package api_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"

	"github.com/lalmax-pro/go-audiokit/api"
)

func TestWAVAndALACPreserve24BitPCM(t *testing.T) {
	const samples = 4801
	config := api.PCMConfig{SampleRate: 44100, Channels: 2, BitDepth: 24}
	pcm := make([]byte, samples*2*3)
	for i := range pcm {
		pcm[i] = byte(i*41 ^ i/911)
	}
	dir := t.TempDir()
	wav := filepath.Join(dir, "test.wav")
	out, err := os.Create(wav)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.PCMToWAV(out, iotest.OneByteReader(bytes.NewReader(pcm)), config); err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}

	alac := filepath.Join(dir, "test.m4a")
	if err := api.TranscodeFile(wav, alac, api.FormatWAV, api.FormatALAC, api.FileConfig{}); err != nil {
		t.Fatal(err)
	}
	compressed, err := os.ReadFile(alac)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := api.NewALACDecoder(bytes.NewReader(compressed), int64(len(compressed)))
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	info := api.PCMInfo{SampleRate: 44100, Channels: 2, BitDepth: 24, TotalSamples: samples}
	if got := dec.Info(); got != info {
		t.Fatalf("ALAC info = %+v, want %+v", got, info)
	}
	decoded, err := io.ReadAll(dec)
	if err != nil || !bytes.Equal(decoded, pcm) {
		t.Fatalf("PCM → WAV → ALAC → PCM changed data: %d bytes, error %v", len(decoded), err)
	}
}

func TestDecodeFileMP3AndContainerMismatch(t *testing.T) {
	samples := filepath.Join("..", "testdata", "audio")
	input := filepath.Join(samples, "voice-44k.mp3")
	dst := filepath.Join(t.TempDir(), "audio.pcm")
	if err := api.DecodeFile(input, dst, api.FormatMP3); err != nil {
		t.Fatal(err)
	}
	decoded, err := os.ReadFile(dst)
	if err != nil || len(decoded) == 0 {
		t.Fatalf("MP3 decode: %d bytes, error %v", len(decoded), err)
	}
	mp3, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	var streamed bytes.Buffer
	info, err := api.MP3ToPCM(&streamed, iotest.OneByteReader(bytes.NewReader(mp3)))
	if err != nil || info.SampleRate != 44100 || info.Channels != 2 || info.BitDepth != 16 ||
		!bytes.Equal(decoded, streamed.Bytes()) {
		t.Fatalf("unexpected MP3 stream result: %+v, error %v", info, err)
	}
	if err := api.TranscodeFile(filepath.Join(samples, "voice-48k.opus.ogg"), dst,
		api.FormatOggVorbis, api.FormatPCM, api.FileConfig{}); err == nil {
		t.Fatal("Opus should be rejected as Vorbis input")
	}
	retained, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(retained, decoded) {
		t.Fatalf("failed conversion replaced existing output: %v", err)
	}
}

func TestOggVorbisStreamPreservesSampleCount(t *testing.T) {
	const samples = 4801
	pcm := make([]byte, samples*2)
	for i := range pcm {
		pcm[i] = byte(i * 19)
	}
	var encoded bytes.Buffer
	if err := api.PCMToOggVorbis(&encoded, iotest.OneByteReader(bytes.NewReader(pcm)),
		api.PCMConfig{SampleRate: 48000, Channels: 1}); err != nil {
		t.Fatal(err)
	}
	dec, err := api.NewOggVorbisDecoder(bytes.NewReader(encoded.Bytes()), int64(encoded.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	info := dec.Info()
	if info.SampleRate != 48000 || info.Channels != 1 || info.BitDepth != 16 {
		t.Fatalf("wrong Vorbis info: %+v", info)
	}
	n, err := io.Copy(io.Discard, dec)
	if err != nil || n != int64(len(pcm)) {
		t.Fatalf("Vorbis decoded %d bytes, want %d, error %v", n, len(pcm), err)
	}
}
