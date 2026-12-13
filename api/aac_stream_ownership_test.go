package api_test

import (
	"bytes"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
)

func TestAACStreamOwnedInputAndPCM(t *testing.T) {
	data := encodeTestAAC(t, 48000, 2, 12)
	cfg := api.AACDecoderConfig{Transport: api.AACTransportADTS}
	want, err := api.AACDecoderDecodeAll(data, cfg)
	if err != nil {
		t.Fatal(err)
	}
	d, err := api.NewAACStreamDecoder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var kept [][]byte
	// Split across frame boundaries and overwrite each input immediately.
	// Both the retained partial input and previously returned PCM must survive.
	chunk := make([]byte, 73)
	for len(data) > 0 {
		n := copy(chunk, data)
		res, err := d.DecodeChunk(chunk[:n])
		if err != nil {
			t.Fatal(err)
		}
		clear(chunk)
		data = data[n:]
		if len(res.PCM) > 0 {
			kept = append(kept, res.PCM)
		}
	}
	last, err := d.Flush()
	if err != nil {
		t.Fatal(err)
	}
	kept = append(kept, last.PCM)
	if len(kept) < 3 || !bytes.Equal(bytes.Join(kept, nil), want.PCM) {
		t.Fatal("buffer reuse changed retained PCM or fragmented input")
	}
}
