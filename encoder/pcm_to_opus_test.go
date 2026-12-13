package encoder

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/thesyncim/gopus"
)

func TestPCMToOpusEncoderEncodesDecodablePacket(t *testing.T) {
	enc, err := NewPCMToOpusEncoder(PCMToOpusConfig{
		InputSampleRate: 48000,
		InputChannels:   1,
		SampleRate:      48000,
		Channels:        1,
		BitDepth:        16,
		Bitrate:         32000,
		Complexity:      5,
	})
	if err != nil {
		t.Fatalf("NewPCMToOpusEncoder failed: %v", err)
	}
	defer enc.Close()

	pcm := makeSinePCM16LE(960, 1, 48000, 440)
	packets, err := enc.Encode(pcm)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	if len(packets) != 1 {
		t.Fatalf("packet count = %d, want 1", len(packets))
	}
	if len(packets[0]) == 0 {
		t.Fatal("encoded packet is empty")
	}

	dec, err := gopus.NewDecoder(gopus.DefaultDecoderConfig(48000, 1))
	if err != nil {
		t.Fatalf("NewDecoder failed: %v", err)
	}
	out := make([]int16, 960)
	n, err := dec.DecodeInt16(packets[0], out)
	if err != nil {
		t.Fatalf("DecodeInt16 failed: %v", err)
	}
	if n != 960 {
		t.Fatalf("decoded samples = %d, want 960", n)
	}
	if !hasPCM16Energy(out[:n]) {
		t.Fatal("decoded PCM has no audible energy")
	}
}

func TestPCMToOpusEncoderResamplesInput(t *testing.T) {
	enc, err := NewPCMToOpusEncoder(PCMToOpusConfig{
		InputSampleRate: 16000,
		InputChannels:   1,
		SampleRate:      48000,
		Channels:        1,
		BitDepth:        16,
	})
	if err != nil {
		t.Fatalf("NewPCMToOpusEncoder failed: %v", err)
	}
	defer enc.Close()

	pcm := makeSinePCM16LE(320, 1, 16000, 440)
	packets, err := enc.Encode(pcm)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	flushed, err := enc.Flush()
	if err != nil {
		t.Fatalf("Flush failed: %v", err)
	}
	packets = append(packets, flushed...)
	if len(packets) == 0 {
		t.Fatal("expected at least one encoded packet")
	}
}

