package api_test

import (
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
)

// BenchmarkAACLatency times one stream at a time. CPU count controls how
// many cores the encoder can use within a frame. Each input is one block.
func BenchmarkAACLatency(b *testing.B) {
	voice := sample(b, "voice-48k-stereo.s16le")
	voice = voice[:len(voice)/4096*4096]
	for _, tc := range []struct {
		name        string
		channels    uint8
		pcm         []byte
		independent bool
	}{
		{"Stereo", 2, codecBenchmarkPCM(1024, 1024, 2), false},
		{"Speech", 2, voice, false},
		{"Surround", 6, codecBenchmarkPCM(1024, 1024, 6), false},
		{"IndependentStereo", 2, codecBenchmarkPCM(1024, 1024, 2), true},
		{"IndependentSpeech", 2, voice, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			e, err := api.NewPCMToAACEncoderWithOptions(48000, tc.channels, 16, api.AACEncodeOptions{IndependentStereo: tc.independent})
			if err != nil {
				b.Fatal(err)
			}
			defer e.Close()
			stride := 1024 * 2 * int(tc.channels)
			for i := range max(8, len(tc.pcm)/stride) {
				off := i * stride % len(tc.pcm)
				if _, err := e.Encode(tc.pcm[off : off+stride]); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			offset := 0
			for b.Loop() {
				frame, err := e.Encode(tc.pcm[offset : offset+stride])
				if err != nil || len(frame) == 0 {
					b.Fatalf("frame length %d, err %v", len(frame), err)
				}
				offset += stride
				if offset == len(tc.pcm) {
					offset = 0
				}
			}
		})
	}
}
