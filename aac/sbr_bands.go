package aac

import (
	"errors"
	"math"
	"slices"
)

var errBands = errors.New("invalid SBR frequency partition")

type sbrHeader struct {
	coarse, alter, interpolate, smooth              bool
	start, stop, cross, scale, noise, limiter, gain int
}

func (r *bitInput) sbrHeader() sbrHeader {
	h := sbrHeader{coarse: r.flag(), start: r.get(4), stop: r.get(4), cross: r.get(3),
		scale: 2, alter: true, noise: 2, limiter: 2, gain: 2, interpolate: true}
	r.skip(2)
	a, b := r.flag(), r.flag()
	if a {
		h.scale = r.get(2)
		h.alter = r.flag()
		h.noise = r.get(2)
	}
	if b {
		h.limiter = r.get(2)
		h.gain = r.get(2)
		h.interpolate = r.flag()
		h.smooth = !r.flag()
	}
	return h
}

type sbrBands struct {
	low, high, noise, limits []int
	source                   [64]int
	k0, start, end           int
}

var startDelta = [...][16]int{
	{-8, -7, -6, -5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7},
	{-5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13},
	{-5, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16},
	{-6, -4, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16},
	{-4, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16, 20},
	{-2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16, 20, 24},
}

func octaveWidths(first, last, n int) []int {
	widths := make([]int, n)
	prev := first
	for i := range widths {
		edge := int(math.Round(float64(first) * math.Pow(float64(last)/float64(first), float64(i+1)/float64(n))))
		widths[i] = edge - prev
		prev = edge
	}
	slices.Sort(widths)
	return widths
}

func (h sbrHeader) partition(rate int) (*sbrBands, error) {
	base, group, maxWidth := 4000, 4, 32
	switch rate {
	case 16000:
		base, group = 3000, 0
	case 22050:
		base, group = 3000, 1
	case 24000:
		base, group = 3000, 2
	case 32000:
		group = 3
	case 44100:
		maxWidth = 35
	case 48000:
	case 64000:
		base = 5000
	case 88200, 96000:
		base, group = 5000, 5
	default:
		return nil, errBands
	}
	if rate <= 32000 {
		maxWidth = 48
	}
	first := (base*128+rate/2)/rate + startDelta[group][h.start]
	last := (base*256 + rate/2) / rate
	if h.stop >= 14 {
		last = min(64, first*(h.stop-12))
	} else {
		for _, v := range octaveWidths(last, 64, 13)[:h.stop] {
			last += v
		}
	}
	if first <= 0 || last <= first || last-first > maxWidth {
		return nil, errBands
	}
	var delta []int
	if h.scale == 0 {
		step := 1
		if h.alter {
			step = 2
		}
		n := 2 * ((last - first + 2*(step-1)) / (step * 2))
		if n == 0 {
			return nil, errBands
		}
		delta = make([]int, n)
		for i := range delta {
			delta[i] = step
		}
		diff := last - first - n*step
		for j := 0; j < -diff; j++ {
			delta[j]--
		}
		if diff > 0 {
			delta[n-1] += diff
		}
	} else {
		middle := last
		if 49*last > 110*first {
			middle = 2 * first
		}
		bands := func(a, b int, w float64) []int {
			n := int(math.Round(float64(7-h.scale)*math.Log2(float64(b)/float64(a))/w)) * 2
			return octaveWidths(a, b, n)
		}
		delta = bands(first, middle, 1)
		if len(delta) == 0 {
			return nil, errBands
		}
		if middle < last {
			warp := 1.0
			if h.alter {
				warp = 1.3
			}
			upper := bands(middle, last, warp)
			if len(upper) == 0 {
				return nil, errBands
			}
			j := len(upper) - 1
			if gap := delta[len(delta)-1] - upper[0]; gap > 0 {
				correction := min(gap, (upper[j]-upper[0])/2)
				upper[0] += correction
				upper[j] -= correction
				slices.Sort(upper)
			}
			delta = append(delta, upper...)
		}
	}
	master := []int{first}
	for _, w := range delta {
		if w <= 0 {
			return nil, errBands
		}
		master = append(master, master[len(master)-1]+w)
	}
	if len(delta) <= h.cross || master[h.cross] > 32 || master[len(delta)] != last {
		return nil, errBands
	}
	b := &sbrBands{k0: first, start: master[h.cross], end: last, high: master[h.cross:]}
	n := len(b.high) - 1
	b.low = []int{b.start}
	for i := 2 - n%2; i <= n; i += 2 {
		b.low = append(b.low, b.high[i])
	}
	q := max(1, int(math.Round(float64(h.noise)*math.Log2(float64(last)/float64(b.start)))))
	if q > 5 || q >= len(b.low) {
		return nil, errBands
	}
	for i, j := 0, 0; i <= q; i++ {
		b.noise = append(b.noise, b.low[j])
		if i < q {
			j += (len(b.low) - 1 - j) / (q - i)
		}
	}
	b.patches(master, rate, h.limiter)
	return b, nil
}

// Place each copied band at an even subband distance from its source.
// Patch boundaries are also mandatory boundaries of the gain limiter.
func (b *sbrBands) patches(master []int, rate, limiter int) {
	goal := (2048000 + rate/2) / rate
	target, _ := slices.BinarySearch(master, goal)
	target = min(target, len(master)-1)
	borders := []int{b.start}
	room := b.k0
	for dst := b.start; dst < b.end; {
		i := target
		for i > 0 && master[i] > b.k0+room-1-((master[i]+b.k0-2)&1) {
			i--
		}
		edge := master[i]
		if edge <= dst {
			if room == b.start && target == len(master)-1 {
				break
			}
			room = b.start
			target = len(master) - 1
			continue
		}
		if edge-dst < 3 && dst > b.start && edge == b.end {
			break
		}
		base := b.k0 - ((edge + b.k0 - 2) & 1)
		for k := dst; k < edge; k++ {
			b.source[k] = base - (edge - k)
		}
		borders = append(borders, edge)
		room = edge
		dst = edge
		if master[target]-edge < 3 {
			target = len(master) - 1
		}
	}
	if limiter == 0 {
		b.limits = []int{b.start, b.end}
		return
	}
	space := [...]float64{0, 1.2, 2, 3}[limiter]
	edges := append(slices.Clone(b.low), borders...)
	slices.Sort(edges)
	for _, k := range slices.Compact(edges) {
		n := len(b.limits)
		if n > 0 && math.Log2(float64(k)/float64(b.limits[n-1]))*space < 0.49 {
			if !slices.Contains(borders, k) && k != b.end {
				continue
			}
			if !slices.Contains(borders, b.limits[n-1]) {
				b.limits = b.limits[:n-1]
			}
		}
		b.limits = append(b.limits, k)
	}
}
