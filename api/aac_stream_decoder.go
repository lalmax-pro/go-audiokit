/*
 * AAC Streaming Decoder API implementation
 * Copyright (c) 2025 kevinzang
 * SPDX-License-Identifier: MIT
 */

package api

import (
	"bytes"
	"fmt"
	"io"

	"github.com/lalmax-pro/go-audiokit/aac"
)

// AACStreamDecoder incrementally decodes AAC access units into 16-bit PCM.
// Use one decoder per stream. Separate streams may be decoded concurrently.
type AACStreamDecoder struct {
	adtsASC            [2]byte
	decoder            *aac.Decoder
	buffer             []byte
	closed             bool
	disableImplicitSBR bool
	sampleRate         uint32
	channels           uint8
	transport          AACTransportFormat
	totalFrames        int
	latmState          latmState
	asc                []byte // Configuration used to initialize the current decoder.
}

type latmState struct {
	haveConfig      bool
	asc             []byte
	frameLengthType uint8
	frameLength     int
	otherDataBits   uint
}

type aacFrame struct {
	payload  []byte
	consumed int
	asc      []byte
}

// NewAACStreamDecoder creates a decoder for successive chunks of one AAC
// stream. Flush at the end of the input and Close to release decoder resources.
func NewAACStreamDecoder(config AACDecoderConfig) (*AACStreamDecoder, error) {
	sampleRate := config.SampleRate
	if sampleRate == 0 {
		sampleRate = 44100
	}

	channels := config.Channels
	if channels == 0 {
		channels = 2
	}

	return &AACStreamDecoder{
		disableImplicitSBR: config.DisableImplicitSBR,
		sampleRate:         sampleRate,
		channels:           channels,
		transport:          config.Transport,
	}, nil
}

// DecodeChunk consumes streamed AAC bytes and returns decoded PCM for all complete frames.
// If decoding a complete access unit fails, the next call resumes after it.
func (d *AACStreamDecoder) DecodeChunk(input []byte) (*DecodeResult, error) {
	return d.decodeInto(input, nil)
}

// DecodeChunkToWriter consumes streamed AAC bytes and writes decoded PCM directly to w.
func (d *AACStreamDecoder) DecodeChunkToWriter(input []byte, w io.Writer) (*DecodeResult, error) {
	if w == nil {
		return nil, fmt.Errorf("writer is nil")
	}
	return d.decodeInto(input, func(pcm []byte, _ uint32, _ uint8) error {
		return writeEncodedAudio(w, pcm)
	})
}

// DecodeChunkFunc consumes streamed AAC bytes and emits decoded PCM through fn.
func (d *AACStreamDecoder) DecodeChunkFunc(input []byte, fn AACPCMHandler) (*DecodeResult, error) {
	if fn == nil {
		return nil, fmt.Errorf("pcm handler is nil")
	}
	return d.decodeInto(input, fn)
}

// Flush finalizes the stream and returns any remaining decoded PCM.
func (d *AACStreamDecoder) Flush() (*DecodeResult, error) {
	return d.flush(nil)
}

// FlushToWriter finalizes the stream and writes any remaining decoded PCM directly to w.
func (d *AACStreamDecoder) FlushToWriter(w io.Writer) (*DecodeResult, error) {
	if w == nil {
		return nil, fmt.Errorf("writer is nil")
	}
	return d.flush(func(pcm []byte, _ uint32, _ uint8) error {
		return writeEncodedAudio(w, pcm)
	})
}

// FlushFunc finalizes the stream and emits any remaining decoded PCM through fn.
func (d *AACStreamDecoder) FlushFunc(fn AACPCMHandler) (*DecodeResult, error) {
	if fn == nil {
		return nil, fmt.Errorf("pcm handler is nil")
	}
	return d.flush(fn)
}

func (d *AACStreamDecoder) flush(fn AACPCMHandler) (*DecodeResult, error) {
	result, err := d.decodeInto(nil, fn)
	if err != nil {
		return nil, err
	}
	if len(d.buffer) != 0 {
		return nil, fmt.Errorf("incomplete AAC frame: %d buffered bytes remain", len(d.buffer))
	}
	return result, nil
}

