package aac

import (
	"math"
	"math/cmplx"
)

type hybridBand struct {
	source, bin, delay int
	negative           bool
	kernel             [13]complex128
	phase              [4]complex128
	decay              float64
}

func hybridPlan(wide bool) []hybridBand {
	var plan []hybridBand
	add := func(k, bin int, f float64, filter [13]complex128) {
		h := hybridBand{negative: k == 0 && f < 0 && bin < 3, source: k, bin: bin, kernel: filter}
		h.decay = min(1, max(0, 1-.05*float64(k-3)))
		if k >= 23 {
			h.delay = 14
		}
		if k >= 35 {
			h.delay = 1
		}
		for i, v := range [...]float64{.39, .43, .75, .347} {
			h.phase[i] = phase(-math.Pi * f * v)
		}
		plan = append(plan, h)
	}
	split := func(k int, window [13]float64, bins []int) {
		size := len(bins)
		for sub, bin := range bins {
			if bin < 0 {
				continue
			}
			f := float64(2*sub+1) / float64(size)
			if f > 1 {
				f -= 2
			}
			var filter [13]complex128
			for i, w := range window {
				shift := float64(6-i) * math.Pi
				filter[i] = times(phase(shift*f), w)
				if !wide && k == 0 && (sub == 2 || sub == 3) {
					filter[i] += times(phase(shift*float64(2*(7-sub)+1)/8), w)
				}
			}
			if size == 2 {
				f = .25
				if sub == 0 {
					f = -.25
				}
				if k%2 == 1 {
					f = -f
				}
				for i, w := range window {
					if sub == 1 && i%2 == 1 {
						w = -w
					}
					filter[i] = complex(w, 0)
				}
				f += float64(k) + .5
			} else if k > 0 {
				f += float64(k) + .5
			}
			add(k, bin, f, filter)
		}
	}
	var edges []int
	if wide {
		split(0, hybrid12_13_34, []int{0, 1, 2, 3, 4, 5, 6, 6, 7, 2, 1, 0})
		split(1, hybrid8_13_34, []int{10, 10, 4, 5, 6, 7, 8, 9})
		split(2, hybrid4_13_34, []int{10, 11, 12, 9})
		split(3, hybrid4_13_34, []int{14, 11, 12, 13})
		split(4, hybrid4_13_34, []int{14, 15, 16, 13})
		edges = []int{5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 21, 24, 27, 30, 33, 37, 41, 64}
	} else {
		split(0, hybrid8_13_20, []int{0, 1, 2, 3, -1, -1, 1, 0})
		split(1, hybrid2_13_20, []int{5, 4})
		split(2, hybrid2_13_20, []int{6, 7})
		edges = []int{3, 4, 5, 6, 7, 8, 9, 11, 14, 18, 23, 35, 64}
	}
	var bypass [13]complex128
	bypass[6] = 1
	for i, end := range edges[1:] {
		for k := edges[i]; k < end; k++ {
			add(k, 4*edges[0]-4+i, float64(k)+.5, bypass)
		}
	}
	return plan
}

var hybrid20 = hybridPlan(false)
var hybrid34 = hybridPlan(true)

type decorrelator struct {
	delay [14]complex128
	stage [3][5]complex128
}

func (d *decorrelator) step(v complex128, b *hybridBand) complex128 {
	if b.delay != 0 {
		delayed := d.delay[b.delay-1]
		copy(d.delay[1:], d.delay[:b.delay-1])
		d.delay[0] = v
		return delayed
	}
	z := d.delay[1] * b.phase[0]
	d.delay[1], d.delay[0] = d.delay[0], v
	for i, a := range [...]float64{.6514390707, .5647181273, .4895416498} {
		queue := &d.stage[i]
		feedback := a * b.decay
		u := queue[2+i]*b.phase[1+i] - times(z, feedback)
		copy(queue[1:], queue[:2+i])
		queue[0] = z + times(u, feedback)
		z = u
	}
	return z
}

type transient struct{ peak, energy, diff float64 }

func (t *transient) ratio(v float64) float64 {
	t.peak = max(v, t.peak*.76592833836465)
	t.energy += .25 * (v - t.energy)
	t.diff += .25 * (t.peak - v - t.diff)
	if t.energy < 1.5*t.diff {
		return t.energy / (1.5 * t.diff)
	}
	return 1
}

type mix [4]complex128
type angleHistory [2]int

func (a *angleHistory) normalize(value int) complex128 {
	z := phase(float64(value)*math.Pi/4) + .5*phase(float64(a[0])*math.Pi/4) + .25*phase(float64(a[1])*math.Pi/4)
	a[0], a[1] = value, a[0]
	return times(z, 1/cmplx.Abs(z))
}

