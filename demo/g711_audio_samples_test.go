package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
)

func TestDemoG711ToAACWritesADTS(t *testing.T) {
	for _, tc := range []struct {
		file, law string
	}{
		{"voice-8k.alaw", "alaw"},
		{"voice-8k.mulaw", "ulaw"},
	} {
		t.Run(tc.law, func(t *testing.T) {
			input := filepath.Join("../testdata/audio", tc.file)
			out := filepath.Join(t.TempDir(), "output.aac")
			if err := (fileOptions{input: input, output: out, from: "g711", to: "aac", law: tc.law, sampleRate: 8000, channels: 1, depth: 16}).run(); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			src, err := os.ReadFile(input)
			if err != nil {
				t.Fatal(err)
			}
			enc, err := api.NewG711ToAACEncoder(tc.law, 1, 8000)
			if err != nil {
				t.Fatal(err)
			}
			defer enc.Close()
			want, err := enc.Encode(src)
			if err != nil {
				t.Fatal(err)
			}
			tail, err := enc.Flush()
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, tail...)
			if len(got) < 7 || got[0] != 0xff || got[1]&0xf6 != 0xf0 || !bytes.Equal(got, want) {
				t.Fatalf("demo output was not the expected complete ADTS stream: %d bytes, want %d", len(got), len(want))
			}
		})
	}
}
