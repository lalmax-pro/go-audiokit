// Package decoder provides incremental decoders for headerless voice streams.
package decoder

import (
	"fmt"
	"slices"

	"github.com/lalmax-pro/go-audiokit/g711"
	"github.com/lalmax-pro/go-audiokit/g726"
	"github.com/lalmax-pro/go-audiokit/internal/pcm"
)

const (
	MuLaw = 0
	ALaw  = 1
	G726  = 3
)

// InAudioInfo specifies a headerless input and the resulting PCM format.
type InAudioInfo struct {
	Codec uint8
	PCM   pcm.Format
	Bits  g726.BitsPerSample
}

func NewInAudioInfoFromParam(codec, channels uint8, rate, depth uint32, bits g726.BitsPerSample) InAudioInfo {
	return InAudioInfo{Codec: codec, PCM: pcm.Format{SampleRate: rate, Channels: channels, BitDepth: depth}, Bits: bits}
}

// G7xx decodes G.711 or a continuous AAL2-packed G.726 stream.
type G7xx struct {
	format    pcm.Format
	law       g711.G711Type
	state     *g726.State
	samples   []int16
	unmatched bool
}

func NewG7xx(info InAudioInfo) (*G7xx, error) {
	format, err := info.PCM.Normalize(2)
	if err != nil {
		return nil, err
	}
	if format.BitDepth != 16 {
		return nil, fmt.Errorf("G.7xx decoders require 16-bit PCM")
	}
	d := &G7xx{format: format}
	switch info.Codec {
	case ALaw:
		d.law = g711.TPALaw
	case MuLaw:
		d.law = g711.TPULaw
	case G726:
		if format.SampleRate != 8000 || format.Channels != 1 {
			return nil, fmt.Errorf("G.726 requires 8 kHz mono")
		}
		state, err := g726.New(info.Bits)
		if err != nil {
			return nil, err
		}
		d.state = state
	default:
		return nil, fmt.Errorf("invalid G.7xx codec: %d", info.Codec)
	}
	return d, nil
}

func (d *G7xx) GetAudioInfo() pcm.Format { return d.format }

// DecodeToPCM returns caller-owned s16le samples. Packet boundaries do not
// reset prediction or discard packed bits between consecutive chunks.
func (d *G7xx) DecodeToPCM(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	n := len(data)
	if d.state != nil {
		n = d.state.DecodedLen(n)
	}
	d.samples = slices.Grow(d.samples[:0], n)[:n]
	if d.state != nil {
		if _, err := d.state.Decode(d.samples, data); err != nil {
			return nil, err
		}
	} else {
		if _, err := g711.Decode(d.samples, data, len(data), d.law); err != nil {
			return nil, err
		}
		if d.format.Channels == 2 && n%2 != 0 {
			d.unmatched = !d.unmatched
		}
	}
	return pcm.Pack16(d.samples[:n]), nil
}

func (d *G7xx) CheckEnd() error {
	if d.state != nil && !d.state.Aligned() {
		return fmt.Errorf("incomplete G.726 codeword")
	}
	if d.unmatched {
		return fmt.Errorf("incomplete stereo G.711 frame")
	}
	return nil
}

func (d *G7xx) Close() error { d.samples = nil; return nil }

func (d *G7xx) ChunkSize() int { return 4096 }
