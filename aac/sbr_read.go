package aac

import (
	"errors"
	"fmt"
	"math/bits"
)

var errGrid = errors.New("invalid SBR time grid")

type sbrGrid struct {
	count, split, attack int
	time                 [6]int
	fine                 [5]bool
	coarse               bool
}

func (r *bitInput) grid(coarse bool) (sbrGrid, error) {
	g := sbrGrid{attack: -1, coarse: coarse}
	kind := r.get(2)
	if kind == 0 {
		g.count = 1 << r.get(2)
		if g.count > 4 {
			return g, errGrid
		}
		if g.count == 1 {
			g.coarse = false
		}
		fine := r.flag()
		for i := range g.count {
			g.time[i+1] = (i + 1) * 32 / g.count
			g.fine[i] = fine
		}
		g.split = g.count / 2
		return g, r.err
	}
	var left, right, n, m int
	right = 32
	if kind&2 != 0 {
		left = 2 * r.get(2)
	}
	if kind&1 != 0 {
		right += 2 * r.get(2)
	}
	if kind&2 != 0 {
		n = r.get(2)
	}
	if kind&1 != 0 {
		m = r.get(2)
	}
	g.count = 1 + n + m
	if g.count > 5 {
		return g, errGrid
	}
	g.time[0], g.time[g.count] = left, right
	for i := 1; i <= n; i++ {
		g.time[i] = g.time[i-1] + 4*(1+r.get(2))
	}
	for i := g.count - 1; i > n; i-- {
		g.time[i] = g.time[i+1] - 4*(1+r.get(2))
	}
	ptr := r.get(bits.Len(uint(g.count)))
	if ptr > g.count+1 || g.time[n] >= g.time[n+1] {
		return g, errGrid
	}
	for i := range g.count {
		slot := i
		if kind == 1 {
			slot = g.count - 1 - i
		}
		g.fine[slot] = r.flag()
	}
	if kind == 2 {
		if ptr > 1 {
			g.attack = ptr - 1
		}
		g.split = 1
		if ptr == 1 {
			g.split = g.count - 1
		} else if ptr > 1 {
			g.split = ptr - 1
		}
	} else {
		if ptr != 0 {
			g.attack = g.count + 1 - ptr
		}
		g.split = g.count - 1
		if ptr >= 2 {
			g.split = g.count + 1 - ptr
		}
	}
	if g.count > 1 && (g.split < 1 || g.split >= g.count) {
		return g, errGrid
	}
	return g, r.err
}

type sbrLevels [64]int16
type sbrChannel struct {
	sbrGrid
	env       [5]sbrLevels
	noise     [2]sbrLevels
	envTime   [5]bool
	noiseTime [2]bool
	inv       [5]int
	harmonic  [64]bool
}
type sbrFrame struct {
	head    sbrHeader
	bands   *sbrBands
	coupled bool
	channel [2]sbrChannel
	ps      psFrame
}

func (c *sbrChannel) noiseCount() int {
	if c.count > 1 {
		return 2
	}
	return 1
}
func (c *sbrChannel) readDelta(r *bitInput) {
	for i := range c.count {
		c.envTime[i] = r.flag()
	}
	for i := range c.noiseCount() {
		c.noiseTime[i] = r.flag()
	}
}

func (r *bitInput) difference(book int) int {
	return r.symbol(len(words)+book) - len(extensionWords[book])/2
}

