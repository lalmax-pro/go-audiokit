//go:build !purego

#include "textflag.h"

// SI and DI walk the low and high halves, AX walks the stage's twiddles.
// A stage is made up of complete groups of 2*CX bytes. The smallest
// half is 32 bytes (two complex128s), so neither loop has a tail.
#define BEGIN_STAGE \
	MOVQ data+0(FP), R8; \
	MOVQ roots+8(FP), R9; \
	MOVQ count+16(FP), R10; \
	SHLQ $4, R10; \
	MOVQ $32, CX; \
	LEAQ (R8)(R10*1), R11; \
stage: \
	MOVQ R8, SI; \
	LEAQ (R9)(CX*1), R12; \
group: \
	LEAQ (SI)(CX*1), DI; \
	MOVQ R9, AX; \
pair:

#define END_STAGE \
	ADDQ $32, SI; \
	ADDQ $32, DI; \
	ADDQ $32, AX; \
	CMPQ AX, R12; \
	JB pair; \
	MOVQ DI, SI; \
	CMPQ SI, R11; \
	JB group; \
	MOVQ AX, R9; \
	ADDQ CX, CX; \
	CMPQ CX, R10; \
	JB stage

TEXT ·fftAVX2(SB), NOSPLIT, $0-24
	BEGIN_STAGE
	VMOVUPD (DI), Y0
	VMOVUPD (AX), Y1
	VMOVDDUP Y0, Y2
	VPERMILPD $15, Y0, Y3
	VPERMILPD $5, Y1, Y4
	VMULPD Y1, Y2, Y2
	VMULPD Y4, Y3, Y3
	VADDSUBPD Y3, Y2, Y2
	VMOVUPD (SI), Y0
	VADDPD Y2, Y0, Y1
	VSUBPD Y2, Y0, Y0
	VMOVUPD Y1, (SI)
	VMOVUPD Y0, (DI)
	END_STAGE
	VZEROUPPER
	RET

// SSE2 is available at every GOAMD64 level. Split two complex numbers
// into real and imaginary lanes and interleave the result before storing.
TEXT ·fftSSE2(SB), NOSPLIT, $0-24
	BEGIN_STAGE
	MOVUPD (DI), X0
	MOVUPD 16(DI), X1
	MOVUPD (AX), X2
	MOVUPD 16(AX), X3
	MOVAPD X0, X4
	MOVAPD X2, X5
	UNPCKLPD X1, X0
	UNPCKHPD X1, X4
	UNPCKLPD X3, X2
	UNPCKHPD X3, X5
	MOVAPD X0, X6
	MOVAPD X4, X7
	MULPD X2, X0
	MULPD X5, X4
	MULPD X5, X6
	MULPD X2, X7
	SUBPD X4, X0
	ADDPD X7, X6
	MOVAPD X0, X1
	UNPCKLPD X6, X0
	UNPCKHPD X6, X1
	MOVUPD (SI), X2
	MOVUPD 16(SI), X3
	MOVAPD X2, X4
	MOVAPD X3, X5
	ADDPD X0, X2
	ADDPD X1, X3
	SUBPD X0, X4
	SUBPD X1, X5
	MOVUPD X2, (SI)
	MOVUPD X3, 16(SI)
	MOVUPD X4, (DI)
	MOVUPD X5, 16(DI)
	END_STAGE
	RET
