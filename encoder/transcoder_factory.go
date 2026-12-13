package encoder

import (
	"fmt"

	"github.com/lalmax-pro/go-audiokit/decoder"
	"github.com/lalmax-pro/go-audiokit/g726"
)

func NewG711ToAACTranscoder(codec, channels uint8, rate uint32) (*AACTranscoder, error) {
	if codec != decoder.MuLaw && codec != decoder.ALaw {
		return nil, fmt.Errorf("invalid G.711 law: %d", codec)
	}
	return fromProvider(NewG7xxPCMProvider(decoder.NewInAudioInfoFromParam(codec, channels, rate, 16, 0)))
}

func NewG726ToAACTranscoder(channels uint8, rate uint32, bits g726.BitsPerSample) (*AACTranscoder, error) {
	return fromProvider(NewG7xxPCMProvider(decoder.NewInAudioInfoFromParam(decoder.G726, channels, rate, 16, bits)))
}

func NewOpusToAACTranscoder(rate, channels int) (*AACTranscoder, error) {
	return fromProvider(decoder.NewOpusDecoder(rate, channels))
}

func NewPCMToAACTranscoder(rate uint32, channels uint8, depth uint32) (*AACTranscoder, error) {
	return NewAACTranscoder(NewRawPCMProvider(rate, channels, depth), DefaultAACEncoderConfig())
}

func fromProvider(provider PCMProvider, err error) (*AACTranscoder, error) {
	if err != nil {
		return nil, err
	}
	t, err := NewAACTranscoder(provider, DefaultAACEncoderConfig())
	if err != nil {
		provider.Close()
	}
	return t, err
}
