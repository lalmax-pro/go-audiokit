package aac

import (
	"math"

	"github.com/lalmax-pro/go-audiokit/internal/mdct"
)

type qmfSlot [64]complex128
type qmfInput struct {
	history [320]float64
	samples [40]qmfSlot
}
type qmfOutput struct {
	delay [10][128]float64
	head  int
}

func phase(phi float64) complex128 {
	s, c := math.Sincos(phi)
	return complex(c, s)
}

var (
	analysisBank     = mdct.New(32)
	synthesisBank    = mdct.New(64)
	analysisRotation = func() (m [32]complex128) {
		for k := range m {
			m[k] = 2 * phase(-.75*math.Pi/32*(float64(k)+.5))
		}
		return
	}()
)

// A type-IV sine transform is a cosine transform of reversed input,
// with alternating output signs. Pair mirrored bins to avoid computing
// the full complex modulation matrix in either direction.
func modulate(p *mdct.Plan, cosine, sine []float64) {
	var scratch [32]complex128
	p.Cosine(cosine, cosine, scratch[:])
	p.Cosine(sine, sine, scratch[:])
	for i := 1; i < len(sine); i += 2 {
		sine[i] = -sine[i]
	}
}

// Thirty-two PCM samples advance the analysis bank by one slot. Preserve
// eight slots across frames for prediction and variable envelope borders.
func (q *qmfInput) analyze(pcm []float64) {
	copy(q.samples[:8], q.samples[32:])
	for t := range 32 {
		copy(q.history[32:], q.history[:288])
		for n := range 32 {
			q.history[n] = pcm[t*32+31-n]
		}
		var folded [64]float64
		for j := range 5 {
			for n, x := range q.history[j*64 : (j+1)*64] {
				folded[n] += x * prototype[128*j+2*n]
			}
		}
		var a, b [32]float64
		for i := range a {
			a[i] = folded[i] - folded[63-i]
			b[31-i] = folded[i] + folded[63-i]
		}
		modulate(analysisBank, a[:], b[:])
		for k := range a {
			q.samples[t+8][k] = complex(a[k], b[k]) * analysisRotation[k]
		}
	}
}

func (q *qmfOutput) synthesize(slot *qmfSlot, pcm []float64) {
	// Rotate slots instead of shifting 1,152 samples per synthesis step.
	q.head = (q.head + len(q.delay) - 1) % len(q.delay)
	slotOut := &q.delay[q.head]
	var a, b [64]float64
	for k, v := range slot {
		a[k], b[63-k] = real(v), imag(v)
	}
	modulate(synthesisBank, a[:], b[:])
	for i := range a {
		slotOut[i] = (b[i] - a[i]) / 64
		slotOut[127-i] = (b[i] + a[i]) / 64
	}
	clear(pcm[:64])
	for j := range 5 {
		even := &q.delay[(q.head+2*j)%len(q.delay)]
		odd := &q.delay[(q.head+2*j+1)%len(q.delay)]
		w := (*[128]float64)(prototype[128*j:])
		for n := range 64 {
			pcm[n] += even[n]*w[n] + odd[64+n]*w[64+n]
		}
	}
}
