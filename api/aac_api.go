/*
 * AAC Encoder/Decoder API
 * Copyright (c) 2025 kevinzang
 * SPDX-License-Identifier: MIT
 */

package api

import (
	"io"

	"github.com/lalmax-pro/go-audiokit/encoder"
	"github.com/lalmax-pro/go-audiokit/g726"
)

// UniversalAACEncoder consumes chunks of one stream or one raw Opus packet
// per Encode call. Flush once at end of input, then Close.
type UniversalAACEncoder = encoder.AACTranscoder

// NewOpusToAACEncoder decodes one Opus packet at a time at the requested rate.
func NewOpusToAACEncoder(sampleRate, channels int) (*UniversalAACEncoder, error) {
	return encoder.NewOpusToAACTranscoder(sampleRate, channels)
}

// NewG726ToAACEncoder accepts 8 kHz mono AAL2-packed G.726.
func NewG726ToAACEncoder(channels uint8, sampleRate uint32, bits g726.BitsPerSample) (*UniversalAACEncoder, error) {
	return encoder.NewG726ToAACTranscoder(channels, sampleRate, bits)
}

// NewPCMToAACEncoder encodes interleaved s16le PCM to ADTS AAC-LC.
// A zero bit depth defaults to 16.
func NewPCMToAACEncoder(sampleRate uint32, channels uint8, bitDepth uint32) (*UniversalAACEncoder, error) {
	return encoder.NewPCMToAACTranscoder(sampleRate, channels, bitDepth)
}

// AACEncodeOptions controls the ADTS AAC-LC encoder. The zero value uses
// joint stereo for two channels and separate elements for surround audio.
type AACEncodeOptions struct {
	// IndependentStereo trades joint coding for parallel left/right encoding.
	// It requires stereo input and benefits from at least two available cores.
	IndependentStereo bool
}

// NewPCMToAACEncoderWithOptions encodes interleaved PCM using the supplied options.
func NewPCMToAACEncoderWithOptions(rate uint32, channels uint8, depth uint32, opts AACEncodeOptions) (*UniversalAACEncoder, error) {
	cfg := encoder.DefaultAACEncoderConfig()
	cfg.IndependentStereo = opts.IndependentStereo
	return encoder.NewAACTranscoder(encoder.NewRawPCMProvider(rate, channels, depth), cfg)
}

func encodeAACPCM(dst io.Writer, src io.Reader, info PCMInfo, opts AACEncodeOptions) error {
	enc, err := NewPCMToAACEncoderWithOptions(info.SampleRate, info.Channels, 16, opts)
	if err != nil {
		return err
	}
	return encodePCM16(dst, src, info, enc)
}
