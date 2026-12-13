// Package vorbis writes Ogg Vorbis I from interleaved signed little-endian
// PCM. The fixed block size keeps the encoder's memory independent of duration.
package vorbis

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"math/bits"

	"github.com/lalmax-pro/go-audiokit/internal/mdct"
)

const (
	hop      = 512
	block    = 2 * hop
	maxLevel = 1023
)

var transform = mdct.New(hop)
var taper = func() (a [block]float64) {
	for i := range a {
		x := math.Sin(math.Pi * (float64(i) + .5) / block)
		a[i] = math.Sin(math.Pi * .5 * x * x)
	}
	return
}()

// Vorbis packs fields least significant bit first. The canonical codewords
// inside a field are reversed explicitly.
type packet struct {
	data []byte
	n    int
}

func (p *packet) put(v, n int) {
	for n > 0 {
		if p.n == 0 {
			p.data = append(p.data, 0)
		}
		count := min(n, 8-p.n)
		p.data[len(p.data)-1] |= byte(v&((1<<count)-1)) << p.n
		p.n = (p.n + count) & 7
		v >>= count
		n -= count
	}
}
func header(kind byte) packet { return packet{data: append([]byte{kind}, "vorbis"...)} }
func identification(rate, channels int) []byte {
	p := header(1)
	p.put(0, 32)
	p.put(channels, 8)
	p.put(rate, 32)
	for range 3 {
		p.put(0, 32)
	}
	p.put(0xaa, 8) // both block sizes are 1024
	p.put(1, 8)
	return p.data
}
func comment() []byte {
	p := header(3)
	const vendor = "Go AudioKit"
	p.put(len(vendor), 32)
	p.data = append(p.data, vendor...)
	p.put(0, 32)
	p.put(1, 8)
	return p.data
}

// Scalar entries follow 0, +1, -1, +2, -2, ... . A zero uses one bit;
// the following octaves get successively longer codes. Close the prefix
// tree at the final octave to avoid any unused leaves.
func length(i int) int {
	k := bits.Len(uint(i+1)) - 1
	if k == 10 {
		return 20
	}
	return 1 + 2*k
}
func setup(channels int) []byte {
	p := header(5)
	w := p.put
	w(1, 8) // classification and scalar codebooks
	for book, n := range []int{2, 2*maxLevel + 1} {
		w(0x564342, 24)
		w(1, 16)
		w(n, 24)
		w(0, 1)
		w(0, 1)
		if book == 0 {
			w(0, 5)
			w(0, 5)
			w(0, 4)
			continue
		}
		for i := range n {
			w(length(i)-1, 5)
		}
		w(1, 4) // lookup type 1 with dimension one
		w(788<<21|maxLevel, 31)
		w(1, 1)
		w(788<<21|1, 32)
		w(10, 4)
		w(0, 1)
		for i := range n {
			q := (i + 1) / 2
			if i%2 == 0 {
				q = -q
			}
			w(maxLevel+q, 11)
		}
	}
	w(0, 6)
	w(0, 16) // time transform placeholder
	w(0, 6)
	w(1, 16)
	w(1, 5) // one floor partition with an unused midpoint
	w(0, 4)
	w(0, 3)
	w(0, 2)
	w(0, 8)
	w(0, 2)
	w(9, 4)
	w(hop/2, 9)
	w(0, 6)
	w(1, 16) // one type 1 residue
	w(0, 24)
	w(hop, 24)
	w(31, 24) // 32 bins per partition
	w(1, 6)   // classification 0 skips an empty partition, 1 uses scalars
	w(0, 8)
	w(0, 4)
	w(1, 4)
	w(1, 8)
	// Stereo can select a second mapping with one magnitude/angle pair.
	w(channels-1, 6)
	for i := range channels {
		w(0, 16)
		w(0, 1)
		w(i, 1)
		if i == 1 {
			w(0, 8)
			w(0, 1)
			w(1, 1)
		}
		w(0, 2)
		w(0, 24)
	}
	w(channels-1, 6)
	for i := range channels {
		w(0, 1)
		w(0, 16)
		w(0, 16)
		w(i, 8)
	}
	w(1, 1)
	return p.data
}

var setupHeader = [2][]byte{setup(1), setup(2)}

type vectorCode struct{ value, width int }

var scalarCodes = func() (a [2*maxLevel + 1]vectorCode) {
	prefix := 0
	for i := range a {
		if i > 0 {
			prefix = (prefix + 1) << (length(i) - length(i-1))
		}
		n := length(i)
		a[i] = vectorCode{int(bits.Reverse32(uint32(prefix)) >> (32 - n)), n}
	}
	return
}()

type channel struct {
	last     [hop]float64
	spectrum [hop]float64
	unit     float64
	floor    int
}
type work struct {
	samples [block]float64
	scratch [hop / 2]complex128
}

