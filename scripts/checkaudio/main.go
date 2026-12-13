// Command checkaudio checks decoded speech and channel probes from
// verify-audio-examples.sh. All measurements use signed 16-bit PCM at 8 kHz.
package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 4 {
		log.Fatal("usage: checkaudio REFERENCE.s16le|tones CHANNELS DECODED.s16le")
	}
	channels, err := strconv.Atoi(os.Args[2])
	if err != nil || channels < 1 || channels > 6 {
		log.Fatal("expected 1-6 channels")
	}
	audio := readPCM(os.Args[3], channels)
	if os.Args[1] == "tones" {
		if channels < 2 {
			log.Fatal("expected at least two channels")
		}
		freq := []float64{440, 970, 550, 810, 660, 770}
		if channels == 6 {
			freq[3] = 80
		}
		for i, samples := range audio {
			checkTone(samples, i, freq[:channels])
		}
		return
	}
	ref := readPCM(os.Args[1], 1)[0]
	for i, samples := range audio {
		delay, corr, gain := match(ref, samples)
		// The recording ends in quiet room tone. A loud quantization error
		// here can be inaudible in the global correlation score.
		quietStart := len(ref) + delay - 410
		quietEnd := min(len(samples), quietStart+400)
		if quietStart < 0 || quietEnd <= quietStart {
			log.Fatal("missing quiet tail")
		}
		var energy float64
		for _, v := range samples[quietStart:quietEnd] {
			energy += v * v
		}
		quietDB := 10 * math.Log10(energy/float64(quietEnd-quietStart)/(32768*32768))
		fmt.Printf("channel=%d samples=%d delay=%d correlation=%.5f gain_dB=%.2f tail_dBFS=%.2f\n", i+1, len(samples), delay, corr, gain, quietDB)
		if quietDB > -60 {
			log.Fatalf("excessive noise on channel %d", i+1)
		}
		if !(corr >= 0.95 && math.Abs(gain) < 5 && len(samples) >= len(ref)+delay-160 && len(samples) <= len(ref)+delay+1100) {
			log.Fatalf("speech does not match reference on channel %d", i+1)
		}
	}
}

func readPCM(path string, channels int) [][]float64 {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	if len(data) == 0 || len(data)%(2*channels) != 0 {
		log.Fatal("empty or incomplete PCM")
	}
	result := make([][]float64, channels)
	for i := 0; i < len(data); i += 2 {
		ch := i / 2 % channels
		s := int16(binary.LittleEndian.Uint16(data[i:]))
		result[ch] = append(result[ch], float64(s))
	}
	return result
}

// Align up to one 8 kHz AAC frame plus decoder latency. Use full-stream
// energies so dropping the edges or adding noise outside the match costs score.
func match(ref, samples []float64) (delay int, correlation, gain float64) {
	var a, b, best float64
	for _, s := range ref {
		a += s * s
	}
	for _, s := range samples {
		b += s * s
	}
	for lag := -160; lag <= 1280; lag++ {
		var cross float64
		end := min(len(ref), len(samples)-lag)
		for i := max(-lag, 0); i < end; i++ {
			cross += samples[i+lag] * ref[i]
		}
		if cross > best {
			best, delay = cross, lag
		}
	}
	return delay, best / math.Sqrt(a*b), 10 * math.Log10(b/a)
}

// Inspect every 100 ms inside a three-second channel probe. Whole cycles
// per window let us measure tone power independently of codec delay.
func checkTone(samples []float64, channel int, freq []float64) {
	if len(samples) < 23990 || len(samples) > 25100 {
		log.Fatalf("unexpected probe duration, %d samples", len(samples))
	}
	minLevel, minIsolation := math.Inf(1), math.Inf(1)
	for start := 800; start < 23200; start += 800 {
		var power [6]float64
		frame := samples[start : start+800]
		for j, hz := range freq {
			var re, im float64
			for k, s := range frame {
				sin, cos := math.Sincos(2 * math.Pi * hz * float64(k) / 8000)
				re += s * cos
				im += s * sin
			}
			power[j] = math.Hypot(re, im) / 400
		}
		level := 20 * math.Log10(power[channel]/32768)
		var leakage float64
		for i, p := range power {
			if i != channel {
				leakage = max(leakage, p)
			}
		}
		isolation := 20 * math.Log10(power[channel]/leakage)
		if !(level > -18 && level < -7 && isolation > 20) {
			log.Fatalf("channel %d at %.2f s, level %.1f dBFS, separation %.1f dB", channel+1, float64(start)/8000, level, isolation)
		}
		minLevel, minIsolation = min(minLevel, level), min(minIsolation, isolation)
	}
	fmt.Printf("channel=%d tone=%.0f min_dBFS=%.2f separation_dB=%.2f\n", channel+1, freq[channel], minLevel, minIsolation)
}
