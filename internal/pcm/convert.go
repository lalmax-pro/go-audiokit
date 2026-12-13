package pcm

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// Converter converts interleaved s16le bytes to mono or stereo PCM16. It keeps
// incomplete frames and filter history until the next call.
type Converter struct {
	inputRate, outputRate         int64
	inputChannels, outputChannels int
	pcmRemainder                  [4]byte
	remainderBytes                int
	inputFrames                   int64
	resampler                     *resampler
}

func NewConverter(in, out Format) (*Converter, error) {
	in, err := in.Normalize(2)
	if err != nil {
		return nil, err
	}
	out, err = out.Normalize(2)
	if err != nil {
		return nil, err
	}
	if in.BitDepth != 16 || out.BitDepth != 16 {
		return nil, fmt.Errorf("PCM converter requires 16-bit samples")
	}
	const maxRatio = 256
	a, b := int64(in.SampleRate), int64(out.SampleRate)
	if a*maxRatio < b || b*maxRatio < a {
		return nil, fmt.Errorf("unsupported sample rate ratio %d to %d", a, b)
	}
	c := &Converter{inputRate: a, outputRate: b, inputChannels: int(in.Channels), outputChannels: int(out.Channels)}
	if a != b {
		c.resampler = newResampler(a, b, c.outputChannels)
	}
	return c, nil
}

// Append accepts arbitrary fragments, including single bytes.
func (e *Converter) Append(out []int16, in []byte) []int16 {
	frameBytes := 2 * e.inputChannels
	if e.remainderBytes != 0 {
		copied := copy(e.pcmRemainder[e.remainderBytes:frameBytes], in)
		e.remainderBytes += copied
		in = in[copied:]
		if e.remainderBytes != frameBytes {
			return out
		}
		out = e.appendPCM(out, e.pcmRemainder[:frameBytes])
	}
	wholeBytes := len(in) / frameBytes * frameBytes
	out = e.appendPCM(out, in[:wholeBytes])
	e.remainderBytes = copy(e.pcmRemainder[:], in[wholeBytes:])
	if e.resampler != nil {
		out = e.resampler.appendOutput(out, e.inputFrames, int64(e.OutputSamples()), false)
	}
	return out
}

// Flush rejects a trailing fraction of a sample frame without losing it.
func (e *Converter) Flush(out []int16) ([]int16, error) {
	if e.remainderBytes != 0 {
		return out, fmt.Errorf("invalid PCM data: %d bytes in incomplete sample frame", e.remainderBytes)
	}
	if e.resampler != nil {
		out = e.resampler.appendOutput(out, e.inputFrames, int64(e.OutputSamples()), true)
	}
	return out, nil
}

// OutputSamples counts valid output frames, rounded once for the whole stream.
func (e *Converter) OutputSamples() uint64 {
	return uint64((e.inputFrames*e.outputRate + e.inputRate/2) / e.inputRate)
}

func (e *Converter) appendPCM(out []int16, in []byte) []int16 {
	frames := len(in) / (2 * e.inputChannels)
	dst := &out
	if e.resampler != nil {
		dst = &e.resampler.samples
	}
	before := len(*dst)
	after := before + frames*e.outputChannels
	samples := slices.Grow(*dst, after-before)[:after]
	added := samples[before:]
	switch {
	case e.inputChannels == e.outputChannels:
		for i := range added {
			added[i] = int16(binary.LittleEndian.Uint16(in[2*i:]))
		}
	case e.inputChannels == 1:
		for i := range frames {
			sample := int16(binary.LittleEndian.Uint16(in[2*i:]))
			added[2*i], added[2*i+1] = sample, sample
		}
	default:
		for i := range added {
			left := int16(binary.LittleEndian.Uint16(in[4*i:]))
			right := int16(binary.LittleEndian.Uint16(in[4*i+2:]))
			added[i] = int16((int(left) + int(right)) / 2)
		}
	}
	*dst = samples
	e.inputFrames += int64(frames)
	return out
}

// Pack16 returns a caller-owned little-endian copy of the samples.
func Pack16(pcm []int16) []byte {
	out := make([]byte, len(pcm)*2)
	for i, sample := range pcm {
		binary.LittleEndian.PutUint16(out[i*2:], uint16(sample))
	}
	return out
}
