package aac

import (
	"math"
	"math/cmplx"
)

type factors [64]float64
type sbrAdjust struct {
	previous     [5]int
	chirp        [5]float64
	harmonic     [64]bool
	attack       bool
	noise, phase int
	initialized  bool
	gain, bg     [5]factors
}

func power(z complex128) float64               { return real(z)*real(z) + imag(z)*imag(z) }
func times(z complex128, f float64) complex128 { return complex(real(z)*f, imag(z)*f) }

// Solve the complex least squares predictor over the current analysis
// interval. Reject unstable solutions before applying inverse filtering.
func (q *qmfInput) predictor(k int) (complex128, complex128) {
	var aa, bb float64
	var ab, ax, bx complex128
	for t := 2; t < len(q.samples); t++ {
		a, b, x := q.samples[t-1][k], q.samples[t-2][k], q.samples[t][k]
		aa += power(a)
		bb += power(b)
		ab += cmplx.Conj(a) * b
		ax += cmplx.Conj(a) * x
		bx += cmplx.Conj(b) * x
	}
	det := aa*bb - power(ab)/1.000001
	if det <= 0 {
		return 0, 0
	}
	y := times(times(bx, aa)-cmplx.Conj(ab)*ax, 1/det)
	x := times(ax-ab*y, 1/aa)
	if power(x) >= 16 || power(y) >= 16 {
		return 0, 0
	}
	return x, y
}

func (a *sbrAdjust) transpose(signal *[38]qmfSlot, q *qmfInput, c *sbrChannel, b *sbrBands) {
	for j := range len(b.noise) - 1 {
		m := c.inv[j]
		v := [4]float64{0, .75, .9, .98}[m]
		if a.previous[j]+m == 1 {
			v = .6
		}
		f := .90625
		if v < a.chirp[j] {
			f = .75
		}
		v = a.chirp[j] + f*(v-a.chirp[j])
		if v < 1./64 {
			v = 0
		}
		a.chirp[j] = min(.99609375, v)
		a.previous[j] = m
		for k := b.noise[j]; k < b.noise[j+1]; k++ {
			p := b.source[k]
			if p == 0 {
				continue
			}
			var u, w complex128
			if v > 0 {
				u, w = q.predictor(p)
				u = times(u, v)
				w = times(w, v*v)
			}
			for t := c.time[0]; t < c.time[c.count]; t++ {
				signal[t][k] = q.samples[t+2][p] - u*q.samples[t+1][p] - w*q.samples[t][p]
			}
		}
	}
}

func (f *sbrFrame) target(ch, i, j, k int) (float64, float64) {
	scale := .5
	if f.channel[ch].coarse {
		scale = 1
	}
	if !f.coupled {
		c := &f.channel[ch]
		return math.Exp2(6 + scale*float64(c.env[i][k])), math.Exp2(6 - float64(c.noise[j][k]))
	}
	total, pan := &f.channel[0], &f.channel[1]
	balance := 12 - scale*float64(pan.env[i][k])
	ratio := 12 - float64(pan.noise[j][k])
	if ch == 1 {
		balance = -balance
		ratio = -ratio
	}
	return math.Exp2(7+scale*float64(total.env[i][k])) / (1 + math.Exp2(balance)), math.Exp2(7-float64(total.noise[j][k])) / (1 + math.Exp2(ratio))
}

type envelope struct {
	input, target, gain, noise, tone factors
}

