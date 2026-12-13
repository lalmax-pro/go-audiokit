// MP3 decoding and conversion.
package api

import (
	"bytes"
	"fmt"
	"io"

	"github.com/hajimehoshi/go-mp3"
)

// NewMP3Decoder streams signed 16-bit stereo PCM at the original sample rate.
// The underlying MP3 decoder expands mono input to stereo.
func NewMP3Decoder(src io.Reader) (*PCMDecoder, error) {
	dec, err := mp3.NewDecoder(src)
	if err != nil {
		return nil, fmt.Errorf("open MP3: %w", err)
	}
	return &PCMDecoder{reader: dec, info: PCMInfo{SampleRate: uint32(dec.SampleRate()), Channels: 2, BitDepth: 16}}, nil
}

// MP3ToPCM decodes an MP3 stream to signed 16-bit stereo PCM.
func MP3ToPCM(dst io.Writer, src io.Reader) (PCMInfo, error) {
	dec, err := NewMP3Decoder(src)
	if err != nil {
		return PCMInfo{}, err
	}
	defer dec.Close()
	_, err = io.Copy(dst, dec)
	return dec.Info(), err
}

// MP3ToAAC streams MP3 as ADTS AAC-LC.
func MP3ToAAC(dst io.Writer, src io.Reader) error {
	dec, err := NewMP3Decoder(src)
	if err != nil {
		return err
	}
	defer dec.Close()
	return encodeAACPCM(dst, dec, dec.Info(), AACEncodeOptions{})
}

// MP3ToG711 compands decoded stereo samples at the source rate.
func MP3ToG711(dst io.Writer, src io.Reader, law string) error {
	dec, err := NewMP3Decoder(src)
	if err != nil {
		return err
	}
	defer dec.Close()
	return encodeG711PCM(dst, dec, dec.Info(), law)
}

// MP3ToAACBytes collects the full encoded stream.
func MP3ToAACBytes(data []byte) ([]byte, error) {
	var dst bytes.Buffer
	if err := MP3ToAAC(&dst, bytes.NewReader(data)); err != nil {
		return nil, err
	}
	return dst.Bytes(), nil
}

// MP3ToG711Bytes collects the full A-law or µ-law stream.
func MP3ToG711Bytes(data []byte, law string) ([]byte, error) {
	var dst bytes.Buffer
	if err := MP3ToG711(&dst, bytes.NewReader(data), law); err != nil {
		return nil, err
	}
	return dst.Bytes(), nil
}

func MP3ToPCMABytes(data []byte) ([]byte, error) { return MP3ToG711Bytes(data, "alaw") }
func MP3ToPCMUBytes(data []byte) ([]byte, error) { return MP3ToG711Bytes(data, "ulaw") }
