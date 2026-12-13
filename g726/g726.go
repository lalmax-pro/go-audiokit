// Package g726 encodes and decodes 8 kHz mono linear PCM using ITU-T
// G.726 (12/1990) with the most significant bit first (AAL2 packing).
package g726

import (
	"fmt"
	"io"
)

// State maintains the predictor and fractional byte for one direction
// of a stream. Construct separate states for encoding and decoding.
type State struct {
	width   BitsPerSample
	model   prediction
	scale   adaptation
	pending uint16
	used    uint
}

// New selects 16, 24, 32 or 40 kbit/s with two to five bits per sample.
func New(width BitsPerSample) (*State, error) {
	if width < Bits2 || width > Bits5 {
		return nil, fmt.Errorf("invalid G.726 codeword width: %d", width)
	}
	s := &State{width: width, scale: adaptation{fast: 544, slow: 34816}}
	for i := range s.model.zeros {
		s.model.zeros[i].delayed = normalized(0, false)
	}
	for i := range s.model.poles {
		s.model.poles[i].delayed = normalized(0, false)
	}
	return s, nil
}

// Aligned reports whether a stream can end here without losing bits.
func (s *State) Aligned() bool { return s.used == 0 }

// DecodedLen counts complete samples including carry from previous calls.
func (s *State) DecodedLen(n int) int { return (8*n + int(s.used)) / int(s.width) }

// EncodedLen counts whole bytes, retaining any partial byte for later.
func (s *State) EncodedLen(n int) int { return (n*int(s.width) + int(s.used)) / 8 }

// advance is shared by both directions so feedback uses exactly the same
// quantized signal. The encoder selects a code using the current estimate.
func (s *State) advance(input int16, code int) (int16, int) {
	partial, estimate := s.model.estimate()
	step := s.scale.step()
	if code < 0 {
		code = s.width.quantize(int(input>>2)-estimate, step)
	}
	grid := levels[s.width]
	rank := code
	negative := code >= len(grid)
	if negative {
		rank = len(grid)*2 - 1 - code
	}
	l := grid[rank]
	mag := l.linear(step)
	delta := mag
	if negative {
		delta = -delta
	}
	sr := int(int16(estimate + delta))

	// TRANS uses the previous slow scale and previous tone decision.
	leak := uint(8)
	if s.width == Bits5 {
		leak++
	}
	whole := uint(s.scale.slow >> 15)
	threshold := (32 + ((s.scale.slow >> 10) & 31)) << whole
	if whole > leak {
		threshold = 62 << leak
	}
	reset := s.model.tone && mag > (threshold*3)>>2
	s.model.update(sr, int(int16(partial+delta)), normalized(mag, negative), mag != 0, reset, leak)
	s.scale.update(l, step, s.model.tone, reset)
	// Saturate only at the PCM boundary. The predictor needs the full
	// reconstructed value even when it exceeds the 14-bit linear range.
	return int16(max(-32768, min(32767, sr<<2))), code
}

// Decode writes one sample per complete code, leaving state unchanged
// on a short output buffer.
func (s *State) Decode(dst []int16, src []byte) (int, error) {
	n := s.DecodedLen(len(src))
	if len(dst) < n {
		return 0, io.ErrShortBuffer
	}
	width := uint(s.width)
	j := 0
	for _, octet := range src {
		s.pending = s.pending<<8 | uint16(octet)
		s.used += 8
		for s.used >= width {
			s.used -= width
			code := (s.pending >> s.used) & ((1 << width) - 1)
			dst[j], _ = s.advance(0, int(code))
			j++
		}
	}
	return j, nil
}

// Encode writes complete bytes in network bit order. A stream must end
// on a byte boundary. No padding codes are inserted.
func (s *State) Encode(dst []byte, src []int16) (int, error) {
	n := s.EncodedLen(len(src))
	if len(dst) < n {
		return 0, io.ErrShortBuffer
	}
	width := uint(s.width)
	j := 0
	for _, x := range src {
		_, code := s.advance(x, -1)
		s.pending = s.pending<<width | uint16(code)
		s.used += width
		if s.used >= 8 {
			s.used -= 8
			dst[j] = byte(s.pending >> s.used)
			j++
		}
	}
	return j, nil
}
