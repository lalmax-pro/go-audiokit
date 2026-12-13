package api

import "io"

const pcmBlockFrames = 4096

// PCMDecoder reads signed, interleaved little-endian PCM from an audio source.
// Close releases decoder state. The caller retains ownership of the source.
type PCMDecoder struct {
	reader    io.Reader
	bytesRead uint64
	info      PCMInfo
	cleanup   func() error
}

// Info returns the format of the decoded PCM.
func (d *PCMDecoder) Info() PCMInfo { return d.info }

// Read decodes PCM into p.
func (d *PCMDecoder) Read(p []byte) (int, error) {
	if d.reader == nil {
		return 0, io.ErrClosedPipe
	}
	n, err := d.reader.Read(p)
	d.bytesRead += uint64(n)
	return n, err
}

// Close releases the decoder without closing the caller's input.
func (d *PCMDecoder) Close() error {
	d.reader = nil
	if d.cleanup == nil {
		return nil
	}
	cleanup := d.cleanup
	d.cleanup = nil
	return cleanup()
}

func pcmInputInfo(config PCMConfig) (PCMInfo, error) {
	format, err := config.Normalize(2)
	return decodedInfo(format), err
}

func decodedInfo(f PCMConfig) PCMInfo {
	return PCMInfo{SampleRate: f.SampleRate, Channels: f.Channels, BitDepth: f.BitDepth}
}

func (i PCMInfo) format() PCMConfig {
	return PCMConfig{SampleRate: i.SampleRate, Channels: i.Channels, BitDepth: i.BitDepth}
}

func (i PCMInfo) validate() error {
	_, err := i.format().Normalize(2)
	return err
}

func (i PCMInfo) frameBytes() int { return i.format().FrameBytes() }

type pcmChunks struct {
	next    func() ([]byte, error)
	pending []byte
	err     error
}

func (r *pcmChunks) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(r.pending) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		r.pending, r.err = r.next()
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

// readPCMBlock distinguishes a clean final short block from an upstream
// decoder reporting truncation, even when the bytes returned are frame-aligned.
func readPCMBlock(src io.Reader, buf []byte, width int) (int, error) {
	n, emptyReads := 0, 0
	for n < len(buf) {
		read, err := src.Read(buf[n:])
		n += read
		if err == io.EOF && n%width != 0 {
			return n, io.ErrUnexpectedEOF
		}
		if err != nil {
			return n, err
		}
		if read > 0 {
			emptyReads = 0
		} else {
			emptyReads++
			if emptyReads >= 100 {
				return n, io.ErrNoProgress
			}
		}
	}
	return n, nil
}

func consumePCM16(src io.Reader, info PCMInfo, write func([]byte) error) error {
	frameBytes := info.frameBytes()
	buf := make([]byte, pcmBlockFrames*frameBytes)
	for {
		n, err := readPCMBlock(src, buf, frameBytes)
		if err != nil && err != io.EOF {
			return err
		}
		if n == 0 {
			return nil
		}
		pcm := buf[:n]
		if info.BitDepth == 24 {
			// Keep the high two bytes of each signed little-endian sample.
			for i := range n / 3 {
				buf[2*i], buf[2*i+1] = buf[3*i+1], buf[3*i+2]
			}
			pcm = buf[:n/3*2]
		}
		if writeErr := write(pcm); writeErr != nil {
			return writeErr
		}
		if err == io.EOF {
			return nil
		}
	}
}

func writeEncodedAudio(dst io.Writer, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	n, err := dst.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}

type pcm16Encoder interface {
	AppendEncode(dst, input []byte) ([]byte, error)
	Flush() ([]byte, error)
	Close() error
}

func encodePCM16(dst io.Writer, src io.Reader, info PCMInfo, enc pcm16Encoder) error {
	defer enc.Close()
	var output []byte
	if err := consumePCM16(src, info, func(pcm []byte) error {
		data, err := enc.AppendEncode(output[:0], pcm)
		output = data
		if err != nil {
			return err
		}
		return writeEncodedAudio(dst, data)
	}); err != nil {
		return err
	}
	tail, err := enc.Flush()
	if err != nil {
		return err
	}
	return writeEncodedAudio(dst, tail)
}
