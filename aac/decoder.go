package aac

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// Decoder consumes one raw access unit at a time. Its PCM buffer is borrowed
// until the next Decode or Close. Each stream owns all overlap and noise state.
type Decoder struct {
	rate          uint32
	channels      uint8
	index, config int
	upsample      bool
	extension     [6]*sbrStream
	received      [6]bool
	explicit      bool
	seed          uint32
	data          []channelData
	history       []overlap
	synth         synthesis
	pcm           []byte
}

func (r *bitInput) frequency() int {
	idx := r.get(4)
	if idx == 15 {
		return ExactSampleRateIndex(uint32(r.get(24)))
	}
	return idx
}

// NewDecoder initializes from an AudioSpecificConfig. Low-rate AAC-LC
// streams are upsampled by default for compatibility with existing clients.
func NewDecoder(asc, firstAU []byte, disableImplicitSBR bool) (*Decoder, error) {
	r := bitInput{data: asc}
	object := r.get(5)
	idx := r.frequency()
	cc := r.get(4)
	if r.err != nil {
		return nil, errors.New("short AAC configuration")
	}
	if idx < 0 || idx >= len(rates) || cc < 1 || cc > 6 {
		return nil, fmt.Errorf("unsupported AAC frequency index %d or layout %d", idx, cc)
	}
	output := uint32(0)
	if object == 5 || object == 29 {
		output = SampleRate(r.frequency())
		object = r.get(5)
		if output == 0 {
			return nil, errors.New("invalid SBR extension rate")
		}
	}
	if object != LC && object != Main {
		return nil, fmt.Errorf("unsupported AAC object type %d", object)
	}
	if r.flag() {
		return nil, errors.New("960-sample AAC frames unsupported")
	}
	if r.flag() {
		r.skip(14)
	}
	if r.flag() && r.flag() {
		return nil, errors.New("unsupported AAC extension")
	}
	if r.err != nil {
		return nil, r.err
	}
	if output == 0 && len(asc)*8-r.pos >= 16 && r.peek(11) == 0x2b7 {
		r.skip(11)
		if r.get(5) == 5 && r.flag() {
			output = SampleRate(r.frequency())
			if output == 0 || r.err != nil {
				return nil, errors.New("invalid SBR sync extension")
			}
		}
	}
	if output != 0 && output != rates[idx]*2 {
		return nil, errors.New("unsupported single-rate SBR")
	}
	d := &Decoder{rate: rates[idx], channels: uint8(max(cc, 2)), config: cc, index: idx, seed: 1,
		data: make([]channelData, cc), history: make([]overlap, cc)}
	n := FrameLen
	d.explicit = output != 0
	if d.explicit || !disableImplicitSBR && d.rate <= 24000 {
		d.upsample = true
		d.rate *= 2
		n *= 2
	}
	d.pcm = make([]byte, n*int(d.channels)*2)
	return d, nil
}
func (d *Decoder) SampleRate() uint32 { return d.rate }
func (d *Decoder) Channels() uint8    { return d.channels }
func (d *Decoder) Close()             { d.pcm = nil; d.history = nil; d.data = nil; d.extension = [6]*sbrStream{} }

func (d *Decoder) readPair(r *bitInput, a, b *channelData, seed *uint32) error {
	var common *windowInfo
	var ms [8][51]bool
	if r.flag() {
		f, err := r.info(d.index)
		if err != nil {
			return err
		}
		common = &f
		mask := r.get(2)
		if mask == 3 {
			return errors.New("reserved ms_mask_present")
		}
		if mask != 0 {
			for g := range f.count {
				for k := range f.maxBand {
					ms[g][k] = mask == 2 || r.flag()
				}
			}
		}
	}
	if err := a.read(r, d.index, common, seed); err != nil {
		return err
	}
	if err := b.read(r, d.index, common, seed); err != nil {
		return err
	}
	if common != nil {
		unmix(a, b, &ms)
	}
	return nil
}

