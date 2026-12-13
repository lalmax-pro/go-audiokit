package api_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/lalmax-pro/go-audiokit/api"
)

func TestFLACStreamingRoundTrip(t *testing.T) {
	for _, test := range []struct {
		name   string
		config api.PCMConfig
	}{
		{"mono16", api.PCMConfig{SampleRate: 8000, Channels: 1, BitDepth: 16}},
		{"stereo24", api.PCMConfig{SampleRate: 44100, Channels: 2, BitDepth: 24}},
	} {
		t.Run(test.name, func(t *testing.T) {
			const samples = 4801
			config := test.config
			pcm := make([]byte, samples*int(config.Channels)*int(config.BitDepth/8))
			for i := range pcm {
				pcm[i] = byte(i*41 ^ i/911)
			}
			var compressed bytes.Buffer
			if err := api.PCMToFLAC(&compressed, iotest.OneByteReader(bytes.NewReader(pcm)), config); err != nil {
				t.Fatal(err)
			}
			var decoded bytes.Buffer
			info, err := api.FLACToPCM(&decoded, iotest.OneByteReader(bytes.NewReader(compressed.Bytes())))
			if err != nil {
				t.Fatal(err)
			}
			if info.SampleRate != config.SampleRate || info.Channels != config.Channels || info.BitDepth != config.BitDepth {
				t.Fatalf("wrong FLAC info: %+v", info)
			}
			if !bytes.Equal(decoded.Bytes(), pcm) {
				t.Fatal("FLAC round trip changed the PCM")
			}
		})
	}
}

func TestFLACFileRoundTripAndErrors(t *testing.T) {
	const samples = 4801
	dir := t.TempDir()
	source := filepath.Join(dir, "input.pcm")
	compressed := filepath.Join(dir, "output.flac")
	decoded := filepath.Join(dir, "decoded.pcm")
	config := api.PCMConfig{SampleRate: 192000, Channels: 2}
	pcm := bytes.Repeat([]byte{0x44, 0x55, 0x66, 0x77}, samples)
	if err := os.WriteFile(source, pcm, 0600); err != nil {
		t.Fatal(err)
	}
	if err := api.EncodeFile(source, compressed, api.FormatFLAC, config); err != nil {
		t.Fatal(err)
	}
	flac, err := os.ReadFile(compressed)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := api.NewFLACDecoder(bytes.NewReader(flac))
	if err != nil {
		t.Fatal(err)
	}
	if got := stream.Info().TotalSamples; got != samples {
		t.Fatalf("total samples = %d, want %d", got, samples)
	}
	if err := api.DecodeFile(compressed, decoded, api.FormatFLAC); err != nil {
		t.Fatal(err)
	}
	result, err := os.ReadFile(decoded)
	if err != nil || !bytes.Equal(result, pcm) {
		t.Fatalf("wrong decoded PCM: %d bytes, error %v", len(result), err)
	}
	var aac bytes.Buffer
	if err := api.FLACToAAC(&aac, bytes.NewReader(flac)); err == nil || !strings.Contains(err.Error(), "192000") || aac.Len() != 0 {
		t.Fatalf("unsupported sample rate must fail before encoding: %v", err)
	}
	if err := api.DecodeFile(compressed, compressed, api.FormatFLAC); err == nil {
		t.Fatal("conversion accepted identical input/output")
	}
	truncated := filepath.Join(dir, "truncated.flac")
	if err := os.WriteFile(truncated, flac[:len(flac)-1], 0600); err != nil {
		t.Fatal(err)
	}
	if err := api.DecodeFile(truncated, decoded, api.FormatFLAC); err == nil {
		t.Fatal("conversion accepted truncated FLAC")
	}
	result, err = os.ReadFile(decoded)
	if err != nil || !bytes.Equal(result, pcm) {
		t.Fatalf("failed conversion replaced existing output: %v", err)
	}
	if err := api.PCMToFLAC(&bytes.Buffer{}, bytes.NewReader(pcm[:len(pcm)-1]), config); err == nil {
		t.Fatal("conversion accepted an incomplete PCM sample")
	}
}