func (e *envelope) level(signal *[38]qmfSlot, f *sbrFrame, ch, i int, a *sbrAdjust, attack bool) {
	c := &f.channel[ch]
	begin, end := c.time[i], c.time[i+1]
	edges := f.bands.low
	if c.fine[i] {
		edges = f.bands.high
	}
	noise := 0
	if c.count > 1 && i >= c.split {
		noise = 1
	}
	for band, top := range edges[1:] {
		low := edges[band]
		sum := 0.
		harmonic := false
		for k := low; k < top; k++ {
			for t := begin; t < end; t++ {
				e.input[k] += power(signal[t][k])
			}
			e.input[k] /= float64(end - begin)
			sum += e.input[k]
			if c.harmonic[k] && (i >= c.attack || a.harmonic[k]) {
				harmonic = true
			}
		}
		for k := low; k < top; k++ {
			if !f.head.interpolate {
				e.input[k] = sum / float64(top-low)
			}
			energy, q := f.target(ch, i, noise, k)
			e.target[k] = energy
			base := energy / (1 + q)
			e.noise[k] = base * q
			if harmonic {
				e.gain[k] = base * q
				if c.harmonic[k] && (i >= c.attack || a.harmonic[k]) {
					e.tone[k] = base
				}
			} else if attack {
				e.gain[k] = energy
			} else {
				e.gain[k] = base
			}
			e.gain[k] /= 1 + e.input[k]
			if attack || e.tone[k] != 0 {
				e.noise[k] = 0
			}
		}
	}
}

// Work in squared magnitudes until both the gain cap and energy recovery
// have been applied. The final boost may not exceed four decibels.
func (e *envelope) limit(b *sbrBands, mode int) {
	for j, end := range b.limits[1:] {
		start := b.limits[j]
		var desired, input, actual float64
		for k := start; k < end; k++ {
			desired += e.target[k]
			input += e.input[k]
		}
		ceiling := min(1e10, [4]float64{.5, 1, 2, 1e10}[mode]*(desired+1e-12)/(input+1e-12))
		for k := start; k < end; k++ {
			if e.gain[k] > ceiling {
				e.noise[k] *= ceiling / e.gain[k]
				e.gain[k] = ceiling
			}
			actual += e.gain[k]*e.input[k] + e.noise[k] + e.tone[k]
		}
		boost := min(2.51188643151, (desired+1e-12)/(actual+1e-12))
		for k := start; k < end; k++ {
			e.gain[k] = math.Sqrt(boost * e.gain[k])
			e.noise[k] = math.Sqrt(boost*e.noise[k]) / 2048
			e.tone[k] = math.Sqrt(boost * e.tone[k])
		}
	}
}

func (a *sbrAdjust) apply(signal *[38]qmfSlot, f *sbrFrame, ch int) {
	b, c := f.bands, &f.channel[ch]
	for i := range c.count {
		attack := i == c.attack || i == 0 && a.attack
		var e envelope
		e.level(signal, f, ch, i, a, attack)
		e.limit(b, f.head.gain)
		if !a.initialized {
			for j := range 5 {
				a.gain[j] = e.gain
				a.bg[j] = e.noise
			}
			a.initialized = true
		}
		for t := c.time[i]; t < c.time[i+1]; t++ {
			copy(a.gain[1:], a.gain[:4])
			copy(a.bg[1:], a.bg[:4])
			a.gain[0] = e.gain
			a.bg[0] = e.noise
			for k := b.start; k < b.end; k++ {
				g, n := e.gain[k], e.noise[k]
				if f.head.smooth && !attack {
					g, n = 0, 0
					for l, w := range [...]float64{.333333333333, .301502832396, .218169499062, .115163834271, .031830500938} {
						g += a.gain[l][k] * w
						n += a.bg[l][k] * w
					}
				}
				a.noise = (a.noise + 1) & 511
				z := times(signal[t][k], g)
				if e.tone[k] != 0 {
					p := [4]complex128{1, 1i, -1, -1i}[a.phase]
					if k%2 != 0 {
						p = cmplx.Conj(p)
					}
					z += times(p, e.tone[k])
				} else if !attack {
					z += times(noisePhase[a.noise], n)
				}
				signal[t][k] = z
			}
			a.phase = (a.phase + 1) & 3
		}
	}
	a.harmonic = c.harmonic
	a.attack = c.attack == c.count
}
