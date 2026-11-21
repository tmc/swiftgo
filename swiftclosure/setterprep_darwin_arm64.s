//go:build darwin && arm64 && swiftsetterprobe

#include "textflag.h"

// Private entry for the measured (@guaranteed String) -> Void closure.
// Save the borrowed x0/x1 value in this frame only for the callback's duration.
// The supported C callback entry receives (context, frame), not tagged storage.
TEXT ·setterPrepTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD.W R30, -64(RSP)
	MOVD R27, 8(RSP)
	MOVD R20, 16(RSP)
	MOVD R0, 32(RSP)
	MOVD R1, 40(RSP)
	MOVD R20, R0
	ADD $32, RSP, R1
	MOVD ·setterPrepCallback(SB), R9
	BL (R9)
	MOVD 16(RSP), R20
	MOVD 8(RSP), R27
	MOVD.P 64(RSP), R30
	RET

// func setterPrepTrampolinePC() uintptr
TEXT ·setterPrepTrampolinePC(SB), NOSPLIT, $0-8
	MOVD $·setterPrepTrampoline(SB), R0
	MOVD R0, ret+0(FP)
	RET
