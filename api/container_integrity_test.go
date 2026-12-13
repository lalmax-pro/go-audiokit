package api_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
)

func TestALACPacketBoundaries(t *testing.T) {
	for _, depth := range []uint32{16, 24} {
		for _, channels := range []uint8{1, 2} {
			for _, frames := range []int{1, 32, 33, 4095, 4096, 4097, 12345} {
				t.Run(fmt.Sprintf("%dbit-%dch-%d", depth, channels, frames), func(t *testing.T) {
					stride := int(channels) * int(depth/8)
					src := make([]byte, frames*stride)
					rng := rand.New(rand.NewPCG(23, 999))
					// Silence runs interrupted by full scale transitions, followed by
					// incompressible data to exercise fallback to verbatim packets.
					for i := range src {
						switch {
						case i >= 4096*stride:
							src[i] = byte(rng.Uint32())
						case i/stride%171 == 0:
							src[i] = 0x7f
						case i/stride%171 == 1:
							src[i] = 0x80
						case i/stride%171 == 2:
							src[i] = 0xff
						}
					}
					// Equal high bytes may use a stereo matrix even when the
					// verbatim low bytes in the two channels differ.
					if depth == 24 && channels == 2 {
						for j := 0; j < min(4096, frames); j++ {
							src[j*stride] = byte(j)
							src[j*stride+3] = byte(j * 3)
						}
					}
					path := filepath.Join(t.TempDir(), "edge.m4a")
					out, err := os.Create(path)
					if err != nil {
						t.Fatal(err)
					}
					err = api.PCMToALAC(out, bytes.NewReader(src), api.PCMConfig{SampleRate: 48000, Channels: channels, BitDepth: depth})
					closeErr := out.Close()
					if err != nil || closeErr != nil {
						t.Fatalf("encode: %v close: %v", err, closeErr)
					}
					encoded, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					d, err := api.NewALACDecoder(bytes.NewReader(encoded), int64(len(encoded)))
					if err != nil {
						t.Fatal(err)
					}
					defer d.Close()
					got, err := io.ReadAll(d)
					if err != nil || !bytes.Equal(got, src) || d.Info().TotalSamples != uint64(frames) {
						t.Fatalf("invalid round trip: %v, %d bytes, %+v", err, len(got), d.Info())
					}
					if os.Getenv("AUDIOKIT_REFERENCE") == "1" {
						raw, err := exec.Command("ffmpeg", "-v", "error", "-xerror", "-i", path, "-f", fmt.Sprintf("s%dle", depth), "-").Output()
						if err != nil || !bytes.Equal(raw, src) {
							t.Fatalf("FFmpeg round trip: %v, %d bytes", err, len(raw))
						}
					}
				})
			}
		}
	}
}

func TestVorbisShortAndTail(t *testing.T) {
	for _, frames := range []int{1, 511, 512, 513, 1024, 1025} {
		for _, channels := range []uint8{1, 2} {
			src := make([]byte, frames*int(channels)*3)
			for i := range src {
				src[i] = byte(i * 109)
			}
			var output bytes.Buffer
			err := api.PCMToOggVorbis(&output, bytes.NewReader(src), api.PCMConfig{SampleRate: 44100, Channels: channels, BitDepth: 24})
			if err != nil {
				t.Fatal(err)
			}
			d, err := api.NewOggVorbisDecoder(bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			n, err := io.Copy(io.Discard, d)
			d.Close()
			if err != nil || n != int64(frames)*int64(channels)*2 {
				t.Fatalf("%d frames %d channels, %d bytes: %v", frames, channels, n, err)
			}
		}
	}
}

// Use a different signal in the middle of an otherwise dual-mono stream.
// The overlap must follow the mode changes in both directions.
func TestVorbisStereoTransitions(t *testing.T) {
	const frames = 8192
	src := make([]byte, frames*4)
	for i := range frames {
		left := int16(7600 * math.Sin(float64(i)*.032))
		right := left
		if i >= 2048 && i < 4096 {
			right = int16(6000 * math.Sin(float64(i)*.07))
		}
		binary.LittleEndian.PutUint16(src[4*i:], uint16(left))
		binary.LittleEndian.PutUint16(src[4*i+2:], uint16(right))
	}
	var encoded bytes.Buffer
	if err := api.PCMToOggVorbis(&encoded, bytes.NewReader(src), api.PCMConfig{SampleRate: 48000, Channels: 2}); err != nil {
		t.Fatal(err)
	}
	d, err := api.NewOggVorbisDecoder(bytes.NewReader(encoded.Bytes()), int64(encoded.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	decoded, err := io.ReadAll(d)
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, pcm []byte) {
		if len(pcm) != len(src) {
			t.Fatalf("%s: %d bytes, want %d", name, len(pcm), len(src))
		}
		for j := 0; j < frames; j += 512 {
			for ch := range 2 {
				var noise, energy float64
				for i := j; i < j+512; i++ {
					x := stereoSample(src, i, ch)
					diff := x - stereoSample(pcm, i, ch)
					noise += diff * diff
					energy += x * x
				}
				if noise > energy*.001 {
					t.Fatalf("%s ch%d at %d: %.2f dB SNR", name, ch, j, 10*math.Log10(energy/noise))
				}
			}
		}
	}
	check("Go", decoded)
	if os.Getenv("AUDIOKIT_REFERENCE") == "1" {
		cmd := exec.Command("ffmpeg", "-v", "error", "-xerror", "-f", "ogg", "-i", "pipe:0", "-f", "s16le", "-")
		cmd.Stdin = bytes.NewReader(encoded.Bytes())
		pcm, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		check("FFmpeg", pcm)
	}
}
