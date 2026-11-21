//go:build darwin && arm64

#include "textflag.h"

// escapingValueTrampoline is the invocation function Swift calls for every
// escaping value-shaped, indirect-result, or throwing closure. Swift enters
// with the heap-box context in x20, direct integer/pointer arguments (or
// pointers to indirect arguments) in x0..x7, floating-point arguments in
// d0..d7, any indirect result buffer address in x8, and (for throwing
// closures) zeroed x21.
//
// The trampoline captures that register set into a 152-byte Frame on the Swift
// stack (at RSP+32, 192-byte 16-byte-aligned stack frame), passes its address
// to escapingValueCallback, and reloads x0..x7, d0..d7, and x21 on exit.
//
// For non-throwing closures Go dispatch leaves Frame.Err untouched, preserving
// the caller's callee-saved x21 bit-for-bit. For throwing closures Go dispatch
// writes 0 on success or a +1 SwiftError* (NSError*) into Frame.Err, which
// returns to Swift in x21.
//
// Callee-saved registers touched here or required by swiftcc -- R30 (LR),
// R27 (used by the Go assembler to address globals), R20 (swiftself context),
// and R29 (FP) -- are saved in the prologue and restored before RET.
TEXT ·escapingValueTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD.W R30, -192(RSP)
	MOVD   R27, 8(RSP)
	MOVD   R20, 16(RSP)
	MOVD   R29, 24(RSP)
	MOVD   R0, 32(RSP)
	MOVD   R1, 40(RSP)
	MOVD   R2, 48(RSP)
	MOVD   R3, 56(RSP)
	MOVD   R4, 64(RSP)
	MOVD   R5, 72(RSP)
	MOVD   R6, 80(RSP)
	MOVD   R7, 88(RSP)
	MOVD   R8, 96(RSP)
	MOVD   R20, 104(RSP)
	FMOVD  F0, 112(RSP)
	FMOVD  F1, 120(RSP)
	FMOVD  F2, 128(RSP)
	FMOVD  F3, 136(RSP)
	FMOVD  F4, 144(RSP)
	FMOVD  F5, 152(RSP)
	FMOVD  F6, 160(RSP)
	FMOVD  F7, 168(RSP)
	MOVD   R21, 176(RSP)
	ADD    $32, RSP, R0
	MOVD   ·escapingValueCallback(SB), R9
	BL     (R9)
	MOVD   32(RSP), R0
	MOVD   40(RSP), R1
	MOVD   48(RSP), R2
	MOVD   56(RSP), R3
	MOVD   64(RSP), R4
	MOVD   72(RSP), R5
	MOVD   80(RSP), R6
	MOVD   88(RSP), R7
	FMOVD  112(RSP), F0
	FMOVD  120(RSP), F1
	FMOVD  128(RSP), F2
	FMOVD  136(RSP), F3
	FMOVD  144(RSP), F4
	FMOVD  152(RSP), F5
	FMOVD  160(RSP), F6
	FMOVD  168(RSP), F7
	MOVD   176(RSP), R21
	MOVD   24(RSP), R29
	MOVD   16(RSP), R20
	MOVD   8(RSP), R27
	MOVD.P 192(RSP), R30
	RET

// func escapingValueTrampolinePC() uintptr
TEXT ·escapingValueTrampolinePC(SB), NOSPLIT, $0-8
	MOVD $·escapingValueTrampoline(SB), R0
	MOVD R0, ret+0(FP)
	RET
