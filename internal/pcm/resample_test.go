package pcm

import (
	"math"
	"slices"
	"testing"
)

func TestDownsamplingFiltersAboveNyquist(t *testing.T) {
	const inputRate = 96000
	const inputFrames = 8192
	rms := func(frequency float64) float64 {
		t.Helper()
		resampler := newResampler(inputRate, 48000, 1)
		for i := range inputFrames {
			sample := int16(12000 * math.Sin(2*math.Pi*frequency*float64(i)/inputRate))
			resampler.samples = append(resampler.samples, sample)
		}
		output := resampler.appendOutput(nil, inputFrames, inputFrames/2, true)
		if len(output) != inputFrames/2 {
			t.Fatalf("downsampled %d frames, want %d", len(output), inputFrames/2)
		}
		// Exclude the finite tone's start and end when measuring attenuation.
		output = output[64 : len(output)-64]
		var energy float64
		for _, sample := range output {
			energy += float64(sample) * float64(sample)
		}
		return math.Sqrt(energy / float64(len(output)))
	}
	if pass, stop := rms(10000), rms(30000); pass < 8000 || stop > 80 {
		t.Fatalf("10/30 kHz RMS = %g/%g, want a preserved passband and at least 40 dB stopband attenuation", pass, stop)
	}
}

func TestMonoWindowsMatchSingleOutputs(t *testing.T) {
	for _, ratio := range []int64{2, 3, 4, 6, 12} {
		const frames = 4099
		samples := make([]int16, frames)
		for i := range samples {
			samples[i] = int16(111*i*i - 31*i)
		}
		convert := func(chunk int) []int16 {
			r := newResampler(8000*ratio, 8000, 1)
			var out []int16
			for start := 0; start < frames; start += chunk {
				end := min(start+chunk, frames)
				r.samples = append(r.samples, samples[start:end]...)
				out = r.appendOutput(out, int64(end), int64(end)/ratio, false)
			}
			return r.appendOutput(out, frames, (frames+ratio/2)/ratio, true)
		}
		want := convert(1)
		for _, step := range []int{23, 97, 960, frames} {
			if got := convert(step); !slices.Equal(got, want) {
				t.Fatalf("ratio=%d chunk=%d: batched PCM differs from single-frame output", ratio, step)
			}
		}
	}
}
