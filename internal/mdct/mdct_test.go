package mdct

import (
	"math"
	"testing"
)

func TestDefinition(t *testing.T) {
	for _, n := range []int{128, 512, 1024} {
		x := make([]float64, 2*n)
		for i := range x {
			x[i] = math.Sin(float64(i)*0.23) + float64((i*139+7)%61)/61
		}
		y := make([]float64, n)
		New(n).Forward(y, x, make([]complex128, n/2))
		for k, got := range y {
			var want float64
			for i, a := range x {
				want += a * math.Cos(math.Pi/float64(n)*(float64(i+n/2)+0.5)*(float64(k)+0.5))
			}
			if math.Abs(got-want) > 1e-8 {
				t.Fatalf("N=%d bin=%d got %g want %g", n, k, got, want)
			}
		}
	}
}
