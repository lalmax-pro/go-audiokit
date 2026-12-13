package api_test

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/lalmax-pro/go-audiokit/aac"
	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/lalmax-pro/go-audiokit/decoder"
	"github.com/lalmax-pro/go-audiokit/encoder"
)

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func read(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	must(t, err)
	return b
}

func sample(t testing.TB, name string) []byte {
	t.Helper()
	return read(t, filepath.Join("..", "testdata", "audio", name))
}

func TestG711DownmixFragments(t *testing.T) {
	pcm := []byte{0, 32, 0, 16}
	encode := func(block int) []byte {
		e, err := api.NewG711EncoderWithConfig("alaw", api.G711EncoderConfig{InputSampleRate: 48000, OutputSampleRate: 48000, InputChannels: 2, OutputChannels: 1})
		must(t, err)
		defer e.Close()
		var result []byte
		for i := 0; i < len(pcm); i += block {
			data, err := e.Encode(pcm[i : i+block])
			must(t, err)
			result = append(result, data...)
		}
		tail, err := e.Flush()
		must(t, err)
		return append(result, tail...)
	}
	whole, split := encode(4), encode(2)
	if len(whole) != 1 || !bytes.Equal(whole, split) {
		t.Fatalf("one frame encoded whole vs split: %d vs %d bytes", len(whole), len(split))
	}
}

