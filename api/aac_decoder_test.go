package api_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
)

func TestAACIndependentStreams(t *testing.T) {
	input := encodeTestAAC(t, 44100, 2, 12)
	config := api.AACDecoderConfig{Transport: api.AACTransportADTS}
	want, err := api.DecodeAAC(input, config)
	if err != nil {
		t.Fatal(err)
	}
	for _, chunk := range []int{17, 128, 511, len(input)} {
		t.Run(fmt.Sprintf("chunk=%d", chunk), func(t *testing.T) {
			t.Parallel()
			got, err := decodeStream(t, input, config, chunk)
			if err != nil || !bytes.Equal(got.PCM, want) {
				t.Fatalf("independent stream differs from sequential decode: %v", err)
			}
		})
	}
}

func TestAACDisableImplicitSBR(t *testing.T) {
	for _, rate := range []uint32{8000, 16000, 24000} {
		t.Run(fmt.Sprintf("%dHz", rate), func(t *testing.T) {
			data := encodeTestAAC(t, rate, 1, 8)
			config := api.AACDecoderConfig{Transport: api.AACTransportADTS, DisableImplicitSBR: true}
			result, err := decodeStream(t, data, config, 13)
			if err != nil {
				t.Fatal(err)
			}
			if result.SampleRate != rate || result.Channels != 2 || result.Samples != uint32(result.Frames*1024) ||
				len(result.PCM) != int(result.Samples)*4 || !hasAudibleEnergy(result.PCM) {
				t.Fatalf("unexpected PCM: %d Hz, %d channels, %d samples, %d bytes", result.SampleRate, result.Channels, result.Samples, len(result.PCM))
			}
		})
	}
}

func TestAACDecoderSkipsCorruptAccessUnit(t *testing.T) {
	dec, err := api.NewAACStreamDecoder(api.AACDecoderConfig{Transport: api.AACTransportADTS})
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	// 44.1 kHz mono ADTS, with the reserved ICS bit set in an SCE.
	bad := []byte{0xff, 0xf1, 0x50, 0x40, 0x01, 0x3f, 0xfc, 0, 1}
	good := encodeTestAAC(t, 44100, 1, 8)
	if _, err := dec.DecodeChunk(append(bad, good...)); err == nil || !strings.Contains(err.Error(), "ics_info reserved bit") {
		t.Fatalf("expected a detailed syntax error, got %v", err)
	}
	result, err := dec.Flush()
	if err != nil {
		t.Fatal(err)
	}
	want, err := api.DecodeAAC(good, api.AACDecoderConfig{})
	if err != nil || !bytes.Equal(result.PCM, want) {
		t.Fatalf("lost subsequent audio after corrupt AAC frame: %v", err)
	}
}

func TestAACDecoderDecodeAll(t *testing.T) {
	sampleRates := []uint32{32000, 44100, 48000, 64000, 88200, 96000}
	channelCounts := []uint8{1, 2, 3, 4, 5, 6}
	for _, sampleRate := range sampleRates {
		for _, channels := range channelCounts {
			t.Run(fmt.Sprintf("%dHz_%dch", sampleRate, channels), func(t *testing.T) {
				aacData := encodeTestAAC(t, sampleRate, channels, 12)
				if len(aacData) < 7 {
					t.Fatal("expected an ADTS header")
				}
				if got := (aacData[2]&1)<<2 | aacData[3]>>6; got != channels {
					t.Fatalf("ADTS header reports %d channels, want %d", got, channels)
				}

				config := api.AACDecoderConfig{Transport: api.AACTransportADTS}
				result, err := api.AACDecoderDecodeAll(aacData, config)
				if err != nil {
					t.Fatalf("decode failed: %v", err)
				}
				// The decoder expands mono AAC to stereo PCM.
				wantChannels := max(channels, 2)
				if result.SampleRate != sampleRate || result.Channels != wantChannels {
					t.Fatalf("got %d Hz, %d channels, want %d Hz, %d channels", result.SampleRate, result.Channels, sampleRate, wantChannels)
				}
				if result.Frames == 0 || result.Samples == 0 || len(result.PCM) != int(result.Samples)*int(wantChannels)*2 {
					t.Fatalf("inconsistent decoded audio: %d frames, %d samples per channel, %d PCM bytes", result.Frames, result.Samples, len(result.PCM))
				}
				if !hasAudibleEnergy(result.PCM) {
					t.Fatal("decoded PCM is silent")
				}

				streamed, err := decodeStream(t, aacData, config, 37)
				if err != nil {
					t.Fatalf("stream decode failed: %v", err)
				}
				if !bytes.Equal(streamed.PCM, result.PCM) {
					t.Fatal("streaming and one-shot decode produced different PCM")
				}
				if streamed.Samples != result.Samples {
					t.Fatalf("streaming decode returned %d samples per channel, want %d", streamed.Samples, result.Samples)
				}
				t.Logf("parity %d Hz %d→%d ch %d frames %d samples per channel ADTS=%x PCM=%x",
					result.SampleRate, channels, result.Channels, result.Frames, result.Samples,
					sha256.Sum256(aacData), sha256.Sum256(result.PCM))
			})
		}
	}
}

