package encoder

import (
	"errors"
	"fmt"

	"github.com/lalmax-pro/go-audiokit/aac"
)

var (
	ErrEncoderNotInitialized = errors.New("encoder not initialized")
	ErrInvalidInput          = errors.New("invalid input data")
)

// AACEncoderConfig selects the AAC profile and framing.
type AACEncoderConfig = aac.EncoderConfig

func DefaultAACEncoderConfig() AACEncoderConfig {
	return AACEncoderConfig{ObjectType: aac.LC, MPEGVersion: 1, OutputFormat: 1}
}

// AACTranscoder accepts PCM chunks, G.7xx bytes or individual Opus packets.
// Only incomplete PCM frames are retained across calls.
type AACTranscoder struct {
	input   PCMProvider
	handle  *aac.Encoder
	partial []byte
	stride  int
	flushed bool
}

// NewAACTranscoder takes ownership of input on success. Use the default config
// for ADTS AAC-LC. A packet provider must receive exactly one packet per call.
func NewAACTranscoder(input PCMProvider, cfg AACEncoderConfig) (*AACTranscoder, error) {
	if input == nil {
		return nil, fmt.Errorf("missing PCM provider")
	}
	format, err := input.GetAudioInfo().Normalize(6)
	if err != nil {
		return nil, err
	}
	if format.BitDepth != 16 {
		return nil, fmt.Errorf("AAC requires 16-bit PCM, got %d", format.BitDepth)
	}
	if !aac.SupportsEncoderRate(format.SampleRate) {
		return nil, fmt.Errorf("sample rate %d Hz is not supported by the AAC encoder", format.SampleRate)
	}
	h, err := aac.NewEncoder(format.SampleRate, format.Channels, cfg)
	if err != nil {
		return nil, err
	}
	return &AACTranscoder{
		input: input, handle: h, partial: make([]byte, 0, aac.FrameLen*format.FrameBytes()), stride: format.FrameBytes(),
	}, nil
}

// Encode consumes all input and returns caller-owned AAC data.
func (t *AACTranscoder) Encode(in []byte) ([]byte, error) {
	return t.AppendEncode(nil, in)
}

// AppendEncode appends to dst. Reuse dst[:0] after consuming the previous
// output to avoid allocating a new slice per block. Do not alias in and dst.
func (t *AACTranscoder) AppendEncode(dst, in []byte) ([]byte, error) {
	if t.handle == nil {
		return dst, ErrEncoderNotInitialized
	}
	if t.flushed {
		return dst, fmt.Errorf("AAC stream is already flushed")
	}
	out := dst
	for len(in) > 0 {
		n := len(in)
		if limit := t.input.ChunkSize(); limit > 0 {
			n = min(limit, n)
		}
		data, err := t.input.DecodeToPCM(in[:n])
		if err != nil {
			return out, fmt.Errorf("decode: %w", err)
		}
		in = in[n:]
		for len(data) > 0 {
			size := cap(t.partial)
			var frame []byte
			if len(t.partial) == 0 && len(data) >= size {
				frame, data = data[:size], data[size:]
			} else {
				take := min(size-len(t.partial), len(data))
				t.partial = append(t.partial, data[:take]...)
				data = data[take:]
				if len(t.partial) < size {
					break
				}
				frame = t.partial
				t.partial = t.partial[:0]
			}
			out, err = t.handle.AppendFrame(out, frame)
			if err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

// Flush drains the overlap and delayed frames once. Incomplete input can
// still be completed and flushed again if validation fails.
func (t *AACTranscoder) Flush() ([]byte, error) {
	if t.handle == nil {
		return nil, ErrEncoderNotInitialized
	}
	if t.flushed {
		return nil, nil
	}
	if err := t.input.CheckEnd(); err != nil {
		return nil, err
	}
	if len(t.partial)%t.stride != 0 {
		return nil, ErrInvalidInput
	}
	var out []byte
	var err error
	if len(t.partial) > 0 {
		frame := t.partial[:cap(t.partial)]
		clear(frame[len(t.partial):])
		out, err = t.handle.AppendFrame(out, frame)
		if err != nil {
			return out, err
		}
		t.partial = t.partial[:0]
	}
	t.flushed = true
	return t.handle.Finish(out)
}

func (t *AACTranscoder) Close() error {
	if t.handle == nil {
		return nil
	}
	t.handle.Close()
	t.handle = nil
	return t.input.Close()
}
