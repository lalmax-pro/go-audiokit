/*
 * Raw PCM Provider - Pass-through provider for raw PCM data
 * Copyright (c) 2025 kevinzang
 * SPDX-License-Identifier: MIT
 */

package encoder

// RawPCMProvider provides raw PCM data without any decoding
// This is useful when the input is already in PCM format
type RawPCMProvider struct {
	audioInfo AudioInfo
}

// NewRawPCMProvider creates a pass-through PCM provider
func NewRawPCMProvider(sampleRate uint32, channels uint8, bitDepth uint32) *RawPCMProvider {
	return &RawPCMProvider{
		audioInfo: AudioInfo{
			SampleRate: sampleRate,
			Channels:   channels,
			BitDepth:   bitDepth,
		},
	}
}

// DecodeToPCM borrows the caller's input for this synchronous call.
func (p *RawPCMProvider) DecodeToPCM(input []byte) ([]byte, error) {
	return input, nil
}

// GetAudioInfo returns audio stream information
func (p *RawPCMProvider) GetAudioInfo() AudioInfo {
	return p.audioInfo
}

// Close releases resources (nothing to do for raw PCM)
func (p *RawPCMProvider) Close() error {
	return nil
}

func (p *RawPCMProvider) ChunkSize() int  { return 0 }
func (p *RawPCMProvider) CheckEnd() error { return nil }
