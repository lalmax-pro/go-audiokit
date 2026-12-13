package aac

import (
	"math"

	"github.com/lalmax-pro/go-audiokit/internal/mdct"
)

const (
	longWindow = iota
	startWindow
	shortWindow
	stopWindow
)

var longMDCT = mdct.New(FrameLen)
var shortMDCT = mdct.New(FrameLen / 8)
var largeWindow = windows(FrameLen, 4)
var smallWindow = windows(FrameLen/8, 6)

// The two allowed overlap windows are sine and Kaiser-Bessel derived.
// Accumulate the Bessel series directly once, outside the audio path.
func windows(n int, alpha float64) [2][]float64 {
	w := [2][]float64{make([]float64, n), make([]float64, n)}
	var sum float64
	for i := range n {
		w[0][i] = math.Sin(math.Pi * (float64(i) + .5) / (2 * float64(n)))
		x := 2*float64(i)/float64(n) - 1
		a := math.Pi * alpha
		v := a * a * (1 - x*x) / 4
		term := 1.
		for k := 1.; term > 1e-16; k++ {
			sum += term
			term *= v / (k * k)
		}
		w[1][i] = sum
	}
	for i := range n {
		w[1][i] = math.Sqrt(w[1][i] / (sum + 1))
	}
	return w
}

type overlap struct {
	tail  [FrameLen]float64
	shape int
}
type synthesis struct {
	fft   [FrameLen / 2]complex128
	block [2 * FrameLen]float64
}

// Unfold the DCT-IV with the MDCT's two symmetries. The coefficients
// use the AAC scale, with PCM expressed in signed 16-bit units.
func (s *synthesis) addShort(dst, coeff, left, right []float64) {
	const n = FrameLen / 8
	shortMDCT.Cosine(coeff, coeff, s.fft[:])
	h := n / 2
	scale := 1 / float64(n)
	for i := range h {
		a, b := coeff[h+i]*scale, coeff[i]*scale
		dst[i] += a * left[i]
		dst[n-1-i] -= a * left[n-1-i]
		dst[n+h-1-i] -= b * right[h+i]
		dst[n+h+i] -= b * right[h-1-i]
	}
}

var transition = func() (a [2][]float64) {
	for k := range a {
		a[k] = make([]float64, FrameLen)
		copy(a[k][448:], smallWindow[k])
		for j := 576; j < FrameLen; j++ {
			a[k][j] = 1
		}
	}
	return
}()

func (s *synthesis) render(ch *channelData, state *overlap) []float64 {
	if ch.info.seq == shortWindow {
		clear(s.block[:])
		for i := range 8 {
			prev := ch.info.shape
			if i == 0 {
				prev = state.shape
			}
			s.addShort(s.block[448+128*i:], ch.spec[128*i:128*(i+1)], smallWindow[prev], smallWindow[ch.info.shape])
		}
		for i, v := range state.tail {
			s.block[i] += v
		}
		copy(state.tail[:], s.block[FrameLen:])
	} else {
		left, right := largeWindow[state.shape], largeWindow[ch.info.shape]
		if ch.info.seq == stopWindow {
			left = transition[state.shape]
		}
		if ch.info.seq == startWindow {
			right = transition[ch.info.shape]
		}
		// Long windows do not overlap within a frame. Consume each pair
		// of old tail samples before writing the next pair in its place.
		longMDCT.Cosine(ch.spec[:], ch.spec[:], s.fft[:])
		const h = FrameLen / 2
		for i := range h {
			j := FrameLen - 1 - i
			a, b := ch.spec[h+i]/FrameLen, -ch.spec[h-1-i]/FrameLen
			s.block[i] = state.tail[i] + float64(a*left[i])
			s.block[j] = state.tail[j] - float64(a*left[j])
			state.tail[i] = b * right[j]
			state.tail[j] = b * right[i]
		}
	}
	state.shape = ch.info.shape
	return s.block[:FrameLen]
}
