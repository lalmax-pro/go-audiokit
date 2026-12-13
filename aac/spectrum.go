package aac

import (
	"errors"
	"fmt"
	"math"
)

type windowInfo struct {
	seq, shape, maxBand, count, windows, size int
	group                                     [8]int
	edge                                      []int
}

func (r *bitInput) info(index int) (windowInfo, error) {
	var f windowInfo
	if r.flag() {
		return f, errors.New("ics_info reserved bit set")
	}
	f.seq = r.get(2)
	f.shape = r.get(1)
	f.count = 1
	f.group[0] = 1
	f.size, f.windows = FrameLen, 1
	f.edge = bandEdges[index][0]
	if f.seq == shortWindow {
		f.size, f.windows = 128, 8
		f.edge = bandEdges[index][1]
		f.maxBand = r.get(4)
		for range 7 {
			if !r.flag() {
				f.count++
			}
			f.group[f.count-1]++
		}
	} else {
		f.maxBand = r.get(6)
		if r.flag() {
			return f, errors.New("AAC prediction unsupported")
		}
	}
	if f.maxBand >= len(f.edge) {
		return f, fmt.Errorf("invalid AAC band count %d", f.maxBand)
	}
	return f, r.err
}

type spectralBand struct {
	book int
	gain float64
}
type channelData struct {
	info  windowInfo
	spec  [FrameLen]float64
	bands [8][51]spectralBand
	tns   [8][3]prediction
}

var pow43 = func() (a [8192]float64) {
	for i := range a {
		a[i] = math.Pow(float64(i), 4./3)
	}
	return
}()
var quarter = func() (a [256]float64) {
	for i := range a {
		a[i] = math.Exp2(float64(i-100) * .25)
	}
	return
}()

func (c *channelData) sections(r *bitInput, startGain int) error {
	f := &c.info
	width := 5
	if f.windows == 8 {
		width = 3
	}
	for g := range f.count {
		for i := 0; i < f.maxBand; {
			book := r.get(4)
			if book == 12 {
				return errors.New("reserved AAC codebook")
			}
			end := i
			for {
				v := r.get(width)
				end += v
				if end > f.maxBand || r.err != nil {
					return errors.New("invalid AAC section length")
				}
				if v != 1<<width-1 {
					break
				}
			}
			if end == i {
				return errors.New("empty AAC section")
			}
			for ; i < end; i++ {
				c.bands[g][i].book = book
			}
		}
	}
	noise, intensity := startGain-90, 0
	firstNoise := true
	for g := range f.count {
		for i := range f.maxBand {
			b := &c.bands[g][i]
			switch b.book {
			case 0:
			case 13:
				if firstNoise {
					noise += r.get(9) - 256
					firstNoise = false
				} else {
					noise += r.symbol(0) - 60
				}
				b.gain = math.Exp2(float64(min(155, max(-100, noise))) * .25)
			case 14, 15:
				intensity += r.symbol(0) - 60
				b.gain = math.Exp2(-.25 * float64(min(100, max(-155, intensity))))
				if b.book == 14 {
					b.gain = -b.gain
				}
			default:
				startGain += r.symbol(0) - 60
				if startGain < 0 || startGain > 255 {
					return errors.New("invalid AAC scalefactor")
				}
				b.gain = quarter[startGain]
			}
		}
	}
	return r.err
}

type vector struct {
	value [4]int8
}

var tuples = func() (all [12][]vector) {
	for b := 1; b <= 11; b++ {
		n, bias := 2, 0
		if b < 5 {
			n = 4
		}
		if b == 1 || b == 2 || b == 5 || b == 6 {
			bias = radix[b] / 2
		}
		all[b] = make([]vector, len(words[b]))
		for j := range all[b] {
			v := j
			for i := n - 1; i >= 0; i-- {
				all[b][j].value[i] = int8(v%radix[b] - bias)
				v /= radix[b]
			}
		}
	}
	return
}()

