package g726

import "math/bits"

// Each positive magnitude level carries the four parameters for that
// decision. ITU-T G.726 (12/1990), Tables 7–14, FUNCTW and FUNCTF. Log
// quantities use seven fractional bits. Negative codes use the same rows.
type level struct {
	lower, reconstruction int
	scale, activity       int
}

var levels = [...][]level{
	Bits2: {
		{-2048, 116, -22, 0}, {261, 365, 439, 7},
	},
	Bits3: {
		{-2048, -2048, -4, 0}, {8, 135, 30, 1}, {218, 273, 137, 2}, {331, 373, 582, 7},
	},
	Bits4: {
		{-2048, -2048, -12, 0}, {-124, 4, 18, 0}, {80, 135, 41, 0}, {178, 213, 64, 1},
		{246, 273, 112, 1}, {300, 323, 198, 1}, {349, 373, 355, 3}, {400, 425, 1122, 7},
	},
	Bits5: {
		{-2048, -2048, 14, 0}, {-122, -66, 14, 0}, {-16, 28, 24, 0}, {68, 104, 39, 0},
		{139, 169, 40, 0}, {198, 224, 41, 1}, {250, 274, 58, 1}, {298, 318, 100, 1},
		{339, 358, 141, 1}, {378, 395, 179, 1}, {413, 429, 219, 2}, {445, 459, 280, 3},
		{475, 488, 358, 4}, {502, 514, 440, 5}, {528, 539, 529, 6}, {553, 566, 696, 6},
	},
}

func magnitude(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// quantize chooses the last interval whose lower boundary is reached.
// Only 16 kbit/s has two distinct levels touching the origin.
func (width BitsPerSample) quantize(delta, step int) int {
	v := magnitude(delta)
	exponent := max(0, bits.Len(uint(v))-1)
	fraction := ((v << 7) >> exponent) & 127
	normalized := exponent*128 + fraction - (step >> 2)
	grid := levels[width]
	rank := len(grid) - 1
	for rank > 0 && normalized < grid[rank].lower {
		rank--
	}
	if delta < 0 || (rank == 0 && width != Bits2) {
		return (1 << width) - 1 - rank
	}
	return rank
}

func (l level) linear(step int) int {
	log := l.reconstruction + (step >> 2)
	if log < 0 {
		return 0
	}
	return ((128 + (log & 127)) << uint(log>>7)) >> 7
}

// The two scale estimates use different binary points. Interpolation
// rounds toward zero, whereas the adaptation filters round down.
type adaptation struct {
	fast, slow          int
	shortMean, longMean int
	speed               int
}

func (a *adaptation) step() int {
	base := a.slow >> 6
	return base + ((a.fast-base)*min(a.speed>>2, 64))/64
}

func (a *adaptation) update(l level, step int, tone, reset bool) {
	a.fast = max(544, min(5120, step+(((l.scale<<5)-step)>>5)))
	a.slow += a.fast + ((-a.slow) >> 6)
	a.shortMean += ((l.activity << 9) - a.shortMean) >> 5
	a.longMean += ((l.activity << 11) - a.longMean) >> 7
	demand := 512
	if step >= 1536 && !tone && magnitude(4*a.shortMean-a.longMean) < a.longMean>>3 {
		demand = 0
	}
	if reset {
		a.speed = 256
	} else {
		a.speed += (demand - a.speed) >> 4
	}
}
