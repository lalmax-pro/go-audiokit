package api

import (
	"fmt"
	"io"

	"github.com/lalmax-pro/go-audiokit/internal/alac"
	decoder "github.com/mycophonic/saprobe-alac"
)

// NewALACDecoder reads signed 16- or 24-bit PCM from ALAC in MP4/M4A.
func NewALACDecoder(src io.ReaderAt, size int64) (*PCMDecoder, error) {
	if src == nil || size <= 0 {
		return nil, fmt.Errorf("ALAC input must have a positive byte length")
	}
	dec, err := decoder.NewDecoder(io.NewSectionReader(src, 0, size))
	if err != nil {
		return nil, err
	}
	f := dec.Format()
	info := PCMInfo{SampleRate: uint32(f.SampleRate), Channels: uint8(f.Channels), BitDepth: uint32(f.BitDepth), TotalSamples: alac.TotalSamples(src, size)}
	if err := info.validate(); err != nil {
		return nil, err
	}
	return &PCMDecoder{reader: dec, info: info}, nil
}

// PCMToALAC writes mono or stereo ALAC in a seekable M4A container, preserving
// the 16- or 24-bit input PCM.
func PCMToALAC(dst io.WriteSeeker, src io.Reader, config PCMConfig) error {
	info, err := pcmInputInfo(config)
	if err != nil {
		return err
	}
	return alac.Encode(dst, int(info.SampleRate), int(info.Channels), int(info.BitDepth)/8, func(b []byte) (int, error) {
		return readPCMBlock(src, b, info.frameBytes())
	})
}
