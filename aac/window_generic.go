//go:build purego || (!arm64 && !amd64)

package aac

func foldWindow(dst, previous, current, win *[FrameLen]float64) {
	foldScalar(dst, previous, current, win)
}
