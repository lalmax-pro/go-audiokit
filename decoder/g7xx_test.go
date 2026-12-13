package decoder

import (
	"bytes"
	"fmt"
	"os"
	"testing"

	"github.com/lalmax-pro/go-audiokit/g726"
)

func TestG726FragmentedVoice(t *testing.T) {
	for _, kb := range []int{16, 24, 32, 40} {
		t.Run(fmt.Sprint(kb), func(t *testing.T) {
			raw, err := os.ReadFile(fmt.Sprintf("../g726/testdata/voice_aal2_%dk.g726", kb))
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(fmt.Sprintf("../g726/testdata/voice_reference_%dk.pcm", kb))
			if err != nil {
				t.Fatal(err)
			}
			d, err := NewG7xx(NewInAudioInfoFromParam(G726, 1, 8000, 16, g726.BitsPerSample(kb/8)))
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			var got []byte
			for i := range raw {
				p, err := d.DecodeToPCM(raw[i : i+1])
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, p...)
				if i == 0 && (kb == 24 || kb == 40) && d.CheckEnd() == nil {
					t.Fatal("accepted incomplete codeword")
				}
			}
			if err := d.CheckEnd(); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatal("decoded PCM differs from ITU reference")
			}
		})
	}
}
