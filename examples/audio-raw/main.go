// go-audiokit-raw demonstrates the library's headerless audio APIs on short files.
package main

import (
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/lalmax-pro/go-audiokit/g726"
	"github.com/lalmax-pro/go-audiokit/internal/audiofile"
)

const usage = `Usage:
  go-audiokit-raw g711-decode alaw|ulaw INPUT OUTPUT.s16le
  go-audiokit-raw g726-decode 16|24|32|40 INPUT OUTPUT.s16le
  go-audiokit-raw g726-encode 16|24|32|40 INPUT.s16le OUTPUT.g726
  go-audiokit-raw mp3-decode INPUT.mp3 OUTPUT.s16le
  go-audiokit-raw loas-to-latm INPUT.loas OUTPUT.latm`

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "-h" || os.Args[1] == "--help") {
		fmt.Println(usage)
		return
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 3 {
		switch args[0] {
		case "mp3-decode":
			return api.DecodeFile(args[1], args[2], api.FormatMP3)
		case "loas-to-latm":
			return audiofile.Convert(args[1], args[2], stripLOAS)
		}
	}
	if len(args) != 4 {
		return fmt.Errorf("%s", usage)
	}
	op, option, input, output := args[0], args[1], args[2], args[3]
	cfg := api.FileConfig{PCM: api.PCMConfig{SampleRate: 8000, Channels: 1}}
	from, to := api.FormatG726, api.FormatPCM
	switch op {
	case "g711-decode":
		switch option {
		case "alaw":
			from = api.FormatPCMA
		case "ulaw":
			from = api.FormatPCMU
		default:
			return fmt.Errorf("G.711 law must be alaw or ulaw")
		}
	case "g726-decode", "g726-encode":
		kb, err := strconv.Atoi(option)
		if err != nil || kb < 16 || kb > 40 || kb%8 != 0 {
			return fmt.Errorf("G.726 rate must be 16, 24, 32 or 40 kbit/s")
		}
		cfg.G726Bits = g726.BitsPerSample(kb / 8)
		if op == "g726-encode" {
			from, to = to, from
		}
	default:
		return fmt.Errorf("%s", usage)
	}
	return api.TranscodeFile(input, output, from, to, cfg)
}

func stripLOAS(dst, src *os.File) error {
	var header [3]byte
	for frames := 0; ; frames++ {
		if _, err := io.ReadFull(src, header[:]); err != nil {
			if err == io.EOF && frames > 0 {
				return nil
			}
			return fmt.Errorf("read LOAS header: %w", err)
		}
		size := int64(header[1]&0x1f)<<8 | int64(header[2])
		if header[0] != 0x56 || header[1]&0xe0 != 0xe0 || size == 0 {
			return fmt.Errorf("invalid LOAS frame header")
		}
		if _, err := io.CopyN(dst, src, size); err != nil {
			return fmt.Errorf("copy LOAS frame: %w", err)
		}
	}
}
