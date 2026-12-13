/*
 * G.711 Encoder API
 * Copyright (c) 2025 kevinzang
 * SPDX-License-Identifier: MIT
 */

package api

import (
	"fmt"
	"io"

	"github.com/lalmax-pro/go-audiokit/decoder"
	"github.com/lalmax-pro/go-audiokit/encoder"
	"github.com/lalmax-pro/go-audiokit/g711"
	"github.com/lalmax-pro/go-audiokit/internal/pcm"
)

// G711Encoder converts fragmented s16le input to A-law or µ-law bytes.
type G711Encoder struct {
	law       g711.G711Type
	converter *pcm.Converter
	scratch   []int16
	finalized bool
}

// G711EncoderConfig describes optional PCM resampling and stereo-to-mono
// conversion before encoding. Zero input values use the output values.
type G711EncoderConfig struct {
	InputSampleRate  uint32
	InputChannels    uint8
	OutputSampleRate uint32
	OutputChannels   uint8
}

// EncodeG711 encodes s16le PCM as G.711 A-law or µ-law.
func EncodeG711(pcm []byte, g711Type string) ([]byte, error) {
	enc, err := NewG711Encoder(g711Type)
	if err != nil {
		return nil, err
	}
	defer enc.Close()
	if len(pcm)%2 != 0 {
		return nil, fmt.Errorf("incomplete 16-bit PCM sample")
	}
	return enc.Encode(pcm)
}

func parseG711Law(law string) (g711.G711Type, error) {
	switch law {
	case "alaw", "pcma", "ALaw", "A-law":
		return g711.TPALaw, nil
	case "ulaw", "pcmu", "ULaw", "U-law":
		return g711.TPULaw, nil
	default:
		return 0, fmt.Errorf("unsupported G.711 law: %q", law)
	}
}

// NewG711Encoder creates an alaw/pcma or ulaw/pcmu encoder for signed
// 16-bit little-endian PCM.
func NewG711Encoder(law string) (*G711Encoder, error) {
	return NewG711EncoderWithConfig(law, G711EncoderConfig{})
}

// NewG711EncoderWithConfig supports mono/stereo conversion and resampling.
// Unspecified output parameters inherit the source layout. With no layout
// specified, each 16-bit sample is companded independently.
func NewG711EncoderWithConfig(law string, config G711EncoderConfig) (*G711Encoder, error) {
	t, err := parseG711Law(law)
	if err != nil {
		return nil, err
	}
	if config.OutputSampleRate == 0 {
		config.OutputSampleRate = config.InputSampleRate
	}
	if config.OutputSampleRate == 0 {
		config.OutputSampleRate = 8000
	}
	if config.OutputChannels == 0 {
		config.OutputChannels = config.InputChannels
	}
	if config.OutputChannels == 0 {
		config.OutputChannels = 1
	}
	if config.InputSampleRate == 0 {
		config.InputSampleRate = config.OutputSampleRate
	}
	if config.InputChannels == 0 {
		config.InputChannels = config.OutputChannels
	}
	c, err := pcm.NewConverter(PCMConfig{SampleRate: config.InputSampleRate, Channels: config.InputChannels},
		PCMConfig{SampleRate: config.OutputSampleRate, Channels: config.OutputChannels})
	if err != nil {
		return nil, err
	}
	return &G711Encoder{law: t, converter: c}, nil
}

// NewG711ToAACEncoder creates an ADTS AAC encoder for alaw/pcma or ulaw/pcmu
// input with the given channel count and sample rate.
func NewG711ToAACEncoder(law string, channels uint8, sampleRate uint32) (*UniversalAACEncoder, error) {
	t, err := parseG711Law(law)
	if err != nil {
		return nil, err
	}
	codec := uint8(decoder.MuLaw)
	if t == g711.TPALaw {
		codec = decoder.ALaw
	}
	return encoder.NewG711ToAACTranscoder(codec, channels, sampleRate)
}

func encodeG711PCM(dst io.Writer, src io.Reader, info PCMInfo, law string) error {
	enc, err := NewG711EncoderWithConfig(law, G711EncoderConfig{InputSampleRate: info.SampleRate, InputChannels: info.Channels})
	if err != nil {
		return err
	}
	return encodePCM16(dst, src, info, enc)
}

// Encode retains a partial sample frame across calls. Flush validates the tail.
func (e *G711Encoder) Encode(data []byte) ([]byte, error) {
	return e.AppendEncode(nil, data)
}

// AppendEncode appends G.711 bytes to caller-owned storage.
func (e *G711Encoder) AppendEncode(dst, data []byte) ([]byte, error) {
	if e.converter == nil || e.finalized {
		return dst, fmt.Errorf("G.711 encoder is closed or flushed")
	}
	e.scratch = e.converter.Append(e.scratch[:0], data)
	return e.compand(dst, e.scratch)
}

func (e *G711Encoder) compand(dst []byte, samples []int16) ([]byte, error) {
	n := len(dst)
	out := append(dst, make([]byte, len(samples))...)
	_, err := g711.Encode(out[n:], samples, len(samples), e.law)
	return out, err
}

// Flush emits remaining resampled frames and ends the stream.
func (e *G711Encoder) Flush() ([]byte, error) {
	if e.converter == nil {
		return nil, fmt.Errorf("G.711 encoder is closed")
	}
	if e.finalized {
		return nil, nil
	}
	samples, err := e.converter.Flush(e.scratch[:0])
	if err != nil {
		return nil, err
	}
	e.finalized = true
	return e.compand(nil, samples)
}

func (e *G711Encoder) Close() error {
	e.converter = nil
	e.scratch = nil
	return nil
}
