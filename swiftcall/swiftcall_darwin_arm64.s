//go:build darwin && arm64

#include "textflag.h"
#include "go_asm.h"

GLOBL ·swiftcallABI0(SB), NOPTR|RODATA, $8
DATA ·swiftcallABI0(SB)/8, $·swiftcall_trampoline(SB)

// swiftcall_trampoline runs on the g0 stack, entered through runtime.cgocall
// with a *callArgs in R0.
//
// The frame is 96 bytes: 32 for the callee-saved registers this trampoline
// itself must preserve, and 64 below them for the stack argument area. The
// argument area is fixed rather than sized per call so that RSP moves by a
// constant, keeping the 16-byte alignment AAPCS64 requires at the call
// without any arithmetic. Slots the callee does not declare are never read,
// so writing all eight unconditionally is harmless.
TEXT ·swiftcall_trampoline(SB), NOSPLIT|NOFRAME, $0
	SUB $32, RSP
	MOVD R19, 0(RSP)
	MOVD R20, 8(RSP)
	MOVD R21, 16(RSP)
	MOVD R30, 24(RSP)

	MOVD R0, R19

	// Stack arguments. AAPCS64 places the first stacked argument at the
	// stack pointer as it stands at the call, so the area must be the
	// lowest thing in the frame.
	SUB  $64, RSP
	ADD  $callArgs_stack, R19, R11
	LDP  0(R11), (R12, R13)
	STP  (R12, R13), 0(RSP)
	LDP  16(R11), (R12, R13)
	STP  (R12, R13), 16(RSP)
	LDP  32(R11), (R12, R13)
	STP  (R12, R13), 32(RSP)
	LDP  48(R11), (R12, R13)
	STP  (R12, R13), 48(RSP)

	// v0 through v7, full 128 bits each, so a SIMD argument travels whole.
	ADD    $callArgs_f, R19, R11
	VLD1.P 64(R11), [V0.B16, V1.B16, V2.B16, V3.B16]
	VLD1   (R11), [V4.B16, V5.B16, V6.B16, V7.B16]

	MOVD callArgs_resultPtr+0(R19), R8
	MOVD callArgs_a+0(R19), R0
	MOVD callArgs_a+8(R19), R1
	MOVD callArgs_a+16(R19), R2
	MOVD callArgs_a+24(R19), R3
	MOVD callArgs_a+32(R19), R4
	MOVD callArgs_a+40(R19), R5
	MOVD callArgs_a+48(R19), R6
	MOVD callArgs_a+56(R19), R7
	MOVD callArgs_self+0(R19), R20
	MOVD ZR, R21
	MOVD callArgs_fn+0(R19), R10
	BL   (R10)

	MOVD R0, callArgs_r1+0(R19)
	MOVD R1, callArgs_r2+0(R19)
	MOVD R2, callArgs_r3+0(R19)
	MOVD R3, callArgs_r4+0(R19)
	MOVD R21, callArgs_err+0(R19)
	ADD  $callArgs_fr, R19, R11
	VST1 [V0.B16, V1.B16, V2.B16, V3.B16], (R11)

	ADD  $64, RSP
	MOVD 0(RSP), R19
	MOVD 8(RSP), R20
	MOVD 16(RSP), R21
	MOVD 24(RSP), R30
	ADD  $32, RSP
	MOVD ZR, R0
	RET
