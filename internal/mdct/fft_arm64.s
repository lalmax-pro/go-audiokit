//go:build !purego

#include "textflag.h"

// Go's ARM64 assembler lacks these three packed double instructions.
// Operands follow Go's source, source, destination convention.
#define FMUL2D(m,n,d) WORD $(0x6e60dc00 | ((m)<<16) | ((n)<<5) | (d))
#define FADD2D(m,n,d) WORD $(0x4e60d400 | ((m)<<16) | ((n)<<5) | (d))
#define FSUB2D(m,n,d) WORD $(0x4ee0d400 | ((m)<<16) | ((n)<<5) | (d))

// Two butterflies per iteration. R3 is half the group width in bytes.
// Each stage reuses its twiddles for every group, then doubles the width.
TEXT ·fftNEON(SB), NOSPLIT, $0-24
	MOVD data+0(FP), R0
	MOVD roots+8(FP), R1
	MOVD count+16(FP), R2
	LSL $4, R2, R2
	MOVD $32, R3
	ADD R0, R2, R4
stage:
	MOVD R0, R5
group:
	ADD R3, R5, R6
	MOVD R1, R7
	ADD R3, R1, R8
pair:
	VLD2 (R5), [V0.D2, V1.D2]
	VLD2 (R6), [V2.D2, V3.D2]
	VLD2.P 32(R7), [V4.D2, V5.D2]
	// t = hi * w. Match the scalar Go multiply and fused add order.
	FMUL2D(4,2,6)
	FMUL2D(5,2,7)
	VFMLS V5.D2, V3.D2, V6.D2
	VFMLA V4.D2, V3.D2, V7.D2
	FADD2D(6,0,8)
	FADD2D(7,1,9)
	FSUB2D(6,0,10)
	FSUB2D(7,1,11)
	VST2.P [V8.D2, V9.D2], 32(R5)
	VST2.P [V10.D2, V11.D2], 32(R6)
	CMP R8, R7
	BLO pair
	MOVD R6, R5
	CMP R4, R5
	BLO group
	MOVD R7, R1
	LSL $1, R3, R3
	CMP R2, R3
	BLO stage
	RET
