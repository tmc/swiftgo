//go:build darwin && arm64 && swiftstringprobe

#include "textflag.h"

// Experimental test entry for measured () -> String: x20 context, x0/x1
// owned result. The callback receives a native frame, never an ordinary Go
// entry address. Preserve x20, x27 and LR across the qualified C callback.
TEXT ·stringPrepTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD.W R30, -64(RSP)
	MOVD R27, 8(RSP)
	MOVD R20, 16(RSP)
	MOVD R20, R0
	ADD $32, RSP, R1
	MOVD ·stringPrepCallback(SB), R9
	BL (R9)
	MOVD 32(RSP), R0
	MOVD 40(RSP), R1
	MOVD 16(RSP), R20
	MOVD 8(RSP), R27
	MOVD.P 64(RSP), R30
	RET

// func stringPrepTrampolinePC() uintptr
TEXT ·stringPrepTrampolinePC(SB), NOSPLIT, $0-8
	MOVD $·stringPrepTrampoline(SB), R0
	MOVD R0, ret+0(FP)
	RET
