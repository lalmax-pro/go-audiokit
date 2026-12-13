package api_test

import (
	"os"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/lalmax-pro/go-audiokit/g726"
)

func TestG726VoiceToAAC(t *testing.T) {
	data, err := os.ReadFile("../g726/testdata/voice_aal2_32k.g726")
	if err != nil {
		t.Fatal(err)
	}
	enc, err := api.NewG726ToAACEncoder(1, 8000, g726.Bits4)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()

	var adts []byte
	const block = 80 // 20 ms of 32 kbit/s G.726
	for start := 0; start < len(data); start += block {
		encoded, err := enc.Encode(data[start:min(start+block, len(data))])
		if err != nil {
			t.Fatal(err)
		}
		adts = append(adts, encoded...)
	}
	tail, err := enc.Flush()
	if err != nil {
		t.Fatal(err)
	}
	adts = append(adts, tail...)
	const frameSamples = 1024
	samples := len(data) * 2                                // 4 bits per G.726 sample
	wantFrames := (samples+frameSamples-1)/frameSamples + 1 // AAC priming
	frames := 0
	for len(adts) > 0 {
		if len(adts) < 7 || adts[0] != 0xff || adts[1]&0xf6 != 0xf0 {
			t.Fatalf("invalid ADTS sync/header at frame %d", frames)
		}
		length := int(adts[3]&3)<<11 | int(adts[4])<<3 | int(adts[5]>>5)
		if length <= 7 || length > len(adts) {
			t.Fatalf("invalid ADTS length %d at frame %d", length, frames)
		}
		profile := adts[2]>>6 + 1
		rateIndex := (adts[2] >> 2) & 0xf
		channels := (adts[2]&1)<<2 | adts[3]>>6
		if profile != 2 || rateIndex != 11 || channels != 1 {
			t.Fatalf("frame %d: AAC object type=%d, rate index=%d, channels=%d; want AAC-LC, 8000 Hz, mono", frames, profile, rateIndex, channels)
		}
		frames++
		adts = adts[length:]
	}
	if frames != wantFrames {
		t.Fatalf("got %d AAC frames, want %d including priming", frames, wantFrames)
	}
}
