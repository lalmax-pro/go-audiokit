package aac

// foldScalar combines the sine window and MDCT folding. Keep the window
// products rounded separately, as in a materialized 2*FrameLen block.
func foldScalar(dst, previous, current, win *[FrameLen]float64) {
	const h = FrameLen / 2
	for i := range h {
		j := FrameLen - 1 - i
		dst[i] = -float64(current[h-1-i]*win[h+i]) - float64(current[h+i]*win[h-1-i])
		dst[h+i] = float64(previous[i]*win[i]) - float64(previous[j]*win[j])
	}
}