func TestG711StereoResample(t *testing.T) {
	e, err := api.NewG711EncoderWithConfig("alaw", api.G711EncoderConfig{InputSampleRate: 48000, OutputSampleRate: 8000, InputChannels: 2, OutputChannels: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	// Left channel at constant amplitude, right channel silent.
	pcm := bytes.Repeat([]byte{0, 65, 0, 0}, 48000)
	data, err := e.Encode(pcm)
	must(t, err)
	tail, err := e.Flush()
	must(t, err)
	data = append(data, tail...)
	if len(data) != 16000 {
		t.Errorf("expected whole stereo sample frames, got %d bytes", len(data))
	}
	if len(data) >= 100 {
		i := len(data) / 4 * 2
		if data[i] == data[i+1] {
			t.Errorf("left and right channels merged near midpoint, codes %x", data[i:i+8])
		}
	}
}

func TestG7xxErrors(t *testing.T) {
	t.Run("InvalidBits", func(t *testing.T) {
		e, err := api.NewG726ToAACEncoder(1, 8000, 6)
		if err == nil {
			e.Close()
			t.Error("accepted 6 bits per sample, expected 2, 3, 4 or 5")
		}
	})
	t.Run("ProviderSize", func(t *testing.T) {
		p, err := encoder.NewG7xxPCMProvider(decoder.NewInAudioInfoFromParam(1, 1, 8000, 16, 0))
		must(t, err)
		defer p.Close()
		out, err := p.DecodeToPCM(make([]byte, 161))
		if err == nil && len(out) != 322 {
			t.Errorf("expected 322 PCM bytes or explicit rejection, got %d bytes and no error", len(out))
		}
	})
}

func BenchmarkAACOpenClose(b *testing.B) {
	for _, ch := range []uint8{1, 2, 6} {
		b.Run(fmt.Sprintf("%dch", ch), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				e, err := api.NewPCMToAACEncoder(48000, ch, 16)
				if err != nil {
					b.Fatal(err)
				}
				if err = e.Close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestG711ResamplingIndependentOfChunking(t *testing.T) {
	for _, law := range []string{"alaw", "ulaw"} {
		for _, cfg := range []api.G711EncoderConfig{
			{InputSampleRate: 48000, InputChannels: 2, OutputSampleRate: 8000, OutputChannels: 1},
			{InputSampleRate: 44100, InputChannels: 2, OutputSampleRate: 8000, OutputChannels: 2},
			{InputSampleRate: 8000, InputChannels: 1, OutputSampleRate: 48000, OutputChannels: 2},
		} {
			t.Run(fmt.Sprintf("%s/%d", law, cfg.InputSampleRate), func(t *testing.T) {
				const frames = 1999
				pcm := sample(t, "voice-8k-mono.s16le")[:frames*2*int(cfg.InputChannels)]
				encode := func(size int) []byte {
					e, err := api.NewG711EncoderWithConfig(law, cfg)
					must(t, err)
					defer e.Close()
					var out []byte
					for start := 0; start < len(pcm); start += size {
						v, err := e.Encode(pcm[start:min(start+size, len(pcm))])
						must(t, err)
						out = append(out, v...)
					}
					tail, err := e.Flush()
					must(t, err)
					repeat, err := e.Flush()
					must(t, err)
					if len(repeat) > 0 {
						t.Fatal("duplicate tail")
					}
					if _, err := e.Encode(pcm); err == nil {
						t.Fatal("accepted PCM after flush")
					}
					return append(out, tail...)
				}
				want := encode(len(pcm))
				if expected := int((frames*cfg.OutputSampleRate+cfg.InputSampleRate/2)/cfg.InputSampleRate) * int(cfg.OutputChannels); len(want) != expected {
					t.Fatalf("got %d bytes, expected %d", len(want), expected)
				}
				for _, size := range []int{1, 3, 7, 257} {
					if !bytes.Equal(encode(size), want) {
						t.Fatalf("output changed for block size %d", size)
					}
				}
			})
		}
	}
}

func TestPCMToAACChunking(t *testing.T) {
	pcm := sample(t, "voice-48k-stereo.s16le")
	encode := func(t *testing.T, block int) []byte {
		e, err := api.NewPCMToAACEncoder(48000, 2, 16)
		must(t, err)
		defer e.Close()
		var out []byte
		for i := 0; i < len(pcm); i += block {
			chunk, err := e.Encode(pcm[i:min(i+block, len(pcm))])
			must(t, err)
			out = append(out, chunk...)
		}
		tail, err := e.Flush()
		must(t, err)
		return append(out, tail...)
	}
	want := encode(t, 4096)
	if len(want) == 0 {
		t.Fatal("empty AAC stream")
	}
	for _, block := range []int{1, 3, 37, 1000, 4095, 4097, 65536, len(pcm)} {
		t.Run(fmt.Sprint(block), func(t *testing.T) {
			t.Parallel()
			if !bytes.Equal(encode(t, block), want) {
				t.Fatal("independent AAC stream differs")
			}
		})
	}
}

type shortSink struct{ frame []byte }

func (s *shortSink) Write(p []byte) (int, error) {
	s.frame = bytes.Clone(p)
	return len(p) - 1, nil
}

func TestAACFailedSinkDoesNotReplayFrame(t *testing.T) {
	data := sample(t, "voice-48k.adts.aac")
	config := api.AACDecoderConfig{}
	want, err := api.DecodeAAC(data, config)
	must(t, err)
	d, err := api.NewAACStreamDecoder(config)
	must(t, err)
	defer d.Close()
	s := &shortSink{}
	if _, err = d.DecodeChunkToWriter(data, s); err != io.ErrShortWrite {
		t.Fatalf("expected a short write, got %v", err)
	}
	rest, err := d.Flush()
	must(t, err)
	if len(s.frame) == 0 || !bytes.Equal(append(s.frame, rest.PCM...), want) {
		t.Fatal("lost or repeated an AAC frame")
	}
}

func TestPartialPCMFlushRecovery(t *testing.T) {
	g, err := api.NewG711EncoderWithConfig("ulaw", api.G711EncoderConfig{InputChannels: 2})
	must(t, err)
	a, err := api.NewPCMToAACEncoder(48000, 2, 16)
	must(t, err)
	for _, e := range []interface {
		Encode([]byte) ([]byte, error)
		Flush() ([]byte, error)
		Close() error
	}{g, a} {
		_, err := e.Encode([]byte{1, 2, 3})
		must(t, err)
		if _, err = e.Flush(); err == nil {
			t.Fatal("accepted truncated stereo PCM")
		}
		chunk, err := e.Encode([]byte{4})
		must(t, err)
		tail, err := e.Flush()
		must(t, err)
		if len(chunk)+len(tail) == 0 {
			t.Fatalf("no output after repairing %T", e)
		}
		must(t, e.Close())
	}
}

func TestAACInvalidConfig(t *testing.T) {
	for _, c := range []api.PCMConfig{
		{SampleRate: 45000, Channels: 2}, {SampleRate: 48000, Channels: 7}, {SampleRate: 48000, Channels: 1, BitDepth: 24},
	} {
		if enc, err := api.NewPCMToAACEncoder(c.SampleRate, c.Channels, c.BitDepth); err == nil {
			enc.Close()
			t.Fatalf("accepted %+v", c)
		}
	}
}

func TestAACSpeechProfiles(t *testing.T) {
	pcm := sample(t, "voice-48k-stereo.s16le")
	for _, profile := range []uint{aac.Main, aac.LC} {
		cfg := encoder.DefaultAACEncoderConfig()
		cfg.ObjectType = profile
		e, err := encoder.NewAACTranscoder(encoder.NewRawPCMProvider(48000, 2, 16), cfg)
		must(t, err)
		stream, err := e.Encode(pcm)
		must(t, err)
		end, err := e.Flush()
		must(t, err)
		must(t, e.Close())
		encoded := append(stream, end...)
		if len(encoded) < 7 || uint(encoded[2]>>6)+1 != profile {
			t.Fatalf("missing ADTS profile %d", profile)
		}
		result, err := api.AACDecoderDecodeAll(encoded, api.AACDecoderConfig{})
		must(t, err)
		if result.Channels != 2 || result.SampleRate != 48000 || len(result.PCM) < len(pcm) || !hasAudibleEnergy(result.PCM) {
			t.Fatalf("invalid AAC profile %d speech output", profile)
		}
	}
}

func TestAppendAACReusesOutput(t *testing.T) {
	input := sample(t, "voice-48k-stereo.s16le")
	for _, split := range []bool{false, true} {
		opts := api.AACEncodeOptions{IndependentStereo: split}
		encode := func(chunk int) []byte {
			e, err := api.NewPCMToAACEncoderWithOptions(48000, 2, 16, opts)
			must(t, err)
			defer e.Close()
			dst := make([]byte, 1, 65536)
			dst[0] = 42
			for start := 0; start < len(input); start += chunk {
				dst, err = e.AppendEncode(dst, input[start:min(start+chunk, len(input))])
				must(t, err)
			}
			if dst[0] != 42 || cap(dst) != 65536 {
				t.Fatalf("prefix or output storage changed")
			}
			tail, err := e.Flush()
			must(t, err)
			return append(dst[1:], tail...)
		}
		whole, fragmented := encode(len(input)), encode(697)
		if !bytes.Equal(whole, fragmented) {
			t.Fatal("AAC output depends on input fragmentation")
		}
		pcm, err := api.DecodeAAC(whole, api.AACDecoderConfig{})
		must(t, err)
		if !hasAudibleEnergy(pcm) || len(pcm) != 41*4096 {
			t.Fatalf("unexpected output, %d bytes", len(pcm))
		}
	}
}
