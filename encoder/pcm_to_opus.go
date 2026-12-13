/*
 * PCM to Opus encoder
 * Copyright (c) 2026 kevinzang
 * SPDX-License-Identifier: MIT
 */

package encoder

import (
	"fmt"
	"slices"

	"github.com/lalmax-pro/go-audiokit/internal/pcm"
	"github.com/thesyncim/gopus"
)

const (
	opusOutputSampleRate = 48000
	defaultOpusFrameSize = 960 // 20 ms at 48 kHz
	maxOpusPacketBytes   = 4000
)

// PCMToOpusConfig configures raw PCM to raw Opus packet encoding.
type PCMToOpusConfig struct {
	// InputSampleRate is the input PCM sample rate. Defaults to SampleRate.
	InputSampleRate uint32
	// InputChannels is the input PCM channel count. Defaults to Channels.
	InputChannels uint8
	// SampleRate is the Opus encoder input sample rate. Only 48000 is currently supported.
	SampleRate uint32
	// Channels is the output Opus channel count. Must be 1 or 2.
	Channels uint8
	// BitDepth is the PCM input bit depth. Only signed 16-bit little-endian PCM is currently supported.
	BitDepth uint32
	// Bitrate is the target Opus bitrate in bits per second. Zero keeps the encoder default.
	Bitrate int
	// Complexity is the Opus complexity level 0-10. Zero keeps the encoder default.
	Complexity int
}

// PCMToOpusEncoder encodes signed 16-bit little-endian PCM into raw Opus packets.
type PCMToOpusEncoder struct {
	enc            *gopus.Encoder
	converter      *pcm.Converter
	outputChannels int
	pending        []int16
	packetBuf      []byte
	finalized      bool
}

