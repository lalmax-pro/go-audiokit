package pcm

import (
	"math"
	"slices"
)

const (
	resamplerRadius = 24
	resamplerPhases = 256
)

// resampler applies the same low-pass filter at the same instant to each
// channel. A centered windowed sinc preserves the input time origin, with a
// small fixed lookahead during streaming and zero extension at both boundaries.
type resampler struct {
	outputRate   int64
	inputRate    int64
	channels     int
	radius       int64
	phases       int64
	kernel       []float64
	samples      []int16
	start        int64
	position     int64
	phase        int64
	outputFrames int64
}

func newResampler(inputRate, outputRate int64, channels int) *resampler {
	// Narrow the low-pass filter and extend its support when downsampling.
	ratio := min(1, float64(outputRate)/float64(inputRate))
	cutoff := 0.94 * ratio
	radius := int64(math.Ceil(resamplerRadius / ratio))
	divisor, remainder := int64(outputRate), inputRate
	for remainder != 0 {
		divisor, remainder = remainder, divisor%remainder
	}
	phases := min(outputRate/divisor, resamplerPhases)
	taps := radius * 2
	kernel := make([]float64, phases*taps)
	for phase := range phases {
		fraction := float64(phase) / float64(phases)
		weights := kernel[phase*taps : (phase+1)*taps]
		sum := 0.0
		for i := range weights {
			distance := float64(int64(i)-radius+1) - fraction
			angle := math.Pi * distance
			// Blackman window centered on the fractional input sample position.
			window := 0.42 + 0.5*math.Cos(angle/float64(radius)) + 0.08*math.Cos(2*angle/float64(radius))
			value := cutoff
			if angle != 0 {
				value = math.Sin(angle*cutoff) / angle
			}
			weights[i] = value * window
			sum += weights[i]
		}
		for i := range weights {
			weights[i] /= sum
		}
	}
	return &resampler{outputRate: outputRate, inputRate: inputRate, channels: channels, radius: radius, phases: phases, kernel: kernel}
}

func (r *resampler) appendOutput(out []int16, inputFrames, outputFrames int64, final bool) []int16 {
	if !final {
		// A full filter window must be available before emitting a sample.
		ready := max(0, inputFrames-r.radius)
		outputFrames = min(outputFrames, (ready*r.outputRate+r.inputRate-1)/r.inputRate)
	}
	out = slices.Grow(out, int(max(0, outputFrames-r.outputFrames))*r.channels)
	taps := 2 * r.radius
	for r.outputFrames < outputFrames {
		first := r.position - r.radius + 1
		// Integer downsampling reuses one phase (e.g. 48 kHz to 8 kHz
		// for G.711). Accumulate four complete mono windows together.
		// Leave both zero-padded edges to the general streaming path.
		if r.phases == 1 && r.channels == 1 && first >= r.start && outputFrames-r.outputFrames >= 4 {
			step := r.inputRate / r.outputRate
			if first+taps+3*step <= inputFrames {
				values := r.samples[first-r.start:]
				a, b, c, d := monoWindows(values, r.kernel, int(step))
				out = append(out, roundPCM16(a), roundPCM16(b), roundPCM16(c), roundPCM16(d))
				r.outputFrames += 4
				r.position += 4 * step
				continue
			}
		}
		begin := max(first, r.start)
		end := min(first+taps, inputFrames)
		phase := r.phase * r.phases / r.outputRate
		weights := r.kernel[phase*taps+begin-first : phase*taps+end-first]
		samples := r.samples[int(begin-r.start)*r.channels : int(end-r.start)*r.channels]
		if r.channels == 1 {
			var sample float64
			for i, weight := range weights {
				sample += float64(samples[i]) * weight
			}
			out = append(out, roundPCM16(sample))
		} else {
			var left, right float64
			for i, weight := range weights {
				left += float64(samples[2*i]) * weight
				right += float64(samples[2*i+1]) * weight
			}
			out = append(out, roundPCM16(left), roundPCM16(right))
		}
		r.outputFrames++
		r.phase += r.inputRate
		r.position += r.phase / r.outputRate
		r.phase %= r.outputRate
	}

	// Retain only history needed by the next filter window across chunks.
	next := max(r.start, min(inputFrames, r.position-r.radius+1))
	r.samples = r.samples[:copy(r.samples, r.samples[int(next-r.start)*r.channels:])]
	r.start = next
	return out
}

func roundPCM16(value float64) int16 {
	return int16(max(-32768, min(32767, math.Round(value))))
}

// Independent sums allow instruction-level parallelism while preserving
// the original tap order and rounding of every output sample.
func monoWindows(x []int16, weights []float64, step int) (a, b, c, d float64) {
	for i, w := range weights {
		a += float64(x[i]) * w
		b += float64(x[i+step]) * w
		c += float64(x[i+2*step]) * w
		d += float64(x[i+3*step]) * w
	}
	return
}
