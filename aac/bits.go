package aac

import (
	"encoding/binary"
	"errors"
	"io"
	"math/bits"
)

type bitInput struct {
	data []byte
	pos  int
	err  error
}

func (r *bitInput) peek(n int) int {
	at := r.pos / 8
	off := uint(r.pos & 7)
	if at+8 <= len(r.data) {
		return int(binary.BigEndian.Uint64(r.data[at:]) << off >> uint(64-n))
	}
	var z uint64
	for i := at; i < len(r.data); i++ {
		z |= uint64(r.data[i]) << uint(56-8*(i-at))
	}
	return int(z << off >> uint(64-n))
}

func (r *bitInput) skip(n int) {
	if n < 0 || n > 8*len(r.data)-r.pos {
		r.err = io.ErrUnexpectedEOF
		r.pos = len(r.data) * 8
		return
	}
	r.pos += n
}
func (r *bitInput) get(n int) int {
	v := r.peek(n)
	r.skip(n)
	return v
}
func (r *bitInput) flag() bool { return r.get(1) != 0 }

// Each internal node has two positive child indices or complemented
// symbol numbers. A short lookahead handles frequent symbols directly.
const prefixBits = 9

type tree struct {
	nodes  [][2]int16
	prefix [1 << prefixBits]struct {
		node   int16
		length uint8
	}
}

var trees [12 + len(extensionWords)]tree
var radix = [12]int{121, 3, 3, 3, 3, 9, 9, 8, 8, 13, 13, 17}

func init() {
	for id := range trees {
		var list []uint32
		if id < len(words) {
			list = words[id]
		} else {
			list = extensionWords[id-len(words)]
		}
		t := &trees[id]
		t.nodes = make([][2]int16, 1, len(list))
		for sym, word := range list {
			node := int16(0)
			for i := bits.Len32(word) - 2; i >= 0; i-- {
				b := word >> i & 1
				if i == 0 {
					t.nodes[node][b] = ^int16(sym)
					break
				}
				if t.nodes[node][b] == 0 {
					t.nodes[node][b] = int16(len(t.nodes))
					t.nodes = append(t.nodes, [2]int16{})
				}
				node = t.nodes[node][b]
			}
		}
		for prefix := range t.prefix {
			item := &t.prefix[prefix]
			for i := prefixBits - 1; i >= 0 && item.node >= 0; i-- {
				item.node = t.nodes[item.node][prefix>>i&1]
				item.length++
			}
		}
	}
}

func (r *bitInput) symbol(book int) int {
	t := &trees[book]
	p := t.prefix[r.peek(prefixBits)]
	r.skip(int(p.length))
	node := p.node
	for node >= 0 {
		node = t.nodes[node][r.get(1)]
	}
	return int(^node)
}

var errInvalidCode = errors.New("invalid AAC spectral escape")

func (r *bitInput) escape() int {
	n := 4
	for r.flag() {
		n++
		if n > 12 {
			r.err = errInvalidCode
			return 0
		}
	}
	return 1<<n | r.get(n)
}

func (s *bitStream) write(value, n int) {
	for n > 8 {
		n -= 8
		s.put(byte(value>>n), 8)
	}
	s.put(byte(value), uint(n))
}

func (s *bitStream) code(book, index int) {
	word := words[book][index]
	s.write(int(word), bits.Len32(word)-1)
}
