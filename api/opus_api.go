/*
 * Opus Decoder API
 * Copyright (c) 2025 kevinzang
 * SPDX-License-Identifier: MIT
 */

package api

import (
	"fmt"
	"io"

	"github.com/lalmax-pro/go-audiokit/decoder"
	"github.com/lalmax-pro/go-audiokit/encoder"
	"github.com/lalmax-pro/go-audiokit/internal/pcm"
	"github.com/thesyncim/gopus"
	ogg "github.com/thesyncim/gopus/container/ogg"
)

// =============================================================================
// Opus Packet Decoder
// =============================================================================

// OpusDecoder consumes a single raw Opus packet per call.
type OpusDecoder = decoder.OpusDecoder

// NewOpusDecoder sets the PCM output format for a raw Opus stream.
func NewOpusDecoder(sampleRate, channels int) (*OpusDecoder, error) {
	return decoder.NewOpusDecoder(sampleRate, channels)
}

// DecodeOpusPacket decodes one raw Opus packet as interleaved s16le PCM.
func DecodeOpusPacket(data []byte, sampleRate, channels int) ([]byte, error) {
	dec, err := NewOpusDecoder(sampleRate, channels)
	if err != nil {
		return nil, err
	}
	return dec.Decode(data)
}

// =============================================================================
// Ogg Opus Stream Decoder
// =============================================================================

// OggOpusDecoder Ogg Opus 流解码器
type OggOpusDecoder struct {
	ogg          *ogg.Reader
	decoder      *gopus.Decoder
	packetBuffer []byte
	pcmBuffer    []int16
	skipSamples  int
	channels     int
	lastGranule  uint64
}

// NewOggOpusDecoder 创建 Ogg Opus 解码器
func NewOggOpusDecoder(r io.Reader) (*OggOpusDecoder, error) {
	oggReader, err := ogg.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("failed to create Ogg reader: %w", err)
	}
	if oggReader.Header == nil {
		return nil, fmt.Errorf("missing opus header")
	}
	header := oggReader.Header

	channels := int(header.Channels)
	config := gopus.DefaultDecoderConfig(48000, channels)
	decoder, err := gopus.NewDecoder(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create opus decoder: %w", err)
	}
	if err := decoder.SetGain(int(header.OutputGain)); err != nil {
		return nil, fmt.Errorf("failed to apply Ogg Opus output gain: %w", err)
	}

	return &OggOpusDecoder{
		ogg:          oggReader,
		decoder:      decoder,
		packetBuffer: make([]byte, config.MaxPacketBytes),
		pcmBuffer:    make([]int16, config.MaxPacketSamples*channels),
		skipSamples:  int(header.PreSkip) * channels,
		channels:     channels,
	}, nil
}

// NewOggOpusPCMDecoder reads the valid PCM samples, including pre-skip and end trim.
func NewOggOpusPCMDecoder(src io.Reader) (*PCMDecoder, error) {
	dec, err := NewOggOpusDecoder(src)
	if err != nil {
		return nil, err
	}
	info := PCMInfo{SampleRate: uint32(dec.SampleRate()), Channels: uint8(dec.Channels()), BitDepth: 16}
	return &PCMDecoder{reader: &pcmChunks{next: dec.DecodeChunk}, info: info, cleanup: dec.Close}, nil
}

// DecodeChunk returns the next PCM chunk. The final page may contain several
// packets because its granule position applies to the entire page.
func (d *OggOpusDecoder) DecodeChunk() ([]byte, error) {
	const unknownGranule = ^uint64(0)
	var lastPage []int16
	var endGranule uint64
	for {
		n, granule, err := d.ogg.ReadPacketInto(d.packetBuffer)
		if err == io.EOF {
			if len(lastPage) == 0 {
				return nil, io.EOF
			}
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read Ogg packet: %w", err)
		}
		sampleCount, err := d.decoder.DecodeInt16(d.packetBuffer[:n], d.pcmBuffer)
		if err != nil {
			return nil, fmt.Errorf("Opus decode failed: %w", err)
		}
		decoded := d.pcmBuffer[:sampleCount*d.channels]
		if !d.ogg.EOF() {
			if granule != unknownGranule {
				d.lastGranule = granule
			}
			return d.skipOpusSamples(decoded), nil
		}
		lastPage = append(lastPage, decoded...)
		endGranule = granule
	}

	if endGranule != unknownGranule && endGranule >= d.lastGranule {
		frames := endGranule - d.lastGranule
		if frames < uint64(len(lastPage)/d.channels) {
			lastPage = lastPage[:int(frames)*d.channels]
		}
	}
	return d.skipOpusSamples(lastPage), nil
}

func (d *OggOpusDecoder) skipOpusSamples(samples []int16) []byte {
	n := min(d.skipSamples, len(samples))
	d.skipSamples -= n
	if n == len(samples) {
		return nil
	}
	return pcm.Pack16(samples[n:])
}

// Flush Ogg 解码无需刷新
func (d *OggOpusDecoder) Flush() ([]byte, error) {
	return nil, nil
}

// Close 关闭解码器
func (d *OggOpusDecoder) Close() error {
	return nil
}

// SampleRate 返回采样率
func (d *OggOpusDecoder) SampleRate() int {
	return 48000
}

// Channels 返回通道数
func (d *OggOpusDecoder) Channels() int {
	return d.channels
}

// =============================================================================
// PCM to Opus Encoder
// =============================================================================

// PCMToOpusEncoder encodes interleaved s16le PCM into individual Opus packets.
type PCMToOpusEncoder = encoder.PCMToOpusEncoder
type PCMToOpusConfig = encoder.PCMToOpusConfig

func NewPCMToOpusEncoder(config PCMToOpusConfig) (*PCMToOpusEncoder, error) {
	return encoder.NewPCMToOpusEncoder(config)
}
