package api

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"

	"github.com/jfreymuth/oggvorbis"
	"github.com/lalmax-pro/go-audiokit/internal/vorbis"
)

// NewOggVorbisDecoder reads signed 16-bit PCM from a mono or stereo Ogg Vorbis stream.
func NewOggVorbisDecoder(src io.ReaderAt, size int64) (*PCMDecoder, error) {
	if src == nil || size <= 0 {
		return nil, fmt.Errorf("Vorbis input must have a positive byte length")
	}
	dec, err := oggvorbis.NewReader(io.NewSectionReader(src, 0, size))
	if err != nil {
		return nil, err
	}
	if dec.Channels() < 1 || dec.Channels() > 2 {
		return nil, fmt.Errorf("unsupported Vorbis layout %d", dec.Channels())
	}
	info := PCMInfo{SampleRate: uint32(dec.SampleRate()), Channels: uint8(dec.Channels()), BitDepth: 16, TotalSamples: uint64(max(0, dec.Length()))}
	if err := info.validate(); err != nil {
		return nil, err
	}
	samples := make([]float32, pcmBlockFrames*dec.Channels())
	out := make([]byte, len(samples)*2)
	stream := &pcmChunks{next: func() ([]byte, error) {
		n, err := dec.Read(samples)
		for i, v := range samples[:n] {
			sample := math.Round(float64(v) * 32768)
			if math.IsNaN(sample) {
				sample = 0
			}
			binary.LittleEndian.PutUint16(out[i*2:], uint16(int16(max(-32768, min(32767, sample)))))
		}
		return out[:2*n], err
	}}
	return &PCMDecoder{reader: stream, info: info}, nil
}

// PCMToOggVorbis writes mono or stereo Ogg Vorbis from signed 16- or 24-bit PCM.
func PCMToOggVorbis(dst io.Writer, src io.Reader, config PCMConfig) error {
	info, err := pcmInputInfo(config)
	if err != nil {
		return err
	}
	return vorbis.Encode(dst, int(info.SampleRate), int(info.Channels), int(info.BitDepth)/8, func(b []byte) (int, error) {
		return readPCMBlock(src, b, info.frameBytes())
	})
}
