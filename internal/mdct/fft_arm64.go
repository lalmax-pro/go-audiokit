//go:build !purego

package mdct

func fft(z, roots []complex128) { fftNEON(&z[0], &roots[0], len(z)) }

//go:noescape
func fftNEON(data, roots *complex128, count int)
