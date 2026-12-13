//go:build !purego

package mdct

import (
	"testing"

	"golang.org/x/sys/cpu"
)

func TestSSE2(t *testing.T) {
	checkButterflies(t, func(z, w []complex128) { fftSSE2(&z[0], &w[0], len(z)) })
}

func TestAVX2(t *testing.T) {
	if !cpu.X86.HasAVX2 {
		t.Skip("AVX2 unavailable")
	}
	checkButterflies(t, func(z, w []complex128) { fftAVX2(&z[0], &w[0], len(z)) })
}
