//go:build darwin && arm64

#include "textflag.h"
#include "go_asm.h"

GLOBL ·swiftcallABI0(SB), NOPTR|RODATA, $8
DATA ·swiftcallABI0(SB)/8, $·swiftcall_trampoline(SB)

// swiftcall_trampoline runs on the g0 stack, entered through runtime.cgocall
// with a *callArgs in R0.
//
// The fixed prologue saves 48 bytes (16-byte aligned): callee-saved R19,
// R20, R21, R23, R29, and R30. R19 holds *callArgs and R23 holds the
// pre-allocation RSP so the epilogue restores RSP unconditionally whether or
// not stack arguments were allocated.
//
// When callArgs.stackBytes is non-zero, callers guarantee it is a positive
// multiple of 16 bounded by MaxStackBytes and callArgs.stackPtr points to a
// pinned buffer of at least stackBytes bytes. The trampoline subtracts
// stackBytes from RSP (preserving 16-byte alignment) and copies the buffer
// in 16-byte chunks so the first spilled argument sits at 0(RSP).
TEXT ·swiftcall_trampoline(SB), NOSPLIT|NOFRAME, $0
	SUB  $48, RSP
	MOVD R19, 0(RSP)
	MOVD R20, 8(RSP)
	MOVD R21, 16(RSP)
	MOVD R23, 24(RSP)
	MOVD R29, 32(RSP)
	MOVD R30, 40(RSP)

	MOVD R0, R19
	MOVD RSP, R23

	// Stack arguments. AAPCS64 places the first stacked argument at the
	// stack pointer as it stands at the call, so the area must be the
	// lowest thing in the frame.
	MOVD callArgs_stackBytes+0(R19), R13
	CBZ  R13, load_regs
	MOVD RSP, R12
	SUB  R13, R12, R12
	MOVD R12, RSP
	MOVD callArgs_stackPtr+0(R19), R11
copy_stack:
	LDP.P 16(R11), (R14, R15)
	STP.P (R14, R15), 16(R12)
	SUBS  $16, R13, R13
	BNE   copy_stack

load_regs:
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

	MOVD R23, RSP
	MOVD 0(RSP), R19
	MOVD 8(RSP), R20
	MOVD 16(RSP), R21
	MOVD 24(RSP), R23
	MOVD 32(RSP), R29
	MOVD 40(RSP), R30
	ADD  $48, RSP
	MOVD ZR, R0
	RET
