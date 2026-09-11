#include "textflag.h"

// These trampolines hand Swift the x8 indirect result and x20 closure context
// that purego's NewCallback cannot see, in the argument registers a Go
// callback does see.
//
// Each one saves R27 before loading its callback global and restores it after,
// and CALLs rather than tail-jumping. Both halves are required. The Go
// assembler materialises a global's address with ADRP into R27 (REGTMP), and
// AAPCS64 makes x27 callee-saved, so a tail-jumping version destroys a live
// x27 in the Swift caller. That is not a theory: testdata/x27probe.c is an
// AAPCS64 caller holding a sentinel in x27 across the call, and against the
// previous shape all nine of these returned a page-aligned ADRP residue in
// place of the sentinel. See TestE5TrampolinesPreserveX27.
//
// Go could not have caught this. Go's arm64 assembler reserves R27 as REGTMP,
// so Go-generated code never keeps a live value in x27 across a call.


TEXT ·genericTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·genericCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

TEXT ·badGenericTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·badGenericCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

TEXT ·anyViewTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·anyViewCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

TEXT ·badAnyViewTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·badAnyViewCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

TEXT ·t1TupleTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·t1TupleCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

TEXT ·t1SwapTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·t1SwapCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

TEXT ·t1ThreeTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·t1ThreeCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

TEXT ·t1TenTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·t1TenCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

TEXT ·t7CondTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·t7CondCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET
