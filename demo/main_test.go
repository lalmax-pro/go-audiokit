package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
)

func TestDecodeOpusToPCM(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "tone.pcm")
	opusPath := filepath.Join(dir, "tone.ogg")
	outPath := filepath.Join(dir, "tone.pcm.out")

	if err := os.WriteFile(inputPath, makeTonePCM(48000, 1, 48000/10), 0o644); err != nil {
		t.Fatalf("write input pcm: %v", err)
	}
	if err := (fileOptions{input: inputPath, output: opusPath, from: "pcm", to: "opus", sampleRate: 48000, channels: 1, depth: 16}).run(); err != nil {
		t.Fatalf("encodePCMToOpus failed: %v", err)
	}

	result, err := api.TranscodeFileWithInfo(opusPath, outPath, api.FormatOggOpus, api.FormatPCM, api.FileConfig{})
	if err != nil {
		t.Fatalf("decodeOpusToPCM failed: %v", err)
	}
	if result.TotalSamples != 4800 {
		t.Fatalf("expected 4800 sample frames, got %d", result.TotalSamples)
	}
	if result.SampleRate == 0 {
		t.Fatal("expected sample rate")
	}
	if result.Channels == 0 {
		t.Fatal("expected channels")
	}
	if result.TotalSamples == 0 {
		t.Fatal("expected decoded frames")
	}

	info, err := os.Stat(outPath)
	if err != nil {
		t.Fatalf("expected output file: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("expected non-empty PCM output")
	}
}

func TestEncodePCMToOpus(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "tone.pcm")
	outputPath := filepath.Join(dir, "tone.ogg")
	decodedPath := filepath.Join(dir, "tone_decoded.pcm")

	pcm := makeTonePCM(48000, 1, 48000/10)
	if err := os.WriteFile(inputPath, pcm, 0o644); err != nil {
		t.Fatalf("write input pcm: %v", err)
	}

	if err := (fileOptions{input: inputPath, output: outputPath, from: "pcm", to: "opus", sampleRate: 48000, channels: 1, depth: 16}).run(); err != nil {
		t.Fatalf("encodePCMToOpus failed: %v", err)
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		t.Fatalf("expected opus output: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("expected non-empty opus output")
	}

	result, err := api.TranscodeFileWithInfo(outputPath, decodedPath, api.FormatOggOpus, api.FormatPCM, api.FileConfig{})
	if err != nil {
		t.Fatalf("decode encoded opus failed: %v", err)
	}
	if result.TotalSamples == 0 {
		t.Fatal("expected decoded opus frames")
	}
	if result.SampleRate != 48000 {
		t.Fatalf("expected 48000 Hz output, got %d", result.SampleRate)
	}
}

func TestTranscodeAACToOpus(t *testing.T) {
	dir := t.TempDir()
	pcmPath := filepath.Join(dir, "tone.pcm")
	aacPath := filepath.Join(dir, "tone.aac")
	opusPath := filepath.Join(dir, "tone.ogg")
	decodedPath := filepath.Join(dir, "tone_decoded.pcm")

	if err := os.WriteFile(pcmPath, makeTonePCM(44100, 2, 44100/10), 0o644); err != nil {
		t.Fatalf("write input pcm: %v", err)
	}
	if err := (fileOptions{input: pcmPath, output: aacPath, from: "pcm", to: "aac", sampleRate: 44100, channels: 2, depth: 16}).run(); err != nil {
		t.Fatalf("encodePCM failed: %v", err)
	}
	if err := (fileOptions{input: aacPath, output: opusPath, from: "aac", to: "opus", transport: "auto"}).run(); err != nil {
		t.Fatalf("transcodeAACToOpus failed: %v", err)
	}

	result, err := api.TranscodeFileWithInfo(opusPath, decodedPath, api.FormatOggOpus, api.FormatPCM, api.FileConfig{})
	if err != nil {
		t.Fatalf("decode transcoded opus failed: %v", err)
	}
	if result.TotalSamples == 0 {
		t.Fatal("expected decoded opus frames")
	}
	if result.SampleRate != 48000 {
		t.Fatalf("expected 48000 Hz output, got %d", result.SampleRate)
	}
	if result.Channels != 2 {
		t.Fatalf("expected stereo output, got %d channels", result.Channels)
	}
	pcm, err := os.ReadFile(decodedPath)
	if err != nil {
		t.Fatalf("read decoded PCM: %v", err)
	}
	if len(pcm) == 0 || len(pcm) != int(result.TotalSamples)*int(result.Channels)*2 {
		t.Fatalf("inconsistent PCM: %d bytes, %d samples per channel", len(pcm), result.TotalSamples)
	}
	for channel := 0; channel < 2; channel++ {
		var power float64
		for i := channel * 2; i < len(pcm); i += 4 {
			sample := float64(int16(binary.LittleEndian.Uint16(pcm[i:])))
			power += sample * sample
		}
		if rms := math.Sqrt(power / float64(len(pcm)/4)); rms < 500 {
			t.Fatalf("channel %d is inaudible: RMS %.1f", channel+1, rms)
		}
	}
}

func makeTonePCM(sampleRate, channels, samplesPerChannel int) []byte {
	pcm := make([]byte, samplesPerChannel*channels*2)
	for i := 0; i < samplesPerChannel; i++ {
		sample := int16(math.Sin(2*math.Pi*440*float64(i)/float64(sampleRate)) * 12000)
		for ch := 0; ch < channels; ch++ {
			offset := (i*channels + ch) * 2
			binary.LittleEndian.PutUint16(pcm[offset:], uint16(sample))
		}
	}
	return pcm
}
