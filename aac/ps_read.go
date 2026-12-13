package aac

import "errors"

type psConfig struct {
	active, iid, icc, extension bool
	level, coherence            int
}
type psParams [34]int
type psFrame struct {
	psConfig
	n        int
	end      [5]int
	pan, cor [5]psParams
	phases   bool
	ipd, opd [5]psParams
}

func (r *bitInput) stereoParams(dst, prev *psParams, mode int, iid bool) error {
	bands := [3]int{10, 20, 34}[mode%3]
	dt := r.flag()
	book, limit := 12, 7
	if iid {
		book = 10
		if mode >= 3 {
			book = 14
			limit = 15
		}
	}
	if !dt {
		book++
	}
	v := 0
	for k := range bands {
		if dt {
			v = prev[k]
		}
		v += r.difference(book)
		if v > limit || v < -limit || !iid && v < 0 {
			return errors.New("out-of-range stereo parameter")
		}
		dst[k] = v
	}
	return r.err
}

func (p *psFrame) read(r *bitInput, stop int, old *psFrame) error {
	p.psConfig = old.psConfig
	if r.flag() {
		p.active = true
		p.iid = r.flag()
		if p.iid {
			p.level = r.get(3)
		}
		p.icc = r.flag()
		if p.icc {
			p.coherence = r.get(3)
		}
		if p.level > 5 || p.coherence > 5 {
			return errors.New("invalid stereo resolution")
		}
		p.extension = r.flag()
	}
	if !p.active {
		return errors.New("missing stereo header")
	}
	variable := r.get(1)
	p.n = [2][4]int{{0, 1, 2, 4}, {1, 2, 3, 4}}[variable][r.get(2)]
	for i := range p.n {
		if variable == 1 {
			p.end[i] = 1 + r.get(5)
		} else {
			p.end[i] = 32 * (i + 1) / p.n
		}
		if i > 0 && p.end[i] <= p.end[i-1] {
			return errors.New("invalid stereo borders")
		}
	}
	last := max(0, old.n-1)
	pan, cor := &old.pan[last], &old.cor[last]
	if p.iid {
		for i := range p.n {
			if err := r.stereoParams(&p.pan[i], pan, p.level, true); err != nil {
				return err
			}
			pan = &p.pan[i]
		}
	}
	if p.icc {
		for i := range p.n {
			if err := r.stereoParams(&p.cor[i], cor, p.coherence, false); err != nil {
				return err
			}
			cor = &p.cor[i]
		}
	}
	if p.extension {
		end := r.extensionEnd()
		if end > stop {
			return errors.New("invalid stereo extension")
		}
		if end-r.pos >= 8 && r.get(2) == 0 && r.flag() {
			p.phases = true
			a, b := &old.ipd[last], &old.opd[last]
			n := [3]int{5, 11, 17}[p.level%3]
			for i := range p.n {
				r.phaseParams(&p.ipd[i], a, n, 0)
				r.phaseParams(&p.opd[i], b, n, 2)
				a, b = &p.ipd[i], &p.opd[i]
			}
			r.skip(1)
			if p.n == 0 || p.end[p.n-1] < 32 {
				p.ipd[p.n] = *a
				p.opd[p.n] = *b
			}
		}
		r.skip(end - r.pos)
	}
	if p.n == 0 || p.end[p.n-1] < 32 {
		if p.iid {
			p.pan[p.n] = *pan
		}
		if p.icc {
			p.cor[p.n] = *cor
		}
		p.end[p.n] = 32
		p.n++
	}
	if r.pos > stop {
		return errors.New("truncated stereo parameters")
	}
	return r.err
}

// Phase codewords measured with single-bin probes. Each prefix starts
// with a marker bit. Indices are eighth-turns modulo eight.
var phaseWords = [4][8]int{
	{0b11, 0b1000, 0b10110, 0b10100, 0b10010, 0b10011, 0b10101, 0b10111},
	{0b11, 0b1010, 0b10010, 0b100011, 0b100010, 0b10000, 0b10011, 0b1011},
	{0b11, 0b1001, 0b10110, 0b10100, 0b101111, 0b101110, 0b10101, 0b1000},
	{0b11, 0b1010, 0b10001, 0b100111, 0b100110, 0b10000, 0b10010, 0b1011},
}

func (r *bitInput) phaseParams(dst, prev *psParams, n, offset int) {
	dt := r.get(1)
	book := phaseWords[offset+dt]
	value := 0
	for k := range n {
		if dt == 1 {
			value = prev[k]
		}
		word := 1
	next:
		for word < 32 {
			word = word*2 + r.get(1)
			for i, v := range book {
				if word == v {
					value = (value + i) & 7
					dst[k] = value
					break next
				}
			}
		}
	}
}