// Close releases decoder resources.
func (d *AACStreamDecoder) Close() error {
	if d.decoder != nil {
		d.decoder.Close()
		d.decoder = nil
	}
	d.closed = true
	d.buffer = nil
	d.latmState = latmState{}
	d.asc = nil
	return nil
}

func (d *AACStreamDecoder) decodeInto(input []byte, sink AACPCMHandler) (*DecodeResult, error) {
	if d.closed {
		return nil, fmt.Errorf("decoder is closed")
	}

	if len(input) != 0 {
		d.buffer = append(d.buffer, input...)
	}

	storage := d.buffer
	result := &DecodeResult{
		SampleRate: d.sampleRate,
		Channels:   d.channels,
	}

	for {
		frame, err := d.nextFrame()
		if err != nil {
			return nil, err
		}
		if frame.consumed == 0 {
			const maxRetainedInput = 64 << 10
			// Keep ordinary access-unit storage across calls. Compact only once
			// after a batch (not after every frame), preserving a partial tail.
			// Do not pin a large one-off batch after it is consumed.
			if len(storage) != len(d.buffer) {
				if cap(storage) <= maxRetainedInput {
					copy(storage, d.buffer)
					d.buffer = storage[:len(d.buffer)]
				} else if len(d.buffer) <= maxRetainedInput {
					d.buffer = append([]byte(nil), d.buffer...)
				}
			}
			return result, nil
		}

		// A failed frame or callback is consumed once. Keep any following frames.
		index := d.totalFrames
		d.buffer = d.buffer[frame.consumed:]
		d.totalFrames++
		if err := d.ensureDecoder(frame.asc, frame.payload); err != nil {
			return nil, fmt.Errorf("initialize decoder at frame %d: %w", index, err)
		}
		pcm, err := d.decoder.Decode(frame.payload)
		if err != nil {
			return nil, fmt.Errorf("decode error at frame %d: %w", index, err)
		}
		d.sampleRate = d.decoder.SampleRate()
		if sink != nil {
			if err := sink(pcm, d.sampleRate, d.channels); err != nil {
				return nil, err
			}
		} else {
			result.PCM = append(result.PCM, pcm...)
		}
		result.Samples += uint32(len(pcm) / (2 * int(d.channels)))
		result.SampleRate = d.sampleRate
		result.Channels = d.channels
		result.Frames++
	}
}

func (d *AACStreamDecoder) ensureDecoder(asc, first []byte) error {
	if d.decoder != nil && bytes.Equal(d.asc, asc) {
		return nil
	}
	dec, err := aac.NewDecoder(asc, first, d.disableImplicitSBR)
	if err != nil {
		return err
	}
	if d.decoder != nil {
		d.decoder.Close()
	}
	d.decoder = dec
	d.sampleRate = dec.SampleRate()
	d.channels = dec.Channels()
	d.asc = append(d.asc[:0], asc...)
	return nil
}

func (d *AACStreamDecoder) nextFrame() (aacFrame, error) {
	transport := d.transport
	if transport == AACTransportAuto {
		transport = detectTransport(d.buffer)
		if transport != AACTransportAuto {
			d.transport = transport
		}
	}

	switch transport {
	case AACTransportADTS:
		return d.nextADTSFrame()
	case AACTransportLOAS:
		return d.nextLOASFrame()
	case AACTransportLATM:
		return d.nextLATMFrame()
	default:
		if len(d.buffer) < 2 {
			return aacFrame{}, nil
		}
		return aacFrame{}, fmt.Errorf("unable to detect AAC transport format")
	}
}

func (d *AACStreamDecoder) nextADTSFrame() (aacFrame, error) {
	if len(d.buffer) < 7 {
		return aacFrame{}, nil
	}

	start := 0
	for start+1 < len(d.buffer) {
		if isADTSSyncword(d.buffer[start:]) {
			break
		}
		start++
	}

	if start > 0 {
		d.buffer = d.buffer[start:]
		if len(d.buffer) < 7 {
			return aacFrame{}, nil
		}
	}

	if !isADTSSyncword(d.buffer) {
		return aacFrame{}, nil
	}

	protectionAbsent := d.buffer[1] & 0x01
	headerLen := 7
	if protectionAbsent == 0 {
		headerLen = 9
	}

	frameLen := int(d.buffer[3]&0x03)<<11 | int(d.buffer[4])<<3 | int(d.buffer[5]>>5)
	if frameLen < headerLen {
		return aacFrame{}, fmt.Errorf("invalid ADTS frame length: %d", frameLen)
	}
	if len(d.buffer) < frameLen {
		return aacFrame{}, nil
	}

	payload, asc, size, err := aac.SplitADTS(d.buffer[:frameLen])
	if err != nil {
		d.buffer = d.buffer[frameLen:]
		d.totalFrames++
		return aacFrame{}, err
	}
	d.adtsASC = asc
	return aacFrame{payload: payload, asc: d.adtsASC[:], consumed: size}, nil
}

