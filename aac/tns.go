package aac

import (
	"errors"
	"math"
)

// Temporal noise shaping uses a separate lattice for each window region.
type prediction struct {
	start, stop, step, order int
	weight                   [12]float64
}

var tnsLimit = [2][13]int{
	{31, 31, 34, 40, 42, 51, 46, 46, 42, 42, 42, 39, 39},
	{9, 9, 10, 14, 14, 14, 14, 14, 14, 14, 14, 14, 14},
}

func (c *channelData) readTNS(r *bitInput, rate int) error {
	f := &c.info
	short := 0
	if f.windows == 8 {
		short = 1
	}
	maxBand := min(f.maxBand, tnsLimit[short][rate])
	for w := range f.windows {
		n := r.get(2 - short)
		if n == 0 {
			continue
		}
		bits := r.get(1) + 3
		upper := len(f.edge) - 1
		for i := range n {
			p := &c.tns[w][i]
			lower := max(0, upper-r.get(6-2*short))
			p.start = w*f.size + f.edge[min(lower, maxBand)]
			p.stop = w*f.size + f.edge[min(upper, maxBand)]
			upper = lower
			p.order = r.get(5 - 2*short)
			if p.order == 0 {
				continue
			}
			if p.order > 12 || short == 1 && p.order > 7 {
				return errors.New("invalid AAC TNS order")
			}
			p.step = 1
			if r.flag() {
				p.start, p.stop, p.step = p.stop-1, p.start-1, -1
			}
			width := bits - r.get(1)
			for j := range p.order {
				q := r.get(width)
				div := float64(int(1) << uint(bits))
				if q >= 1<<(width-1) {
					q -= 1 << width
					div++
				} else {
					div--
				}
				k := math.Sin(math.Pi * float64(q) / div)
				prev := p.weight
				for h := range j {
					p.weight[h] += k * prev[j-1-h]
				}
				p.weight[j] = k
			}
		}
	}
	return r.err
}

func (c *channelData) filter() {
	for i := range c.info.windows {
		for j := range c.tns[i] {
			p := &c.tns[i][j]
			if p.order == 0 {
				continue
			}
			for k, n := p.start, 0; k != p.stop; k, n = k+p.step, n+1 {
				for l := range min(p.order, n) {
					c.spec[k] -= p.weight[l] * c.spec[k-p.step*(l+1)]
				}
			}
		}
	}
}
