package decoder

import (
	"fmt"

	"github.com/lalmax-pro/go-audiokit/internal/pcm"
	"github.com/thesyncim/gopus"
)

// OpusDecoder decodes one raw Opus packet per call and preserves state across
// packets in the same stream.
type OpusDecoder struct {
	decoder    *gopus.Decoder
	sampleRate int
	channels   int
	pcmBuffer  []int16
}

// NewOpusDecoder creates a decoder for raw Opus packets. The sample rate and
// channel count describe the PCM output.
func NewOpusDecoder(sampleRate, channels int) (*OpusDecoder, error) {
	config := gopus.DefaultDecoderConfig(sampleRate, channels)
	decoder, err := gopus.NewDecoder(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create opus decoder: %w", err)
	}

	return &OpusDecoder{
		decoder:    decoder,
		sampleRate: sampleRate,
		channels:   channels,
		pcmBuffer:  make([]int16, config.MaxPacketSamples*channels),
	}, nil
}

// Decode decodes one raw Opus packet to interleaved s16le PCM.
func (d *OpusDecoder) Decode(in []byte) ([]byte, error) {
	sampleCount, err := d.DecodeToPCM16(in, d.pcmBuffer)
	if err != nil {
		return nil, err
	}
	return pcm.Pack16(d.pcmBuffer[:sampleCount*d.channels]), nil
}

// DecodeToPCM16 decodes a raw Opus packet into interleaved PCM in dst, without
// allocating an output slice. It returns the number of samples per channel.
// dst must hold each channel's samples. To accept any valid packet duration,
// provide space for up to 120 ms at the configured sample rate.
func (d *OpusDecoder) DecodeToPCM16(in []byte, dst []int16) (int, error) {
	if d.decoder == nil {
		return 0, fmt.Errorf("decoder not initialized")
	}
	sampleCount, err := d.decoder.DecodeInt16(in, dst)
	if err != nil {
		return 0, fmt.Errorf("decode failed: %w", err)
	}
	return sampleCount, nil
}

func (d *OpusDecoder) GetAudioInfo() pcm.Format {
	return pcm.Format{SampleRate: uint32(d.sampleRate), Channels: uint8(d.channels), BitDepth: 16}
}

func (d *OpusDecoder) DecodeToPCM(packet []byte) ([]byte, error) { return d.Decode(packet) }
func (d *OpusDecoder) ChunkSize() int                            { return 0 }
func (d *OpusDecoder) CheckEnd() error                           { return nil }
func (d *OpusDecoder) Close() error                              { d.decoder = nil; d.pcmBuffer = nil; return nil }