// Expand scalefactors across QMF bins as they are read. A differential
// value in a new resolution then indexes the previous band by frequency.
func (r *bitInput) levels(dst, prev *sbrLevels, edges []int, temporal, balance, coarse, noise bool) error {
	book, width, step := 0, 7, 1
	if coarse {
		book = 4
		width--
	}
	if balance {
		book += 2
		width--
		step = 2
	}
	if noise {
		width = 5
	}
	if !temporal {
		book++
	} else if noise {
		book = 8
		if balance {
			book++
		}
	}
	v := 0
	for i, k := range edges[:len(edges)-1] {
		if temporal {
			v = int(prev[k]) + step*r.difference(book)
		} else if i == 0 {
			v = step * r.get(width)
		} else {
			v += step * r.difference(book)
		}
		if v < 0 || v > 127 || noise && v > 30 {
			return fmt.Errorf("invalid SBR level %d at band %d", v, k)
		}
		for j := k; j < edges[i+1]; j++ {
			dst[j] = int16(v)
		}
	}
	return r.err
}

func (c *sbrChannel) readLevels(r *bitInput, b *sbrBands, old *sbrChannel, balance, noise bool) error {
	if noise {
		prev := &old.noise[old.noiseCount()-1]
		for i := range c.noiseCount() {
			if err := r.levels(&c.noise[i], prev, b.noise, c.noiseTime[i], balance, true, true); err != nil {
				return err
			}
			prev = &c.noise[i]
		}
	} else {
		prev := &old.env[max(0, old.count-1)]
		for i := range c.count {
			edges := b.low
			if c.fine[i] {
				edges = b.high
			}
			if err := r.levels(&c.env[i], prev, edges, c.envTime[i], balance, c.coarse, false); err != nil {
				return err
			}
			prev = &c.env[i]
		}
	}
	return nil
}

func (r *bitInput) extensionEnd() int {
	n := r.get(4)
	if n == 15 {
		n += r.get(8)
	}
	return r.pos + 8*n
}

func (f *sbrFrame) read(r *bitInput, end, rate, count int, old *sbrFrame) error {
	*f = sbrFrame{head: old.head, bands: old.bands}
	if r.get(4) == 14 {
		r.skip(10)
	}
	if r.flag() {
		h := r.sbrHeader()
		if f.bands == nil || f.head != h {
			b, err := h.partition(rate)
			if err != nil {
				return fmt.Errorf("%w: %+v at %d Hz", err, h, rate)
			}
			f.head = h
			f.bands = b
		}
	}
	if f.bands == nil {
		return errors.New("SBR frame before header")
	}
	if r.flag() {
		r.skip(4 * count)
	}
	f.coupled = count == 2 && r.flag()
	channels := f.channel[:count]
	for i := range channels {
		if i == 1 && f.coupled {
			channels[i].sbrGrid = channels[0].sbrGrid
			continue
		}
		grid, err := r.grid(f.head.coarse)
		if err != nil {
			return err
		}
		channels[i].sbrGrid = grid
	}
	for i := range channels {
		channels[i].readDelta(r)
	}
	for i := range channels {
		if i == 1 && f.coupled {
			channels[i].inv = channels[0].inv
			continue
		}
		for j := 0; j < len(f.bands.noise)-1; j++ {
			channels[i].inv[j] = r.get(2)
		}
	}
	for step := 0; step < 2*count; step++ {
		i, noise := step%count, step >= count
		if f.coupled {
			i = step / 2
			noise = step%2 != 0
		}
		if err := channels[i].readLevels(r, f.bands, &old.channel[i], i == 1 && f.coupled, noise); err != nil {
			return fmt.Errorf("SBR ch%d noise=%v: %w", i, noise, err)
		}
	}
	for i := range channels {
		if r.flag() {
			for j, k := range f.bands.high[1:] {
				channels[i].harmonic[(k+f.bands.high[j])/2] = r.flag()
			}
		}
	}
	if r.flag() {
		stop := r.extensionEnd()
		if stop > end {
			return errors.New("invalid SBR extension length")
		}
		if stop-r.pos >= 8 && r.get(2) == 2 && count == 1 {
			if err := f.ps.read(r, stop, &old.ps); err != nil {
				return fmt.Errorf("parametric stereo: %w", err)
			}
		}
		r.skip(stop - r.pos)
	}
	if r.pos > end {
		return errors.New("truncated SBR payload")
	}
	return r.err
}
