package api_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lalmax-pro/go-audiokit/aac"
	"github.com/lalmax-pro/go-audiokit/api"
)

func heFixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "he", name+".adts"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func stereoSample(pcm []byte, i, c int) float64 {
	return float64(int16(binary.LittleEndian.Uint16(pcm[4*i+2*c:])))
}

// A channel-specific tone must dominate the opposite channel. The fourth
// difference suppresses low frequencies, so simple LC doubling fails too.
func checkSpectrum(t *testing.T, pcm []byte, rate int) {
	t.Helper()
	for c, freq := range []int{440, 990} {
		var realPart, imagPart, otherReal, otherImag, high float64
		for i := rate / 2; i < rate+rate/2; i++ {
			x, y := stereoSample(pcm, i, c), stereoSample(pcm, i, 1-c)
			s, co := math.Sincos(2 * math.Pi * float64(freq*i) / float64(rate))
			realPart += x * co
			imagPart += x * s
			otherReal += y * co
			otherImag += y * s
			d := x - 4*stereoSample(pcm, i-1, c) + 6*stereoSample(pcm, i-2, c) - 4*stereoSample(pcm, i-3, c) + stereoSample(pcm, i-4, c)
			high += d * d
		}
		main, leak := math.Hypot(realPart, imagPart), math.Hypot(otherReal, otherImag)
		if main < float64(rate)*2500 || main < 6*leak || math.Sqrt(high/float64(rate)) < 1000 {
			t.Fatalf("channel %d: %.1f dB separation at %d Hz, fourth-difference RMS %.1f", c, 20*math.Log10(main/leak), freq, math.Sqrt(high/float64(rate)))
		}
	}
}

func TestHEAAC(t *testing.T) {
	for _, tc := range []struct {
		name         string
		rate, frames int
	}{
		{"tone32-v1", 32000, 50}, {"tone32-v2", 32000, 50},
		{"tone44-v1", 44100, 68}, {"tone44-v2", 44100, 68},
		{"tone48-v1", 48000, 73}, {"tone48-v2", 48000, 73},
		{"voice48-v1", 48000, 23}, {"voice48-v2", 48000, 23}, {"phase48-v2", 48000, 33},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := heFixture(t, tc.name)
			result, err := api.AACDecoderDecodeAll(data, api.AACDecoderConfig{DisableImplicitSBR: true})
			if err != nil {
				t.Fatal(err)
			}
			pcm := result.PCM
			if int(result.SampleRate) != tc.rate || result.Channels != 2 || result.Frames != tc.frames || int(result.Samples) != 2048*tc.frames || len(pcm) != 8192*tc.frames {
				t.Fatalf("got %d Hz, %d channels, %d frames, %d samples, %d bytes", result.SampleRate, result.Channels, result.Frames, result.Samples, len(pcm))
			}
			if strings.HasPrefix(tc.name, "tone") {
				checkSpectrum(t, pcm, tc.rate)
			}
			if strings.HasPrefix(tc.name, "phase") {
				var cross, energy float64
				for i := 2048 * 12; i < 2048*17; i++ {
					a, b := stereoSample(pcm, i, 0), stereoSample(pcm, i, 1)
					cross += a * b
					energy += a * a
				}
				if energy == 0 || math.Abs(cross) > .1*energy {
					t.Fatalf("expected quadrature, normalized dot product %v", cross/energy)
				}
			}
			stream, err := api.NewAACStreamDecoder(api.AACDecoderConfig{})
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			var got []byte
			for pos := 0; pos < len(data); pos += 37 {
				v, err := stream.DecodeChunk(data[pos:min(pos+37, len(data))])
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, v.PCM...)
			}
			tail, err := stream.Flush()
			if err != nil || !bytes.Equal(append(got, tail.PCM...), pcm) {
				t.Fatalf("fragmented decode differs: %v", err)
			}
			if os.Getenv("AUDIOKIT_REFERENCE") == "1" {
				compareHE(t, tc.name, pcm)
			}
		})
	}
}

func compareHE(t *testing.T, name string, pcm []byte) {
	t.Helper()
	path := filepath.Join("..", "testdata", "he", name+".adts")
	ref, err := exec.Command("ffmpeg", "-v", "error", "-xerror", "-i", path, "-f", "s16le", "-").Output()
	if err != nil || len(ref) != len(pcm) {
		t.Fatalf("FFmpeg reference length %d vs %d, error %v", len(ref), len(pcm), err)
	}
	for c := range 2 {
		var xy, xx, yy float64
		for i := range len(pcm) / 4 {
			x, y := stereoSample(pcm, i, c), stereoSample(ref, i, c)
			xx += x * x
			yy += y * y
			xy += x * y
		}
		correlation := xy / math.Sqrt(xx*yy)
		gain := math.Sqrt(xx / yy)
		minimum := .999
		if strings.HasPrefix(name, "phase") {
			minimum = .99
		}
		t.Logf("ch%d: samples=%d correlation=%.9f RMS ratio=%.6f", c, len(pcm)/4, correlation, gain)
		if !(correlation > minimum && gain > .9 && gain < 1.1) {
			t.Fatal("unexpected waveform error")
		}
	}
}

func BenchmarkHEAAC(b *testing.B) {
	for v := 1; v <= 2; v++ {
		b.Run(fmt.Sprintf("v%d", v), func(b *testing.B) {
			data := heFixture(b, fmt.Sprintf("tone48-v%d", v))
			var packets [][]byte
			var asc [2]byte
			for len(data) > 0 {
				au, config, n, err := aac.SplitADTS(data)
				if err != nil {
					b.Fatal(err)
				}
				asc = config
				packets = append(packets, au)
				data = data[n:]
			}
			d, err := aac.NewDecoder(asc[:], packets[0], false)
			if err != nil {
				b.Fatal(err)
			}
			defer d.Close()
			if _, err = d.Decode(packets[0]); err != nil {
				b.Fatal(err)
			}
			b.SetBytes(8192)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := d.Decode(packets[(i+1)%len(packets)]); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
