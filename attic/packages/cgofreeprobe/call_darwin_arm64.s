//go:build darwin && arm64

#include "textflag.h"

// Call0 crosses to a C-ABI leaf without runtime.cgocall. It preserves the
// callee-saved registers swiftcall normally owns and clears Swift's x20/x21/x8
// state before the foreign branch.
TEXT ·Call0(SB), NOSPLIT, $0-16
	SUB $32, RSP
	MOVD R19, 0(RSP)
	MOVD R20, 8(RSP)
	MOVD R21, 16(RSP)
	MOVD R30, 24(RSP)
	MOVD fn+0(FP), R10
	MOVD ZR, R8
	MOVD ZR, R20
	MOVD ZR, R21
	BL (R10)
	MOVD R0, ret+8(FP)
	MOVD 0(RSP), R19
	MOVD 8(RSP), R20
	MOVD 16(RSP), R21
	MOVD 24(RSP), R30
	ADD $32, RSP
	RET