func (d *Decoder) parse(r *bitInput, seed *uint32) error {
	clear(d.received[:])
	order := layouts[d.config]
	next := 0
	for r.err == nil {
		id := r.get(3)
		switch id {
		case single, pair, lfe:
			if next == len(order) || order[next].kind != byte(id) {
				return fmt.Errorf("unexpected AAC channel element %d", id)
			}
			pos := order[next].slot
			next++
			r.skip(4)
			var err error
			if id == pair {
				err = d.readPair(r, &d.data[pos], &d.data[pos+1], seed)
			} else {
				err = d.data[pos].read(r, d.index, nil, seed)
			}
			if err != nil {
				return err
			}
		case 4: // data_stream_element
			r.skip(4)
			align := r.flag()
			n := r.get(8)
			if n == 255 {
				n += r.get(8)
			}
			if align {
				r.skip((-r.pos) & 7)
			}
			r.skip(8 * n)
		case 6:
			n := r.get(4)
			if n == 15 {
				n += r.get(8) - 1
			}
			if n > 0 && r.peek(4) >= 13 && r.peek(4) <= 14 {
				if next == 0 {
					return errors.New("SBR data without channel")
				}
				e := order[next-1]
				if d.received[e.slot] || e.kind == lfe {
					return errors.New("unexpected SBR extension")
				}
				if d.extension[e.slot] == nil {
					d.extension[e.slot] = new(sbrStream)
				}
				x := d.extension[e.slot]
				sub := *r
				if err := x.pending.read(&sub, r.pos+n*8, int(rates[d.index])*2, int(e.width()), &x.current); err != nil {
					return err
				}
				d.received[e.slot] = true
			}
			r.skip(8 * n)
		case 7:
			if next != len(order) {
				return errors.New("incomplete AAC channel layout")
			}
			return r.err
		default:
			return fmt.Errorf("unsupported AAC element %d", id)
		}
	}
	return r.err
}

func sample16(v float64) uint16 { return uint16(int16(math.Round(max(-32768, min(32767, v))))) }

func (d *Decoder) Decode(au []byte) ([]byte, error) {
	if d.pcm == nil {
		return nil, errors.New("AAC decoder closed")
	}
	// Report the leading syntax violation even if the channel layout is also wrong.
	if len(au) >= 2 && (au[0]>>5 == single || au[0]>>5 == lfe) && au[1]&1 != 0 {
		return nil, errors.New("ics_info reserved bit set")
	}
	r := bitInput{data: au}
	seed := d.seed
	if err := d.parse(&r, &seed); err != nil {
		return nil, err
	}
	// Commit the previous window state only after all elements are valid.
	d.seed = seed
	for _, active := range d.received {
		if active {
			d.explicit = true
			break
		}
	}
	if d.explicit {
		if !d.upsample {
			d.upsample = true
			d.rate *= 2
			d.pcm = make([]byte, FrameLen*4*int(d.channels))
		}
		for _, e := range layouts[d.config] {
			if d.extension[e.slot] == nil {
				d.extension[e.slot] = new(sbrStream)
			}
			x := d.extension[e.slot]
			x.render(d, e)
			if d.received[e.slot] {
				x.current, x.pending = x.pending, x.current
			}
		}
		return d.pcm, nil
	}
	for i := range d.data {
		c := &d.data[i]
		c.filter()
		samples := d.synth.render(c, &d.history[i])
		pitch := 2 * int(d.channels)
		at := 2 * i
		for j, v := range samples {
			binary.LittleEndian.PutUint16(d.pcm[at:], sample16(v))
			at += pitch
			if d.upsample {
				next := d.history[i].tail[0]
				if j+1 < len(samples) {
					next = samples[j+1]
				}
				binary.LittleEndian.PutUint16(d.pcm[at:], sample16((v+next)*.5))
				at += pitch
			}
		}
	}
	if d.config == 1 {
		for j := 0; j < len(d.pcm); j += 4 {
			copy(d.pcm[j+2:j+4], d.pcm[j:j+2])
		}
	}
	return d.pcm, nil
}
