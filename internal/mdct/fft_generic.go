//go:build purego || (!arm64 && !amd64)

package mdct

func fft(z, roots []complex128) { fftScalar(z, roots) }