func TestDecodeFileAACMultichannel(t *testing.T) {
	data := encodeTestAAC(t, 48000, 6, 12)
	dec := api.NewAACDecoder(api.AACDecoderConfig{Transport: api.AACTransportADTS})
	want, err := dec.Decode(data)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "input.aac")
	output := filepath.Join(dir, "output.pcm")
	if err := os.WriteFile(input, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := api.DecodeFile(input, output, api.FormatAAC); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("decoded %d bytes, want %d bytes matching whole-stream AAC decode: %v", len(got), len(want), err)
	}

	if err := os.WriteFile(input, data[:len(data)-1], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := api.DecodeFile(input, output, api.FormatAAC); err == nil {
		t.Fatal("decoding succeeded with a truncated final AAC frame")
	}
	got, err = os.ReadFile(output)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("failed AAC decode replaced the output file: %v", err)
	}
}

func TestAACStreamDecoderDecodeChunk(t *testing.T) {
	const sampleRate, channels = 44100, 2
	aacData := encodeTestAAC(t, sampleRate, channels, 12)

	decoder, err := api.NewAACStreamDecoder(api.AACDecoderConfig{
		SampleRate: sampleRate,
		Channels:   channels,
	})
	if err != nil {
		t.Fatalf("create stream decoder failed: %v", err)
	}
	defer decoder.Close()

	var pcm []byte
	totalFrames := 0
	totalSamples := uint32(0)

	for start := 0; start < len(aacData); {
		end := start + 37
		if end > len(aacData) {
			end = len(aacData)
		}

		chunk, err := decoder.DecodeChunk(aacData[start:end])
		if err != nil {
			t.Fatalf("stream decode failed: %v", err)
		}
		pcm = append(pcm, chunk.PCM...)
		totalFrames += chunk.Frames
		totalSamples += chunk.Samples
		start = end
	}

	flushed, err := decoder.Flush()
	if err != nil {
		t.Fatalf("flush failed: %v", err)
	}
	pcm = append(pcm, flushed.PCM...)
	totalFrames += flushed.Frames
	totalSamples += flushed.Samples

	if totalFrames == 0 {
		t.Fatal("expected decoded frames")
	}
	if totalSamples == 0 {
		t.Fatal("expected decoded samples")
	}
	if len(pcm) != int(totalSamples)*channels*2 {
		t.Fatalf("decoded %d stereo PCM bytes for %d samples per channel", len(pcm), totalSamples)
	}
	if !hasAudibleEnergy(pcm) {
		t.Fatal("decoded pcm is silent")
	}
}

func TestAACStreamDecoderToWriterAndCallback(t *testing.T) {
	aacData := encodeTestAAC(t, 44100, 2, 12)

	decoder, err := api.NewAACStreamDecoder(api.AACDecoderConfig{
		SampleRate: 44100,
		Channels:   2,
	})
	if err != nil {
		t.Fatalf("create stream decoder failed: %v", err)
	}
	defer decoder.Close()

	var writerBuf bytes.Buffer
	var callbackBuf bytes.Buffer

	for start := 0; start < len(aacData); {
		end := start + 53
		if end > len(aacData) {
			end = len(aacData)
		}

		before := writerBuf.Len()
		chunk, err := decoder.DecodeChunkToWriter(aacData[start:end], &writerBuf)
		if err != nil {
			t.Fatalf("writer decode failed: %v", err)
		}
		if written := writerBuf.Len() - before; written != int(chunk.Samples)*int(chunk.Channels)*2 {
			t.Fatalf("wrote %d PCM bytes for %d samples per channel across %d channels", written, chunk.Samples, chunk.Channels)
		}
		start = end
	}

	flushed, err := decoder.FlushFunc(func(pcm []byte, _ uint32, _ uint8) error {
		_, writeErr := callbackBuf.Write(pcm)
		return writeErr
	})
	if err != nil {
		t.Fatalf("flush callback failed: %v", err)
	}

	if writerBuf.Len() == 0 {
		t.Fatal("expected writer output")
	}
	if callbackBuf.Len() != 0 || flushed.Samples != 0 {
		t.Fatal("expected empty callback output from final flush for this input")
	}
}

