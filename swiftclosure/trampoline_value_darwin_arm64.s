//go:build darwin && arm64

#include "textflag.h"

// valueTrampoline is the invocation function of every value-shaped loan.
// Swift enters it with the closure context in x20, the closure's own
// arguments from x0, and, for an indirect result, the result address in x8.
// A Go callback cannot be given that register set as arguments -- there are
// ten of them and a callback takes fewer -- so the trampoline writes them to
// a block on the Swift stack and hands the callback its address.
//
// On the way out x0 through x7 are reloaded from the block, which is how a
// closure answers with a direct result of one or two words. An indirect
// result was written through the address that arrived in x8, so nothing needs
// to come back in x8.
//
// R27 needs care. AAPCS64 makes R19 through R28 callee-saved, but the Go
// assembler materialises the address of a Go global through R27, so it is
// saved before the callback address is loaded and restored on the way out.
TEXT ·valueTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD.W R30, -112(RSP)
	MOVD   R27, 8(RSP)
	MOVD   R0, 16(RSP)
	MOVD   R1, 24(RSP)
	MOVD   R2, 32(RSP)
	MOVD   R3, 40(RSP)
	MOVD   R4, 48(RSP)
	MOVD   R5, 56(RSP)
	MOVD   R6, 64(RSP)
	MOVD   R7, 72(RSP)
	MOVD   R8, 80(RSP)
	MOVD   R20, 88(RSP)
	ADD    $16, RSP, R0
	MOVD   ·valueCallback(SB), R9
	BL     (R9)
	MOVD   16(RSP), R0
	MOVD   24(RSP), R1
	MOVD   32(RSP), R2
	MOVD   40(RSP), R3
	MOVD   48(RSP), R4
	MOVD   56(RSP), R5
	MOVD   64(RSP), R6
	MOVD   72(RSP), R7
	MOVD   8(RSP), R27
	MOVD.P 112(RSP), R30
	RET