func (d *AACStreamDecoder) nextLOASFrame() (aacFrame, error) {
	if len(d.buffer) < 3 {
		return aacFrame{}, nil
	}

	start := 0
	for start+2 < len(d.buffer) {
		if isLOASSyncword(d.buffer[start:]) {
			break
		}
		start++
	}

	if start > 0 {
		d.buffer = d.buffer[start:]
		if len(d.buffer) < 3 {
			return aacFrame{}, nil
		}
	}

	if !isLOASSyncword(d.buffer) {
		return aacFrame{}, nil
	}

	frameLen := int(d.buffer[1]&0x1F)<<8 | int(d.buffer[2])
	totalLen := 3 + frameLen
	if len(d.buffer) < totalLen {
		return aacFrame{}, nil
	}

	payload, asc, err := d.parseLATMAccessUnit(d.buffer[3:totalLen])
	if err != nil {
		return aacFrame{}, err
	}

	return aacFrame{
		payload:  payload,
		consumed: totalLen,
		asc:      asc,
	}, nil
}

func (d *AACStreamDecoder) nextLATMFrame() (aacFrame, error) {
	if len(d.buffer) == 0 {
		return aacFrame{}, nil
	}

	payload, consumed, asc, err := d.parseLATMRawAccessUnit(d.buffer)
	if err != nil {
		if err == errNeedMoreData {
			return aacFrame{}, nil
		}
		return aacFrame{}, err
	}

	return aacFrame{
		payload:  payload,
		consumed: consumed,
		asc:      asc,
	}, nil
}

func (d *AACStreamDecoder) parseLATMAccessUnit(data []byte) ([]byte, []byte, error) {
	br := newBitReader(data)
	payload, asc, err := d.parseAudioMuxElement(br)
	if err != nil {
		return nil, nil, err
	}
	return payload, asc, nil
}

func (d *AACStreamDecoder) parseLATMRawAccessUnit(data []byte) ([]byte, int, []byte, error) {
	br := newBitReader(data)
	payload, asc, err := d.parseAudioMuxElement(br)
	if err != nil {
		if err == errBitReaderUnderflow {
			return nil, 0, nil, errNeedMoreData
		}
		return nil, 0, nil, err
	}
	return payload, br.bytesConsumed(), asc, nil
}

func (d *AACStreamDecoder) parseAudioMuxElement(br *bitReader) ([]byte, []byte, error) {
	useSameStreamMux, err := br.readBit()
	if err != nil {
		return nil, nil, err
	}

	state := d.latmState
	if !useSameStreamMux {
		if err := state.parseStreamMuxConfig(br); err != nil {
			return nil, nil, err
		}
	}
	if !state.haveConfig {
		return nil, nil, fmt.Errorf("missing LATM stream configuration")
	}

	payloadLen, err := state.readPayloadLengthInfo(br)
	if err != nil {
		return nil, nil, err
	}
	payload, err := br.readBytes(payloadLen)
	if err != nil {
		return nil, nil, err
	}

	if err := br.skipBits(state.otherDataBits); err != nil {
		return nil, nil, err
	}

	// A raw LATM element can arrive in fragments. Commit its configuration
	// only after the entire element is available.
	d.latmState = state
	return payload, state.asc, nil
}

