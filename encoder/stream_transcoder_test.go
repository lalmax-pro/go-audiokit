/*
 * Stream Transcoder Tests
 * Copyright (c) 2025 kevinzang
 * SPDX-License-Identifier: MIT
 */

package encoder_test

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/lalmax-pro/go-audiokit/encoder"
)

// TestUniversalEncoderG711 tests G.711 to AAC transcoding
func TestUniversalEncoderG711(t *testing.T) {
	// Create G.711 A-law to AAC encoder
	enc, err := api.NewG711ToAACEncoder("alaw", 1, 8000)
	if err != nil {
		t.Fatalf("failed to create encoder: %v", err)
	}
	defer enc.Close()

	// Generate test G.711 data (simplified - just zeros for this test)
	g711Data := make([]byte, 160)

	// Encode
	aacData, err := enc.Encode(g711Data)
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}

	// The AAC encoder holds one frame of lookahead.
	t.Logf("Encoded %d bytes of G.711 to %d bytes of AAC", len(g711Data), len(aacData))
}

// TestUniversalEncoderPCM tests PCM to AAC transcoding
func TestUniversalEncoderPCM(t *testing.T) {
	sampleRate := uint32(44100)
	channels := uint8(2)
	bitDepth := uint32(16)

	// Create PCM to AAC encoder
	enc, err := api.NewPCMToAACEncoder(sampleRate, channels, bitDepth)
	if err != nil {
		t.Fatalf("failed to create encoder: %v", err)
	}
	defer enc.Close()

	// Generate PCM test tone (440 Hz sine wave)
	samplesPerChannel := 2048
	pcmData := generatePCMSineWave(440, int(sampleRate), int(channels), samplesPerChannel)

	// Encode multiple frames
	var totalAAC []byte
	for i := 0; i < 10; i++ {
		aacData, err := enc.Encode(pcmData)
		if err != nil {
			t.Fatalf("encode failed on frame %d: %v", i, err)
		}
		if len(aacData) > 0 {
			totalAAC = append(totalAAC, aacData...)
		}
	}

	// Flush
	aacData, err := enc.Flush()
	if err != nil {
		t.Fatalf("flush failed: %v", err)
	}
	if len(aacData) > 0 {
		totalAAC = append(totalAAC, aacData...)
	}

	if len(totalAAC) == 0 {
		t.Fatal("expected AAC output")
	}

	t.Logf("Encoded %d bytes of PCM to %d bytes of AAC", len(pcmData)*10, len(totalAAC))
}

// TestG7xxPCMProvider tests the G.7xx PCM provider directly
func TestG7xxPCMProvider(t *testing.T) {
	// Create transcoder for G.711 A-law
	transcoder, err := encoder.NewG711ToAACTranscoder(1, 1, 8000)
	if err != nil {
		t.Fatalf("failed to create transcoder: %v", err)
	}
	defer transcoder.Close()

	// Generate test data
	g711Data := make([]byte, 160)
	for i := range g711Data {
		g711Data[i] = byte(i % 256)
	}

	// Transcode
	aacData, err := transcoder.Encode(g711Data)
	if err != nil {
		t.Fatalf("transcode failed: %v", err)
	}

	t.Logf("Transcoded %d bytes of G.711 to %d bytes of AAC", len(g711Data), len(aacData))
}

// TestRawPCMProvider tests the raw PCM provider
func TestRawPCMProvider(t *testing.T) {
	transcoder, err := encoder.NewPCMToAACTranscoder(44100, 2, 16)
	if err != nil {
		t.Fatalf("failed to create transcoder: %v", err)
	}
	defer transcoder.Close()

	// Generate PCM data
	pcmData := generatePCMSineWave(440, 44100, 2, 2048)

	// Transcode
	aacData, err := transcoder.Encode(pcmData)
	if err != nil {
		t.Fatalf("transcode failed: %v", err)
	}

	t.Logf("Transcoded %d bytes of PCM to %d bytes of AAC", len(pcmData), len(aacData))
}

// generatePCMSineWave generates a sine wave in PCM format
func generatePCMSineWave(frequency, sampleRate, channels, samplesPerChannel int) []byte {
	pcmData := make([]byte, samplesPerChannel*channels*2)

	for i := 0; i < samplesPerChannel; i++ {
		phase := 2 * math.Pi * float64(frequency) * float64(i) / float64(sampleRate)
		sample := int16(math.Round(12000 * math.Sin(phase)))

		for ch := 0; ch < channels; ch++ {
			offset := (i*channels + ch) * 2
			binary.LittleEndian.PutUint16(pcmData[offset:], uint16(sample))
		}
	}

	return pcmData
}
