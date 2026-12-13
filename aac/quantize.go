package aac

import (
	"math"
	"math/bits"
)

// One independently coded spectral channel. Reuse the nonlinear magnitudes
// across rate-control trials, which change only a per-band multiplier.
type analysis struct {
	pcm                           [3][FrameLen]float64
	spectrum, magnitudes          [FrameLen]float64
	quant                         [FrameLen]int16
	bands                         [51]quantBand
	edge                          []int
	limit, used, global, estimate int
}
type quantBand struct {
	adjustment, scale, book int
	maximum                 float64
}

var quantScale = func() (table [256]float64) {
	for i := range table {
		table[i] = math.Exp2(-3 * float64(i-100) / 16)
	}
	return
}()

func (a *analysis) prepare(edge []int, limit int) {
	a.edge = edge
	a.limit = limit
	for band := range limit {
		peak := 0.
		for i := edge[band]; i < edge[band+1]; i++ {
			x := math.Abs(a.spectrum[i])
			peak = max(peak, x)
			a.magnitudes[i] = math.Sqrt(x * math.Sqrt(x))
		}
		a.bands[band].maximum = math.Sqrt(peak * math.Sqrt(peak))
		// Spread quantization noise towards louder bands. Limit the spread so
		// adjacent scalefactor deltas fit the AAC differential codebook.
		a.bands[band].adjustment = min(26, max(-25, int(math.Log2(1+peak)*2)-20)) + band/9
	}
}

func (a *analysis) quantize(base int) int {
	a.used = 0
	a.global = 100
	size := 0
	for k := range a.limit {
		b := &a.bands[k]
		b.scale = min(255, max(0, base+b.adjustment))
		mul := quantScale[b.scale]
		first, last := a.edge[k], a.edge[k+1]
		// The quantizer is monotone. Select the book once and skip silent
		// bands without writing coefficients that will never be emitted.
		peak := int(b.maximum*mul + .4054)
		if peak > 8191 {
			return 1 << 20
		}
		switch {
		case peak == 0:
			b.book = 0
			continue
		case peak == 1:
			b.book = 1
		case peak == 2:
			b.book = 4
		case peak <= 4:
			b.book = 5
		case peak <= 7:
			b.book = 7
		case peak <= 12:
			b.book = 9
		default:
			b.book = 11
		}
		for i := first; i < last; i++ {
			v := int(a.magnitudes[i]*mul + .4054)
			if a.spectrum[i] < 0 {
				v = -v
			}
			a.quant[i] = int16(v)
		}
		if a.used == 0 {
			a.global = b.scale
		}
		a.used = k + 1
		size += spectralCost(a.quant[first:last], b.book)
	}
	gain := a.global
	for i := 0; i < a.used; {
		book := a.bands[i].book
		end := i
		for end < a.used && a.bands[end].book == book {
			if book != 0 {
				scale := a.bands[end].scale
				size += bits.Len32(words[0][60+scale-gain]) - 1
				gain = scale
			}
			end++
		}
		size += 9 + 5*((end-i)/31)
		i = end
	}
	return size
}

func (a *analysis) allocate(budget int) {
	// Reuse the previous frame's estimate. Bracket the finest legal step
	// by varying the common gain, then refine in quarter octaves.
	low, high := 65, 205
	v := a.estimate
	if v == 0 {
		v = 113
	}
	for low < high {
		cost := a.quantize(v)
		if cost <= budget {
			high = v
			if cost*10 >= budget*9 || low == high {
				a.estimate = v
				return
			}
		} else {
			low = v + 1
		}
		v = (low + high) / 2
	}
	a.estimate = high
	a.quantize(high)
}

// Rate control visits the same books repeatedly. Cache the exact cost of
// each signed tuple, including sign bits, using the payload writer itself.
// Book 11 has unbounded escape lengths and uses the regular counter.
var costs = func() (tables [12][]uint8) {
	for book, peak := range [...]int{1: 1, 4: 2, 5: 4, 7: 7, 9: 12} {
		if peak == 0 {
			continue
		}
		base, width := 2*peak+1, 2
		if book < 5 {
			width = 4
		}
		count := 1
		for range width {
			count *= base
		}
		tables[book] = make([]uint8, count)
		var q [4]int16
		for index := range count {
			v := index
			for i := width - 1; i >= 0; i-- {
				q[i] = int16(v%base - peak)
				v /= base
			}
			tables[book][index] = uint8(encodeLines(nil, q[:width], book))
		}
	}
	return
}()

func spectralCost(src []int16, book int) int {
	if book == 11 {
		return encodeLines(nil, src, book)
	}
	table := costs[book]
	total, center := 0, len(table)/2
	if book < 5 {
		base := 3
		if book == 4 {
			base = 5
		}
		for i := 0; i < len(src); i += 4 {
			symbol := ((int(src[i])*base+int(src[i+1]))*base+int(src[i+2]))*base + int(src[i+3])
			total += int(table[center+symbol])
		}
	} else {
		base := radix[book]
		if book != 5 {
			base = 2*base - 1
		}
		for i := 0; i < len(src); i += 2 {
			total += int(table[center+int(src[i])*base+int(src[i+1])])
		}
	}
	return total
}

// With a nil stream this counts exactly the bits that the selected
// codebook will emit, including signs and escape sequences.
func encodeLines(out *bitStream, src []int16, book int) int {
	size := 0
	width := 2
	if book < 5 {
		width = 4
	}
	bias := 0
	if book == 1 || book == 5 {
		bias = radix[book] / 2
	}
	for i := 0; i < len(src); i += width {
		var symbol, sign, signBits int
		esc := false
		for _, q := range src[i : i+width] {
			v := int(q)
			if bias == 0 {
				if v != 0 {
					signBits++
					sign <<= 1
					if v < 0 {
						sign++
						v = -v
					}
				}
				if v >= 16 {
					esc = true
					v = 16
				}
			}
			symbol = symbol*radix[book] + v + bias
		}
		word := words[book][symbol]
		length := bits.Len32(word) - 1
		size += length + signBits
		if out != nil {
			out.write(int(word), length)
			out.write(sign, signBits)
		}
		if esc {
			for _, q := range src[i : i+width] {
				v := max(int(q), -int(q))
				if v < 16 {
					continue
				}
				k := bits.Len(uint(v)) - 1
				size += 2*k - 3
				if out != nil {
					out.write((1<<(k-4)-1)<<1, k-3)
					out.write(v, k)
				}
			}
		}
	}
	return size
}

func (a *analysis) payload(out *bitStream, common bool) {
	out.write(a.global, 8)
	if !common {
		out.write(a.used<<1, 11)
	}
	for i := 0; i < a.used; {
		book := a.bands[i].book
		end := i + 1
		for end < a.used && a.bands[end].book == book {
			end++
		}
		out.write(book, 4)
		n := end - i
		for n >= 31 {
			out.write(31, 5)
			n -= 31
		}
		out.write(n, 5)
		i = end
	}
	gain := a.global
	for _, b := range a.bands[:a.used] {
		if b.book != 0 {
			out.code(0, 60+b.scale-gain)
			gain = b.scale
		}
	}
	out.write(0, 3) // no pulse, TNS or gain-control side data
	for k, b := range a.bands[:a.used] {
		if b.book != 0 {
			encodeLines(out, a.quant[a.edge[k]:a.edge[k+1]], b.book)
		}
	}
}
