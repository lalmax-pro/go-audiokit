package api

import (
	"fmt"
	"io"

	"github.com/tphakala/go-wav"
	wavpcm "github.com/tphakala/go-wav/pcm"
)

// NewWAVDecoder reads mono or stereo 16- or 24-bit integer PCM from WAV.
func NewWAVDecoder(src io.Reader) (*PCMDecoder, error) {
	decoder, err := wavpcm.NewDecoder(src)
	if err != nil {
		return nil, err
	}
	stream := decoder.Info()
	if stream.SourceFormat != wav.SampleFormatPCM || stream.Channels > 2 {
		return nil, fmt.Errorf("unsupported WAV format: %s, %d channels", stream.SourceFormat, stream.Channels)
	}
	info := PCMInfo{SampleRate: uint32(stream.SampleRate), Channels: uint8(stream.Channels),
		BitDepth: uint32(stream.BitDepth), TotalSamples: stream.TotalFrames}
	if err := info.validate(); err != nil {
		return nil, err
	}
	return &PCMDecoder{reader: decoder, info: info}, nil
}

// NewWAVEncoder wraps signed mono or stereo 16- or 24-bit PCM in WAV.
// Close finalizes the header and leaves dst open.
func NewWAVEncoder(dst io.WriteSeeker, config PCMConfig) (io.WriteCloser, error) {
	info, err := pcmInputInfo(config)
	if err != nil {
		return nil, err
	}
	return wavpcm.NewEncoder(dst, wavpcm.Config{
		SampleRate: int(info.SampleRate), Channels: int(info.Channels), BitDepth: int(info.BitDepth),
	})
}

// PCMToWAV copies raw PCM into a WAV container.
func PCMToWAV(dst io.WriteSeeker, src io.Reader, config PCMConfig) error {
	enc, err := NewWAVEncoder(dst, config)
	if err != nil {
		return err
	}
	if _, err := io.Copy(enc, src); err != nil {
		return err
	}
	return enc.Close()
}