func (r *bitInput) vector(dst []float64, b spectralBand) {
	book := b.book
	n := 2
	if book <= 4 {
		n = 4
	}
	unsigned := book == 3 || book == 4 || book >= 7
	for j := 0; j < len(dst); j += n {
		v := tuples[book][r.symbol(book)].value
		if unsigned {
			for i := range n {
				if v[i] != 0 && r.flag() {
					v[i] = -v[i]
				}
			}
		}
		for i := range n {
			mag, scale := int(v[i]), b.gain
			if mag < 0 {
				mag, scale = -mag, -scale
			}
			if mag == 16 {
				mag = r.escape()
			}
			dst[j+i] = pow43[mag] * scale
		}
	}
}
func (c *channelData) read(r *bitInput, index int, shared *windowInfo, seed *uint32) error {
	gain := r.get(8)
	if shared == nil {
		f, err := r.info(index)
		if err != nil {
			return err
		}
		c.info = f
	} else {
		c.info = *shared
	}
	f := &c.info
	if err := c.sections(r, gain); err != nil {
		return err
	}
	var pulse [4]struct{ line, amplitude int }
	count := 0
	if r.flag() {
		count = r.get(2) + 1
		band := r.get(6)
		if f.windows != 1 || band >= len(f.edge)-1 {
			return errors.New("invalid AAC pulse start")
		}
		pos := f.edge[band]
		for i := range count {
			pos += r.get(5)
			if pos >= FrameLen {
				return errors.New("invalid AAC pulse offset")
			}
			pulse[i].line = pos
			pulse[i].amplitude = r.get(4)
		}
	}
	clear(c.tns[:])
	if r.flag() {
		if err := c.readTNS(r, index); err != nil {
			return err
		}
	}
	if r.flag() {
		return errors.New("AAC gain control unsupported")
	}
	clear(c.spec[:])
	offset := 0
	for g, num := range f.group[:f.count] {
		for k, b := range c.bands[g][:f.maxBand] {
			if b.book == 0 || b.book >= 14 {
				continue
			}
			for j := range num {
				at := offset + j*f.size
				dst := c.spec[at+f.edge[k] : at+f.edge[k+1]]
				if b.book == 13 {
					energy := 0.
					for i := range dst {
						*seed = 1664525*(*seed) + 1013904223
						dst[i] = float64(int32(*seed))
						energy += dst[i] * dst[i]
					}
					scale := b.gain / math.Sqrt(energy)
					for i := range dst {
						dst[i] *= scale
					}
				} else {
					r.vector(dst, b)
				}
				if r.err != nil {
					return r.err
				}
			}
		}
		offset += num * f.size
	}
	for _, p := range pulse[:count] {
		k := 0
		for k < f.maxBand && p.line >= f.edge[k+1] {
			k++
		}
		if k == f.maxBand {
			continue
		}
		b := c.bands[0][k]
		if b.book == 0 || b.book >= 13 {
			continue
		}
		s := c.spec[p.line]
		q := int(math.Round(math.Pow(math.Abs(s)/b.gain, .75))) + p.amplitude
		if q >= len(pow43) {
			return errors.New("AAC pulse overflow")
		}
		c.spec[p.line] = pow43[q] * b.gain
		if s <= 0 {
			c.spec[p.line] = -c.spec[p.line]
		}
	}
	return r.err
}
func unmix(a, b *channelData, ms *[8][51]bool) {
	f := &b.info
	offset := 0
	for g, n := range f.group[:f.count] {
		for k, x := range b.bands[g][:f.maxBand] {
			if !ms[g][k] && x.book < 14 {
				continue
			}
			for j := range n {
				at := offset + j*f.size
				for i := at + f.edge[k]; i < at+f.edge[k+1]; i++ {
					u, v := a.spec[i], b.spec[i]
					switch {
					case x.book >= 14:
						scale := x.gain
						if ms[g][k] {
							scale = -scale
						}
						b.spec[i] = u * scale
					case a.bands[g][k].book == 13 && x.book == 13:
						b.spec[i] = u * x.gain / a.bands[g][k].gain
					case a.bands[g][k].book != 13 && x.book != 13:
						a.spec[i], b.spec[i] = u+v, u-v
					}
				}
			}
		}
		offset += n * f.size
	}
}
