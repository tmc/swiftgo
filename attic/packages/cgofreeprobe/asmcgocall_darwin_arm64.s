//go:build darwin && arm64 && swiftgoasmcgocall

#include "textflag.h"

// asmCall is called by runtime.asmcgocall with a *callFrame in x0. It is a
// C-ABI stub: it does not use a Go frame or Go stack arguments.
TEXT ·asmCall(SB), NOSPLIT, $0-0
	SUB $16, RSP
	MOVD R0, 0(RSP)
	MOVD 0(RSP), R9
	MOVD 0(R9), R16
	MOVD 8(R9), R0
	MOVD 16(R9), R1
	MOVD 24(R9), R2
	BL (R16)
	MOVD 0(RSP), R9
	MOVD R0, 32(R9)
	MOVD ZR, R0
	ADD $16, RSP
	RET
