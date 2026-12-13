/*
 * AAC Decoder API implementation
 * Copyright (c) 2025 kevinzang
 * SPDX-License-Identifier: MIT
 */

package api

import (
	"fmt"
	"io"
)

// AACDecoder decodes complete AAC streams with a reusable configuration.
// Each Decode call starts a new stream. For chunks of a single stream, use
// AACStreamDecoder.
type AACDecoder struct {
	config AACDecoderConfig
}

// NewAACDecoder creates a decoder for complete AAC streams.
func NewAACDecoder(config AACDecoderConfig) *AACDecoder {
	return &AACDecoder{config: config}
}

// Decode decodes a complete AAC stream to interleaved s16le PCM.
func (d *AACDecoder) Decode(in []byte) ([]byte, error) {
	return DecodeAAC(in, d.config)
}

// DecodeAAC decodes a complete AAC stream to interleaved s16le PCM.
func DecodeAAC(data []byte, config AACDecoderConfig) ([]byte, error) {
	result, err := AACDecoderDecodeAll(data, config)
	if err != nil {
		return nil, err
	}
	return result.PCM, nil
}

// AACDecoderDecodeAll decodes a complete AAC stream and returns PCM and metadata.
func AACDecoderDecodeAll(aacData []byte, config AACDecoderConfig) (*DecodeResult, error) {
	if len(aacData) == 0 {
		return nil, fmt.Errorf("aac input is empty")
	}

	decoder, err := NewAACStreamDecoder(config)
	if err != nil {
		return nil, err
	}
	defer decoder.Close()

	chunk, err := decoder.DecodeChunk(aacData)
	if err != nil {
		return nil, err
	}

	flushed, err := decoder.Flush()
	if err != nil {
		return nil, err
	}

	result := &DecodeResult{
		PCM:        append(chunk.PCM, flushed.PCM...),
		SampleRate: chunk.SampleRate,
		Channels:   chunk.Channels,
		Frames:     chunk.Frames + flushed.Frames,
		Samples:    chunk.Samples + flushed.Samples,
	}
	if flushed.SampleRate != 0 {
		result.SampleRate = flushed.SampleRate
	}
	if flushed.Channels != 0 {
		result.Channels = flushed.Channels
	}

	return result, nil
}

// NewAACPCMDecoder adapts a continuous AAC byte stream to a PCM reader.
// It reads through the first PCM frame to determine the output layout.
func NewAACPCMDecoder(src io.Reader, config AACDecoderConfig) (*PCMDecoder, error) {
	dec, err := NewAACStreamDecoder(config)
	if err != nil {
		return nil, err
	}
	var info PCMInfo
	var pcm []byte
	collect := func(chunk []byte, rate uint32, channels uint8) error {
		if info.SampleRate == 0 {
			info = PCMInfo{SampleRate: rate, Channels: channels, BitDepth: 16}
			if _, err := info.format().Normalize(6); err != nil {
				return err
			}
			// Reuse space for a small batch of decoded frames.
			pcm = make([]byte, 0, 8*len(chunk))
		} else if info.SampleRate != rate || info.Channels != channels {
			return fmt.Errorf("AAC stream changed sample rate or channel count")
		}
		pcm = append(pcm, chunk...)
		return nil
	}
	buf := make([]byte, 1024)
	done := false
	next := func() ([]byte, error) {
		pcm = pcm[:0]
		for len(pcm) == 0 && !done {
			n, readErr := src.Read(buf)
			if n > 0 {
				if _, err := dec.DecodeChunkFunc(buf[:n], collect); err != nil {
					return nil, err
				}
			}
			if readErr == io.EOF {
				done = true
				if _, err := dec.FlushFunc(collect); err != nil {
					return nil, err
				}
			} else if readErr != nil {
				return nil, readErr
			}
		}
		if len(pcm) == 0 {
			return nil, io.EOF
		}
		return pcm, nil
	}
	first, err := next()
	if err != nil {
		dec.Close()
		if err == io.EOF {
			return nil, fmt.Errorf("AAC input produced no PCM")
		}
		return nil, err
	}
	return &PCMDecoder{reader: &pcmChunks{next: next, pending: first}, info: info, cleanup: dec.Close}, nil
}
