// Package aac encodes AAC-LC and decodes AAC-LC and dual-rate HE-AAC v1/v2.
// Use interleaved signed 16-bit PCM, ADTS streams or raw access units.
// Each stream owns its codec state.
package aac

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"slices"
)

const (
	Main     = 1
	LC       = 2
	FrameLen = 1024
	adtsSize = 7
)

// The index in the MPEG-4 sampling frequency table is sent in ADTS and ASC.
var rates = [...]uint32{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

func SampleRate(index int) uint32 {
	if index < 0 || index >= len(rates) {
		return 0
	}
	return rates[index]
}

func ExactSampleRateIndex(rate uint32) int { return slices.Index(rates[:], rate) }
func SupportsEncoderRate(rate uint32) bool { return ExactSampleRateIndex(rate) >= 0 }

func (e *Encoder) appendPacket(dst []byte, packet int) ([]byte, error) {
	start := len(dst)
	// Combining multiple elements removes their separate end markers and
	// padding. The sum of their lengths is an upper bound on the payload.
	size := 0
	for i := range e.parts {
		size += len(e.parts[i].packets[packet])
	}
	if e.config.OutputFormat == 1 {
		size += adtsSize
	}
	dst = slices.Grow(dst, size)
	if e.config.OutputFormat == 1 {
		dst = append(dst, 0, 0, 0, 0, 0, 0, 0)
	}
	if len(e.parts) == 1 {
		dst = append(dst, e.parts[0].packets[packet]...)
	} else {
		// Each independent encoder emits one element, ID_END and zero pad.
		// Assign element_instance_tags and align only the combined block.
		var stream bitStream
		stream.data = dst
		if e.config.IndependentStereo {
			// One CPE with tag 0 and common_window=0. Both individual channel
			// streams carry their own window information.
			stream.put(pair<<5, 8)
		}
		for i := range e.parts {
			p := &e.parts[i]
			if err := stream.element(p.packets[packet], p.layout, e.config.IndependentStereo); err != nil {
				return dst[:start], err
			}
		}
		stream.put(7, 3)
		dst = stream.data
	}
	if e.config.OutputFormat == 1 {
		size := len(dst) - start
		if size > 8191 {
			return dst[:start], fmt.Errorf("AAC frame too long: %d", size)
		}
		h := dst[start:]
		h[0], h[1] = 0xff, 0xf1|byte(e.config.MPEGVersion)<<3
		h[2] = byte(e.config.ObjectType-1)<<6 | e.index<<2 | e.channels>>2
		h[3] = e.channels<<6 | byte(size>>11)
		h[4], h[5], h[6] = byte(size>>3), byte(size<<5)|31, 0xfc
	}
	return dst, nil
}

// bitStream appends most-significant bits first. A partial byte is kept at
// the end with its unused low bits clear.
type bitStream struct {
	data []byte
	used uint
}

func (s *bitStream) put(v byte, n uint) {
	if n == 0 {
		return
	}
	if s.used == 0 {
		s.data = append(s.data, 0)
	}
	v <<= 8 - n
	s.data[len(s.data)-1] |= v >> s.used
	if s.used+n > 8 {
		s.data = append(s.data, v<<(8-s.used))
	}
	s.used = (s.used + n) % 8
}

func (s *bitStream) element(au []byte, layout element, insidePair bool) error {
	if len(au) < 2 || au[len(au)-1] == 0 || au[0]>>5 != layout.width()-1 {
		return fmt.Errorf("unexpected AAC channel element")
	}
	// The 111 terminator may straddle the final two bytes.
	tail := binary.BigEndian.Uint16(au[len(au)-2:])
	pad := bits.TrailingZeros16(tail)
	n := len(au)*8 - pad - 3
	if n < 8 || (tail>>pad)&7 != 7 {
		return fmt.Errorf("invalid AAC element terminator")
	}
	if insidePair {
		// Skip the 3-bit SCE ID and 4-bit element tag, keeping global_gain.
		s.put(au[0]&1, 1)
	} else {
		s.put(layout.kind<<5|layout.tag<<1|au[0]&1, 8)
	}
	for _, v := range au[1 : n/8] {
		s.put(v, 8)
	}
	if rem := uint(n % 8); rem > 0 {
		s.put(au[n/8]>>(8-rem), rem)
	}
	return nil
}

// SplitADTS returns one frame, ignoring optional CRC bytes and leaving
// subsequent frames in the caller's buffer.
func SplitADTS(src []byte) (payload []byte, asc [2]byte, size int, err error) {
	if len(src) < adtsSize || src[0] != 0xff || src[1]&0xf6 != 0xf0 || src[6]&3 != 0 {
		return nil, asc, 0, fmt.Errorf("invalid ADTS header or multiple raw blocks")
	}
	header := adtsSize
	if src[1]&1 == 0 {
		header += 2
	}
	size = int(src[3]&3)<<11 | int(src[4])<<3 | int(src[5]>>5)
	if size <= header || size > len(src) {
		return nil, asc, 0, fmt.Errorf("invalid ADTS length %d", size)
	}
	profile := (src[2] >> 6) + 1
	freq := src[2] >> 2 & 15
	if int(freq) >= len(rates) {
		return nil, asc, 0, fmt.Errorf("invalid ADTS frequency index %d", freq)
	}
	channels := (src[2]&1)<<2 | src[3]>>6
	asc = [2]byte{profile<<3 | freq>>1, freq<<7 | channels<<3}
	return src[header:size:size], asc, size, nil
}
