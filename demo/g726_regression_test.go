package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/lalmax-pro/go-audiokit/g726"
)

func TestEncodeG726DoesNotDropFinalFrames(t *testing.T) {
	input := "../g726/testdata/voice_aal2_32k.g726"
	output := filepath.Join(t.TempDir(), "voice.aac")
	if err := (fileOptions{input: input, output: output, from: "g726", to: "aac", rate: "32k", sampleRate: 8000, channels: 1, depth: 16}).run(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := api.NewG726ToAACEncoder(1, 8000, g726.Bits4)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	want, err := enc.Encode(payload)
	if err != nil {
		t.Fatal(err)
	}
	tail, err := enc.Flush()
	if err != nil {
		t.Fatal(err)
	}
	if len(tail) == 0 {
		t.Fatal("fixture did not exercise encoder flush")
	}
	want = append(want, tail...)
	if !bytes.Equal(got, want) {
		t.Fatalf("demo wrote %d bytes; want the complete %d-byte stream", len(got), len(want))
	}
}

func TestG726FileRates(t *testing.T) {
	dir := t.TempDir()
	packed := filepath.Join(dir, "input.g726")
	opts := fileOptions{input: "../testdata/audio/voice-8k-mono.s16le", output: packed, from: "pcm", to: "g726", sampleRate: 8000, channels: 1, depth: 16}
	if err := opts.run(); err != nil {
		t.Fatal(err)
	}
	data := readDemoFile(t, packed)
	if len(data) != 6760/2 {
		t.Fatalf("default G.726 rate should produce 3380 bytes, got %d", len(data))
	}
	opts.input, opts.output, opts.from, opts.to = packed, filepath.Join(dir, "decoded.wav"), "g726", "wav"
	if err := opts.run(); err == nil {
		t.Fatal("accepted raw G.726 without a bitrate")
	}
	opts.rate = "32k"
	if err := opts.run(); err != nil {
		t.Fatal(err)
	}
}