func TestAACStreamDecoderLOASAndLATM(t *testing.T) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available")
	}

	for _, rate := range []uint32{44100, 48000} {
		for _, channels := range []uint8{1, 2} {
			t.Run(fmt.Sprintf("%dHz_%dch", rate, channels), func(t *testing.T) {
				pcm := make([]byte, 12*1024*int(channels)*2)
				fillTestPCM(pcm, rate, channels, 0)
				loas := runAACFFmpeg(t, ffmpegPath, pcm,
					"-f", "s16le", "-ar", fmt.Sprint(rate), "-ac", fmt.Sprint(channels), "-i", "pipe:0",
					"-c:a", "aac", "-profile:a", "aac_low", "-smc-interval", "3", "-f", "latm", "pipe:1")
				reference := runAACFFmpeg(t, ffmpegPath, loas, "-f", "loas", "-i", "pipe:0", "-f", "s16le", "pipe:1")
				latm, frames := stripLOASHeaders(t, loas)
				wantChannels := max(channels, 2) // Mono is expanded to two PCM channels.
				var expectedPCM []byte
				for _, tc := range []struct {
					name      string
					data      []byte
					transport api.AACTransportFormat
					chunkSize int
				}{
					{name: "loas", data: loas, transport: api.AACTransportLOAS, chunkSize: 113},
					{name: "loas_auto_one_byte", data: loas, transport: api.AACTransportAuto, chunkSize: 1},
					{name: "latm", data: latm, transport: api.AACTransportLATM, chunkSize: 97},
					{name: "latm_one_byte", data: latm, transport: api.AACTransportLATM, chunkSize: 1},
				} {
					t.Run(tc.name, func(t *testing.T) {
						result, err := decodeStream(t, tc.data, api.AACDecoderConfig{Transport: tc.transport}, tc.chunkSize)
						if err != nil {
							t.Fatal(err)
						}
						if result.SampleRate != rate || result.Channels != wantChannels || result.Frames != frames ||
							result.Samples == 0 || int(result.Samples)*int(wantChannels)*2 != len(result.PCM) {
							t.Fatalf("unexpected decode metadata: %d Hz, %d channels, %d frames, %d samples per channel, %d bytes",
								result.SampleRate, result.Channels, result.Frames, result.Samples, len(result.PCM))
						}
						if expectedPCM == nil {
							checkLOASReferencePCM(t, result.PCM, reference, int(channels))
							expectedPCM = result.PCM
						} else if !bytes.Equal(result.PCM, expectedPCM) {
							t.Fatal("LOAS and raw LATM must produce the same PCM regardless of chunk boundaries")
						}
					})
				}

				for _, cut := range []int{1, 3, len(latm) - 1} {
					t.Run(fmt.Sprintf("latm_truncated_at_%d", cut), func(t *testing.T) {
						decoder, err := api.NewAACStreamDecoder(api.AACDecoderConfig{Transport: api.AACTransportLATM})
						if err != nil {
							t.Fatal(err)
						}
						defer decoder.Close()
						result, err := decoder.DecodeChunk(latm[:cut])
						if err != nil {
							t.Fatalf("a partial chunk must wait for more data: %v", err)
						}
						if cut == len(latm)-1 && result.Frames != frames-1 {
							t.Fatalf("decoded %d complete frames, want %d", result.Frames, frames-1)
						}
						if _, err := decoder.Flush(); err == nil || !strings.Contains(err.Error(), "incomplete AAC frame") {
							t.Fatalf("flush with truncated LATM: got %v, want incomplete AAC frame", err)
						}
					})
				}
			})
		}
	}
}

