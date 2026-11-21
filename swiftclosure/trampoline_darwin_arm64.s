//go:build darwin && arm64

#include "textflag.h"

// intFuncTrampoline is the invocation function of a lent (Int) -> Int
// closure. Swift hands the closure context in x20 and the closure's own
// first argument in x0; the Go callback takes the token first and the
// argument second, so both move.
//
// R27 needs care. AAPCS64 makes R19 through R28 callee-saved, but the Go
// assembler materialises the address of a Go global through R27, so a
// trampoline that tail jumps to the callback returns to Swift with a Go
// address in R27. Save it, call rather than jump, and restore it on the way
// out.
TEXT ·intFuncTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R0, R1
	MOVD   R20, R0
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·intFuncCallback(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

// func intFuncTrampolinePC() uintptr
// Returns the raw ABI0 assembly entry point, bypassing any Go compiler
// ABIInternal wrapper (which under -cover or -fuzz clobbers R0/R1/R27).
TEXT ·intFuncTrampolinePC(SB), NOSPLIT, $0-8
	MOVD $·intFuncTrampoline(SB), R0
	MOVD R0, ret+0(FP)
	RET
