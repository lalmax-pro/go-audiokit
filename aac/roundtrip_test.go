package aac_test

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/lalmax-pro/go-audiokit/aac"
	"github.com/lalmax-pro/go-audiokit/encoder"
)

func TestDecodeErrorContextIsPerDecoder(t *testing.T) {
	create := func() *aac.Decoder {
		d, err := aac.NewDecoder([]byte{0x12, 0x10}, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.Close)
		return d
	}
	first, second := create(), create()
	_, a := first.Decode([]byte{0, 1})
	_, b := second.Decode([]byte{0x21, 0, 0x18})
	_, _ = first.Decode([]byte{0xe0})
	if a == nil || b == nil || !strings.Contains(a.Error(), "ics_info reserved bit") || !strings.Contains(b.Error(), "ms_mask_present") {
		t.Fatalf("diagnostics crossed streams: %v / %v", a, b)
	}
}

func TestAACRoundTripMono(t *testing.T) {
	result := roundTripAAC(t, 44100, 1, 12)

	if result.sampleRate != 44100 {
		t.Fatalf("unexpected sample rate: got %d want %d", result.sampleRate, 44100)
	}
	if result.channels != 2 {
		t.Fatalf("unexpected output channels: got %d want %d", result.channels, 2)
	}
	if result.frames == 0 {
		t.Fatal("expected decoded frames")
	}
	if len(result.pcm) == 0 {
		t.Fatal("expected decoded pcm bytes")
	}
	if !hasAudibleEnergy(result.pcm) {
		t.Fatal("decoded pcm is silent")
	}
}

func TestAACRoundTripStereo(t *testing.T) {
	result := roundTripAAC(t, 44100, 2, 12)

	if result.sampleRate != 44100 {
		t.Fatalf("unexpected sample rate: got %d want %d", result.sampleRate, 44100)
	}
	if result.channels != 2 {
		t.Fatalf("unexpected output channels: got %d want %d", result.channels, 2)
	}
	if result.frames == 0 {
		t.Fatal("expected decoded frames")
	}
	if len(result.pcm) == 0 {
		t.Fatal("expected decoded pcm bytes")
	}
	if !hasAudibleEnergy(result.pcm) {
		t.Fatal("decoded pcm is silent")
	}
}

func TestAACRoundTripLowSampleRates(t *testing.T) {
	sampleRates := []uint32{7350, 8000, 11025, 12000, 16000, 22050, 24000}
	for _, sampleRate := range sampleRates {
		for channels := uint8(1); channels <= 6; channels++ {
			t.Run(fmt.Sprintf("%dHz_%dch", sampleRate, channels), func(t *testing.T) {
				encoded := encodeTestAAC(t, sampleRate, channels, 12)
				result := decodeTestAAC(t, encoded, true)
				wantChannels := max(channels, 2)
				if result.sampleRate != sampleRate || result.channels != wantChannels {
					t.Fatalf("got %d Hz, %d channels, want %d Hz, %d channels",
						result.sampleRate, result.channels, sampleRate, wantChannels)
				}
				if result.frames != 13 || len(result.pcm) != 13*aac.FrameLen*2*int(wantChannels) ||
					!hasAudibleEnergy(result.pcm) {
					t.Fatalf("invalid PCM: %d frames, %d bytes", result.frames, len(result.pcm))
				}
				t.Logf("parity %d Hz %d→%d ch %d frames %d samples ADTS=%x PCM=%x",
					result.sampleRate, channels, result.channels, result.frames, len(result.pcm)/2,
					sha256.Sum256(encoded), sha256.Sum256(result.pcm))
			})
		}
	}
}

type roundTripResult struct {
	sampleRate uint32
	channels   uint8
	frames     int
	pcm        []byte
}

func roundTripAAC(t *testing.T, sampleRate uint32, channels uint8, frameCount int) roundTripResult {
	t.Helper()

	return decodeTestAAC(t, encodeTestAAC(t, sampleRate, channels, frameCount), false)
}

func decodeTestAAC(t *testing.T, aacData []byte, disableImplicitSBR bool) roundTripResult {
	t.Helper()

	if len(aacData) == 0 {
		t.Fatal("encoder produced no aac data")
	}

	first, asc, _, err := aac.SplitADTS(aacData)
	if err != nil {
		t.Fatal(err)
	}
	decoder, err := aac.NewDecoder(asc[:], first, disableImplicitSBR)
	if err != nil {
		t.Fatal(err)
	}
	defer decoder.Close()
	result := roundTripResult{sampleRate: decoder.SampleRate(), channels: decoder.Channels()}
	for len(aacData) > 0 {
		payload, config, n, err := aac.SplitADTS(aacData)
		if err != nil || config != asc || n == 0 {
			t.Fatalf("invalid ADTS frame %d: %v", result.frames, err)
		}
		pcm, err := decoder.Decode(payload)
		if err != nil {
			t.Fatalf("decode error at frame %d: %v", result.frames, err)
		}
		result.pcm = append(result.pcm, pcm...)
		result.frames++
		aacData = aacData[n:]
	}
	return result
}

func encodeTestAAC(t *testing.T, sampleRate uint32, channels uint8, frameCount int) []byte {
	t.Helper()

	enc, err := encoder.NewPCMToAACTranscoder(sampleRate, channels, 16)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	pcmBytesPerFrame := aac.FrameLen * int(channels) * 2
	var output []byte
	pcmBytes := make([]byte, pcmBytesPerFrame)
	samplesPerChannel := int(pcmBytesPerFrame) / int(channels) / 2
	freq := 440.0

	for frameIdx := 0; frameIdx < frameCount; frameIdx++ {
		for i := 0; i < samplesPerChannel; i++ {
			phase := 2 * math.Pi * freq * float64(frameIdx*samplesPerChannel+i) / float64(sampleRate)
			base := i * int(channels) * 2
			left := int16(math.Round(12000 * math.Sin(phase)))
			binary.LittleEndian.PutUint16(pcmBytes[base:base+2], uint16(left))
			for channel := 1; channel < int(channels); channel++ {
				sample := int16(math.Round(9000 * math.Sin(phase+float64(channel)*math.Pi/2)))
				offset := base + channel*2
				binary.LittleEndian.PutUint16(pcmBytes[offset:offset+2], uint16(sample))
			}
		}

		frame, err := enc.Encode(pcmBytes)
		if err != nil {
			t.Fatalf("frame %d: %v", frameIdx, err)
		}
		output = append(output, frame...)
	}

	tail, err := enc.Flush()
	if err != nil {
		t.Fatal(err)
	}
	return append(output, tail...)
}

func hasAudibleEnergy(pcm []byte) bool {
	for i := 0; i+1 < len(pcm); i += 2 {
		sample := int16(binary.LittleEndian.Uint16(pcm[i : i+2]))
		if sample > 64 || sample < -64 {
			return true
		}
	}
	return false
}

func TestImplicitSBRDuration(t *testing.T) {
	for _, rate := range []uint32{8000, 16000, 22050, 24000} {
		for _, ch := range []uint8{1, 2, 6} {
			t.Run(fmt.Sprintf("%dHz_%dch", rate, ch), func(t *testing.T) {
				result := roundTripAAC(t, rate, ch, 4)
				want := max(2, ch)
				if result.sampleRate != rate*2 || result.channels != want || result.frames != 5 || len(result.pcm) != 5*aac.FrameLen*4*int(want) || !hasAudibleEnergy(result.pcm) {
					t.Fatalf("implicit SBR returned %d Hz, %d channels, %d frames, %d bytes", result.sampleRate, result.channels, result.frames, len(result.pcm))
				}
			})
		}
	}
}
