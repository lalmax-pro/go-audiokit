package api

import (
	"bytes"
	"io"
	"testing"
	"testing/iotest"
)

func TestReadPCMBlockEnd(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input io.Reader
		want  error
	}{
		{"clean", iotest.DataErrReader(bytes.NewReader(make([]byte, 4))), io.EOF},
		{"unaligned", bytes.NewReader(make([]byte, 3)), io.ErrUnexpectedEOF},
		{"decoder", io.MultiReader(bytes.NewReader(make([]byte, 4)), iotest.ErrReader(io.ErrUnexpectedEOF)), io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := readPCMBlock(tc.input, make([]byte, 16), 4)
			if err != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}
