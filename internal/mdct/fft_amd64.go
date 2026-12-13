//go:build !purego

package mdct

import "golang.org/x/sys/cpu"

func fft(z, roots []complex128) {
	if cpu.X86.HasAVX2 {
		fftAVX2(&z[0], &roots[0], len(z))
	} else {
		fftSSE2(&z[0], &roots[0], len(z))
	}
}

//go:noescape
func fftSSE2(data, roots *complex128, count int)

//go:noescape
func fftAVX2(data, roots *complex128, count int)
