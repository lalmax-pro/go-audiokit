//go:build !purego

#include "textflag.h"
#include "go_asm.h"

#define HALF (const_FrameLen * 4)

// Use two double lanes on all AMD64 CPUs. AX and CX move in opposite
// directions through each half of the window, in bytes.
TEXT ·foldWindow(SB), NOSPLIT, $0-32
	MOVQ dst+0(FP), DI
	MOVQ previous+8(FP), SI
	MOVQ current+16(FP), R8
	MOVQ win+24(FP), R9
	XORQ AX, AX
	MOVQ $HALF, CX
	PCMPEQL X8, X8
	PSLLQ $63, X8
loop:
	SUBQ $16, CX
	MOVUPD (R8)(CX*1), X0
	MOVUPD HALF(R9)(AX*1), X1
	MOVUPD HALF(R8)(AX*1), X2
	MOVUPD (R9)(CX*1), X3
	MOVUPD (SI)(AX*1), X4
	MOVUPD (R9)(AX*1), X5
	MOVUPD HALF(SI)(CX*1), X6
	MOVUPD HALF(R9)(CX*1), X7
	SHUFPD $1, X0, X0
	SHUFPD $1, X3, X3
	MULPD X1, X0
	MULPD X3, X2
	MULPD X5, X4
	MULPD X7, X6
	XORPD X8, X0
	SHUFPD $1, X6, X6
	SUBPD X2, X0
	SUBPD X6, X4
	MOVUPD X0, (DI)(AX*1)
	MOVUPD X4, HALF(DI)(AX*1)
	ADDQ $16, AX
	TESTQ CX, CX
	JNZ loop
	RET
