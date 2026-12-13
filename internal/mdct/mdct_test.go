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

// Exercise every AAC and QMF size, including the two smallest legal
// plans. Sentinel elements guard both ends of the scratch buffer.
func TestButterflies(t *testing.T) { checkButterflies(t, fft) }

func checkButterflies(t *testing.T, run func([]complex128, []complex128)) {
	t.Helper()
	for _, n := range []int{8, 16, 32, 64, 128, 256, 512, 1024, 2048} {
		p := New(n)
		m := n / 2
		initial := make([]complex128, m)
		for i := range initial {
			initial[i] = complex(float64(i%13)-4.25, math.Sin(float64(i)*.1))
		}
		want := append([]complex128(nil), initial...)
		fftScalar(want, p.roots)
		buf := make([]complex128, m+2)
		buf[0], buf[m+1] = 42i, -42i
		got := buf[1 : m+1]
		copy(got, initial)
		run(got, p.roots)
		if buf[0] != 42i || buf[m+1] != -42i {
			t.Fatalf("N=%d: FFT wrote beyond the input", n)
		}
		for i, x := range got {
			if !(math.Abs(real(x-want[i])) <= 1e-10 && math.Abs(imag(x-want[i])) <= 1e-10) {
				t.Fatalf("N=%d bin=%d: got %v, want %v", n, i, x, want[i])
			}
		}
	}
}

func TestCosineInPlace(t *testing.T) {
	for _, n := range []int{4, 8, 16, 32, 64, 128, 1024} {
		p := New(n)
		x := make([]float64, n)
		for i := range x {
			x[i] = math.Cos(float64(i)*.133) + .1*float64(i%7)
		}
		got := append([]float64(nil), x...)
		p.Cosine(got, got, make([]complex128, n/2))
		for k, v := range got {
			var want float64
			for j, s := range x {
				want += s * math.Cos(math.Pi/float64(n)*(float64(j)+.5)*(float64(k)+.5))
			}
			if !(math.Abs(v-want) < 1e-8) {
				t.Fatalf("N=%d bin=%d: got %g, want %g", n, k, v, want)
			}
		}
	}
}
