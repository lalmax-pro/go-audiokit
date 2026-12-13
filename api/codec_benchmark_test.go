package api_test

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"testing"

	"github.com/lalmax-pro/go-audiokit/api"
	"github.com/lalmax-pro/go-audiokit/decoder"
)

const codecBenchmarkSampleRate = 48000

// BenchmarkCodecs measures one frame on a warm stream. MB/s represents PCM throughput.
// Opus rate suffixes refer to input PCM for encoding and output PCM for decoding.
func BenchmarkCodecs(b *testing.B) {
	for _, tc := range []struct {
		name     string
		channels uint8
	}{
		{name: "Mono", channels: 1},
		{name: "Stereo", channels: 2},
	} {
		for _, sampleRate := range []int{codecBenchmarkSampleRate, 32000, 44100, 96000} {
			benchmarkAACCodecs(b, codecBenchmarkName(tc.name, sampleRate), uint32(sampleRate), tc.channels)
		}
		for _, sampleRate := range []int{codecBenchmarkSampleRate, 16000, 24000} {
			benchmarkOpusCodecs(b, codecBenchmarkName(tc.name, sampleRate), sampleRate, tc.channels)
		}
	}
}

// BenchmarkAACParallelDecode measures aggregate throughput in frames per
// second. Each worker decodes one independent, pre-warmed stereo stream.
func BenchmarkAACParallelDecode(b *testing.B) {
	_, frame := prepareBenchmarkAACEncoder(b, 48000, 2, codecBenchmarkPCM(1024, 1024, 2))
	for _, streams := range []int{1, 8, 32, 64} {
		b.Run(fmt.Sprintf("streams=%d", streams), func(b *testing.B) {
			decoders := make([]*api.AACStreamDecoder, streams)
			for i := range decoders {
				d, err := api.NewAACStreamDecoder(api.AACDecoderConfig{Transport: api.AACTransportADTS})
				if err != nil {
					b.Fatal(err)
				}
				b.Cleanup(func() { d.Close() })
				if _, err := d.DecodeChunk(frame); err != nil {
					b.Fatal(err)
				}
				decoders[i] = d
			}
			b.ReportAllocs()
			b.ResetTimer()
			var wg sync.WaitGroup
			for i, d := range decoders {
				wg.Go(func() {
					for n := i; n < b.N; n += streams {
						result, err := d.DecodeChunk(frame)
						if err != nil || result.Samples != 1024 {
							b.Errorf("stream %d: invalid AAC decode, error: %v", i, err)
							return
						}
					}
				})
			}
			wg.Wait()
			b.StopTimer()
			b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "frames/s")
		})
	}
}

// BenchmarkG711 measures one 20 ms block on a warm stream. The conversion
// cases include stereo downmix and resampling as well as companding.
func BenchmarkG711(b *testing.B) {
	const samples = 160
	for _, law := range []struct {
		name string
		code uint8
	}{
		{"pcma", decoder.ALaw},
		{"pcmu", decoder.MuLaw},
	} {
		for _, input := range []struct {
			name     string
			rate     uint32
			channels uint8
		}{
			{"Encode", 8000, 1},
			{"DownmixResampleEncode", 48000, 2},
		} {
			b.Run(law.name+"/"+input.name, func(b *testing.B) {
				pcm := codecBenchmarkPCM(int(input.rate)/50, 960, input.channels)
				enc, err := api.NewG711EncoderWithConfig(law.name, api.G711EncoderConfig{
					InputSampleRate: input.rate, InputChannels: input.channels,
					OutputSampleRate: 8000, OutputChannels: 1,
				})
				if err != nil {
					b.Fatal(err)
				}
				defer enc.Close()
				// The first block fills the resampler's lookahead.
				if _, err := enc.Encode(pcm); err != nil {
					b.Fatal(err)
				}
				b.SetBytes(int64(len(pcm)))
				b.ReportAllocs()
				for b.Loop() {
					block, err := enc.Encode(pcm)
					if err != nil || len(block) != samples {
						b.Fatalf("G.711 encode returned %d bytes, error: %v", len(block), err)
					}
				}
			})
		}
		b.Run(law.name+"/Decode", func(b *testing.B) {
			block, err := api.EncodeG711(codecBenchmarkPCM(samples, 960, 1), law.name)
			if err != nil {
				b.Fatal(err)
			}
			dec, err := decoder.NewG7xx(decoder.NewInAudioInfoFromParam(law.code, 1, 8000, 16, 0))
			if err != nil {
				b.Fatal(err)
			}
			defer dec.Close()
			if _, err := dec.DecodeToPCM(block); err != nil {
				b.Fatal(err)
			}
			b.SetBytes(samples * 2)
			b.ReportAllocs()
			for b.Loop() {
				pcm, err := dec.DecodeToPCM(block)
				if err != nil || len(pcm) != samples*2 {
					b.Fatalf("G.711 decode returned %d bytes, error: %v", len(pcm), err)
				}
			}
		})
	}
}

func codecBenchmarkName(channels string, sampleRate int) string {
	if sampleRate == codecBenchmarkSampleRate {
		return channels
	}
	return fmt.Sprintf("%s/%dHz", channels, sampleRate)
}

