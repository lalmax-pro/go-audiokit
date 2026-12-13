// Package pcm contains the sample format and stream conversions shared by codecs.
package pcm

import "fmt"

// Format describes signed, interleaved little-endian PCM. Zero bit depth defaults to 16.
type Format struct {
	SampleRate uint32
	Channels   uint8
	BitDepth   uint32
}

// Normalize validates the input against the capabilities of the consuming codec.
func (f Format) Normalize(maxChannels uint8) (Format, error) {
	if f.BitDepth == 0 {
		f.BitDepth = 16
	}
	if f.SampleRate == 0 || f.SampleRate > 1<<31-1 {
		return f, fmt.Errorf("invalid PCM sample rate: %d Hz", f.SampleRate)
	}
	if f.Channels == 0 || f.Channels > maxChannels {
		return f, fmt.Errorf("expected 1 to %d PCM channels, got %d", maxChannels, f.Channels)
	}
	if f.BitDepth != 16 && f.BitDepth != 24 {
		return f, fmt.Errorf("PCM must have 16 or 24 bits per sample, got %d", f.BitDepth)
	}
	return f, nil
}

func (f Format) FrameBytes() int { return int(f.Channels) * int(f.BitDepth/8) }
