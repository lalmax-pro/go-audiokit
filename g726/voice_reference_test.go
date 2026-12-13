package g726

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func voiceFixture(t testing.TB, kb int) (payload []byte, reference []int16) {
	t.Helper()
	payload, err := os.ReadFile(filepath.Join("testdata", fmt.Sprintf("voice_aal2_%dk.g726", kb)))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("testdata", fmt.Sprintf("voice_reference_%dk.pcm", kb)))
	if err != nil {
		t.Fatal(err)
	}
	bits := kb / 8
	if len(payload) == 0 || len(payload)*8%bits != 0 || len(raw) != (len(payload)*8/bits)*2 {
		t.Fatalf("invalid fixture dimensions: %d compressed bytes, %d reference bytes", len(payload), len(raw))
	}
	reference = make([]int16, len(raw)/2)
	for i := range reference {
		reference[i] = int16(binary.LittleEndian.Uint16(raw[2*i:]))
	}
	return payload, reference
}

func decodeVoiceChunks(t *testing.T, payload []byte, kb int, blockSizes []int) []int16 {
	t.Helper()
	state, err := New(BitsPerSample(kb / 8))
	if err != nil {
		t.Fatalf("could not initialize G.726-%d", kb)
	}
	referenceLen := len(payload) * 8 / (kb / 8)
	decoded := make([]int16, referenceLen)
	written := 0
	for i := 0; len(payload) > 0; i++ {
		n := min(blockSizes[i%len(blockSizes)], len(payload))
		count, err := state.Decode(decoded[written:], payload[:n])
		if err != nil {
			t.Fatal(err)
		}
		written += count
		payload = payload[n:]
	}
	if written != referenceLen {
		t.Fatalf("decoded %d samples; want %d", written, referenceLen)
	}
	return decoded
}

// Compare with the signed linear reconstruction from the independent ITU-T
// G.191 implementation; do not pass either output through companding.
func TestVoiceAgainstITU(t *testing.T) {
	for _, kb := range []int{16, 24, 32, 40} {
		t.Run(fmt.Sprintf("%dk", kb), func(t *testing.T) {
			data, want := voiceFixture(t, kb)
			whole := decodeVoiceChunks(t, data, kb, []int{len(data)})
			for _, blocks := range [][]int{{kb * 20 / 8}, {1}, {31, 2, 79, 7}} {
				got := decodeVoiceChunks(t, data, kb, blocks)
				if !slices.Equal(whole, got) {
					for i := range got {
						if got[i] != whole[i] {
							t.Fatalf("chunk sizes %v changed sample %d: got %d, want %d", blocks, i, got[i], whole[i])
						}
					}
				}
			}
			for i, expected := range want {
				if whole[i] != expected {
					t.Fatalf("sample %d: got %d, want ITU reference %d", i, whole[i], expected)
				}
			}
			t.Logf("%d samples match the ITU reference exactly", len(want))
		})
	}
}

func BenchmarkVoiceDecode32k(b *testing.B) {
	payload, _ := voiceFixture(b, 32)
	st, err := New(Bits4)
	if err != nil {
		b.Fatal(err)
	}
	const block = 80 // 20 ms, 160 samples
	pcm := make([]int16, 160)
	blocks := len(payload) / block
	i := 0
	b.ReportAllocs()
	b.SetBytes(320)
	for b.Loop() {
		p := payload[i*block : (i+1)*block]
		if n, err := st.Decode(pcm, p); err != nil || n != len(pcm) {
			b.Fatal("wrong decoded frame size")
		}
		i = (i + 1) % blocks
	}
}

// At this amplitude a narrow left shift changes the normalized log enough
// to select a different ADPCM code (6 instead of 4 for the positive input).
func TestQuantizeWideMantissa(t *testing.T) {
	const step = 4096
	for _, tc := range []struct {
		difference int
		want       int
	}{{1280, 4}, {-1280, 11}} {
		if got := Bits4.quantize(tc.difference, step); got != tc.want {
			t.Errorf("difference %d: code=%d, want %d", tc.difference, got, tc.want)
		}
	}
}

func TestVoiceEncode40kAgainstITU(t *testing.T) {
	want, _ := voiceFixture(t, 40)
	raw, err := os.ReadFile(filepath.Join("testdata", "voice_input_40k.pcm"))
	if err != nil {
		t.Fatal(err)
	}
	const bits = 5
	if len(raw) != (len(want)*8/bits)*2 {
		t.Fatalf("invalid encoder sample dimensions: %d PCM bytes, %d coded bytes", len(raw), len(want))
	}
	pcm := make([]int16, len(raw)/2)
	for i := range pcm {
		pcm[i] = int16(binary.LittleEndian.Uint16(raw[2*i:]))
	}

	for _, block := range []int{len(pcm), 160} {
		st, err := New(Bits5)
		if err != nil {
			t.Fatal("could not initialize G.726-40")
		}
		got := make([]byte, len(want))
		offset := 0
		for start := 0; start < len(pcm); start += block {
			in := pcm[start:min(start+block, len(pcm))]
			n, err := st.Encode(got[offset:], in)
			if err != nil {
				t.Fatal(err)
			}
			offset += n
		}
		if offset != len(want) {
			t.Fatalf("block %d: got %d bytes, want %d", block, offset, len(want))
		}
		for i, value := range got {
			if value != want[i] {
				t.Fatalf("block %d, byte %d: got %02x, want ITU reference %02x", block, i, value, want[i])
			}
		}
	}
}
