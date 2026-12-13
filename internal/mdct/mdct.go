// Package mdct performs the cosine transforms shared by audio codecs.
package mdct

import (
	"math"
	"math/bits"
)

// Plan holds read-only rotations for an N-coefficient transform. A block of
// 2N real samples folds to a DCT-IV, implemented with an N/2 complex FFT.
type Plan struct {
	n             int
	order         []int
	rotate, roots []complex128
}

func New(n int) *Plan {
	if n < 4 || n&(n-1) != 0 {
		panic("mdct: invalid transform length")
	}
	m := n / 2
	p := &Plan{n: n, order: make([]int, m), rotate: make([]complex128, m), roots: make([]complex128, m/2)}
	unit := func(angle float64) complex128 { s, c := math.Sincos(angle); return complex(c, s) }
	for i := range m {
		p.order[i] = int(bits.Reverse(uint(i)) >> (bits.UintSize - bits.Len(uint(m-1))))
		p.rotate[i] = unit(-math.Pi * (float64(i) + 0.125) / float64(n))
		if i < m/2 {
			p.roots[i] = unit(-2 * math.Pi * float64(i) / float64(m))
		}
	}
	return p
}

// Cosine computes an unscaled DCT-IV. dst and x can alias. scratch must
// contain at least N/2 entries and belongs to the caller.
func (p *Plan) Cosine(dst, x []float64, scratch []complex128) {
	n := p.n
	z := scratch[:n/2]
	for i, j := range p.order {
		z[j] = complex(x[2*i], x[n-1-2*i]) * p.rotate[i]
	}
	for half := 1; half < len(z); half *= 2 {
		step := len(z) / (2 * half)
		for start := 0; start < len(z); start += 2 * half {
			for i := 0; i < half; i++ {
				a := z[start+i]
				b := z[start+half+i] * p.roots[i*step]
				z[start+i] = a + b
				z[start+half+i] = a - b
			}
		}
	}
	for i, v := range z {
		q := v * p.rotate[i]
		dst[2*i], dst[n-1-2*i] = real(q), -imag(q)
	}
}

// Forward transforms an already windowed 2N-sample block without scaling.
func (p *Plan) Forward(dst, x []float64, scratch []complex128) {
	h := p.n / 2
	for i := range h {
		dst[i] = -x[3*h-1-i] - x[3*h+i]
		dst[h+i] = x[i] - x[2*h-1-i]
	}
	p.Cosine(dst, dst, scratch)
}
