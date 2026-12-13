package aac

import (
	"encoding/binary"
	"fmt"
	"math"
	"runtime"
	"sync"
)

// EncoderConfig selects the AAC profile and transport.
type EncoderConfig struct {
	ObjectType   uint // LC, or Main using only LC-compatible tools
	MPEGVersion  uint // ADTS ID: 0 for MPEG-4, 1 for MPEG-2
	OutputFormat uint // 0 for a raw access unit, 1 for ADTS
	// IndependentStereo uses separate L/R windows and bit budgets so two cores
	// can encode one frame concurrently. It disables joint stereo coding.
	IndependentStereo bool
}

const (
	single = 0
	pair   = 1
	lfe    = 3
)

// Each element reads contiguous channels starting at an interleaved PCM
// slot. Tags are unique within a kind, including 4.0's second single.
type element struct {
	kind, tag, slot byte
}

func (x element) width() byte {
	if x.kind == pair {
		return 2
	}
	return 1
}

var layouts = [][]element{
	nil,
	{{single, 0, 0}},
	{{pair, 0, 0}},
	{{single, 0, 2}, {pair, 0, 0}},
	{{single, 0, 2}, {pair, 0, 0}, {single, 1, 3}},
	{{single, 0, 2}, {pair, 0, 0}, {pair, 1, 3}},
	{{single, 0, 2}, {pair, 0, 0}, {pair, 1, 4}, {lfe, 0, 3}},
}

type elementEncoder struct {
	layout    element
	rateIndex int
	lanes     []analysis
	packets   [2][]byte
	count     int
	err       error
	primed    bool
	fft       [FrameLen / 2]complex128
	current   int // index of the middle frame in the three-slot PCM ring
}

// Encoder holds the lookahead and filter state for one PCM stream.
type Encoder struct {
	config            EncoderConfig
	index, channels   byte
	parts             []elementEncoder
	bass              lowPass
	started, finished bool
	parallel          bool
	workers           sync.WaitGroup
}

// NewEncoder accepts the WAVE channel order for configurations 1 through 6.
func NewEncoder(rate uint32, channels uint8, cfg EncoderConfig) (*Encoder, error) {
	idx := ExactSampleRateIndex(rate)
	if idx < 0 || channels == 0 || int(channels) >= len(layouts) || (cfg.ObjectType != LC && cfg.ObjectType != Main) || cfg.MPEGVersion > 1 || cfg.OutputFormat > 1 {
		return nil, fmt.Errorf("invalid AAC configuration: %d Hz, %d channels, %+v", rate, channels, cfg)
	}
	order := layouts[channels]
	if cfg.IndependentStereo {
		if channels != 2 {
			return nil, fmt.Errorf("independent AAC stereo requires two channels")
		}
		order = []element{{single, 0, 0}, {single, 0, 1}}
	}
	e := &Encoder{config: cfg, index: byte(idx), channels: channels,
		parts: make([]elementEncoder, 0, len(order)), parallel: len(order) > 1 && runtime.GOMAXPROCS(0) > 1}
	if channels == 6 {
		e.bass = newLowPass(float64(rate))
	}
	for _, layout := range order {
		p := elementEncoder{layout: layout, rateIndex: idx, lanes: make([]analysis, layout.width())}
		e.parts = append(e.parts, p)
	}
	return e, nil
}

// AppendFrame accepts one complete 1024-sample block of interleaved s16le.
// Output is appended to caller-owned storage after one block of lookahead.
func (e *Encoder) AppendFrame(dst, pcm []byte) ([]byte, error) {
	if e.finished || len(e.parts) == 0 {
		return dst, fmt.Errorf("AAC encoder is not active")
	}
	if len(pcm) != FrameLen*2*int(e.channels) {
		return dst, fmt.Errorf("invalid AAC PCM block of %d bytes", len(pcm))
	}
	for i := range e.parts {
		p := &e.parts[i]
		for c := range p.lanes {
			offset := 2 * (int(p.layout.slot) + c)
			samples := p.lanes[c].pcm[(p.current+1)%3][:]
			for j := range samples {
				samples[j] = float64(int16(binary.LittleEndian.Uint16(pcm[offset:])))
				offset += 2 * int(e.channels)
			}
			if p.layout.kind == lfe {
				e.bass.apply(samples)
			}
		}
	}
	e.started = true
	return e.run(dst, false)
}

func (p *elementEncoder) encode(drain bool) {
	p.count = 0
	if drain {
		if p.primed {
			for i := range p.lanes {
				clear(p.lanes[i].pcm[(p.current+1)%3][:])
			}
			p.encodeBlock()
			if p.err == nil {
				p.encodeBlock()
			}
		}
		return
	}
	if !p.primed {
		p.current = (p.current + 1) % 3
		p.primed = true
		return
	}
	p.encodeBlock()
}

func (e *Encoder) run(dst []byte, drain bool) ([]byte, error) {
	// Every part has its own analysis and bit reservoir. Join before
	// reading any packet, including when an encoder reported an error.
	if e.parallel {
		for i := 1; i < len(e.parts); i++ {
			p := &e.parts[i]
			e.workers.Go(func() { p.encode(drain) })
		}
		e.parts[0].encode(drain)
		e.workers.Wait()
	} else {
		for i := range e.parts {
			e.parts[i].encode(drain)
		}
	}
	for i := range e.parts {
		if err := e.parts[i].err; err != nil {
			return dst, err
		}
		if e.parts[i].count != e.parts[0].count {
			return dst, fmt.Errorf("AAC element count mismatch")
		}
	}
	for i := 0; i < e.parts[0].count; i++ {
		var err error
		dst, err = e.appendPacket(dst, i)
		if err != nil {
			return dst, err
		}
	}
	return dst, nil
}

// Finish emits the deferred block and filterbank tail once.
func (e *Encoder) Finish(dst []byte) ([]byte, error) {
	if e.finished || !e.started {
		e.finished = true
		return dst, nil
	}
	e.finished = true
	return e.run(dst, true)
}

func (e *Encoder) Close() {
	e.parts = nil
	e.finished = true
}

// A 120 Hz Butterworth biquad limits the dedicated 5.1 effects channel.
// Its delay elements persist across frame boundaries.
type lowPass struct{ b, a1, a2, z1, z2 float64 }

func newLowPass(rate float64) lowPass {
	k := math.Tan(math.Pi * 120 / rate)
	norm := 1 / (1 + math.Sqrt2*k + k*k)
	return lowPass{b: k * k * norm, a1: 2 * (k*k - 1) * norm, a2: (1 - math.Sqrt2*k + k*k) * norm}
}

func (f *lowPass) apply(samples []float64) {
	for i, s := range samples {
		x := s * f.b
		y := x + f.z1
		f.z1 = 2*x - f.a1*y + f.z2
		f.z2 = x - f.a2*y
		samples[i] = y
	}
}
