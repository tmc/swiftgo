//go:build darwin && arm64

#include "textflag.h"

// escapingTrampoline is the invocation function of a lent escaping
// () -> Int closure. Swift hands the closure context -- here a heap box, not
// an integer token, because an escaping callee retains it -- in x20, and the
// closure takes no arguments of its own, so the only move on the way in is
// x20 into the callback's first argument register. The Int the closure
// answers comes back in x0 and is left there.
//
// R27 needs care for the reason it does in the other two trampolines: the Go
// assembler materialises the address of a Go global through R27, so a
// trampoline that does not save it returns to Swift with a Go address in a
// callee-saved register. This is a third trampoline and therefore a third
// obligation; TestEscapingTrampolineKeepsCalleeSavedRegisters is its own
// witness.
TEXT ·escapingTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   R20, R0
	MOVD   ·escapingCallback(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

// func escapingTrampolinePC() uintptr
TEXT ·escapingTrampolinePC(SB), NOSPLIT, $0-8
	MOVD $·escapingTrampoline(SB), R0
	MOVD R0, ret+0(FP)
	RET
