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
	p := &Plan{n: n, order: make([]int, m/2), rotate: make([]complex128, m), roots: make([]complex128, m-2)}
	unit := func(angle float64) complex128 { s, c := math.Sincos(angle); return complex(c, s) }
	for i := range p.order {
		p.order[i] = int(bits.Reverse(uint(i)) >> (bits.UintSize - bits.Len(uint(m-1))))
	}
	for i := range m {
		p.rotate[i] = unit(-math.Pi * (float64(i) + 0.125) / float64(n))
	}
	// Pack each stage consecutively, so adjacent butterflies can load
	// two complex roots at once. The first stage needs only unity.
	for half := 2; half < m; half *= 2 {
		for i := range half {
			p.roots[half-2+i] = unit(-math.Pi * float64(i) / float64(half))
		}
	}
	return p
}

// Cosine computes an unscaled DCT-IV. dst and x can alias. scratch must
// contain at least N/2 entries and belongs to the caller.
func (p *Plan) Cosine(dst, x []float64, scratch []complex128) {
	n, m := p.n, p.n/2
	z := scratch[:m]
	// Inputs m/2 complex samples apart are adjacent in bit-reversed
	// order. Do their unity butterfly before writing scratch.
	for i, j := range p.order {
		a := complex(x[2*i], x[n-1-2*i]) * p.rotate[i]
		b := complex(x[m+2*i], x[m-1-2*i]) * p.rotate[m/2+i]
		z[j], z[j+1] = a+b, a-b
	}
	if m >= 4 {
		fft(z, p.roots)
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

// fftScalar is also the reference for the SIMD kernels. z contains a
// power of two complex values with the first butterfly already applied.
func fftScalar(z, roots []complex128) {
	for half := 2; half < len(z); half *= 2 {
		w := roots[half-2 : 2*half-2]
		for start := 0; start < len(z); start += 2 * half {
			lo := z[start : start+half]
			hi := z[start+half : start+2*half]
			for i, r := range w {
				a, b := lo[i], hi[i]*r
				lo[i], hi[i] = a+b, a-b
			}
		}
	}
}