func (s *latmState) parseStreamMuxConfig(br *bitReader) error {
	audioMuxVersion, err := br.readBit()
	if err != nil {
		return err
	}

	audioMuxVersionA := false
	if audioMuxVersion {
		audioMuxVersionA, err = br.readBit()
		if err != nil {
			return err
		}
		if audioMuxVersionA {
			return fmt.Errorf("unsupported LATM audioMuxVersionA=1")
		}

		if _, err := readLatmValue(br); err != nil {
			return err
		}
	}

	allStreamsSameTimeFraming, err := br.readBit()
	if err != nil {
		return err
	}
	if !allStreamsSameTimeFraming {
		return fmt.Errorf("unsupported LATM allStreamsSameTimeFraming=0")
	}

	numSubFrames, err := br.readBits(6)
	if err != nil {
		return err
	}
	if numSubFrames != 0 {
		return fmt.Errorf("unsupported LATM numSubFrames=%d", numSubFrames)
	}

	numPrograms, err := br.readBits(4)
	if err != nil {
		return err
	}
	if numPrograms != 0 {
		return fmt.Errorf("unsupported LATM numPrograms=%d", numPrograms)
	}

	numLayers, err := br.readBits(3)
	if err != nil {
		return err
	}
	if numLayers != 0 {
		return fmt.Errorf("unsupported LATM numLayers=%d", numLayers)
	}

	var asc []byte
	if audioMuxVersion {
		ascLen, err := readLatmValue(br)
		if err != nil {
			return err
		}
		asc, err = br.readBitsBytes(ascLen)
		if err != nil {
			return err
		}
	} else {
		ascBits, err := measureAudioSpecificConfigBits(br)
		if err != nil {
			return err
		}
		asc, err = br.readBitsBytes(ascBits)
		if err != nil {
			return err
		}
	}

	frameLengthType, err := br.readBits(3)
	if err != nil {
		return err
	}

	state := latmState{
		haveConfig:      true,
		asc:             asc,
		frameLengthType: uint8(frameLengthType),
	}

	switch frameLengthType {
	case 0:
		if _, err := br.readBits(8); err != nil {
			return err
		}
	case 1:
		frameLength, err := br.readBits(9)
		if err != nil {
			return err
		}
		state.frameLength = int(frameLength)
	default:
		return fmt.Errorf("unsupported LATM frameLengthType=%d", frameLengthType)
	}

	otherDataPresent, err := br.readBit()
	if err != nil {
		return err
	}
	if otherDataPresent {
		if audioMuxVersion {
			state.otherDataBits, err = readLatmValue(br)
			if err != nil {
				return err
			}
		} else {
			for {
				esc, err := br.readBit()
				if err != nil {
					return err
				}
				length, err := br.readBits(8)
				if err != nil {
					return err
				}
				if state.otherDataBits > ^uint(0)>>8 {
					return fmt.Errorf("LATM other data length overflows")
				}
				state.otherDataBits = state.otherDataBits<<8 | uint(length)
				if !esc {
					break
				}
			}
		}
	}

	crcCheckPresent, err := br.readBit()
	if err != nil {
		return err
	}
	if crcCheckPresent {
		if _, err := br.readBits(8); err != nil {
			return err
		}
	}

	*s = state
	return nil
}

func (s latmState) readPayloadLengthInfo(br *bitReader) (int, error) {
	switch s.frameLengthType {
	case 0:
		total := 0
		for {
			v, err := br.readBits(8)
			if err != nil {
				return 0, err
			}
			total += int(v)
			if v != 255 {
				return total, nil
			}
		}
	case 1:
		return s.frameLength, nil
	default:
		return 0, fmt.Errorf("unsupported LATM frameLengthType=%d", s.frameLengthType)
	}
}

func detectTransport(data []byte) AACTransportFormat {
	if len(data) >= 2 && isADTSSyncword(data) {
		return AACTransportADTS
	}
	if len(data) >= 2 && isLOASSyncword(data) {
		return AACTransportLOAS
	}
	return AACTransportAuto
}

func isADTSSyncword(data []byte) bool {
	if len(data) < 2 {
		return false
	}
	return data[0] == 0xFF && (data[1]&0xF0) == 0xF0 && (data[1]&0x06) == 0
}

func isLOASSyncword(data []byte) bool {
	if len(data) < 2 {
		return false
	}
	return data[0] == 0x56 && (data[1]&0xE0) == 0xE0
}

