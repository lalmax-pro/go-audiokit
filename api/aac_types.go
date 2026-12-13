package api

// AACDecoderConfig represents AAC decoder initialization parameters.
type AACDecoderConfig struct {
	SampleRate uint32             // Default sample rate hint, 0 means 44100
	Channels   uint8              // Default channel hint, 0 means 2
	Transport  AACTransportFormat // AAC transport format
	// DisableImplicitSBR keeps low-rate AAC-LC at its signaled sample rate.
	// Explicit SBR signaling still applies. The default preserves auto-upsampling.
	DisableImplicitSBR bool
}

// DecodeResult reports the output of an AAC decode operation.
type DecodeResult struct {
	PCM        []byte // Interleaved s16le PCM. Writer and callback APIs leave this nil.
	SampleRate uint32 // Output sample rate in Hz.
	Channels   uint8  // Output channel count.
	Frames     int    // Number of AAC frames consumed.
	Samples    uint32 // Number of PCM samples produced per output channel.
}

// AACTransportFormat identifies the AAC transport format for streamed input.
type AACTransportFormat uint8

const (
	AACTransportAuto AACTransportFormat = iota
	AACTransportADTS
	AACTransportLOAS
	AACTransportLATM
)

// AACPCMHandler receives decoded PCM directly from the streaming decoder.
// The pcm slice is valid only for the duration of the callback.
type AACPCMHandler func(pcm []byte, sampleRate uint32, channels uint8) error
