package encoder

import "github.com/lalmax-pro/go-audiokit/internal/pcm"

type AudioInfo = pcm.Format

// PCMProvider consumes one input chunk or one complete packet per call.
// The transcoder consumes the returned PCM before the next call.
type PCMProvider interface {
	DecodeToPCM([]byte) ([]byte, error)
	GetAudioInfo() AudioInfo
	// ChunkSize is an optional upper bound for byte streams. Zero keeps input intact.
	ChunkSize() int
	CheckEnd() error
	Close() error
}
