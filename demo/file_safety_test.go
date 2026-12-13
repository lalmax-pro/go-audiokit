package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCLIProtectsFiles(t *testing.T) {
	pcm := readDemoFile(t, "../testdata/audio/voice-48k-stereo.s16le")
	adts := readDemoFile(t, "../testdata/audio/voice-48k.adts.aac")
	for _, tc := range []struct {
		name, from, to string
		data           []byte
		rate           string
	}{
		{"empty", "pcm", "wav", nil, "48000"},
		{"same", "pcm", "aac", pcm, "48000"},
		{"link", "pcm", "opus", pcm, "48000"},
		{"truncated", "aac", "pcm", adts[:len(adts)-1], "48000"},
		{"unknown", "aac", "unknown", adts, "48000"},
		{"rate", "pcm", "aac", pcm, "45000"},
		{"law", "g711", "unknown", pcm, "8000"},
		{"partial", "pcm", "pcma", pcm[:len(pcm)-2], "48000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "input"), filepath.Join(dir, "output")
			if err := os.WriteFile(src, tc.data, 0600); err != nil {
				t.Fatal(err)
			}
			switch tc.name {
			case "same":
				dst = src
			case "link":
				if err := os.Link(src, dst); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.WriteFile(dst, []byte("old result"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			before := readDemoFile(t, dst)
			cmd := exec.Command(os.Args[0], "-test.run=^TestDemoCLISubprocess$", "--", "-format", tc.from, "-outformat", tc.to, "-samplerate", tc.rate, "-channels", "2", "-input", src, "-output", dst)
			cmd.Env = append(cmd.Environ(), "GO_AUDIOKIT_TEST_CLI=1")
			if output, err := cmd.CombinedOutput(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
				t.Errorf("want a conversion error, got %v: %s", err, output)
			}
			if !bytes.Equal(before, readDemoFile(t, dst)) || !bytes.Equal(tc.data, readDemoFile(t, src)) {
				t.Error("failed conversion modified input or target")
			}
			if files, _ := filepath.Glob(filepath.Join(dir, ".go-audiokit-*")); len(files) > 0 {
				t.Fatalf("temporary files left behind: %v", files)
			}
		})
	}
}
