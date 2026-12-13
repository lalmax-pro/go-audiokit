package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/lalmax-pro/go-audiokit/aac"
	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/thesyncim/gopus/container/ogg"
)

func TestDemoCLIAudioConversions(t *testing.T) {
	const sampleRate, channels = 44100, 2
	dir := t.TempDir()
	source := filepath.Join(dir, "input.raw")
	if err := os.WriteFile(source, makeTonePCM(sampleRate, channels, sampleRate), 0o600); err != nil {
		t.Fatal(err)
	}

	// The default PCM settings are 44.1 kHz stereo.
	runDemoCLI(t, "-format", "pcm", "-input", source, "-outformat", "aac")
	aacPath := filepath.Join(dir, "from-aac.aac")
	if err := os.Rename(filepath.Join(dir, "input.aac"), aacPath); err != nil {
		t.Fatal(err)
	}
	checkDemoAAC(t, aacPath, sampleRate, channels)

	runDemoCLI(t, "-format", "pcm", "-input", source, "-outformat", "opus")
	opusPath := filepath.Join(dir, "from-opus.ogg")
	if err := os.Rename(filepath.Join(dir, "input.ogg"), opusPath); err != nil {
		t.Fatal(err)
	}
	checkDemoOpus(t, opusPath, channels, 48000)

	runDemoCLI(t, "-format", "aac", "-input", aacPath, "-outformat", "pcm")
	aacPCM := readDemoFile(t, filepath.Join(dir, "from-aac.pcm"))
	assertDemoTone(t, aacPCM, sampleRate, channels, sampleRate, 2048)

	runDemoCLI(t, "-format", "opus", "-input", opusPath, "-outformat", "pcm")
	assertDemoTone(t, readDemoFile(t, filepath.Join(dir, "from-opus.pcm")), 48000, channels, 48000, 0)

	runDemoCLI(t, "-format", "aac", "-input", aacPath, "-outformat", "opus")
	// AAC can include padding. The Ogg output preserves the decoded AAC duration.
	aacFrames := len(aacPCM) / (2 * channels)
	opusFrames := (aacFrames*48000 + sampleRate/2) / sampleRate
	checkDemoOpus(t, filepath.Join(dir, "from-aac.ogg"), channels, opusFrames)

	runDemoCLI(t, "-format", "opus", "-input", opusPath, "-outformat", "aac")
	checkDemoAAC(t, filepath.Join(dir, "from-opus.aac"), 48000, channels)
}

func TestDemoCLIExplicitPCMFormat(t *testing.T) {
	const sampleRate, channels = 8000, 1
	dir := t.TempDir()
	source := filepath.Join(dir, "input.raw")
	if err := os.WriteFile(source, makeTonePCM(sampleRate, channels, sampleRate), 0o600); err != nil {
		t.Fatal(err)
	}

	args := []string{"-format", "pcm", "-input", source, "-samplerate", strconv.Itoa(sampleRate), "-channels", strconv.Itoa(channels)}
	runDemoCLI(t, append(args, "-outformat", "aac")...)
	data := readDemoFile(t, filepath.Join(dir, "input.aac"))
	if len(data) < 7 || data[0] != 0xff || data[1]&0xf0 != 0xf0 {
		t.Fatal("expected an AAC ADTS header")
	}
	gotRate := aac.SampleRate(int(data[2] >> 2 & 0x0f))
	gotChannels := (data[2]&1)<<2 | data[3]>>6
	if gotRate != sampleRate || gotChannels != channels {
		t.Fatalf("AAC contains %d Hz, %d channels, want %d Hz, %d channel", gotRate, gotChannels, sampleRate, channels)
	}

	runDemoCLI(t, append(args, "-outformat", "opus")...)
	checkDemoOpus(t, filepath.Join(dir, "input.ogg"), channels, 48000)
}

