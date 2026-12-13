package api_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
)

func BenchmarkFLACFiles(b *testing.B) {
	config := api.FileConfig{
		PCM: api.PCMConfig{SampleRate: 48000, Channels: 2, BitDepth: 16},
		AAC: api.AACDecoderConfig{Transport: api.AACTransportADTS},
	}
	for _, route := range []struct {
		name  string
		input string
		from  api.AudioFormat
		to    api.AudioFormat
	}{
		{"PCMToFLAC", "voice-48k-stereo.s16le", api.FormatPCM, api.FormatFLAC},
		{"FLACToPCM", "voice-48k.flac", api.FormatFLAC, api.FormatPCM},
		{"AACToFLAC", "voice-48k.adts.aac", api.FormatAAC, api.FormatFLAC},
		{"FLACToAAC", "voice-48k.flac", api.FormatFLAC, api.FormatAAC},
		{"OggOpusToFLAC", "voice-48k.opus.ogg", api.FormatOggOpus, api.FormatFLAC},
		{"FLACToOggOpus", "voice-48k.flac", api.FormatFLAC, api.FormatOggOpus},
	} {
		b.Run(route.name, func(b *testing.B) {
			input := filepath.Join("..", "testdata", "audio", route.input)
			output := filepath.Join(b.TempDir(), "converted")
			if err := api.TranscodeFile(input, output, route.from, route.to, config); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := api.TranscodeFile(input, output, route.from, route.to, config); err != nil {
					b.Fatal(err)
				}
			}
			info, err := os.Stat(output)
			if err != nil {
				b.Fatal(err)
			}
			if info.Size() == 0 {
				b.Fatal("conversion produced an empty file")
			}
		})
	}
}
