package aac

import (
	"fmt"
	"math"
)

func (p *elementEncoder) encodeBlock() {
	edge := bandEdges[p.rateIndex][0]
	rate := int(rates[p.rateIndex])
	limit := len(edge) - 1
	cutoff := min(18000, rate/2)
	if p.layout.kind == lfe {
		cutoff = 240
	}
	for limit > 1 && edge[limit-1]*rate >= cutoff*2*FrameLen {
		limit--
	}
	win := largeWindow[0]
	for c := range p.lanes {
		a := &p.lanes[c]
		for k := range FrameLen {
			p.block[k] = a.previous[k] * win[k]
			p.block[FrameLen+k] = a.current[k] * win[FrameLen-1-k]
		}
		longMDCT.Forward(a.spectrum[:], p.block[:], p.fft[:])
		for i := range a.spectrum {
			a.spectrum[i] *= 2
		}
		a.previous = a.current
		a.current = a.incoming
	}
	common := len(p.lanes) == 2
	ms := false
	bits := min(3072, 64000*FrameLen/rate)
	if p.layout.kind == lfe {
		bits = min(768, 16000*FrameLen/rate)
	}
	budget := [2]int{bits, bits}
	if common {
		a, b := &p.lanes[0].spectrum, &p.lanes[1].spectrum
		var xx, xy, yy float64
		for i := range edge[limit] {
			xx += a[i] * a[i]
			xy += a[i] * b[i]
			yy += b[i] * b[i]
		}
		// Avoid sum/difference coding for unrelated channels. For correlated
		// channels, spend more bits on the stronger component.
		if math.Abs(xy) > .32*(xx+yy) {
			ms = true
			for i := range edge[limit] {
				a[i], b[i] = (a[i]+b[i])*.5, (a[i]-b[i])*.5
			}
			xx, yy = xx+yy+2*xy, xx+yy-2*xy
		}
		left, right := math.Sqrt(math.Sqrt(max(0, xx))), math.Sqrt(math.Sqrt(max(0, yy)))
		if left+right > 0 {
			budget[0] = min(6000, max(2*bits-6000, bits/4+int(1.5*float64(bits)*left/(left+right))))
			budget[1] = bits*2 - budget[0]
		}
	}
	used := 0
	for c := range p.lanes {
		a := &p.lanes[c]
		a.prepare(edge, limit)
		a.allocate(max(32, budget[c]-40))
		used = max(used, a.used)
	}
	out := bitStream{data: p.packets[p.count][:0]}
	if common {
		out.write(pair<<5|1, 8)
		out.write(used<<1, 11)
		if ms {
			out.write(2, 2)
		} else {
			out.write(0, 2)
		}
	} else {
		out.write(0, 7)
	}
	for c := range p.lanes {
		a := &p.lanes[c]
		a.used = used
		a.payload(&out, common)
	}
	out.write(7, 3)
	if len(out.data) > 768*len(p.lanes) {
		p.err = fmt.Errorf("AAC bit budget exceeded: %d bytes", len(out.data))
		return
	}
	p.packets[p.count] = out.data
	p.count++
}
