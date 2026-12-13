package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/lalmax-pro/go-audiokit/g726"
)

var formats = map[string]api.AudioFormat{
	"pcm": api.FormatPCM, "aac": api.FormatAAC, "opus": api.FormatOggOpus,
	"flac": api.FormatFLAC, "wav": api.FormatWAV, "vorbis": api.FormatOggVorbis,
	"alac": api.FormatALAC, "mp3": api.FormatMP3, "pcma": api.FormatPCMA,
	"pcmu": api.FormatPCMU, "g726": api.FormatG726,
}

type fileOptions struct {
	input, output, from, to     string
	transport, law, rate        string
	sampleRate, channels, depth int
	independentStereo           bool
}

func (opts fileOptions) run() error {
	from, to := opts.from, opts.to
	input, output := opts.input, opts.output

	if from == "g711" {
		switch strings.ToLower(opts.law) {
		case "alaw", "pcma":
			from = "pcma"
		case "ulaw", "pcmu":
			from = "pcmu"
		default:
			return fmt.Errorf("invalid G.711 law %q", opts.law)
		}
	}
	if to == "" {
		switch from {
		case "pcm", "pcma", "pcmu", "g726":
			to = "aac"
		default:
			to = "pcm"
		}
	}
	if formats[from] == api.FormatUnknown || formats[to] == api.FormatUnknown {
		return fmt.Errorf("unsupported conversion %q to %q", from, to)
	}
	var cfg api.FileConfig
	if opts.independentStereo && to != "aac" {
		return fmt.Errorf("-aac-independent-stereo requires AAC output")
	}
	cfg.AACOutput.IndependentStereo = opts.independentStereo
	switch from {
	case "pcm", "pcma", "pcmu", "g726":
		sampleRate, channels, depth := opts.sampleRate, opts.channels, opts.depth
		if sampleRate <= 0 || sampleRate > 1<<31-1 || channels < 1 || channels > 6 || (depth != 16 && depth != 24) {
			return fmt.Errorf("invalid format: %d Hz, %d channels, %d bits", sampleRate, channels, depth)
		}
		cfg.PCM = api.PCMConfig{SampleRate: uint32(sampleRate), Channels: uint8(channels), BitDepth: uint32(depth)}
	case "aac":
		tr, err := parseAACTransport(opts.transport)
		if err != nil {
			return err
		}
		cfg.AAC.Transport = tr
	}
	if from == "g726" || to == "g726" {
		rate := opts.rate
		if rate == "" {
			if from == "g726" {
				return fmt.Errorf("raw G.726 input requires -g726rate")
			}
			rate = "32k"
		}
		bits := map[string]g726.BitsPerSample{"16k": g726.Bits2, "24k": g726.Bits3, "32k": g726.Bits4, "40k": g726.Bits5}
		cfg.G726Bits = bits[strings.ToLower(rate)]
		if cfg.G726Bits == 0 {
			return fmt.Errorf("invalid G.726 rate %q", rate)
		}
	}
	if output == "" {
		ext := map[string]string{"opus": "ogg", "vorbis": "ogg", "alac": "m4a", "pcma": "g711a", "pcmu": "g711u"}[to]
		if ext == "" {
			ext = to
		}
		orig := filepath.Ext(input)
		base := strings.TrimSuffix(input, orig)
		if strings.EqualFold(orig, "."+ext) {
			base += "-" + to
		}
		output = base + "." + ext
	}
	info, err := api.TranscodeFileWithInfo(input, output, formats[from], formats[to], cfg)
	if err != nil {
		return err
	}
	fmt.Printf("%s → %s: %s -> %s\n", formats[from], formats[to], input, output)
	fmt.Printf("Decoded PCM · Sample Rate: %d Hz, Channels: %d, Bit depth: %d, Samples per channel: %d\n", info.SampleRate, info.Channels, info.BitDepth, info.TotalSamples)
	return nil
}

func parseAACTransport(name string) (api.AACTransportFormat, error) {
	switch strings.ToLower(name) {
	case "", "auto":
		return api.AACTransportAuto, nil
	case "adts":
		return api.AACTransportADTS, nil
	case "loas":
		return api.AACTransportLOAS, nil
	case "latm":
		return api.AACTransportLATM, nil
	default:
		return api.AACTransportAuto, fmt.Errorf("unsupported AAC transport %q", name)
	}
}
