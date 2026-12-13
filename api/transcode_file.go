package api

import (
	"fmt"
	"io"
	"os"

	"github.com/lalmax-pro/go-audiokit/g726"
	"github.com/lalmax-pro/go-audiokit/internal/audiofile"
)

// FileConfig holds format-specific options for file conversions.
type FileConfig struct {
	PCM       PCMConfig          // Raw PCM input or the decoded format of headerless G.711.
	G726Bits  g726.BitsPerSample // Required for G.726 (8 kHz, mono, AAL2).
	AAC       AACDecoderConfig   // Used for AAC input.
	AACOutput AACEncodeOptions   // Used for AAC output.
}

// EncodeFile reads raw PCM described by config and encodes it as format.
// Output is replaced on success.
func EncodeFile(inputFile, outputFile string, format AudioFormat, config PCMConfig) error {
	return TranscodeFile(inputFile, outputFile, FormatPCM, format, FileConfig{PCM: config})
}

// DecodeFile decodes an audio file to raw PCM using default settings.
// Use TranscodeFile with FileConfig.AAC to select an AAC input transport.
// For raw Opus packets, use DecodeOpusPacket or NewOpusDecoder.
func DecodeFile(inputFile, outputFile string, format AudioFormat) error {
	return TranscodeFile(inputFile, outputFile, format, FormatPCM, FileConfig{})
}

// TranscodeFile decodes the source to PCM and writes it in the requested format.
// Output is replaced only after a successful conversion.
func TranscodeFile(inputFile, outputFile string, from, to AudioFormat, config FileConfig) error {
	_, err := TranscodeFileWithInfo(inputFile, outputFile, from, to, config)
	return err
}

// TranscodeFileWithInfo reports the decoded PCM layout and number of sample
// frames consumed, before output resampling, padding or bit-depth reduction.
func TranscodeFileWithInfo(inputFile, outputFile string, from, to AudioFormat, config FileConfig) (PCMInfo, error) {
	var info PCMInfo
	if from == to {
		return PCMInfo{}, fmt.Errorf("input and output formats must differ: %s", from)
	}
	err := audiofile.Convert(inputFile, outputFile, func(dst, src *os.File) error {
		dec, err := openFilePCM(src, from, config)
		if err != nil {
			return err
		}
		convertErr := writeFilePCM(dst, dec, to, config)
		closeErr := dec.Close()
		if convertErr != nil {
			return convertErr
		}
		if dec.bytesRead == 0 {
			return fmt.Errorf("input produced no PCM samples")
		}
		info = dec.Info()
		if dec.bytesRead%uint64(info.frameBytes()) != 0 {
			return io.ErrUnexpectedEOF
		}
		info.TotalSamples = dec.bytesRead / uint64(info.frameBytes())
		return closeErr
	})
	if err != nil {
		return PCMInfo{}, fmt.Errorf("%s to %s: %w", from, to, err)
	}
	return info, nil
}

func openFilePCM(src *os.File, format AudioFormat, config FileConfig) (*PCMDecoder, error) {
	switch format {
	case FormatPCM:
		raw, err := config.PCM.Normalize(6)
		if err != nil {
			return nil, err
		}
		return &PCMDecoder{reader: src, info: decodedInfo(raw)}, nil
	case FormatPCMA, FormatPCMU, FormatG726:
		return openG7xxPCM(src, format, config)
	case FormatWAV:
		return NewWAVDecoder(src)
	case FormatMP3:
		return NewMP3Decoder(src)
	case FormatFLAC:
		return NewFLACDecoder(src)
	case FormatAAC:
		return NewAACPCMDecoder(src, config.AAC)
	case FormatOpus:
		return nil, fmt.Errorf("use DecodeOpusPacket or NewOpusDecoder for raw Opus packets")
	case FormatOggOpus:
		return NewOggOpusPCMDecoder(src)
	case FormatOggVorbis, FormatALAC:
		stat, err := src.Stat()
		if err != nil {
			return nil, err
		}
		if format == FormatALAC {
			return NewALACDecoder(src, stat.Size())
		}
		return NewOggVorbisDecoder(src, stat.Size())
	default:
		return nil, fmt.Errorf("unsupported input format: %s", format)
	}
}

func writeFilePCM(dst *os.File, src *PCMDecoder, format AudioFormat, opts FileConfig) error {
	info := src.Info()
	config := info.format()
	switch format {
	case FormatPCM:
		_, err := io.Copy(dst, src)
		return err
	case FormatWAV:
		return PCMToWAV(dst, src, config)
	case FormatFLAC:
		return PCMToFLAC(dst, src, config)
	case FormatAAC:
		return encodeAACPCM(dst, src, info, opts.AACOutput)
	case FormatG726:
		return encodeG726PCM(dst, src, info, opts.G726Bits)
	case FormatPCMA:
		return encodeG711PCM(dst, src, info, "alaw")
	case FormatPCMU:
		return encodeG711PCM(dst, src, info, "ulaw")
	case FormatOggOpus:
		return encodeOggOpusPCM(dst, src, info)
	case FormatOggVorbis:
		return PCMToOggVorbis(dst, src, config)
	case FormatALAC:
		return PCMToALAC(dst, src, config)
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}
