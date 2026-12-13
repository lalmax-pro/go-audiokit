package api_test

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
)

func TestMP3AudioSampleConversionsDrainInput(t *testing.T) {
	input, err := os.ReadFile("../testdata/audio/voice-44k.mp3")
	if err != nil {
		t.Fatal(err)
	}
	p, err := api.NewMP3Decoder(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	info := p.Info()
	pcm, err := io.ReadAll(p)
	if err != nil {
		t.Fatal(err)
	}
	samples := len(pcm) / 4 // signed 16-bit interleaved stereo
	if info.SampleRate != 44100 || info.Channels != 2 || samples < 35000 || samples > 48000 {
		t.Fatalf("decoded %d PCM frames at %+v, expected roughly one second of stereo PCM", samples, info)
	}
	for name, encode := range map[string]func([]byte) ([]byte, error){
		"PCMA": api.MP3ToPCMABytes, "PCMU": api.MP3ToPCMUBytes,
	} {
		out, err := encode(input)
		if err != nil || len(out) != len(pcm)/2 {
			t.Fatalf("%s: %d bytes (want %d), error: %v", name, len(out), len(pcm)/2, err)
		}
	}
	adts, err := api.MP3ToAACBytes(input)
	if err != nil {
		t.Fatal(err)
	}
	result, err := api.AACDecoderDecodeAll(adts, api.AACDecoderConfig{Transport: api.AACTransportADTS})
	if err != nil {
		t.Fatal(err)
	}
	const aacFrameSamples = 1024
	wantFrames := (samples+aacFrameSamples-1)/aacFrameSamples + 1 // encoder priming
	if result.SampleRate != 44100 || result.Channels != 2 || result.Frames != wantFrames {
		t.Fatalf("AAC output has %d frames at %d Hz, %d ch; want %d frames at 44100 Hz, 2 ch",
			result.Frames, result.SampleRate, result.Channels, wantFrames)
	}
}
