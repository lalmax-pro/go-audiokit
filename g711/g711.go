// Package g711 implements ITU-T G.711 (11/1988) companding and direct
// conversion between A-law and µ-law. PCM input and output are signed 16-bit.
package g711

import (
	"errors"
	"io"
	"math/bits"
)

type G711Type int

const (
	TPALaw G711Type = iota
	TPULaw
)

// The finest quantizer is the 14-bit µ-law input. Four consecutive PCM
// values therefore share an entry, including on the negative half-axis.
type compander struct {
	compress [1 << 14]byte
	expand   [256]int16
}

var laws [2]compander
var toA, toMu [256]byte

func init() {
	// Tables 1 and 2. Work in signed 14-bit units. A-law has two segments
	// with the same interval, then the step doubles at each boundary.
	for i := range 1 << 14 {
		x := int(int16(i<<2) >> 2)
		a, u, polarity := x, x, byte(128)
		if x < 0 {
			a, u, polarity = ^x, -x, 0
		}
		segment := max(0, bits.Len(uint(a))-6)
		interval := a >> max(2, segment+1)
		laws[TPALaw].compress[i] = polarity ^ 0x55 ^ byte(segment*16+interval%16)
		u = min(8191, u+33)
		exponent := bits.Len(uint(u)) - 6
		laws[TPULaw].compress[i] = polarity ^ 127 ^ byte(exponent*16+(u>>(exponent+1))%16)
	}

	// Reconstruct the midpoint of each interval for both polarities.
	for rank := range 128 {
		segment, position := rank/16, rank%16
		a := (2*position + 1) * 8
		if segment != 0 {
			a = (a + 256) << (segment - 1)
		}
		u := ((33+2*position)<<segment - 33) * 4
		for _, sign := range []int{1, -1} {
			polarity := byte(0)
			if sign > 0 {
				polarity = 128
			}
			laws[TPALaw].expand[polarity^85^byte(rank)] = int16(sign * a)
			laws[TPULaw].expand[polarity^127^byte(rank)] = int16(sign * u)
		}
	}

	// Tables 3 and 4 preserve seven bits on a round trip. Eight pairs of
	// µ-law levels near zero collapse to the odd member. At higher levels
	// eight A-law levels map to a neighbour within their even/odd pair.
	for _, sign := range []byte{0, 128} {
		mu := 0
		for a := range 128 {
			ac := sign ^ 85 ^ byte(a)
			switch a + 1 {
			case 26, 28, 30, 32, 80:
				toMu[ac] = sign ^ 127 ^ byte(mu-1)
				continue
			case 45, 47, 63:
				toMu[ac] = sign ^ 127 ^ byte(mu)
				continue
			}
			uc := sign ^ 127 ^ byte(mu)
			toA[uc] = ac
			if a < 8 {
				mu++
				uc = sign ^ 127 ^ byte(mu)
				toA[uc] = ac
			}
			toMu[ac] = uc
			mu++
		}
	}
}

func Linear2Alaw(x int) byte { return laws[TPALaw].compress[uint16(max(-32768, min(32767, x)))>>2] }
func Linear2Ulaw(x int) byte { return laws[TPULaw].compress[uint16(max(-32768, min(32767, x)))>>2] }
func Alaw2Linear(x byte) int { return int(laws[TPALaw].expand[x]) }
func Ulaw2Linear(x byte) int { return int(laws[TPULaw].expand[x]) }
func Alaw2Ulaw(x byte) byte  { return toMu[x] }
func Ulaw2Alaw(x byte) byte  { return toA[x] }

var errInput = errors.New("g711: invalid law or sample count")

// Encode writes one octet per input sample and returns the byte count.
func Encode(dst []byte, pcm []int16, n int, law G711Type) (int, error) {
	if uint(law) >= uint(len(laws)) || n < 0 || n > len(pcm) {
		return 0, errInput
	}
	if n > len(dst) {
		return 0, io.ErrShortBuffer
	}
	table := &laws[law].compress
	dst = dst[:n]
	for i, x := range pcm[:n] {
		dst[i] = table[uint16(x)>>2]
	}
	return n, nil
}

// Decode returns the number of PCM bytes, two per code.
func Decode(dst []int16, src []byte, n int, law G711Type) (int, error) {
	if uint(law) >= uint(len(laws)) || n < 0 || n > len(src) {
		return 0, errInput
	}
	if n > len(dst) {
		return 0, io.ErrShortBuffer
	}
	table := &laws[law].expand
	dst = dst[:n]
	for i, x := range src[:n] {
		dst[i] = table[x]
	}
	return 2 * n, nil
}

func EncodePCMA(pcm []int16) []byte { return encodeAll(pcm, TPALaw) }
func EncodePCMU(pcm []int16) []byte { return encodeAll(pcm, TPULaw) }
func encodeAll(pcm []int16, law G711Type) []byte {
	out := make([]byte, len(pcm))
	_, _ = Encode(out, pcm, len(pcm), law)
	return out
}
