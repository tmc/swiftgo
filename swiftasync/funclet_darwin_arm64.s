//go:build darwin && arm64

#include "textflag.h"

// Async entry and resume funclets for swiftasync on darwin/arm64.
//
// Measured against swiftc 6.3.3 swifttailcc output:
//
//   - x22 carries the async context into and out of every funclet.
//   - x0..x7 carry up to 8 integer/pointer arguments. An indirect result
//     buffer leads in x0, shifting declared integer arguments up one register.
//   - d0..d7 carry up to 8 floating-point arguments independently of x0..x7.
//   - x20 carries a borrowed receiver at entry and a +1 thrown error box on
//     resume for throwing callees.
//   - Direct async results arrive at the resume funclet across x0..x3 (up to
//     4 integer/pointer words, including 2-word Swift.String) and d0..d3 (up
//     to 4 floating-point words).
//   - R27 (Go assembler temp) and R30 (LR) are preserved across every funclet.
//
// Initial context layout (asyncCtxTotal = 192 bytes):
//
//   0   Parent (ABI)
//   8   ResumeParent (ABI)
//   16  calleeEntry
//   24  calleeSize
//   32  calleeCtx
//   40  token
//   48  intArgs[0..7]   (64 bytes: 48..111)
//   112 self            (x20)
//   120 reserved
//   128 floatArgs[0..7] (64 bytes: 128..191)

TEXT ·asyncEntryTrampoline(SB), NOSPLIT|NOFRAME, $0
	SUB  $32, RSP
	MOVD R30, 0(RSP)
	MOVD R27, 8(RSP)
	MOVD R22, 16(RSP)

	// Allocate the callee's async frame from the task stack allocator.
	MOVD 24(R22), R0
	MOVD ·asyncTaskAllocFn(SB), R9
	BL   (R9)

	MOVD 16(RSP), R22 // our initial context
	MOVD R0, R10      // callee context

	// Write {Parent, ResumeParent} header into the callee's context.
	MOVD R22, (R10)
	MOVD ·asyncResumeAddr(SB), R11
	MOVD R11, 8(R10)
	MOVD R10, 32(R22)

	MOVD 16(R22), R9 // callee direct entry point

	// Load all integer/pointer argument registers (x0..x7).
	MOVD 48(R22), R0
	MOVD 56(R22), R1
	MOVD 64(R22), R2
	MOVD 72(R22), R3
	MOVD 80(R22), R4
	MOVD 88(R22), R5
	MOVD 96(R22), R6
	MOVD 104(R22), R7

	// Load all floating-point argument registers (d0..d7) after the BL.
	FMOVD 128(R22), F0
	FMOVD 136(R22), F1
	FMOVD 144(R22), F2
	FMOVD 152(R22), F3
	FMOVD 160(R22), F4
	FMOVD 168(R22), F5
	FMOVD 176(R22), F6
	FMOVD 184(R22), F7

	// Load receiver into x20 (zero when the plan declares no receiver).
	MOVD 112(R22), R20

	MOVD 8(RSP), R27
	MOVD 0(RSP), R30
	ADD  $32, RSP
	MOVD R10, R22
	B    (R9)

// asyncResumeTrampoline captures x0..x3, d0..d3, and x20 onto its stack frame,
// frees the callee's task-allocated context, delivers the captured registers
// to Go via asyncDeliverFn(token, framePtr), and tail-branches to the task's
// own ResumeParent completion funclet.
//
// Stack layout (112 bytes, 16-byte aligned):
//
//   0(RSP)  R30
//   8(RSP)  R27
//   16(RSP) Parent (our initial context)
//   24(RSP) frame[0] = R0
//   32(RSP) frame[1] = R1
//   40(RSP) frame[2] = R2
//   48(RSP) frame[3] = R3
//   56(RSP) frame[4] = F0
//   64(RSP) frame[5] = F1
//   72(RSP) frame[6] = F2
//   80(RSP) frame[7] = F3
//   88(RSP) frame[8] = R20 (thrown error box if Throws)
TEXT ·asyncResumeTrampoline(SB), NOSPLIT|NOFRAME, $0
	SUB   $112, RSP
	MOVD  R30, 0(RSP)
	MOVD  R27, 8(RSP)
	MOVD  (R22), R10
	MOVD  R10, 16(RSP)
	MOVD  R0, 24(RSP)
	MOVD  R1, 32(RSP)
	MOVD  R2, 40(RSP)
	MOVD  R3, 48(RSP)
	FMOVD F0, 56(RSP)
	FMOVD F1, 64(RSP)
	FMOVD F2, 72(RSP)
	FMOVD F3, 80(RSP)
	MOVD  R20, 88(RSP)

	// Deallocate the callee's frame from the task stack allocator.
	MOVD R22, R0
	MOVD ·asyncTaskDeallocFn(SB), R9
	BL   (R9)

	// Deliver (token, &frame[0]) into Go while the stack frame is live.
	MOVD 16(RSP), R10
	MOVD 40(R10), R0
	ADD  $24, RSP, R1
	MOVD ·asyncDeliverFn(SB), R9
	BL   (R9)

	MOVD 16(RSP), R22
	MOVD 8(RSP), R27
	MOVD 0(RSP), R30
	ADD  $112, RSP

	// Tail-branch to our own ResumeParent (the Swift runtime's task completion).
	MOVD 8(R22), R9
	MOVD ZR, R0
	MOVD ZR, R20
	B    (R9)

// asyncEntryTrampolinePC and asyncResumeTrampolinePC return the direct ABI0
// entry addresses of the assembly funclets, bypassing any Go ABIInternal
// wrapper that -cover or -fuzz (-d=libfuzzer) may instrument.
TEXT ·asyncEntryTrampolinePC(SB), NOSPLIT, $0-8
	MOVD $·asyncEntryTrampoline(SB), R0
	MOVD R0, ret+0(FP)
	RET

TEXT ·asyncResumeTrampolinePC(SB), NOSPLIT, $0-8
	MOVD $·asyncResumeTrampoline(SB), R0
	MOVD R0, ret+0(FP)
	RET