func TestPCMToOpusResamplingPreservesStereo(t *testing.T) {
	const inputRate = 44100
	const inputFrames = 4411
	pcm := makeSinePCM16LE(inputFrames, 2, inputRate, 997)
	for i := range inputFrames {
		binary.LittleEndian.PutUint16(pcm[4*i+2:], 0)
	}

	enc, err := NewPCMToOpusEncoder(PCMToOpusConfig{
		InputSampleRate: inputRate,
		Channels:        2,
		Bitrate:         128000,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	packets, err := enc.Encode(pcm)
	if err != nil {
		t.Fatal(err)
	}
	tail, err := enc.FlushWithLookahead()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := enc.OutputSamples(), uint64(4801); got != want {
		t.Fatalf("valid output frames = %d, want %d", got, want)
	}
	decoded := decodeOpusTestPackets(t, append(packets, tail...), 2)
	first := enc.Lookahead() * 2
	valid := decoded[first : first+int(enc.OutputSamples())*2]
	var left, right float64
	for i := 0; i < len(valid); i += 2 {
		left += float64(valid[i]) * float64(valid[i])
		right += float64(valid[i+1]) * float64(valid[i+1])
	}
	if left/float64(len(valid)/2) < 5000*5000 || right > left/100000 {
		t.Fatalf("left/right energy = %g/%g, want a strong signal and at least 50 dB channel isolation", left, right)
	}
}

func TestPCMToOpusResamplingPreservesShortInput(t *testing.T) {
	const inputRate = 8000
	pcm := makeSinePCM16LE(80, 1, inputRate, 500)
	enc, err := NewPCMToOpusEncoder(PCMToOpusConfig{InputSampleRate: inputRate})
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	packets, err := enc.Encode(pcm)
	if err != nil {
		t.Fatal(err)
	}
	tail, err := enc.FlushWithLookahead()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := enc.OutputSamples(), uint64(480); got != want {
		t.Fatalf("valid output frames = %d, want %d", got, want)
	}
	decoded := decodeOpusTestPackets(t, append(packets, tail...), 1)
	first := enc.Lookahead()
	var product, referenceEnergy, actualEnergy float64
	for i, value := range decoded[first : first+480] {
		reference := math.Sin(2 * math.Pi * 500 * float64(i) / 48000)
		product += float64(value) * reference
		referenceEnergy += reference * reference
		actualEnergy += float64(value) * float64(value)
	}
	if actualEnergy < 480*5000*5000 || product/math.Sqrt(referenceEnergy*actualEnergy) < 0.97 {
		t.Fatalf("short-input energy = %g, correlation = %g", actualEnergy, product/math.Sqrt(referenceEnergy*actualEnergy))
	}
}

func TestPCMToOpusEncoderPreservesPCMFragments(t *testing.T) {
	const inputRate = 16000
	pcm := makeSinePCM16LE(641, 2, inputRate, 500)
	encode := func(chunkSize int) [][]byte {
		t.Helper()
		enc, err := NewPCMToOpusEncoder(PCMToOpusConfig{InputSampleRate: inputRate, Channels: 2})
		if err != nil {
			t.Fatal(err)
		}
		defer enc.Close()
		var packets [][]byte
		for start := 0; start < len(pcm); start += chunkSize {
			out, err := enc.Encode(pcm[start:min(start+chunkSize, len(pcm))])
			if err != nil {
				t.Fatal(err)
			}
			packets = append(packets, out...)
		}
		out, err := enc.Flush()
		if err != nil {
			t.Fatal(err)
		}
		return append(packets, out...)
	}
	whole, fragmented := encode(len(pcm)), encode(53)
	if len(whole) != 3 || len(fragmented) != len(whole) {
		t.Fatalf("whole/fragmented packet counts = %d/%d, want 3/3", len(whole), len(fragmented))
	}
	for i, packet := range whole {
		if !bytes.Equal(packet, fragmented[i]) {
			t.Fatalf("packet %d changed with fragmented PCM", i)
		}
	}
}

func TestPCMToOpusLookaheadFlush(t *testing.T) {
	enc, err := NewPCMToOpusEncoder(PCMToOpusConfig{Channels: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	pcm := makeSinePCM16LE(960, 2, 48000, 440)
	got, err := enc.Encode(pcm[:len(pcm)-1])
	if err != nil || len(got) != 0 {
		t.Fatalf("partial encode returned %d packets, error %v", len(got), err)
	}
	if _, err := enc.FlushWithLookahead(); err == nil {
		t.Fatal("flush accepted an incomplete PCM sample frame")
	}
	got, err = enc.Encode(pcm[len(pcm)-1:])
	if err != nil || len(got) != 1 {
		t.Fatalf("complete encode returned %d packets, error %v", len(got), err)
	}
	got, err = enc.FlushWithLookahead()
	if err != nil || len(got) != 1 || enc.Lookahead() != 120 || enc.OutputSamples() != 960 {
		t.Fatalf("flush returned %d packets, error %v, lookahead %d, samples %d", len(got), err, enc.Lookahead(), enc.OutputSamples())
	}
	got, err = enc.FlushWithLookahead()
	if err != nil || len(got) != 0 {
		t.Fatalf("second flush returned %d packets, error %v", len(got), err)
	}
}

func decodeOpusTestPackets(t *testing.T, packets [][]byte, channels int) []int16 {
	t.Helper()
	dec, err := gopus.NewDecoder(gopus.DefaultDecoderConfig(48000, channels))
	if err != nil {
		t.Fatal(err)
	}
	packetPCM := make([]int16, 960*channels)
	var pcm []int16
	for _, packet := range packets {
		n, err := dec.DecodeInt16(packet, packetPCM)
		if err != nil || n != 960 {
			t.Fatalf("decoded %d frames, error %v", n, err)
		}
		pcm = append(pcm, packetPCM...)
	}
	return pcm
}

func makeSinePCM16LE(samplesPerChannel, channels, sampleRate int, hz float64) []byte {
	out := make([]byte, samplesPerChannel*channels*2)
	for i := 0; i < samplesPerChannel; i++ {
		sample := int16(math.Sin(2*math.Pi*hz*float64(i)/float64(sampleRate)) * 12000)
		for ch := 0; ch < channels; ch++ {
			binary.LittleEndian.PutUint16(out[(i*channels+ch)*2:], uint16(sample))
		}
	}
	return out
}

func hasPCM16Energy(samples []int16) bool {
	for _, sample := range samples {
		if sample > 64 || sample < -64 {
			return true
		}
	}
	return false
}
