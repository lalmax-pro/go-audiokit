package g726

import (
	"bytes"
	"io"
	"testing"
)

func TestEncodeFragmentsAndShortBuffers(t *testing.T) {
	for width := Bits2; width <= Bits5; width++ {
		_, pcm := voiceFixture(t, int(width)*8)
		pcm = pcm[:len(pcm)/8*8]
		ref, err := New(width)
		if err != nil {
			t.Fatal(err)
		}
		full := make([]byte, ref.EncodedLen(len(pcm)))
		if n, err := ref.Encode(full, pcm); err != nil || n != len(full) || !ref.Aligned() {
			t.Fatalf("%d-bit encode: n=%d, err=%v", width, n, err)
		}
		e, _ := New(width)
		d, _ := New(width)
		var streamed []byte
		for _, x := range pcm {
			input := []int16{x}
			n := e.EncodedLen(1)
			if n != 0 {
				before := *e
				if _, err := e.Encode(nil, input); err != io.ErrShortBuffer || *e != before {
					t.Fatal("short output advanced the encoder")
				}
			}
			var buf [1]byte
			written, err := e.Encode(buf[:n], input)
			if err != nil || written != n {
				t.Fatalf("%d-bit fragment: n=%d, err=%v", width, written, err)
			}
			streamed = append(streamed, buf[:written]...)
		}
		if !bytes.Equal(full, streamed) || !e.Aligned() {
			t.Fatalf("%d-bit packing depends on chunk size", width)
		}
		for _, b := range full {
			before := *d
			if _, err := d.Decode(nil, []byte{b}); err != io.ErrShortBuffer || *d != before {
				t.Fatal("short output advanced the decoder")
			}
			var block [4]int16
			n := d.DecodedLen(1)
			if got, err := d.Decode(block[:n], []byte{b}); err != nil || got != n {
				t.Fatalf("got %d samples, want %d: %v", got, n, err)
			}
		}
		if !d.Aligned() || d.model != e.model || d.scale != e.scale {
			t.Fatalf("%d-bit predictor states diverged", width)
		}
	}
}
