package encoder_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/lalmax-pro/go-audiokit/aac"
	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/lalmax-pro/go-audiokit/encoder"
)

func TestPCMToAACEncoderRejects24BitInput(t *testing.T) {
	enc, err := api.NewPCMToAACEncoder(48000, 2, 24)
	if err == nil {
		enc.Close()
		t.Fatal("the 16-bit AAC encoder accepted 24-bit PCM")
	}
}

func TestPCMToAACFlushDrainsBufferedAudio(t *testing.T) {
	const sampleRate = 48000
	const channels = 2
	const frameSamples = 1024
	for _, samples := range []int{0, 130, 1024, 2048, 3072, 4096, 4411} {
		t.Run(fmt.Sprintf("%dSamples", samples), func(t *testing.T) {
			enc, err := api.NewPCMToAACEncoder(sampleRate, channels, 16)
			if err != nil {
				t.Fatal(err)
			}
			defer enc.Close()

			pcm := generatePCMSineWave(439, sampleRate, channels, samples)
			var adts []byte
			for offset := 0; offset < len(pcm); offset += 697 {
				encoded, err := enc.Encode(pcm[offset:min(offset+697, len(pcm))])
				if err != nil {
					t.Fatal(err)
				}
				adts = append(adts, encoded...)
			}
			if samples < 2*frameSamples && len(adts) != 0 {
				t.Fatal("encoder emitted output before the lookahead was filled")
			}
			tail, err := enc.Flush()
			if err != nil {
				t.Fatal(err)
			}
			adts = append(adts, tail...)
			repeated, err := enc.Flush()
			if err != nil || len(repeated) != 0 {
				t.Fatalf("repeated flush returned %d bytes, error %v", len(repeated), err)
			}
			if _, err := enc.Encode(make([]byte, channels*2)); err == nil {
				t.Fatal("encoding after successful flush should fail")
			}

			if samples == 0 {
				if len(adts) != 0 {
					t.Fatalf("empty stream produced %d AAC bytes", len(adts))
				}
				return
			}
			decoded, err := api.AACDecoderDecodeAll(adts, api.AACDecoderConfig{Transport: api.AACTransportADTS})
			if err != nil {
				t.Fatal(err)
			}
			pcmFrames := (samples + frameSamples - 1) / frameSamples
			if decoded.Frames != pcmFrames+1 {
				t.Fatalf("got %d AAC frames, want %d including priming", decoded.Frames, pcmFrames+1)
			}
			pcmBytesPerFrame := frameSamples * channels * 2
			if want := (pcmFrames + 1) * pcmBytesPerFrame; len(decoded.PCM) != want {
				t.Fatalf("got %d PCM bytes, want %d including priming and padding", len(decoded.PCM), want)
			}
			lastFrame := decoded.PCM[len(decoded.PCM)-pcmBytesPerFrame:]
			var nonZero bool
			for _, sampleByte := range lastFrame {
				nonZero = nonZero || sampleByte != 0
			}
			if !nonZero {
				t.Fatal("last decoded PCM frame is silent")
			}
		})
	}
}

func TestPCMToAACFlushWithIncompleteSample(t *testing.T) {
	enc, err := api.NewPCMToAACEncoder(48000, 2, 16)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	if _, err := enc.Encode([]byte{0}); err != nil {
		t.Fatal(err)
	}
	if _, err := enc.Flush(); !errors.Is(err, encoder.ErrInvalidInput) {
		t.Fatalf("flush returned %v, want invalid input", err)
	}
	if _, err := enc.Encode([]byte{0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if tail, err := enc.Flush(); err != nil || len(tail) == 0 {
		t.Fatalf("flush after completing the sample returned %d bytes, error %v", len(tail), err)
	}
}

func TestAACEncodeRejectsInvalidBufferSize(t *testing.T) {
	enc, err := aac.NewEncoder(48000, 2, encoder.DefaultAACEncoderConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	in := make([]byte, 4*aac.FrameLen)
	dst := []byte{42}
	for _, invalid := range [][]byte{nil, in[:len(in)-1], append(in, 0)} {
		if out, err := enc.AppendFrame(dst, invalid); err == nil || len(out) != 1 || out[0] != 42 {
			t.Fatalf("invalid input of %d bytes returned %d bytes, error %v", len(invalid), len(out), err)
		}
	}
	if out, err := enc.AppendFrame(dst, in); err != nil || len(out) != 1 {
		t.Fatalf("invalid input advanced encoder, got %d bytes, error %v", len(out), err)
	}
	out, err := enc.Finish(dst)
	if err != nil || len(out) <= 1 || out[0] != 42 {
		t.Fatalf("flush returned %d bytes, error %v", len(out), err)
	}
}
