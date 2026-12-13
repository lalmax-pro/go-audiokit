// Package alac writes mono and stereo Apple Lossless audio in M4A.
package alac

import (
	"encoding/binary"
	"math/bits"
)

const blockSize = 4096

type packet struct {
	data []byte
	used int
}

func (b *packet) write(x, n int) {
	for n > 0 {
		if b.used == 0 {
			b.data = append(b.data, 0)
		}
		take := min(8-b.used, n)
		n -= take
		b.data[len(b.data)-1] |= byte((x>>n)&(1<<take-1)) << (8 - b.used - take)
		b.used = (b.used + take) & 7
	}
}

// ALAC uses truncated binary remainders for division by 2^k - 1.
// A run of nine ones escapes to the original fixed-width representation.
func (b *packet) rice(x, k, width int) {
	d := 1<<k - 1
	q, r := x/d, x%d
	if q >= 9 {
		b.write(511, 9)
		b.write(x, width)
		return
	}
	b.write(-2, q+1)
	if r == 0 {
		b.write(0, k-1)
	} else {
		b.write(r+1, k)
	}
}

func (b *packet) residuals(values []int, width int) {
	history, adjust := 10, 0
	for i := 0; i < len(values); {
		k := min(14, bits.Len(uint((history>>9)+3))-1)
		v := values[i]
		i++
		code := (v<<1 ^ v>>31) - adjust
		b.rice(code, k, width)
		code += adjust
		history += 40*code - (history * 40 >> 9)
		if code > 65535 {
			history = 65535
		}
		adjust = 0
		if history < 128 && i < len(values) {
			k = 7 - (bits.Len(uint(history)) - 1) + ((history + 16) >> 6)
			start := i
			for i < len(values) && values[i] == 0 {
				i++
			}
			b.rice(i-start, k, 16)
			adjust = 1
			history = 0
		}
	}
}

func (b *packet) header(channels, count, low int, raw bool) {
	b.data = b.data[:0]
	b.used = 0
	b.write(channels-1, 3)
	b.write(0, 16)
	b.write(1, 1) // explicit sample count, including the final partial packet
	b.write(low, 2)
	if raw {
		b.write(1, 1)
	} else {
		b.write(0, 1)
	}
	b.write(count, 32)
}
func (b *packet) finish() []byte { b.write(7, 3); return b.data }

// Use first differences (predictor order 31) and entropy code the high
// 16 bits. When prediction expands the input, send an ALAC escape frame.
func (b *packet) encode(pcm []byte, channels, depth int, deltas []int) []byte {
	stride := channels * depth
	count := len(pcm) / stride
	low := depth - 2
	if count > 32 {
		b.header(channels, count, low, false)
		// For dual mono the difference channel is identically zero.
		// Compare only the predicted high bytes. Low bytes travel verbatim.
		duplicate := channels == 2
		if duplicate {
			for i := low; i < len(pcm); i += stride {
				if binary.LittleEndian.Uint16(pcm[i:]) != binary.LittleEndian.Uint16(pcm[i+depth:]) {
					duplicate = false
					break
				}
			}
		}
		if duplicate {
			b.write(1, 8)
			b.write(1, 8)
		} else {
			b.write(0, 16)
		}
		for range channels {
			b.write(0, 4)
			b.write(9, 4)
			b.write(4, 3)
			b.write(31, 5)
			for range 31 {
				b.write(0, 16)
			}
		}
		if low > 0 {
			for i := 0; i < len(pcm); i += depth {
				b.write(int(pcm[i]), 8)
			}
		}
		for c := range channels {
			if c == 1 && duplicate {
				clear(deltas[:count])
				b.residuals(deltas[:count], 17)
				continue
			}
			prev := 0
			for j := range count {
				offset := j*stride + c*depth + low
				v := int(int16(binary.LittleEndian.Uint16(pcm[offset:])))
				delta := v - prev
				if channels == 1 {
					delta = int(int16(delta))
				}
				deltas[j] = delta
				prev = v
			}
			b.residuals(deltas[:count], 15+channels)
		}
		if len(b.data) < len(pcm) {
			return b.finish()
		}
	}
	b.header(channels, count, 0, true)
	for i := 0; i < len(pcm); i += depth {
		for j := depth - 1; j >= 0; j-- {
			b.write(int(pcm[i+j]), 8)
		}
	}
	return b.finish()
}