func benchmarkAACCodecs(b *testing.B, name string, sampleRate uint32, channels uint8) {
	b.Run("AACEncode/"+name, func(b *testing.B) {
		pcm := codecBenchmarkPCM(1024, 1024, channels)
		enc, _ := prepareBenchmarkAACEncoder(b, sampleRate, channels, pcm)
		b.ReportAllocs()
		b.SetBytes(int64(len(pcm)))
		for b.Loop() {
			if packet, err := enc.Encode(pcm); err != nil || len(packet) == 0 {
				b.Fatalf("AAC encode returned %d bytes, error: %v", len(packet), err)
			}
		}
	})
	b.Run("AACDecode/"+name, func(b *testing.B) {
		pcm := codecBenchmarkPCM(1024, 1024, channels)
		_, packet := prepareBenchmarkAACEncoder(b, sampleRate, channels, pcm)
		dec, err := api.NewAACStreamDecoder(api.AACDecoderConfig{
			SampleRate: sampleRate,
			Channels:   channels,
			Transport:  api.AACTransportADTS,
		})
		if err != nil {
			b.Fatal(err)
		}
		defer dec.Close()
		if _, err := dec.DecodeChunk(packet); err != nil {
			b.Fatal(err)
		}
		warm, err := dec.DecodeChunk(packet)
		if err != nil || warm == nil || len(warm.PCM) == 0 {
			b.Fatalf("AAC decode warm-up produced no PCM, error: %v", err)
		}
		// The decoder can expand mono AAC to stereo PCM.
		outputBytes := len(warm.PCM)
		b.ReportAllocs()
		b.SetBytes(int64(outputBytes))
		for b.Loop() {
			result, err := dec.DecodeChunk(packet)
			if err != nil {
				b.Fatal(err)
			}
			if len(result.PCM) != outputBytes {
				b.Fatalf("AAC decode returned %d bytes, want %d", len(result.PCM), outputBytes)
			}
		}
	})
}

func benchmarkOpusCodecs(b *testing.B, name string, sampleRate int, channels uint8) {
	b.Run("OpusEncode/"+name, func(b *testing.B) {
		pcm := codecBenchmarkPCM(sampleRate/50, 960, channels)
		enc, _ := prepareBenchmarkOpusEncoder(b, sampleRate, channels, pcm)
		b.ReportAllocs()
		b.SetBytes(int64(len(pcm)))
		for b.Loop() {
			if packets, err := enc.Encode(pcm); err != nil || len(packets) != 1 {
				b.Fatalf("Opus encode returned %d packets, error: %v", len(packets), err)
			}
		}
	})
	b.Run("OpusDecode/"+name, func(b *testing.B) {
		pcm := codecBenchmarkPCM(960, 960, channels)
		outputBytes := sampleRate / 50 * int(channels) * 2
		_, packet := prepareBenchmarkOpusEncoder(b, codecBenchmarkSampleRate, channels, pcm)
		dec, err := api.NewOpusDecoder(sampleRate, int(channels))
		if err != nil {
			b.Fatal(err)
		}
		if _, err := dec.Decode(packet); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.SetBytes(int64(outputBytes))
		for b.Loop() {
			decoded, err := dec.Decode(packet)
			if err != nil || len(decoded) != outputBytes {
				b.Fatalf("Opus decode returned %d bytes, want %d, error: %v", len(decoded), outputBytes, err)
			}
		}
	})
}

func codecBenchmarkPCM(samples, referenceSamples int, channels uint8) []byte {
	pcm := make([]byte, samples*int(channels)*2)
	scale := float64(referenceSamples) / float64(samples)
	for i := range samples {
		for channel := range int(channels) {
			// Both tones complete a whole number of periods in each frame.
			frequency := float64(750 * (channel + 1))
			phase := 2 * math.Pi * frequency * float64(i) / codecBenchmarkSampleRate * scale
			sample := int16(12000 * math.Sin(phase))
			binary.LittleEndian.PutUint16(pcm[(i*int(channels)+channel)*2:], uint16(sample))
		}
	}
	return pcm
}

func prepareBenchmarkAACEncoder(b *testing.B, sampleRate uint32, channels uint8, pcm []byte) (*api.UniversalAACEncoder, []byte) {
	b.Helper()
	enc, err := api.NewPCMToAACEncoder(sampleRate, channels, 16)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { enc.Close() })
	var packet []byte
	for range 8 {
		packet, err = enc.Encode(pcm)
		if err != nil {
			b.Fatal(err)
		}
	}
	if len(packet) == 0 {
		b.Fatal("AAC encoder returned no packet after warm-up")
	}
	return enc, packet
}

func prepareBenchmarkOpusEncoder(b *testing.B, sampleRate int, channels uint8, pcm []byte) (*api.PCMToOpusEncoder, []byte) {
	b.Helper()
	enc, err := api.NewPCMToOpusEncoder(api.PCMToOpusConfig{
		InputSampleRate: uint32(sampleRate),
		SampleRate:      codecBenchmarkSampleRate,
		Channels:        channels,
		BitDepth:        16,
		Bitrate:         int(channels) * 64000,
	})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { enc.Close() })
	warmupFrames := 1
	if sampleRate != codecBenchmarkSampleRate {
		warmupFrames = 8 // Let the resampler fill its internal buffer.
	}
	var packets [][]byte
	for range warmupFrames {
		packets, err = enc.Encode(pcm)
		if err != nil {
			b.Fatal(err)
		}
	}
	if len(packets) != 1 || len(packets[0]) == 0 {
		b.Fatalf("Opus warm-up returned %d packets", len(packets))
	}
	return enc, packets[0]
}
