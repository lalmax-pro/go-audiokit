package api

import (
	"io"

	flacpcm "github.com/tphakala/go-flac/pcm"
)

// NewFLACEncoder writes native FLAC from mono or stereo signed little-endian PCM.
// A zero BitDepth defaults to 16; 16 and 24 are supported. Close flushes the
// final frame and fills in STREAMINFO when w is seekable. The caller owns w.
func NewFLACEncoder(w io.Writer, config PCMConfig) (io.WriteCloser, error) {
	config, err := config.Normalize(2)
	if err != nil {
		return nil, err
	}
	return flacpcm.NewEncoder(w, flacpcm.Config{
		SampleRate:       int(config.SampleRate),
		Channels:         int(config.Channels),
		BitDepth:         int(config.BitDepth),
		CompressionLevel: 5,
	})
}

// NewFLACDecoder reads native FLAC metadata from r. It supports 16- and 24-bit
// mono or stereo streams. The caller owns r.
func NewFLACDecoder(r io.Reader) (*PCMDecoder, error) {
	decoder, err := flacpcm.NewDecoder(r)
	if err != nil {
		return nil, err
	}
	info := decoder.Info()
	format := PCMInfo{
		SampleRate:   uint32(info.SampleRate),
		Channels:     uint8(info.Channels),
		BitDepth:     uint32(info.BitDepth),
		TotalSamples: info.TotalSamples,
	}
	if err := format.validate(); err != nil {
		return nil, err
	}
	return &PCMDecoder{reader: decoder, info: format}, nil
}

// PCMToFLAC encodes a raw PCM stream to native FLAC.
func PCMToFLAC(dst io.Writer, src io.Reader, config PCMConfig) error {
	enc, err := NewFLACEncoder(dst, config)
	if err != nil {
		return err
	}
	if _, err := io.Copy(enc, src); err != nil {
		return err
	}
	return enc.Close()
}

// FLACToPCM decodes native FLAC, preserving sample rate, channels and bit depth.
func FLACToPCM(dst io.Writer, src io.Reader) (PCMInfo, error) {
	dec, err := NewFLACDecoder(src)
	if err != nil {
		return PCMInfo{}, err
	}
	defer dec.Close()
	_, err = io.Copy(dst, dec)
	return dec.Info(), err
}

// AACToFLAC encodes the PCM produced by the AAC decoder as 16-bit native FLAC.
func AACToFLAC(dst io.Writer, src io.Reader, config AACDecoderConfig) error {
	dec, err := NewAACPCMDecoder(src, config)
	if err != nil {
		return err
	}
	defer dec.Close()
	return PCMToFLAC(dst, dec, dec.Info().format())
}

// OggOpusToFLAC encodes the PCM produced by the Ogg Opus decoder as 48 kHz,
// 16-bit native FLAC, preserving the decoded stream's sample count.
func OggOpusToFLAC(dst io.Writer, src io.Reader) error {
	dec, err := NewOggOpusPCMDecoder(src)
	if err != nil {
		return err
	}
	defer dec.Close()
	return PCMToFLAC(dst, dec, dec.Info().format())
}

// FLACToAAC encodes native FLAC as ADTS AAC. Input rate must be supported
// exactly by the AAC encoder. 24-bit PCM is reduced to 16 bits for encoding.
func FLACToAAC(dst io.Writer, src io.Reader) error {
	dec, err := NewFLACDecoder(src)
	if err != nil {
		return err
	}
	defer dec.Close()
	return encodeAACPCM(dst, dec, dec.Info(), AACEncodeOptions{})
}

// FLACToOggOpus encodes native FLAC as 48 kHz Ogg Opus, resampling as necessary.
// 24-bit PCM is reduced to 16 bits for encoding.
func FLACToOggOpus(dst io.Writer, src io.Reader) error {
	dec, err := NewFLACDecoder(src)
	if err != nil {
		return err
	}
	defer dec.Close()
	return encodeOggOpusPCM(dst, dec, dec.Info())
}
