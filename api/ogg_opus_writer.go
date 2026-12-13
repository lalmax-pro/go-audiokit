package api

import (
	"fmt"
	"io"

	"github.com/thesyncim/gopus/container/ogg"
)

// OggOpusWriter encodes interleaved signed 16-bit PCM to Ogg Opus.
type OggOpusWriter struct {
	enc       *PCMToOpusEncoder
	output    io.Writer
	oggWriter *ogg.Writer
	pending   []byte
	packets   int
	closed    bool
}

// NewOggOpusWriter converts mono or stereo PCM to 48 kHz Ogg Opus.
// The caller owns w. Close finalizes the Ogg stream.
func NewOggOpusWriter(w io.Writer, sampleRate, channels int) (*OggOpusWriter, error) {
	if sampleRate <= 0 || uint64(sampleRate) > uint64(^uint32(0)) || channels < 1 || channels > 2 {
		return nil, fmt.Errorf("invalid Opus PCM format: %d Hz, %d channels", sampleRate, channels)
	}
	enc, err := NewPCMToOpusEncoder(PCMToOpusConfig{
		InputSampleRate: uint32(sampleRate),
		InputChannels:   uint8(channels),
		SampleRate:      48000,
		Channels:        uint8(channels),
		BitDepth:        16,
		Bitrate:         64000,
		Complexity:      5,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to initialize Opus encoder: %v", err)
	}

	oggWriter, err := ogg.NewWriterWithConfig(w, ogg.WriterConfig{
		SampleRate: uint32(sampleRate),
		Channels:   uint8(channels),
		PreSkip:    uint16(enc.Lookahead()),
	})
	if err != nil {
		_ = enc.Close()
		return nil, fmt.Errorf("failed to create Ogg Opus writer: %v", err)
	}

	return &OggOpusWriter{
		enc:       enc,
		output:    w,
		oggWriter: oggWriter,
	}, nil
}

// WritePCM encodes the next chunk of PCM.
func (w *OggOpusWriter) WritePCM(pcm []byte) error {
	if err := w.enc.EncodeTo(pcm, w.writePacket); err != nil {
		return fmt.Errorf("encoding error: %w", err)
	}
	return nil
}

// Close flushes the encoder and finalizes the Ogg stream.
func (w *OggOpusWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	defer w.enc.Close()

	packets, err := w.enc.FlushWithLookahead()
	if err != nil {
		return fmt.Errorf("Opus flush failed: %w", err)
	}
	if err := w.writePackets(packets); err != nil {
		return err
	}
	if len(w.pending) == 0 {
		return w.oggWriter.Close()
	}

	// Put the last packet on the EOS page so players can trim its padding.
	page := ogg.Page{
		HeaderType:   ogg.PageFlagEOS,
		GranulePos:   w.enc.OutputSamples() + uint64(w.enc.Lookahead()),
		SerialNumber: w.oggWriter.Serial(),
		PageSequence: w.oggWriter.PageCount(),
		Segments:     ogg.BuildSegmentTable(len(w.pending)),
		Payload:      w.pending,
	}
	data := page.Encode()
	n, err := w.output.Write(data)
	if err != nil {
		return fmt.Errorf("failed to write final Ogg page: %w", err)
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	w.packets++
	w.pending = nil
	return nil
}

// Packets reports the number of written audio packets.
func (w *OggOpusWriter) Packets() int {
	return w.packets
}

func (w *OggOpusWriter) writePackets(packets [][]byte) error {
	for _, packet := range packets {
		if err := w.writePacket(packet); err != nil {
			return err
		}
	}
	return nil
}

func (w *OggOpusWriter) writePacket(packet []byte) error {
	if len(w.pending) > 0 {
		if err := w.oggWriter.WritePacket(w.pending, 960); err != nil {
			return fmt.Errorf("failed to write Opus packet: %w", err)
		}
		w.packets++
	}
	w.pending = append(w.pending[:0], packet...)
	return nil
}

func encodeOggOpusPCM(dst io.Writer, src io.Reader, info PCMInfo) error {
	enc, err := NewOggOpusWriter(dst, int(info.SampleRate), int(info.Channels))
	if err != nil {
		return err
	}
	if err := consumePCM16(src, info, enc.WritePCM); err != nil {
		return err
	}
	return enc.Close()
}
