package g726

// BitsPerSample is the width of one G.726 codeword. At 8 kHz it determines
// the encoded bit rate.
type BitsPerSample uint8

const (
	Bits2 BitsPerSample = 2 // 16 kbit/s
	Bits3 BitsPerSample = 3 // 24 kbit/s
	Bits4 BitsPerSample = 4 // 32 kbit/s
	Bits5 BitsPerSample = 5 // 40 kbit/s
)