func TestDemoCLIFLAC24Bit(t *testing.T) {
	const sampleRate, channels = 44100, 2
	pcm16 := makeTonePCM(sampleRate, channels, sampleRate)
	pcm24 := make([]byte, len(pcm16)/2*3)
	for i := range len(pcm16) / 2 {
		pcm24[i*3+1], pcm24[i*3+2] = pcm16[i*2], pcm16[i*2+1]
	}
	base := filepath.Join(t.TempDir(), "tone")
	if err := os.WriteFile(base+".raw", pcm24, 0o600); err != nil {
		t.Fatal(err)
	}
	runDemoCLI(t, "-format", "pcm", "-input", base+".raw", "-bitdepth", "24", "-outformat", "flac")
	runDemoCLI(t, "-format", "flac", "-input", base+".flac")
	if got := readDemoFile(t, base+".pcm"); !bytes.Equal(got, pcm24) {
		t.Fatal("FLAC decode changed the 24-bit PCM")
	}
	runDemoCLI(t, "-format", "flac", "-input", base+".flac", "-outformat", "aac")
	checkDemoAAC(t, base+".aac", sampleRate, channels)
	runDemoCLI(t, "-format", "flac", "-input", base+".flac", "-outformat", "opus")
	checkDemoOpus(t, base+".ogg", channels, 48000)
	runDemoCLI(t, "-format", "pcm", "-input", base+".raw", "-bitdepth", "24", "-output", base+"-from-raw.aac")
	checkDemoAAC(t, base+"-from-raw.aac", sampleRate, channels)
}

func TestDemoCLIOpusExactSampleCount(t *testing.T) {
	const channels = 2
	for _, tc := range []struct {
		name        string
		sampleRate  int
		inputFrames int
		wantFrames  int
	}{
		{name: "native", sampleRate: 48000, inputFrames: 961, wantFrames: 961},
		{name: "resampled", sampleRate: 44100, inputFrames: 883, wantFrames: 961},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "input.raw")
			if err := os.WriteFile(source, makeTonePCM(tc.sampleRate, channels, tc.inputFrames), 0o600); err != nil {
				t.Fatal(err)
			}

			runDemoCLI(t, "-format", "pcm", "-input", source, "-samplerate", strconv.Itoa(tc.sampleRate), "-channels", "2", "-outformat", "opus")
			runDemoCLI(t, "-format", "opus", "-input", filepath.Join(dir, "input.ogg"), "-outformat", "pcm")
			pcm := readDemoFile(t, filepath.Join(dir, "input.pcm"))
			if wantBytes := tc.wantFrames * channels * 2; len(pcm) != wantBytes {
				t.Fatalf("decoded %d bytes, want %d (%d frames)", len(pcm), wantBytes, tc.wantFrames)
			}
		})
	}
}