func runAACFFmpeg(t *testing.T, binary string, input []byte, args ...string) []byte {
	t.Helper()
	cmd := exec.Command(binary, append([]string{"-hide_banner", "-v", "error", "-xerror"}, args...)...)
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil || len(output) == 0 {
		t.Fatalf("ffmpeg %v: %d bytes, error %v: %s", args, len(output), err, stderr.String())
	}
	return output
}

func checkLOASReferencePCM(t *testing.T, pcm, reference []byte, channels int) {
	t.Helper()
	if len(reference)%(channels*2) != 0 || len(pcm) != len(reference)*2/channels {
		t.Fatalf("PCM length mismatch: got %d bytes stereo, FFmpeg got %d bytes with %d channels", len(pcm), len(reference), channels)
	}
	for ch := 0; ch < 2; ch++ {
		refChannel := min(ch, channels-1)
		var dot, pcmEnergy, refEnergy float64
		for i := 0; i < len(pcm)/4; i++ {
			actual := float64(int16(binary.LittleEndian.Uint16(pcm[i*4+ch*2:])))
			expected := float64(int16(binary.LittleEndian.Uint16(reference[(i*channels+refChannel)*2:])))
			dot += actual * expected
			pcmEnergy += actual * actual
			refEnergy += expected * expected
		}
		correlation := dot / math.Sqrt(pcmEnergy*refEnergy)
		if !(correlation > 0.999) {
			t.Fatalf("channel %d waveform correlation with FFmpeg = %.6f, want > 0.999", ch+1, correlation)
		}
	}
}

func TestEncodeFilePCMToAAC(t *testing.T) {
	const sampleRate, channels = 48000, 2
	const inputFrames = 40000 // Larger than one transcoder input buffer.
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "input.pcm")
	outputPath := filepath.Join(dir, "output.aac")
	pcm := make([]byte, inputFrames*channels*2)
	fillTestPCM(pcm, sampleRate, channels, 0)
	if err := os.WriteFile(inputPath, pcm, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := api.EncodeFile(inputPath, outputPath, api.FormatAAC, api.PCMConfig{
		SampleRate: sampleRate, Channels: channels, BitDepth: 16,
	}); err != nil {
		t.Fatal(err)
	}
	encoded, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	result, err := api.AACDecoderDecodeAll(encoded, api.AACDecoderConfig{})
	if err != nil {
		t.Fatal(err)
	}
	const frameSamples = 1024
	const expectedFrames = (inputFrames+frameSamples-1)/frameSamples + 1 // Includes AAC priming.
	if result.SampleRate != sampleRate || result.Channels != channels ||
		result.Samples != expectedFrames*frameSamples || len(result.PCM) != int(result.Samples)*channels*2 {
		t.Fatalf("AAC output: %d Hz, %d channels, %d samples per channel; want %d Hz, %d channels, %d samples per channel",
			result.SampleRate, result.Channels, result.Samples, sampleRate, channels, expectedFrames*frameSamples)
	}
	if !hasAudibleEnergy(result.PCM[len(result.PCM)-frameSamples*channels*2:]) {
		t.Fatal("the final AAC frame lost the tail PCM")
	}
}

func TestOpusToAACRoundTrip(t *testing.T) {
	const sampleRate, channels = 48000, 2
	opus, err := api.NewPCMToOpusEncoder(api.PCMToOpusConfig{SampleRate: sampleRate, Channels: channels})
	if err != nil {
		t.Fatalf("initialize Opus encoder: %v", err)
	}
	defer opus.Close()

	pcm := make([]byte, sampleRate/5*channels*2)
	fillTestPCM(pcm, sampleRate, channels, 0)
	packets, err := opus.Encode(pcm)
	if err != nil || len(packets) == 0 {
		t.Fatalf("encode PCM to Opus: %d packets, error %v", len(packets), err)
	}

	transcoder, err := api.NewOpusToAACEncoder(sampleRate, channels)
	if err != nil {
		t.Fatalf("initialize Opus to AAC transcoder: %v", err)
	}
	defer transcoder.Close()
	var aacData []byte
	for i, packet := range packets {
		encoded, err := transcoder.Encode(packet)
		if err != nil {
			t.Fatalf("transcode Opus packet %d: %v", i, err)
		}
		aacData = append(aacData, encoded...)
	}
	flushed, err := transcoder.Flush()
	if err != nil {
		t.Fatalf("flush transcoder: %v", err)
	}
	result, err := api.AACDecoderDecodeAll(append(aacData, flushed...), api.AACDecoderConfig{})
	if err != nil {
		t.Fatalf("decode transcoded AAC: %v", err)
	}
	if result.SampleRate != sampleRate || result.Channels != channels || !hasAudibleEnergy(result.PCM) {
		t.Fatalf("invalid transcoded audio: %d Hz, %d channels, %d PCM bytes", result.SampleRate, result.Channels, len(result.PCM))
	}
}

