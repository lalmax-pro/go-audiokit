package audiofile

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestConvertRollback(t *testing.T) {
	for _, failAt := range []string{"write", "close"} {
		t.Run(failAt, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "input"), filepath.Join(dir, "output")
			for _, path := range []string{input, output} {
				if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			err := Convert(input, output, func(dst, src *os.File) error {
				if _, err := dst.WriteString("partial"); err != nil {
					return err
				}
				if failAt == "close" {
					return dst.Close()
				}
				return io.ErrShortWrite
			})
			if err == nil {
				t.Fatal("expected failure")
			}
			got, err := os.ReadFile(output)
			if err != nil || string(got) != "original" {
				t.Fatalf("destination changed: %q %v", got, err)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
				t.Fatalf("staging file leaked: %v %v", files, err)
			}
		})
	}
}