func matrix(iid, icc int, fine, modeB bool) [4]float64 {
	db := []float64{0, 2, 4, 7, 10, 14, 18, 25}
	if fine {
		db = []float64{0, 2, 4, 6, 8, 10, 13, 16, 19, 22, 25, 30, 35, 40, 45, 50}
	}
	level := db[min(len(db)-1, max(iid, -iid))]
	if iid < 0 {
		level = -level
	}
	ratio := math.Pow(10, level/20)
	rho := [...]float64{1, .937, .84118, .60092, .36764, 0, -.589, -1}[icc]
	if modeB {
		rho = max(.05, rho)
		angle := .5 * math.Atan2(2*ratio*rho, ratio*ratio-1)
		mu := math.Sqrt(1 + 4*(rho*rho-1)/math.Pow(ratio+1/ratio, 2))
		a, b := math.Sqrt(1+mu), math.Sqrt(1-mu)
		return [4]float64{a * math.Cos(angle), a * math.Sin(angle), -b * math.Sin(angle), b * math.Cos(angle)}
	}
	right := math.Sqrt(2 / (1 + ratio*ratio))
	left := right * ratio
	alpha := .5 * math.Acos(rho)
	beta := alpha * (right - left) / math.Sqrt2
	return [4]float64{left * math.Cos(beta+alpha), right * math.Cos(beta-alpha), left * math.Sin(beta+alpha), right * math.Sin(beta-alpha)}
}

type stereoImage struct {
	history  [12][5]complex128
	decor    [91]decorrelator
	envelope [34]transient
	last     [34]mix
	ipd, opd [17]angleHistory
	wide     bool
}

func (s *stereoImage) apply(input, output *[38]qmfSlot, f *psFrame) {
	wide := f.iid && f.level%3 == 2 || f.icc && f.coherence%3 == 2
	plan, count := hybrid20, 20
	if wide {
		plan, count = hybrid34, 34
	}
	if s.wide != wide {
		*s = stereoImage{wide: wide}
	}
	index := func(k, mode int) int {
		if wide && mode%3 != 2 {
			k = [34]int{0, 0, 1, 1, 2, 2, 3, 4, 4, 5, 5, 6, 7, 8, 8, 9, 9, 10, 11, 12, 13, 14, 14, 15, 15, 16, 16, 17, 17, 18, 18, 18, 18, 19}[k]
		}
		if mode%3 == 0 {
			k /= 2
		}
		return k
	}
	begin := 0
	for env := range f.n {
		end := f.end[env]
		var target [34]mix
		for k := range count {
			coeff := matrix(f.pan[env][index(k, f.level)], f.cor[env][index(k, f.coherence)], f.level >= 3, f.coherence >= 3)
			left, right := complex(1, 0), complex(1, 0)
			if f.phases && (k < 11 || wide && k < 17) {
				j := index(k, f.level)
				left = s.opd[k].normalize(f.opd[env][j])
				right = left * cmplx.Conj(s.ipd[k].normalize(f.ipd[env][j]))
			}
			target[k] = mix{times(left, coeff[0]), times(right, coeff[1]), times(left, coeff[2]), times(right, coeff[3])}
		}
		for t := begin; t < end; t++ {
			copy(s.history[:], s.history[1:])
			copy(s.history[11][:], input[t+5][:5])
			var values [91]complex128
			var energy [34]float64
			for j := range plan {
				b := &plan[j]
				k := b.source
				z := input[t][k]
				if k < 3 || wide && k < 5 {
					z = input[t+6][k] * b.kernel[12]
					for i := range 12 {
						z += s.history[i][k] * b.kernel[i]
					}
				}
				values[j] = z
				energy[b.bin] += power(z)
			}
			var m [34]mix
			frac := float64(t-begin+1) / float64(end-begin)
			for k := range count {
				attenuation := s.envelope[k].ratio(energy[k])
				for j, v := range target[k] {
					m[k][j] = s.last[k][j] + times(v-s.last[k][j], frac)
				}
				m[k][2] *= complex(attenuation, 0)
				m[k][3] *= complex(attenuation, 0)
			}
			clear(input[t][:])
			clear(output[t][:])
			for j := range plan {
				b := &plan[j]
				direct := values[j]
				side := s.decor[j].step(direct, b)
				h := m[b.bin]
				if b.negative {
					for i := range h {
						h[i] = cmplx.Conj(h[i])
					}
				}
				input[t][b.source] += direct*h[0] + side*h[2]
				output[t][b.source] += direct*h[1] + side*h[3]
			}
		}
		s.last = target
		begin = end
	}
}
