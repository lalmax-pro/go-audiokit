package mdct

import (
	"math"
	"strconv"
	"testing"
)

// BenchmarkCosine isolates the transform shared by long and short AAC
// windows and the two HE-AAC filter banks.
func BenchmarkCosine(b *testing.B) {
	for _, n := range []int{32, 64, 128, 1024} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			plan := New(n)
			src, dst := make([]float64, n), make([]float64, n)
			scratch := make([]complex128, n/2)
			for i := range src {
				src[i] = math.Cos(.17 * float64(i))
			}
			b.ReportAllocs()
			for b.Loop() {
				plan.Cosine(dst, src, scratch)
			}
		})
	}
}