func encodeTestAAC(t *testing.T, sampleRate uint32, channels uint8, frameCount int) []byte {
	t.Helper()

	enc, err := api.NewPCMToAACEncoder(sampleRate, channels, 16)
	if err != nil {
		t.Fatalf("failed to initialize encoder: %v", err)
	}
	defer enc.Close()

	const samplesPerChannel = 1024
	pcmBytes := make([]byte, samplesPerChannel*int(channels)*2)
	var output []byte
	for frameIdx := 0; frameIdx < frameCount; frameIdx++ {
		fillTestPCM(pcmBytes, sampleRate, channels, frameIdx*samplesPerChannel)
		encoded, err := enc.Encode(pcmBytes)
		if err != nil {
			t.Fatalf("encode failed on frame %d: %v", frameIdx, err)
		}
		output = append(output, encoded...)
	}

	flushed, err := enc.Flush()
	if err != nil {
		t.Fatalf("flush encoder: %v", err)
	}
	return append(output, flushed...)
}

func fillTestPCM(pcm []byte, sampleRate uint32, channels uint8, sampleOffset int) {
	stride := int(channels) * 2
	for base := 0; base < len(pcm); base += stride {
		phase := 2 * math.Pi * 440 * float64(sampleOffset+base/stride) / float64(sampleRate)
		left := int16(math.Round(12000 * math.Sin(phase)))
		binary.LittleEndian.PutUint16(pcm[base:base+2], uint16(left))
		for channel := 1; channel < int(channels); channel++ {
			sample := int16(math.Round(9000 * math.Sin(phase+float64(channel)*math.Pi/2)))
			offset := base + channel*2
			binary.LittleEndian.PutUint16(pcm[offset:offset+2], uint16(sample))
		}
	}
}

func hasAudibleEnergy(pcm []byte) bool {
	for i := 0; i+1 < len(pcm); i += 2 {
		sample := int16(binary.LittleEndian.Uint16(pcm[i : i+2]))
		if sample > 64 || sample < -64 {
			return true
		}
	}
	return false
}

func decodeStream(t *testing.T, input []byte, config api.AACDecoderConfig, chunkSize int) (*api.DecodeResult, error) {
	t.Helper()

	decoder, err := api.NewAACStreamDecoder(config)
	if err != nil {
		return nil, err
	}
	defer decoder.Close()

	var result api.DecodeResult
	for start := 0; start < len(input); {
		end := start + chunkSize
		if end > len(input) {
			end = len(input)
		}
		chunk, err := decoder.DecodeChunk(input[start:end])
		if err != nil {
			return nil, err
		}
		result.PCM = append(result.PCM, chunk.PCM...)
		result.Frames += chunk.Frames
		result.Samples += chunk.Samples
		start = end
	}

	flushed, err := decoder.Flush()
	if err != nil {
		return nil, err
	}
	result.PCM = append(result.PCM, flushed.PCM...)
	result.Frames += flushed.Frames
	result.Samples += flushed.Samples
	result.SampleRate = flushed.SampleRate
	result.Channels = flushed.Channels
	return &result, nil
}

func stripLOASHeaders(t *testing.T, loas []byte) ([]byte, int) {
	t.Helper()
	var latm []byte
	frames := 0
	for offset := 0; offset < len(loas); {
		if len(loas)-offset < 3 || loas[offset] != 0x56 || loas[offset+1]&0xE0 != 0xE0 {
			t.Fatalf("invalid LOAS header at offset %d", offset)
		}
		frameLen := int(loas[offset+1]&0x1F)<<8 | int(loas[offset+2])
		totalLen := offset + 3 + frameLen
		if frameLen == 0 || totalLen > len(loas) {
			t.Fatalf("invalid LOAS frame length %d at offset %d", frameLen, offset)
		}
		latm = append(latm, loas[offset+3:totalLen]...)
		frames++
		offset = totalLen
	}
	return latm, frames
}
