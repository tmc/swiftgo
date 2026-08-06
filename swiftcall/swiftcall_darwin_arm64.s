//go:build darwin && arm64

#include "textflag.h"
#include "go_asm.h"

GLOBL ·swiftcallABI0(SB), NOPTR|RODATA, $8
DATA ·swiftcallABI0(SB)/8, $swiftcall_trampoline(SB)

TEXT swiftcall_trampoline(SB), NOSPLIT|NOFRAME, $0
	SUB $32, RSP
	MOVD R19, 0(RSP)
	MOVD R20, 8(RSP)
	MOVD R21, 16(RSP)
	MOVD R30, 24(RSP)

	MOVD R0, R19
	MOVD callArgs_resultPtr+0(R19), R8
	MOVD callArgs_a+0(R19), R0
	MOVD callArgs_a+8(R19), R1
	MOVD callArgs_a+16(R19), R2
	MOVD callArgs_a+24(R19), R3
	MOVD callArgs_a+32(R19), R4
	MOVD callArgs_a+40(R19), R5
	MOVD callArgs_a+48(R19), R6
	MOVD callArgs_self+0(R19), R20
	MOVD ZR, R21
	MOVD callArgs_fn+0(R19), R10
	BL (R10)

	MOVD R0, callArgs_r1+0(R19)
	MOVD R1, callArgs_r2+0(R19)
	MOVD R2, callArgs_r3+0(R19)
	MOVD R21, callArgs_err+0(R19)

	MOVD 0(RSP), R19
	MOVD 8(RSP), R20
	MOVD 16(RSP), R21
	MOVD 24(RSP), R30
	ADD $32, RSP
	RET
