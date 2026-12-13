package api_test

import (
	"fmt"
	"io"
	"path/filepath"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
)

// Use the same recorded input across decoder versions. One operation
// processes a whole clip on an already initialized stream.
func BenchmarkReferenceAAC(b *testing.B) {
	for _, tc := range []struct {
		name, path string
		samples    int
	}{
		{"LC", "voice-48k.adts.aac", 41984},
		{"HEv1", "../he/tone48-v1.adts", 149504},
		{"HEv2", "../he/tone48-v2.adts", 149504},
	} {
		b.Run(tc.name, func(b *testing.B) {
			data := sample(b, tc.path)
			d, err := api.NewAACStreamDecoder(api.AACDecoderConfig{Transport: api.AACTransportADTS})
			if err != nil {
				b.Fatal(err)
			}
			defer d.Close()
			run := func() {
				v, err := d.DecodeChunkToWriter(data, io.Discard)
				if err != nil {
					b.Fatal(err)
				}
				if int(v.Samples) != tc.samples || v.Channels != 2 || v.SampleRate != 48000 {
					b.Fatalf("unexpected decode: %d frames, %d samples, %d Hz, %d ch", v.Frames, v.Samples, v.SampleRate, v.Channels)
				}
			}
			run()
			b.SetBytes(int64(tc.samples * 4))
			b.ReportAllocs()
			for b.Loop() {
				run()
			}
		})
	}
}

func BenchmarkContainerFiles(b *testing.B) {
	config := api.FileConfig{PCM: api.PCMConfig{SampleRate: 48000, Channels: 2, BitDepth: 16}}
	for _, tc := range []struct {
		name, src string
		from, to  api.AudioFormat
	}{
		{"ALACEncode", "voice-48k-stereo.s16le", api.FormatPCM, api.FormatALAC},
		{"ALACDecode", "voice-48k.alac.m4a", api.FormatALAC, api.FormatPCM},
		{"VorbisEncode", "voice-48k-stereo.s16le", api.FormatPCM, api.FormatOggVorbis},
		{"VorbisDecode", "voice-48k.vorbis.ogg", api.FormatOggVorbis, api.FormatPCM},
	} {
		b.Run(tc.name, func(b *testing.B) {
			in := filepath.Join("..", "testdata", "audio", tc.src)
			out := filepath.Join(b.TempDir(), fmt.Sprint("clip.", tc.to))
			b.ReportAllocs()
			for b.Loop() {
				if err := api.TranscodeFile(in, out, tc.from, tc.to, config); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
