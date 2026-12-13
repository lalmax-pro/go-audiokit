package aac

import (
	"bytes"
	"fmt"
	"testing"
)

func TestSplitADTS(t *testing.T) {
	// MPEG-4 LC, 44.1 kHz stereo, two CRC bytes and two payload bytes.
	frame := []byte{0xff, 0xf0, 0x50, 0x80, 0x01, 0x7f, 0xfc, 0x12, 0x34, 0xaa, 0xbb}
	pair := bytes.Repeat(frame, 2)
	payload, asc, n, err := SplitADTS(pair)
	if err != nil || n != len(frame) || asc != [2]byte{0x12, 0x10} || !bytes.Equal(payload, frame[9:]) {
		t.Fatalf("payload=%x asc=%x size=%d err=%v", payload, asc, n, err)
	}
	for i := range frame {
		if _, _, _, err := SplitADTS(frame[:i]); err == nil {
			t.Fatalf("accepted %d bytes", i)
		}
	}
	for _, tc := range []struct {
		pos   int
		value byte
	}{{0, 0}, {1, 0xf3}, {2, 0x74}, {5, 0x3f}, {6, 0xfd}} {
		bad := bytes.Clone(frame)
		bad[tc.pos] = tc.value
		if _, _, _, err := SplitADTS(bad); err == nil {
			t.Fatalf("accepted invalid header %x", bad)
		}
	}
}

// Build the expected stream a bit at a time, independently of bitStream.
func TestElementAlignmentAndTags(t *testing.T) {
	pack := func(bits string) []byte {
		data := make([]byte, (len(bits)+7)/8)
		for i, b := range bits {
			if b == '1' {
				data[i/8] |= 1 << (7 - i%8)
			}
		}
		return data
	}
	for offset := 0; offset < 8; offset++ {
		for n := 0; n < 8; n++ {
			prefix := "1011010"[:offset]
			body := "011001101010111"[:8+n]
			src := pack("00000001" + body + "111")
			s := bitStream{data: pack(prefix), used: uint(offset)}
			if err := s.element(src, element{kind: single, tag: 1}, false); err != nil {
				t.Fatal(err)
			}
			if err := s.element(src, element{kind: lfe}, false); err != nil {
				t.Fatal(err)
			}
			s.put(7, 3)
			want := pack(prefix + "00000011" + body + "01100001" + body + "111")
			if !bytes.Equal(s.data, want) {
				t.Fatalf("offset=%d remainder=%d got=%x want=%x", offset, n, s.data, want)
			}
		}
	}
	for _, au := range [][]byte{nil, {0}, {0, 0}, {0, 1}, {0, 0x50}, {0x20, 0xe0}} {
		var s bitStream
		if err := s.element(au, element{kind: single}, false); err == nil {
			t.Fatalf("accepted invalid element %x", au)
		}
	}
}

func TestEncoderConfigurationAndClose(t *testing.T) {
	for _, cfg := range []EncoderConfig{{}, {ObjectType: LC, MPEGVersion: 2}, {ObjectType: LC, OutputFormat: 2}} {
		if e, err := NewEncoder(48000, 2, cfg); err == nil {
			e.Close()
			t.Fatalf("accepted %+v", cfg)
		}
	}
	for _, c := range []uint8{0, 7} {
		if e, err := NewEncoder(48000, c, EncoderConfig{ObjectType: LC}); err == nil {
			e.Close()
			t.Fatalf("accepted %d channels", c)
		}
	}
	for _, channels := range []uint8{1, 2, 3, 4, 5, 6} {
		t.Run(fmt.Sprintf("%dch", channels), func(t *testing.T) {
			e, err := NewEncoder(48000, channels, EncoderConfig{ObjectType: LC, OutputFormat: 1})
			if err != nil {
				t.Fatal(err)
			}
			pcm := make([]byte, FrameLen*2*int(channels))
			out, err := e.AppendFrame(nil, pcm)
			if err != nil || len(out) != 0 {
				t.Fatalf("first frame: %d bytes, %v", len(out), err)
			}
			out, err = e.Finish(out)
			if err != nil {
				t.Fatal(err)
			}
			e.Close()
			e.Close()
			if _, err := e.AppendFrame(nil, pcm); err == nil {
				t.Fatal("accepted PCM after Close")
			}
			for range 2 {
				payload, asc, n, err := SplitADTS(out)
				if err != nil || asc != [2]byte{0x11, 0x80 | channels<<3} {
					t.Fatalf("ASC=%x, err=%v", asc, err)
				}
				d, err := NewDecoder(asc[:], payload, true)
				if err != nil {
					t.Fatal(err)
				}
				got, err := d.Decode(payload)
				if err != nil || len(got) != FrameLen*2*max(int(channels), 2) {
					t.Fatalf("decoded %d bytes, %v", len(got), err)
				}
				d.Close()
				d.Close()
				if _, err := d.Decode(payload); err == nil {
					t.Fatal("decoded after Close")
				}
				out = out[n:]
			}
			if len(out) != 0 {
				t.Fatalf("extra %d bytes", len(out))
			}
		})
	}
}
