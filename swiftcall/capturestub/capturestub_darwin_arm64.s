//go:build darwin && arm64

#include "textflag.h"

// captureStub is a Swift-symbol stand-in. It is entered by the swiftcall
// trampoline's BL (R10) and stores the whole call-in register image into
// capbuf, then returns.
//
// It must preserve R19 (the trampoline's *callArgs) and R30 (its return
// address). R9-R15 are scratch under AAPCS64 and are the only registers it
// writes.
//
// capbuf layout, in 8-byte words:
//	 0..7   x0..x7
//	 8      x8   (indirect result address)
//	 9      x20  (self)
//	10      x21  (error)
//	11      sp at entry
//	12..27  v0..v7, low then high 64 bits of each
//	28..35  the first 64 bytes of the stack argument area
TEXT ·captureStub(SB), NOSPLIT|NOFRAME, $0
	MOVD $·capbuf(SB), R9

	STP (R0, R1), 0(R9)
	STP (R2, R3), 16(R9)
	STP (R4, R5), 32(R9)
	STP (R6, R7), 48(R9)
	MOVD R8, 64(R9)
	MOVD R20, 72(R9)
	MOVD R21, 80(R9)
	MOVD RSP, R10
	MOVD R10, 88(R9)

	ADD    $96, R9, R11
	VST1.P [V0.B16, V1.B16, V2.B16, V3.B16], 64(R11)
	VST1   [V4.B16, V5.B16, V6.B16, V7.B16], (R11)

	MOVD RSP, R12
	ADD  $224, R9, R13
	LDP  0(R12), (R14, R15)
	STP  (R14, R15), 0(R13)
	LDP  16(R12), (R14, R15)
	STP  (R14, R15), 16(R13)
	LDP  32(R12), (R14, R15)
	STP  (R14, R15), 32(R13)
	LDP  48(R12), (R14, R15)
	STP  (R14, R15), 48(R13)

	RET

// resultStub writes distinct sentinels into every result register the
// trampoline reads back -- x0..x3 and v0..v3 -- and returns. It also writes
// x21, so a plan that declares a throw sees a distinguishable word.
TEXT ·resultStub(SB), NOSPLIT|NOFRAME, $0
	MOVD $·resbuf(SB), R9
	LDP  0(R9), (R0, R1)
	LDP  16(R9), (R2, R3)
	MOVD 32(R9), R21
	ADD  $40, R9, R11
	VLD1 (R11), [V0.B16, V1.B16, V2.B16, V3.B16]
	RET

GLOBL ·captureStubAddr(SB), NOPTR|RODATA, $8
DATA ·captureStubAddr(SB)/8, $·captureStub(SB)

GLOBL ·resultStubAddr(SB), NOPTR|RODATA, $8
DATA ·resultStubAddr(SB)/8, $·resultStub(SB)