func (w *work) analyze(c *channel, input []byte, slot, stride, depth int) {
	at := slot*depth + depth - 2
	for j := range hop {
		v := 0.
		if at+2 <= len(input) {
			v = float64(int16(binary.LittleEndian.Uint16(input[at:]))) / 32768
		}
		w.samples[j] = c.last[j] * taper[j]
		w.samples[hop+j] = v * taper[hop+j]
		c.last[j] = v
		at += stride
	}
	transform.Forward(c.spectrum[:], w.samples[:], w.scratch[:])
	peak := 0.
	for j := range c.spectrum {
		c.spectrum[j] *= 2. / hop
		peak = max(peak, math.Abs(c.spectrum[j]))
	}
	if peak == 0 {
		c.unit = 0
		return
	}
	const step = math.Ln10 * 140 / (20 * 256)
	y := max(0, min(255, 255+int(math.Ceil(math.Log(peak/768)/step))))
	c.unit = math.Exp(float64(y-255) * step)
	c.floor = y
}
func audio(p *packet, lanes []channel, w *work, input []byte, depth int) {
	p.data, p.n = p.data[:0], 0
	p.put(0, 1)
	for i := range lanes {
		w.analyze(&lanes[i], input, i, depth*len(lanes), depth)
	}
	// Identical spectra can be represented exactly by a zero angle.
	// Test the overlapped block, including the previous packet's tail.
	duplicate := len(lanes) == 2 && lanes[0].spectrum == lanes[1].spectrum
	if len(lanes) == 2 {
		if duplicate {
			p.put(1, 1)
		} else {
			p.put(0, 1)
		}
	}
	for i := range lanes {
		c := &lanes[i]
		if c.unit == 0 {
			p.put(0, 1)
			continue
		}
		p.put(1, 1)
		p.put(c.floor, 8)
		p.put(c.floor, 8)
	}
	for start := 0; start < hop; start += 32 {
		var codes [2][32]vectorCode
		var present [2]int
		for i := range lanes {
			c := &lanes[i]
			if c.unit == 0 {
				continue
			}
			if i == 0 || !duplicate {
				for j, x := range c.spectrum[start : start+32] {
					q := int(math.Round(x / c.unit))
					index := 2 * max(-q, q)
					if q > 0 {
						index--
					}
					if index != 0 {
						present[i] = 1
					}
					codes[i][j] = scalarCodes[index]
				}
			}
			p.put(present[i], 1)
		}
		for i := range lanes {
			if present[i] != 0 {
				for _, code := range codes[i] {
					p.put(code.value, code.width)
				}
			}
		}
	}
}

func writePage(dst io.Writer, seq uint32, flags byte, pos uint64, body []byte) error {
	segments := len(body)/255 + 1
	if segments > 255 {
		return errors.New("oversized Ogg page")
	}
	var head [282]byte
	copy(head[:], "OggS")
	head[5] = flags
	binary.LittleEndian.PutUint64(head[6:], pos)
	binary.LittleEndian.PutUint32(head[14:], 1)
	binary.LittleEndian.PutUint32(head[18:], seq)
	head[26] = byte(segments)
	for i := range segments {
		head[27+i] = byte(min(255, len(body)-255*i))
	}
	var crc uint32
	for _, part := range [][]byte{head[:27+segments], body} {
		for _, v := range part {
			crc = crc<<8 ^ crcTable[byte(crc>>24)^v]
		}
	}
	binary.LittleEndian.PutUint32(head[22:], crc)
	for _, part := range [][]byte{head[:27+segments], body} {
		n, err := dst.Write(part)
		if err != nil {
			return err
		}
		if n != len(part) {
			return io.ErrShortWrite
		}
	}
	return nil
}

var crcTable = func() (table [256]uint32) {
	for i := range table {
		c := uint32(i) << 24
		for range 8 {
			if c>>31 != 0 {
				c = c<<1 ^ 0x04c11db7
			} else {
				c <<= 1
			}
		}
		table[i] = c
	}
	return
}()

// Encode emits a priming packet at granule zero and a final overlap
// packet with the exact PCM length, excluding any zero padding.
func Encode(dst io.Writer, rate, channels, depth int, read func([]byte) (int, error)) error {
	for i, b := range [][]byte{identification(rate, channels), comment(), setupHeader[channels-1]} {
		var flags byte
		if i == 0 {
			flags = 2
		}
		if err := writePage(dst, uint32(i), flags, 0, b); err != nil {
			return err
		}
	}
	stride := channels * depth
	buf := make([]byte, hop*stride)
	lanes := make([]channel, channels)
	var w work
	var pkt packet
	var total uint64
	seq := uint32(3)
	for {
		n, err := read(buf)
		if err != nil && err != io.EOF {
			return err
		}
		if n > 0 {
			audio(&pkt, lanes, &w, buf[:n], depth)
			if e := writePage(dst, seq, 0, total, pkt.data); e != nil {
				return e
			}
			seq++
			total += uint64(n / stride)
		}
		if err == io.EOF || n == 0 {
			audio(&pkt, lanes, &w, nil, depth)
			return writePage(dst, seq, 4, total, pkt.data)
		}
	}
}
