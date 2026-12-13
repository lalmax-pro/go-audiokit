// Command go-audiokit converts audio files or compares AAC decoding with FFmpeg.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const commandName = "go-audiokit"

func main() {
	if err := execute(os.Args[1:], os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func execute(args []string, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "compare-aac" {
		return runCompareAAC(args[1:], stderr)
	}
	opts, err := parseConversion(args, stderr)
	if err != nil {
		return err
	}
	return opts.run()
}

func parseConversion(args []string, stderr io.Writer) (fileOptions, error) {
	var opts fileOptions
	fs := flag.NewFlagSet(commandName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, commandName, "-input FILE -format FORMAT [-outformat FORMAT] [-output FILE]")
		fmt.Fprintln(stderr, commandName, "compare-aac -input FILE [-aactransport TRANSPORT] [-ffmpeg PATH]")
		fs.PrintDefaults()
	}
	fs.StringVar(&opts.from, "format", "g711", "Source format (pcm, wav, aac, opus, flac, vorbis, alac, mp3, g711, pcma, pcmu, g726)")
	fs.StringVar(&opts.to, "outformat", "", "Target format")
	fs.StringVar(&opts.input, "input", "", "Source file")
	fs.StringVar(&opts.output, "output", "", "Destination file (defaults to the source name with a new extension)")
	fs.StringVar(&opts.transport, "aactransport", "auto", "AAC framing (auto, adts, loas, latm)")
	fs.BoolVar(&opts.independentStereo, "aac-independent-stereo", false, "Encode stereo AAC with separate left and right bit budgets")
	fs.StringVar(&opts.rate, "g726rate", "", "G.726 bitrate (16k, 24k, 32k, 40k)")
	fs.StringVar(&opts.law, "g711type", "alaw", "G.711 law (alaw, ulaw)")
	fs.IntVar(&opts.depth, "bitdepth", 16, "PCM sample depth (16 or 24 bits)")
	fs.Func("samplerate", "Raw sample rate in Hz (44100 for PCM, 8000 for telephony)", positive(&opts.sampleRate))
	fs.Func("channels", "Raw channel count (2 for PCM, 1 for telephony)", positive(&opts.channels))
	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	if fs.NArg() != 0 {
		return opts, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if opts.input == "" {
		return opts, errors.New("missing -input FILE")
	}
	opts.from = strings.ToLower(opts.from)
	opts.to = strings.ToLower(opts.to)
	rate, channels := 8000, 1
	if opts.from == "pcm" {
		rate, channels = 44100, 2
	}
	if opts.sampleRate == 0 {
		opts.sampleRate = rate
	}
	if opts.channels == 0 {
		opts.channels = channels
	}
	return opts, nil
}

func positive(dst *int) func(string) error {
	return func(s string) error {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return fmt.Errorf("expected a positive integer, got %q", s)
		}
		*dst = n
		return nil
	}
}
