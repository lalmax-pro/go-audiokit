package encoder

import "github.com/lalmax-pro/go-audiokit/decoder"

// NewG7xxPCMProvider uses the same stateful decoder as file conversion.
func NewG7xxPCMProvider(info decoder.InAudioInfo) (*decoder.G7xx, error) {
	return decoder.NewG7xx(info)
}