// NewPCMToOpusEncoder creates a pure Go PCM to Opus encoder.
func NewPCMToOpusEncoder(config PCMToOpusConfig) (*PCMToOpusEncoder, error) {
	if config.SampleRate == 0 {
		config.SampleRate = opusOutputSampleRate
	}
	if config.SampleRate != opusOutputSampleRate {
		return nil, fmt.Errorf("opus encoder currently supports only %d Hz output, got %d", opusOutputSampleRate, config.SampleRate)
	}
	if config.Channels == 0 {
		config.Channels = 1
	}
	if config.InputSampleRate == 0 {
		config.InputSampleRate = config.SampleRate
	}
	if config.InputChannels == 0 {
		config.InputChannels = config.Channels
	}
	converter, err := pcm.NewConverter(
		pcm.Format{SampleRate: config.InputSampleRate, Channels: config.InputChannels, BitDepth: config.BitDepth},
		pcm.Format{SampleRate: config.SampleRate, Channels: config.Channels},
	)
	if err != nil {
		return nil, err
	}
	opusEnc, err := gopus.NewEncoder(gopus.EncoderConfig{
		SampleRate:  opusOutputSampleRate,
		Channels:    int(config.Channels),
		Application: gopus.ApplicationRestrictedCelt,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create opus encoder: %w", err)
	}
	if err = opusEnc.SetFrameSize(defaultOpusFrameSize); err != nil {
		return nil, fmt.Errorf("failed to set opus frame size: %w", err)
	}
	if config.Bitrate > 0 {
		if err = opusEnc.SetBitrate(config.Bitrate); err != nil {
			return nil, fmt.Errorf("failed to set opus bitrate: %w", err)
		}
	}
	if config.Complexity > 0 {
		if err = opusEnc.SetComplexity(config.Complexity); err != nil {
			return nil, fmt.Errorf("failed to set opus complexity: %w", err)
		}
	}

	return &PCMToOpusEncoder{enc: opusEnc, converter: converter,
		outputChannels: int(config.Channels),
		packetBuf:      make([]byte, maxOpusPacketBytes),
	}, nil
}

// Encode encodes any complete frames from the input PCM and returns raw Opus packets.
// A partial interleaved PCM sample frame is buffered until more input arrives.
func (e *PCMToOpusEncoder) Encode(in []byte) ([][]byte, error) {
	var packets [][]byte
	if err := e.EncodeTo(in, func(packet []byte) error {
		packets = append(packets, slices.Clone(packet))
		return nil
	}); err != nil {
		return nil, err
	}
	return packets, nil
}

// EncodeTo encodes complete PCM frames and passes each raw Opus packet to emit.
// Packet storage belongs to the encoder and is only valid until emit returns.
// Copy packets you need to retain. Do not call this encoder from inside emit.
// If emit returns an error, the current packet is consumed; EncodeTo can be
// called with nil input to drain any complete frames still buffered.
func (e *PCMToOpusEncoder) EncodeTo(in []byte, emit func([]byte) error) error {
	if e.enc == nil {
		return ErrEncoderNotInitialized
	}
	if e.finalized {
		return fmt.Errorf("opus encoder is finalized")
	}
	if emit == nil {
		return fmt.Errorf("opus packet callback is nil")
	}
	e.pending = e.converter.Append(e.pending, in)
	return e.encodePending(emit)
}

// Flush zero-pads and encodes any remaining partial frame.
func (e *PCMToOpusEncoder) Flush() ([][]byte, error) {
	return e.flush(0)
}

// FlushWithLookahead encodes the remaining PCM and feeds the encoder enough
// silence to release its delayed audio. An Ogg muxer can trim the result to
// OutputSamples using Lookahead and the final granule position.
func (e *PCMToOpusEncoder) FlushWithLookahead() ([][]byte, error) {
	return e.flush(e.Lookahead())
}

func (e *PCMToOpusEncoder) flush(lookahead int) ([][]byte, error) {
	if e.enc == nil {
		return nil, ErrEncoderNotInitialized
	}
	if e.finalized {
		return nil, nil
	}
	pending, err := e.converter.Flush(e.pending)
	if err != nil {
		return nil, err
	}
	e.pending = pending
	frameSamples := defaultOpusFrameSize * e.outputChannels
	paddedLength := len(e.pending) + lookahead*e.outputChannels
	paddedLength = (paddedLength + frameSamples - 1) / frameSamples * frameSamples
	oldLength := len(e.pending)
	e.pending = slices.Grow(e.pending, paddedLength-oldLength)[:paddedLength]
	clear(e.pending[oldLength:])
	var packets [][]byte
	if err := e.encodePending(func(packet []byte) error {
		packets = append(packets, slices.Clone(packet))
		return nil
	}); err != nil {
		return nil, err
	}
	e.finalized = true
	return packets, nil
}

// OutputSamples is the number of valid PCM sample frames at 48 kHz, excluding
// the codec's lookahead and frame padding. Fractional frames are rounded to nearest.
func (e *PCMToOpusEncoder) OutputSamples() uint64 {
	if e.converter == nil {
		return 0
	}
	return e.converter.OutputSamples()
}

// Lookahead reports the encoder delay in 48 kHz sample frames.
func (e *PCMToOpusEncoder) Lookahead() int {
	if e.enc == nil {
		return 0
	}
	return e.enc.Lookahead()
}

// Close releases encoder resources.
func (e *PCMToOpusEncoder) Close() error {
	e.enc = nil
	e.pending = nil
	e.converter = nil
	e.packetBuf = nil
	return nil
}

func (e *PCMToOpusEncoder) encodePending(emit func([]byte) error) error {
	frameSamples := defaultOpusFrameSize * e.outputChannels
	pending := e.pending
	defer func() {
		e.pending = e.pending[:copy(e.pending, pending)]
	}()
	for len(pending) >= frameSamples {
		n, err := e.enc.EncodeInt16(pending[:frameSamples], e.packetBuf)
		if err != nil {
			return fmt.Errorf("opus encode failed: %w", err)
		}
		pending = pending[frameSamples:]
		if n > 0 {
			if err := emit(e.packetBuf[:n:n]); err != nil {
				return err
			}
		}
	}
	return nil
}
