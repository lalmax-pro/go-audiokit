package encoder

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

func TestOpusEncodeToMatchesOwnedPackets(t *testing.T) {
	configs := []PCMToOpusConfig{
		{InputSampleRate: 48000, InputChannels: 1, Channels: 1, Bitrate: 32000, Complexity: 10},
		{InputSampleRate: 44100, InputChannels: 2, Channels: 2, Bitrate: 64000, Complexity: 10},
		{InputSampleRate: 16000, InputChannels: 1, Channels: 2, Bitrate: 64000, Complexity: 5},
		{InputSampleRate: 48000, InputChannels: 2, Channels: 1, Bitrate: 32000, Complexity: 10},
	}
	for _, cfg := range configs {
		owned, err := NewPCMToOpusEncoder(cfg)
		if err != nil {
			t.Fatal(err)
		}
		stream, err := NewPCMToOpusEncoder(cfg)
		if err != nil {
			t.Fatal(err)
		}
		pcm := make([]byte, 2*int(cfg.InputChannels)*4007)
		for i := range pcm {
			pcm[i] = byte(i*53 + 11)
		}
		var output, expected [][]byte
		copyPacket := func(p []byte) error {
			output = append(output, slices.Clone(p))
			return nil
		}
		for offset := 0; offset < len(pcm); offset += 257 {
			in := pcm[offset:min(offset+257, len(pcm))]
			got, err := owned.Encode(in)
			if err != nil {
				t.Fatal(err)
			}
			expected = append(expected, got...)
			if err := stream.EncodeTo(in, copyPacket); err != nil {
				t.Fatal(err)
			}
		}
		ownTail, err := owned.FlushWithLookahead()
		if err != nil {
			t.Fatal(err)
		}
		toTail, err := stream.FlushWithLookahead()
		if err != nil {
			t.Fatal(err)
		}
		expected = append(expected, ownTail...)
		output = append(output, toTail...)
		if !slices.EqualFunc(expected, output, bytes.Equal) || len(output) < 2 || owned.OutputSamples() != stream.OutputSamples() {
			t.Fatalf("packet or duration mismatch at %d Hz, input=%d channels, output=%d channels", cfg.InputSampleRate, cfg.InputChannels, cfg.Channels)
		}
	}
}

func TestOpusEncodeToCallbackErrorConsumesOnlyOnePacket(t *testing.T) {
	cfg := PCMToOpusConfig{InputSampleRate: 48000, Channels: 1, Bitrate: 32000, Complexity: 10}
	stream, err := NewPCMToOpusEncoder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	owned, err := NewPCMToOpusEncoder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]byte, 6*960)
	want, err := owned.Encode(pcm)
	if err != nil || len(want) != 3 {
		t.Fatalf("owned stream: packets=%d err=%v", len(want), err)
	}
	stop := errors.New("sink stopped")
	if err := stream.EncodeTo(pcm, func([]byte) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("got %v, want callback error", err)
	}
	var remaining [][]byte
	if err := stream.EncodeTo(nil, func(p []byte) error {
		remaining = append(remaining, slices.Clone(p))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(want[1:], remaining, bytes.Equal) {
		t.Fatalf("remaining packets = %d; want two subsequent packets", len(remaining))
	}
}
