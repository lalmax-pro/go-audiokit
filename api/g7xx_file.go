package api

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/lalmax-pro/go-audiokit/decoder"
	"github.com/lalmax-pro/go-audiokit/g726"
)

func openG7xxPCM(src io.Reader, format AudioFormat, config FileConfig) (*PCMDecoder, error) {
	pcm := config.PCM
	if pcm.Channels == 0 {
		pcm.Channels = 1
	}
	if pcm.SampleRate == 0 {
		pcm.SampleRate = 8000
	}
	var codec uint8
	switch format {
	case FormatG726:
		codec = decoder.G726
	case FormatPCMA:
		codec = decoder.ALaw
	case FormatPCMU:
		codec = decoder.MuLaw
	}
	dec, err := decoder.NewG7xx(decoder.InAudioInfo{Codec: codec, PCM: pcm, Bits: config.G726Bits})
	if err != nil {
		return nil, err
	}
	buf := make([]byte, dec.ChunkSize())
	next := func() ([]byte, error) {
		n, readErr := src.Read(buf)
		data, err := dec.DecodeToPCM(buf[:n])
		if err != nil {
			return nil, err
		}
		if readErr == io.EOF {
			if err := dec.CheckEnd(); err != nil {
				return nil, err
			}
		}
		return data, readErr
	}
	return &PCMDecoder{reader: &pcmChunks{next: next}, info: decodedInfo(dec.GetAudioInfo()), cleanup: dec.Close}, nil
}

func encodeG726PCM(dst io.Writer, src io.Reader, info PCMInfo, bits g726.BitsPerSample) error {
	if info.SampleRate != 8000 || info.Channels != 1 || info.BitDepth != 16 {
		return fmt.Errorf("G.726 requires 8 kHz mono s16le PCM")
	}
	state, err := g726.New(bits)
	if err != nil {
		return err
	}
	var samples [pcmBlockFrames]int16
	var out [pcmBlockFrames]byte
	err = consumePCM16(src, info, func(data []byte) error {
		n := len(data) / 2
		for i := range n {
			samples[i] = int16(binary.LittleEndian.Uint16(data[2*i:]))
		}
		written, err := state.Encode(out[:], samples[:n])
		if err != nil {
			return err
		}
		return writeEncodedAudio(dst, out[:written])
	})
	if err != nil {
		return err
	}
	if !state.Aligned() {
		return fmt.Errorf("PCM input ends in an incomplete packed G.726 byte")
	}
	return nil
}
