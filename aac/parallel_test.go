package aac

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// Compare the same element layout with serial and concurrent scheduling.
// The main goroutine must join all workers before reusing packet storage.
func TestParallelElements(t *testing.T) {
	for ch := uint8(2); ch <= 6; ch++ {
		cfg := EncoderConfig{ObjectType: LC, OutputFormat: 1, IndependentStereo: ch == 2}
		encode := func(parallel bool) []byte {
			e, err := NewEncoder(48000, ch, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			e.parallel = parallel
			var out []byte
			pcm := make([]byte, FrameLen*int(ch)*2)
			for frame := range 10 {
				for i := range FrameLen {
					for c := range int(ch) {
						// Stagger bursts to exercise different window decisions.
						sample := uint16(0)
						if (frame+c)%4 != 0 {
							sample = uint16(271 * (frame*FrameLen + i) * (c + 1))
						}
						binary.LittleEndian.PutUint16(pcm[2*(i*int(ch)+c):], sample)
					}
				}
				out, err = e.AppendFrame(out, pcm)
				if err != nil {
					t.Fatal(err)
				}
			}
			out, err = e.Finish(out)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		serial, parallel := encode(false), encode(true)
		if !bytes.Equal(serial, parallel) {
			t.Fatalf("%d channels: worker scheduling changed stream", ch)
		}
		if ch == 2 && parallel[7] != pair<<5 {
			t.Fatalf("expected CPE without a shared window, got %x", parallel[7])
		}
		var dec *Decoder
		count := 0
		for len(parallel) > 0 {
			payload, asc, n, err := SplitADTS(parallel)
			if err != nil {
				t.Fatal(err)
			}
			if dec == nil {
				dec, err = NewDecoder(asc[:], payload, true)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(dec.Close)
			}
			pcm, err := dec.Decode(payload)
			if err != nil || len(pcm) != int(ch)*FrameLen*2 {
				t.Fatalf("channel count %d at frame %d: %d bytes, %v", ch, count, len(pcm), err)
			}
			parallel = parallel[n:]
			count++
		}
		if count != 11 {
			t.Fatalf("got %d frames, want 11", count)
		}
	}
}

func TestIndependentStereoRequiresTwoChannels(t *testing.T) {
	for _, ch := range []uint8{1, 3, 6} {
		if enc, err := NewEncoder(48000, ch, EncoderConfig{ObjectType: LC, IndependentStereo: true}); err == nil {
			enc.Close()
			t.Fatalf("accepted independent stereo for %d channels", ch)
		}
	}
}
