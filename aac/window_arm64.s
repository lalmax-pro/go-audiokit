//go:build !purego

#include "textflag.h"
#include "go_asm.h"

#define HALF (const_FrameLen * 4)
#define FMUL2D(m,n,d) WORD $(0x6e60dc00 | ((m)<<16) | ((n)<<5) | (d))
#define FSUB2D(m,n,d) WORD $(0x4ee0d400 | ((m)<<16) | ((n)<<5) | (d))

// FrameLen/2 pairs of folded samples. The previous frame folds from
// its ends inward and the current frame from its center outward.
TEXT ·foldWindow(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD previous+8(FP), R1
	MOVD current+16(FP), R2
	MOVD win+24(FP), R3
	ADD $HALF, R0, R4
	ADD $(2*HALF), R1, R5
	ADD $HALF, R2
	MOVD R2, R6
	ADD $(2*HALF), R3, R7
	ADD $HALF, R3, R8
	MOVD R8, R9
	MOVD $HALF, R10
loop:
	SUB $16, R2
	SUB $16, R5
	SUB $16, R7
	SUB $16, R8
	VLD1 (R2), [V0.D2]
	VLD1.P 16(R9), [V1.D2]
	VLD1.P 16(R6), [V2.D2]
	VLD1 (R8), [V3.D2]
	VLD1.P 16(R1), [V4.D2]
	VLD1.P 16(R3), [V5.D2]
	VLD1 (R5), [V6.D2]
	VLD1 (R7), [V7.D2]
	VEXT $8, V0.B16, V0.B16, V0.B16
	VEXT $8, V3.B16, V3.B16, V3.B16
	FMUL2D(1,0,0)
	FMUL2D(3,2,2)
	FMUL2D(5,4,4)
	FMUL2D(7,6,6)
	WORD $0x6ee0f800 // FNEG V0.2D, V0.2D
	VEXT $8, V6.B16, V6.B16, V6.B16
	FSUB2D(2,0,0)
	FSUB2D(6,4,4)
	VST1.P [V0.D2], 16(R0)
	VST1.P [V4.D2], 16(R4)
	SUBS $16, R10
	BNE loop
	RET
