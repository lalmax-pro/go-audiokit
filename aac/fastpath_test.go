package aac

import (
	"math"
	"testing"
)

func TestFoldWindow(t *testing.T) {
	var previous, current, win, got, want [FrameLen]float64
	for i := range previous {
		previous[i] = float64(int16(i*719 + 11))
		current[i] = math.Cos(float64(i)*.017) * 29999
		win[i] = largeWindow[0][i]
	}
	for _, x := range []*[FrameLen]float64{&current, &previous} {
		foldScalar(&want, &previous, x, &win)
		foldWindow(&got, &previous, x, &win)
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("fold[%d] = %.17g, want %.17g", i, got[i], want[i])
			}
		}
	}
}

// Check the fused long-window path against a full two-frame overlap-add,
// including both shape transitions around a run of short windows.
func TestLongOverlap(t *testing.T) {
	for _, seq := range []int{longWindow, startWindow, stopWindow} {
		for prev := range 2 {
			for shape := range 2 {
				var c channelData
				var state overlap
				var s synthesis
				c.info.seq, c.info.shape, state.shape = seq, shape, prev
				for i := range c.spec {
					c.spec[i] = math.Cos(float64(i)*0.17) * 1e4
					state.tail[i] = float64(i - 217)
				}
				left, right := largeWindow[prev], largeWindow[shape]
				if seq == startWindow {
					right = transition[shape]
				}
				if seq == stopWindow {
					left = transition[prev]
				}
				spec := c.spec
				longMDCT.Cosine(spec[:], spec[:], s.fft[:])
				var block [2 * FrameLen]float64
				const h = FrameLen / 2
				for i := range h {
					a, b := spec[h+i]/FrameLen, spec[i]/FrameLen
					block[i] = a * left[i]
					block[FrameLen-1-i] = -a * left[FrameLen-1-i]
					block[FrameLen+h-1-i] = -b * right[h+i]
					block[FrameLen+h+i] = -b * right[h-1-i]
				}
				for i, v := range state.tail {
					block[i] += v
				}
				got := s.render(&c, &state)
				for i, x := range got {
					if x != block[i] || state.tail[i] != block[FrameLen+i] || state.shape != shape {
						t.Fatalf("sequence=%d shapes=%d/%d sample=%d", seq, prev, shape, i)
					}
				}
			}
		}
	}
}

func TestSpectralCost(t *testing.T) {
	for _, tc := range []struct{ book, peak, width int }{{1, 1, 4}, {4, 2, 4}, {5, 4, 2}, {7, 7, 2}, {9, 12, 2}, {11, 8191, 2}} {
		// Include escape boundaries and both signs.
		var src []int16
		for i := 0; i < 256*tc.width; i++ {
			src = append(src, int16((i*113+i*i*73)%(tc.peak*2+1)-tc.peak))
		}
		if tc.book == 11 {
			src = append(src, 0, -15, 16, -17, 31, 32, -8191, 8191)
		}
		var stream bitStream
		encodeLines(&stream, src, tc.book)
		n := 8*len(stream.data) - int((8-stream.used)%8)
		if got := spectralCost(src, tc.book); got != n {
			t.Fatalf("book %d: estimated %d bits, emitted %d", tc.book, got, n)
		}
	}
}
