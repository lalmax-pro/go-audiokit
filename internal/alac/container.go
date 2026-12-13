package alac

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
)

var be = binary.BigEndian

func words(v ...uint32) []byte {
	b := make([]byte, len(v)*4)
	for i, x := range v {
		be.PutUint32(b[4*i:], x)
	}
	return b
}
func box(name string, parts ...[]byte) []byte {
	size := 8
	for _, p := range parts {
		size += len(p)
	}
	b := make([]byte, 8, size)
	be.PutUint32(b, uint32(size))
	copy(b[4:], name)
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}
func write(dst io.Writer, b []byte) error {
	n, err := dst.Write(b)
	if err == nil && n != len(b) {
		return io.ErrShortWrite
	}
	return err
}

type track struct {
	rate, channels, depth uint32
	count, offset         uint64
	sizes                 []uint32
	largest               uint32
}

func (t *track) table() []byte {
	count := uint32(len(t.sizes))
	cookie := words(blockSize, t.depth<<19|40<<8|10, 14<<24|t.channels<<16|255, t.largest, 0, t.rate)
	config := box("alac", words(0), cookie)
	audio := box("alac", words(0, 1, 0, 0, t.channels<<16|t.depth<<3, 0, t.rate<<16), config)
	desc := box("stsd", words(0, 1), audio)
	// One contiguous chunk with a variable-size last packet.
	times := words(0, 1, count, blockSize)
	if tail := uint32(t.count % blockSize); tail != 0 {
		if count == 1 {
			times = words(0, 1, 1, tail)
		} else {
			times = words(0, 2, count-1, blockSize, 1, tail)
		}
	}
	// A constant size keeps demuxers from treating a one-sample track
	// as uncompressed audio with a zero packet size.
	var sizes []byte
	if count == 1 {
		sizes = box("stsz", words(0, t.sizes[0], 1))
	} else {
		sizes = box("stsz", words(0, 0, count), words(t.sizes...))
	}
	return box("stbl", desc, box("stts", times), box("stsc", words(0, 1, 1, count, 1)),
		sizes, box("co64", words(0, 1, uint32(t.offset>>32), uint32(t.offset))))
}

func (t *track) metadata() []byte {
	matrix := words(65536, 0, 0, 0, 65536, 0, 0, 0, 1<<30)
	hi, lo := uint32(t.count>>32), uint32(t.count)
	clock := words(1<<24, 0, 0, 0, 0, t.rate, hi, lo)
	mvhd := box("mvhd", clock, words(65536, 1<<24, 0, 0), matrix, words(0, 0, 0, 0, 0, 0, 2))
	tkhd := box("tkhd", words(1<<24|7, 0, 0, 0, 0, 1, 0, hi, lo, 0, 0, 0, 1<<24), matrix, words(0, 0))
	mdhd := box("mdhd", clock, words(0x55c40000))
	handler := box("hdlr", words(0, 0), []byte("soun"), words(0, 0, 0), []byte("Go AudioKit\x00"))
	ref := box("dref", words(0, 1), box("url ", words(1)))
	minf := box("minf", box("smhd", words(0, 0)), box("dinf", ref), t.table())
	return box("moov", mvhd, box("trak", tkhd, box("mdia", mdhd, handler, minf)))
}

// Encode streams the media data and retains only packet sizes. Use extended
// lengths and chunk offsets so recording size is not limited to 4 GiB.
func Encode(dst io.WriteSeeker, rate, channels, depth int, read func([]byte) (int, error)) error {
	if err := write(dst, box("ftyp", []byte("M4A "), words(0), []byte("M4A isommp42"))); err != nil {
		return err
	}
	start, err := dst.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if err = write(dst, words(1, 0x6d646174, 0, 0)); err != nil {
		return err
	}
	t := track{rate: uint32(rate), channels: uint32(channels), depth: uint32(depth), offset: uint64(start + 16)}
	var p packet
	buf := make([]byte, blockSize*channels*depth)
	delta := make([]int, blockSize)
	for {
		n, e := read(buf)
		if e != nil && e != io.EOF {
			return e
		}
		if n > 0 {
			payload := p.encode(buf[:n], channels, depth, delta)
			if err = write(dst, payload); err != nil {
				return err
			}
			t.sizes = append(t.sizes, uint32(len(payload)))
			t.largest = max(t.largest, uint32(len(payload)))
			t.count += uint64(n / (depth * channels))
		}
		if n == 0 || e == io.EOF {
			break
		}
	}
	if t.count == 0 {
		return errors.New("empty ALAC input")
	}
	if len(t.sizes) > (math.MaxUint32-4096)/4 {
		return errors.New("ALAC sample table too large")
	}
	end, err := dst.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if _, err = dst.Seek(start+8, io.SeekStart); err != nil {
		return err
	}
	var size [8]byte
	be.PutUint64(size[:], uint64(end-start))
	if err = write(dst, size[:]); err != nil {
		return err
	}
	if _, err = dst.Seek(end, io.SeekStart); err != nil {
		return err
	}
	return write(dst, t.metadata())
}

// TotalSamples uses the ALAC track's time-to-sample table. The decoder's
// duration estimate assumes full packets, which overcounts a short tail.
func TotalSamples(src io.ReaderAt, size int64) uint64 {
	for _, moov := range children(src, span{0, size}, "moov") {
		for _, track := range children(src, moov, "trak") {
			parent := track
			for _, kind := range []string{"mdia", "minf", "stbl"} {
				boxes := children(src, parent, kind)
				if len(boxes) == 0 {
					parent = span{}
					break
				}
				parent = boxes[0]
			}
			desc := children(src, parent, "stsd")
			if len(desc) == 0 || desc[0].size < 16 {
				continue
			}
			var id [4]byte
			if _, err := src.ReadAt(id[:], desc[0].at+12); err != nil || string(id[:]) != "alac" {
				continue
			}
			times := children(src, parent, "stts")
			if len(times) == 0 || times[0].size < 8 {
				return 0
			}
			r := io.NewSectionReader(src, times[0].at, times[0].size)
			var pair [8]byte
			if _, err := io.ReadFull(r, pair[:]); err != nil {
				return 0
			}
			entries := be.Uint32(pair[4:])
			if int64(entries) > (r.Size()-8)/8 {
				return 0
			}
			var total uint64
			for range entries {
				if _, err := io.ReadFull(r, pair[:]); err != nil {
					return 0
				}
				n := uint64(be.Uint32(pair[:])) * uint64(be.Uint32(pair[4:]))
				if n > math.MaxUint64-total {
					return 0
				}
				total += n
			}
			return total
		}
	}
	return 0
}

type span struct{ at, size int64 }

func children(src io.ReaderAt, parent span, kind string) []span {
	var result []span
	var header [8]byte
	for parent.size >= 8 {
		if _, err := src.ReadAt(header[:], parent.at); err != nil {
			break
		}
		match := string(header[4:]) == kind
		length, skip := int64(be.Uint32(header[:])), int64(8)
		if length == 1 {
			if parent.size < 16 {
				break
			}
			if _, err := src.ReadAt(header[:], parent.at+8); err != nil {
				break
			}
			length, skip = int64(be.Uint64(header[:])), 16
		} else if length == 0 {
			length = parent.size
		}
		if length < skip || length > parent.size {
			break
		}
		if match {
			result = append(result, span{parent.at + skip, length - skip})
		}
		parent.at += length
		parent.size -= length
	}
	return result
}
