//go:build darwin && arm64

#include "textflag.h"

// The two funclets of a swiftgo async call, in the shape the compiler's own
// funclets have. Both are measured against the compiler's output for
// swiftfixture.a1xWrap and swiftfixture.a1xYield on darwin/arm64:
//
//	x22 carries the async context, into and out of every funclet.
//	x0 through x7 carry the ordinary arguments. An indirect result's
//	buffer is x0 and LEADS them, so every declared argument shifts up one
//	register; the shift is done where the register vector is composed, in
//	AsyncPlan.StartWith, not here.
//	x20 carries the receiver of an async member on entry, and the error of
//	a throwing callee on resume. One register, two phases.
//	A funclet never returns. It restores the stack pointer, the frame
//	pointer and the link register to what it was entered with and tail
//	branches to the next funclet, so the whole chain runs at one stack
//	level and the eventual RET out of the runtime's completion function
//	finds the link register it saved.
//
// Two Go-specific hazards are handled here rather than assumed away.
//
// R27 is the Go assembler's temporary: materialising the address of a Go
// global clobbers it. AAPCS64 makes R19 through R28 callee-saved, and this
// chain returns into libswift_Concurrency, so a funclet that left a Go address
// in R27 would hand it to the runtime. Each funclet saves R27 and restores it
// before its tail branch. This is the same clobber swiftclosure's trampoline
// records.
//
// R30 is clobbered by the BL each funclet makes. Restoring it before the tail
// branch is what the compiler does too: a1xYield's entry ends
// "ldp x29, x30, [sp, #0x10]" before its "b".

// asyncEntryTrampoline is the async entry point of the task swiftcall creates,
// named by the async function pointer in ·asyncEntryPointer. It is entered on
// whichever thread the executor chose, with x22 pointing at the initial
// context swift_task_create allocated and swiftcall filled in.
//
// It does what a Swift caller of an async function does, in the order the
// compiler emits: allocate the callee's frame from the task allocator at the
// size the callee's own async function pointer declares, write the two-word
// header {Parent, ResumeParent} into it, load the arguments, and tail branch
// to the callee with the callee's context in x22.
TEXT ·asyncEntryTrampoline(SB), NOSPLIT|NOFRAME, $0
	SUB  $32, RSP
	MOVD R30, 0(RSP)
	MOVD R27, 8(RSP)
	MOVD R22, 16(RSP)

	// swift_task_alloc(calleeContextSize). The size is read from the
	// callee's async function pointer at call time and stored in our own
	// context; it is not a constant and is not derivable from the
	// signature.
	MOVD 24(R22), R0
	MOVD ·asyncTaskAllocFn(SB), R9
	BL   (R9)

	MOVD 16(RSP), R22 // our own context; x22 is callee-saved but reload anyway
	MOVD R0, R10      // the callee's context

	// The two-word async context header. Parent is our context, which is
	// how the resume funclet finds its way home; ResumeParent is the
	// funclet the callee tail branches to when it is done.
	MOVD R22, (R10)
	MOVD ·asyncResumeAddr(SB), R11
	MOVD R11, 8(R10)
	MOVD R10, 32(R22)

	MOVD 16(R22), R9 // the callee's direct entry point

	// All eight argument registers are loaded whether or not the callee
	// declares them, the way swiftcall's synchronous trampoline does: a
	// callee never reads a register it did not declare, and a fixed load
	// keeps the funclet branch-free.
	MOVD 48(R22), R0
	MOVD 56(R22), R1
	MOVD 64(R22), R2
	MOVD 72(R22), R3
	MOVD 80(R22), R4
	MOVD 88(R22), R5
	MOVD 96(R22), R6
	MOVD 104(R22), R7

	// x20 is the receiver of an async member at ENTRY, and the error of a
	// throwing callee on RESUME. They are different phases of one call, so
	// it is written here, after the last BL, and read in the resume
	// funclet below; neither is ever taken for the other.
	//
	// It is written unconditionally, and zero where the plan declares no
	// receiver. x20 is callee-saved, so leaving it alone would hand the
	// callee whatever the previous call left there.
	MOVD 112(R22), R20

	MOVD 8(RSP), R27
	MOVD 0(RSP), R30
	ADD  $32, RSP
	MOVD R10, R22
	B    (R9)

// asyncResumeTrampoline is the continuation the callee resumes into. It is
// entered with the callee's result in x0, the callee's thrown error in x20 if
// the callee is declared throws, and the CALLEE's context — not ours — in x22.
//
// The task allocator is a stack, so the callee's frame is freed here, in the
// resume funclet, which is where the compiler's own callers free it. Freeing
// it at the call site instead is the "freed pointer was not the last
// allocation" abort recorded in async-probe-2026-08-07.md.
TEXT ·asyncResumeTrampoline(SB), NOSPLIT|NOFRAME, $0
	SUB  $48, RSP
	MOVD R30, 0(RSP)
	MOVD R27, 8(RSP)
	MOVD R0, 16(RSP)  // the result
	MOVD R20, 24(RSP) // the error, meaningful only for a throwing callee
	MOVD (R22), R10   // Parent: our own context
	MOVD R10, 32(RSP)

	// swift_task_dealloc(calleeContext). Read Parent first: after this the
	// callee's context is gone.
	MOVD R22, R0
	MOVD ·asyncTaskDeallocFn(SB), R9
	BL   (R9)

	// Deliver into Go. The token names the call; a Go pointer is never
	// stored in the context, for the reason swiftclosure lends an integer
	// token rather than an address.
	MOVD 32(RSP), R10
	MOVD 40(R10), R0
	MOVD 16(RSP), R1
	MOVD 24(RSP), R2
	MOVD ·asyncDeliverFn(SB), R9
	BL   (R9)

	MOVD 32(RSP), R22
	MOVD 8(RSP), R27
	MOVD 0(RSP), R30
	ADD  $48, RSP

	// Tail branch to our own ResumeParent, which the runtime installed
	// when it created the task: the task's completion function.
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
