//go:build darwin && arm64

#include "textflag.h"

// escapingArgTrampoline is the invocation function of a lent escaping
// (Int) -> Int closure. Swift hands the closure context -- a heap box, not an
// integer token, because an escaping callee retains it -- in x20, and the
// closure's own argument in x0, so both move: the argument to the callback's
// second argument register and the context to its first. The Int the closure
// answers comes back in x0 and is left there.
//
// R27 needs care for the reason it does in the other trampolines: the Go
// assembler materialises the address of a Go global through R27, so a
// trampoline that does not save it returns to Swift with a Go address in a
// callee-saved register. This is a fourth trampoline and therefore a fourth
// obligation; TestEscapingArgTrampolineKeepsCalleeSavedRegisters is its own
// witness.
TEXT ·escapingArgTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R0, R1
	MOVD   R20, R0
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·escapingArgCallback(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

// func escapingArgTrampolinePC() uintptr
TEXT ·escapingArgTrampolinePC(SB), NOSPLIT, $0-8
	MOVD $·escapingArgTrampoline(SB), R0
	MOVD R0, ret+0(FP)
	RET
