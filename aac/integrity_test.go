package aac

import (
	"bytes"
	"fmt"
	"math/bits"
	"os"
	"testing"
)

func TestWireParameters(t *testing.T) {
	check := func(id int, list []uint32) {
		var total uint64
		for symbol, v := range list {
			length := bits.Len32(v) - 1
			if length < 1 {
				t.Fatalf("book %d symbol %d has no code", id, symbol)
			}
			total += 1 << (32 - length)
			s := bitStream{}
			s.write(int(v), length)
			r := bitInput{data: s.data}
			if got := r.symbol(id); r.err != nil || got != symbol || r.pos != length {
				t.Fatalf("book %d symbol %d: got %d in %d bits, err %v", id, symbol, got, r.pos, r.err)
			}
		}
		if total != 1<<32 {
			t.Fatalf("book %d incomplete", id)
		}
	}
	for id, book := range words {
		check(id, book)
	}
	for id, book := range extensionWords {
		check(len(words)+id, book)
	}
	for rate, edges := range bandEdges {
		for size, table := range edges {
			if table[0] != 0 || len(table) > 52 || table[len(table)-1] != FrameLen>>(3*size) {
				t.Fatalf("rate %d invalid boundaries", rate)
			}
			for i, n := range table[1:] {
				if n <= table[i] || n%4 != 0 {
					t.Fatalf("rate %d invalid band %d", rate, i)
				}
			}
		}
	}
}

func TestSBRPartitions(t *testing.T) {
	for _, rate := range rates[:9] {
		for start := range 16 {
			for stop := range 16 {
				for scale := range 4 {
					for cross := range 8 {
						h := sbrHeader{start: start, stop: stop, cross: cross, scale: scale, alter: true, limiter: 2, noise: 2}
						b, err := h.partition(int(rate))
						if err != nil {
							continue
						}
						for k := b.start; k < b.end; k++ {
							p := b.source[k]
							if p < 0 || p >= b.k0 || p != 0 && (k-p)%2 != 0 {
								t.Fatalf("%d Hz %+v invalid source %d at %d", rate, h, p, k)
							}
						}
					}
				}
			}
		}
	}
}

func TestDecoderRecovery(t *testing.T) {
	for _, path := range []string{"../he/tone48-v1.adts", "../he/tone48-v2.adts", "voice-48k.adts.aac"} {
		t.Run(path, func(t *testing.T) {
			data, err := os.ReadFile("../testdata/audio/" + path)
			if err != nil {
				t.Fatal(err)
			}
			au, asc, n, err := SplitADTS(data)
			if err != nil {
				t.Fatal(err)
			}
			clean, err := NewDecoder(asc[:], au, false)
			if err != nil {
				t.Fatal(err)
			}
			defer clean.Close()
			retry, err := NewDecoder(asc[:], au, false)
			if err != nil {
				t.Fatal(err)
			}
			defer retry.Close()
			for frame := range 6 {
				if frame > 0 {
					au, _, n, err = SplitADTS(data)
					if err != nil {
						t.Fatal(err)
					}
				}
				data = data[n:]
				for j := 0; j < len(au); j += max(1, len(au)/7) {
					if _, err := retry.Decode(au[:j]); err == nil {
						t.Fatalf("accepted truncated frame %d at %d", frame, j)
					}
				}
				want, err := clean.Decode(au)
				if err != nil {
					t.Fatal(err)
				}
				got, err := retry.Decode(au)
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("state changed after truncated frame %d: %v", frame, err)
				}
			}
		})
	}
}

func TestExplicitSBR(t *testing.T) {
	for i, tc := range []struct {
		asc []byte
		ch  int
	}{
		{[]byte{0x2b, 0x11, 0x88, 0}, 2}, {[]byte{0xeb, 0x09, 0x88, 0}, 1},
		{[]byte{0x13, 0x10, 0x56, 0xe5, 0x98}, 2}, {[]byte{0x13, 0x08, 0x56, 0xe5, 0x9d, 0x48, 0x80}, 1},
	} {
		data, err := os.ReadFile(fmt.Sprintf("../testdata/he/tone48-v%d.adts", 3-tc.ch))
		if err != nil {
			t.Fatal(err)
		}
		d, err := NewDecoder(tc.asc, nil, true)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if d.SampleRate() != 48000 || d.config != tc.ch {
			t.Fatalf("case %d: %d Hz %d ch", i, d.rate, d.config)
		}
		au, _, _, err := SplitADTS(data)
		if err != nil {
			t.Fatal(err)
		}
		pcm, err := d.Decode(au)
		if err != nil || len(pcm) != 8192 {
			t.Fatalf("case %d: %d bytes %v", i, len(pcm), err)
		}
		d.Close()
	}
}

func FuzzAccessUnit(f *testing.F) {
	for _, path := range []string{"he/tone48-v1.adts", "he/tone48-v2.adts", "audio/voice-48k.adts.aac", "he/phase48-v2.adts"} {
		data, err := os.ReadFile("../testdata/" + path)
		if err != nil {
			f.Fatal(err)
		}
		raw, asc, _, err := SplitADTS(data)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(asc[:], raw)
	}
	f.Fuzz(func(t *testing.T, asc, raw []byte) {
		if len(asc) > 64 || len(raw) > 8192 {
			return
		}
		d, err := NewDecoder(asc, raw, false)
		if err != nil {
			return
		}
		defer d.Close()
		if pcm, err := d.Decode(raw); err == nil {
			n := len(pcm) / (int(d.Channels()) * 2)
			if n != 1024 && n != 2048 {
				t.Fatalf("decoded %d samples", n)
			}
		}
	})
}