func TestDemoCLIOpusToAACWithLargeFinalPage(t *testing.T) {
	const sampleRate, channels = 48000, 2
	var source bytes.Buffer
	enc, err := api.NewOggOpusWriter(&source, sampleRate, channels)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.WritePCM(makeTonePCM(sampleRate, channels, sampleRate)); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := ogg.NewReader(&source)
	if err != nil {
		t.Fatal(err)
	}

	var grouped bytes.Buffer
	writer, err := ogg.NewWriterWithConfig(&grouped, ogg.WriterConfig{
		SampleRate: sampleRate, Channels: channels, PreSkip: reader.Header.PreSkip,
	})
	if err != nil {
		t.Fatal(err)
	}
	page := ogg.Page{
		HeaderType: ogg.PageFlagEOS, SerialNumber: writer.Serial(), PageSequence: writer.PageCount(),
	}
	for {
		packet, granule, err := reader.ReadPacket()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		page.GranulePos = granule
		page.Segments = append(page.Segments, ogg.BuildSegmentTable(len(packet))...)
		page.Payload = append(page.Payload, packet...)
	}
	grouped.Write(page.Encode())
	input := filepath.Join(t.TempDir(), "grouped.ogg")
	if err := os.WriteFile(input, grouped.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	runDemoCLI(t, "-format", "opus", "-input", input, "-outformat", "aac")
	checkDemoAAC(t, filepath.Join(filepath.Dir(input), "grouped.aac"), sampleRate, channels)
}

func checkDemoAAC(t *testing.T, path string, sampleRate, channels int) {
	t.Helper()
	result, err := api.AACDecoderDecodeAll(readDemoFile(t, path), api.AACDecoderConfig{})
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if int(result.SampleRate) != sampleRate || int(result.Channels) != channels {
		t.Fatalf("AAC contains %d Hz, %d channels, want %d Hz, %d channels", result.SampleRate, result.Channels, sampleRate, channels)
	}
	assertDemoTone(t, result.PCM, sampleRate, channels, sampleRate, 2048)
}

func checkDemoOpus(t *testing.T, path string, channels, expectedFrames int) {
	t.Helper()
	const sampleRate = 48000
	pcmPath := path + ".decoded.pcm"
	result, err := api.TranscodeFileWithInfo(path, pcmPath, api.FormatOggOpus, api.FormatPCM, api.FileConfig{})
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if result.SampleRate != sampleRate || int(result.Channels) != channels {
		t.Fatalf("Opus contains %d Hz, %d channels, want %d Hz, %d channels", result.SampleRate, result.Channels, sampleRate, channels)
	}
	assertDemoTone(t, readDemoFile(t, pcmPath), sampleRate, channels, expectedFrames, 0)
}

func assertDemoTone(t *testing.T, pcm []byte, sampleRate, channels, expectedFrames, tolerance int) {
	t.Helper()
	stride := channels * 2
	frames := len(pcm) / stride
	if len(pcm)%stride != 0 || frames < expectedFrames-tolerance || frames > expectedFrames+tolerance {
		t.Fatalf("unexpected PCM duration: %d frames for %d Hz, %d channels, want %d ± %d", frames, sampleRate, channels, expectedFrames, tolerance)
	}
	// Compare the middle half to a phase-independent 440 Hz reference.
	start, end := frames/4, frames*3/4
	for ch := 0; ch < channels; ch++ {
		var power, sine, cosine float64
		for i := start; i < end; i++ {
			sample := float64(int16(binary.LittleEndian.Uint16(pcm[i*stride+ch*2:])))
			phase := 2 * math.Pi * 440 * float64(i) / float64(sampleRate)
			power += sample * sample
			sine += sample * math.Sin(phase)
			cosine += sample * math.Cos(phase)
		}
		if power < 500*500*float64(end-start) {
			t.Fatalf("channel %d has too little signal", ch+1)
		}
		if fraction := 2 * (sine*sine + cosine*cosine) / (power * float64(end-start)); fraction < 0.7 {
			t.Fatalf("channel %d has only %.2f of its energy near 440 Hz", ch+1, fraction)
		}
	}
}

func readDemoFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func runDemoCLI(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestDemoCLISubprocess$", "--"}, args...)...)
	cmd.Env = append(cmd.Environ(), "GO_AUDIOKIT_TEST_CLI=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("demo %v: %v\n%s", args, err, output)
	}
}

func TestDemoCLISubprocess(t *testing.T) {
	if os.Getenv("GO_AUDIOKIT_TEST_CLI") != "1" {
		return
	}
	os.Args = append(os.Args[:1], flag.Args()...)
	main()
}

func TestCLIHelp(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, "go-audiokit -input"},
		{[]string{"compare-aac", "--help"}, "go-audiokit compare-aac"},
	} {
		var out bytes.Buffer
		if err := execute(tc.args, &out); err != flag.ErrHelp {
			t.Fatalf("%v returned %v, want flag.ErrHelp", tc.args, err)
		}
		if !bytes.Contains(out.Bytes(), []byte(tc.want)) {
			t.Errorf("%v help does not contain %q: %s", tc.args, tc.want, out.String())
		}
	}
}

func TestConversionArguments(t *testing.T) {
	for _, tc := range []struct {
		args           []string
		rate, channels int
	}{
		{nil, 8000, 1},
		{[]string{"-format", "PCM"}, 44100, 2},
		{[]string{"-channels", "1", "-format", "pcm"}, 44100, 1},
		{[]string{"-format", "pcm", "-samplerate", "8000"}, 8000, 2},
	} {
		opts, err := parseConversion(append([]string{"-input", "source"}, tc.args...), io.Discard)
		if err != nil || opts.sampleRate != tc.rate || opts.channels != tc.channels {
			t.Fatalf("args %v got %+v, %v", tc.args, opts, err)
		}
	}
	for _, args := range [][]string{nil, {"-input", "x", "-channels", "0"}, {"-input", "x", "-samplerate", "-1"}, {"-input", "x", "extra"}} {
		if _, err := parseConversion(args, io.Discard); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
