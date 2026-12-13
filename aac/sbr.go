package aac

import "encoding/binary"

type sbrStream struct {
	image            *stereoImage
	adjust           [2]sbrAdjust
	current, pending sbrFrame
	in               [2]qmfInput
	out              [2]qmfOutput
	signal           [2][38]qmfSlot
}

func (x *sbrStream) render(d *Decoder, e element) {
	width := int(e.width())
	for i := range width {
		k := int(e.slot) + i
		c := &d.data[k]
		c.filter()
		x.in[i].analyze(d.synth.render(c, &d.history[k]))
		q, s := &x.in[i], &x.signal[i]
		if d.received[e.slot] {
			f := &x.pending
			c, b := &f.channel[i], f.bands
			copy(s[:6], s[32:])
			for t := range 38 {
				if t >= c.time[0] {
					s[t] = q.samples[2+t]
					clear(s[t][b.start:])
				}
			}
			a := &x.adjust[i]
			if x.current.bands != b {
				*a = sbrAdjust{}
			}
			a.transpose(s, q, c, b)
			a.apply(s, f, i)
		} else {
			copy(s[:], q.samples[2:])
		}
	}
	if d.config == 1 {
		if d.received[e.slot] && x.pending.ps.active {
			if x.image == nil {
				x.image = new(stereoImage)
			}
			x.image.apply(&x.signal[0], &x.signal[1], &x.pending.ps)
		} else {
			x.signal[1] = x.signal[0]
		}
		width = 2
	}
	for i := range width {
		at := 2 * (int(e.slot) + i)
		var pcm [64]float64
		for t := range 32 {
			x.out[i].synthesize(&x.signal[i][t], pcm[:])
			for _, v := range pcm {
				binary.LittleEndian.PutUint16(d.pcm[at:], sample16(v))
				at += 2 * int(d.channels)
			}
		}
	}
}