func measureAudioSpecificConfigBits(br *bitReader) (uint, error) {
	// LATM version 0 omits the ASC length. Walk the supported GA syntax
	// on a copy to preserve the caller's position on a partial chunk.
	v := *br
	object, err := v.readBits(5)
	if err != nil {
		return 0, err
	}
	if err := v.skipFrequency(); err != nil {
		return 0, err
	}
	config, err := v.readBits(4)
	if err != nil {
		return 0, err
	}
	if config == 0 {
		return 0, fmt.Errorf("unsupported LATM program configuration")
	}
	if object == 5 || object == 29 {
		if err := v.skipFrequency(); err != nil {
			return 0, err
		}
		object, err = v.readBits(5)
		if err != nil {
			return 0, err
		}
	}
	if object != aac.Main && object != aac.LC {
		return 0, fmt.Errorf("unsupported LATM audio object type %d", object)
	}
	if err := v.skipBits(1); err != nil {
		return 0, err
	} // frameLengthFlag
	depends, err := v.readBit()
	if err != nil {
		return 0, err
	}
	if depends {
		if err := v.skipBits(14); err != nil {
			return 0, err
		}
	}
	extension, err := v.readBit()
	if err != nil {
		return 0, err
	}
	if extension {
		if err := v.skipBits(1); err != nil {
			return 0, err
		}
	} // extensionFlag3
	return v.bitPos - br.bitPos, nil
}

func (br *bitReader) skipFrequency() error {
	index, err := br.readBits(4)
	if err != nil {
		return err
	}
	if index == 15 {
		return br.skipBits(24)
	}
	return nil
}

func readLatmValue(br *bitReader) (uint, error) {
	bytesForValue, err := br.readBits(2)
	if err != nil {
		return 0, err
	}

	total := uint(0)
	for i := uint(0); i <= uint(bytesForValue); i++ {
		v, err := br.readBits(8)
		if err != nil {
			return 0, err
		}
		total = (total << 8) | uint(v)
	}
	return total, nil
}

var errNeedMoreData = fmt.Errorf("need more data")
var errBitReaderUnderflow = fmt.Errorf("bitreader underflow")

type bitReader struct {
	buf    []byte
	bitPos uint
}

func newBitReader(buf []byte) *bitReader {
	return &bitReader{buf: buf}
}

func (br *bitReader) remainingBits() uint {
	return uint(len(br.buf))*8 - br.bitPos
}

func (br *bitReader) bytesConsumed() int {
	return int((br.bitPos + 7) / 8)
}

func (br *bitReader) readBit() (bool, error) {
	v, err := br.readBits(1)
	return v != 0, err
}

func (br *bitReader) readBits(n uint) (uint64, error) {
	if n == 0 {
		return 0, nil
	}
	if br.remainingBits() < n {
		return 0, errBitReaderUnderflow
	}

	var v uint64
	for i := uint(0); i < n; i++ {
		pos := br.bitPos + i
		bit := (br.buf[pos/8] >> (7 - (pos % 8))) & 1
		v = (v << 1) | uint64(bit)
	}
	br.bitPos += n
	return v, nil
}

func (br *bitReader) readBitsBytes(bits uint) ([]byte, error) {
	if br.remainingBits() < bits {
		return nil, errBitReaderUnderflow
	}
	src := br.buf[br.bitPos/8:]
	out := make([]byte, (bits+7)/8)
	shift := br.bitPos % 8
	if shift == 0 {
		copy(out, src)
	} else {
		for i := range out {
			out[i] = src[i] << shift
			if i+1 < len(src) {
				out[i] |= src[i+1] >> (8 - shift)
			}
		}
	}
	if remainder := bits % 8; remainder != 0 {
		out[len(out)-1] &= 0xff << (8 - remainder)
	}
	br.bitPos += bits
	return out, nil
}

func (br *bitReader) skipBits(n uint) error {
	if br.remainingBits() < n {
		return errBitReaderUnderflow
	}
	br.bitPos += n
	return nil
}

func (br *bitReader) readBytes(n int) ([]byte, error) {
	if n == 0 {
		return nil, nil
	}
	if uint(n) > br.remainingBits()/8 {
		return nil, errBitReaderUnderflow
	}
	if br.bitPos%8 != 0 {
		return br.readBitsBytes(uint(n) * 8)
	}
	start := br.bitPos / 8
	end := start + uint(n)
	br.bitPos += uint(n) * 8
	return br.buf[start:end], nil
}
