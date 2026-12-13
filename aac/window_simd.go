//go:build (amd64 || arm64) && !purego

package aac

//go:noescape
func foldWindow(dst, previous, current, win *[FrameLen]float64)
