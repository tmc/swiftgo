//go:build darwin && arm64

#include "textflag.h"

// Async reverse closure entry and resume funclets on darwin/arm64.
//
// Measured against swiftc 6.3.3 swifttailcc output:
//
//   - A Swift async closure value is two words: {afpPtr, contextBox}.
//     afpPtr points to a Swift AsyncFunctionPointer {int32 relEntry, uint32 ctxSize}.
//   - Before tail-branching to relEntry, the Swift caller calls
//     swift_task_alloc(ctxSize), writes {Parent, ResumeParent} into [x22+0..15],
//     places the closure heap-box context in x20, arguments in x0..x7 and d0..d7
//     (indirect result buffer leading in x0 when applicable), and branches here.
//   - Our async context layout (asyncClosureCtxSize = 240 bytes, 16-byte aligned):
//       0   Parent        (written by Swift caller)
//       8   ResumeParent  (written by Swift caller)
//      16   cont.Parent       = x22 (our context)
//      24   cont.ResumeParent = asyncClosureResumeTrampoline
//      32   cont.AwaitSync    (initialized by swift_continuation_init)
//      40   cont.ResumeExec   (initialized by swift_continuation_init)
//      48   cont.ErrorResult  (zeroed)
//      56   cont.NormalResult = x22 + 80 (&Frame)
//      64   reserved (16 bytes)
//      80   Frame (152 bytes: X[0..7] at 80..136, Ret at 144, Ctx at 152,
//                  F[0..7] at 160..216, Err at 224)
//     232   padding (8 bytes)
//   - We initialize a non-throwing ContinuationAsyncContext via
//     swift_continuation_init(x22+16, 0), hand (task, &Frame) to Go so Go can
//     run work on a Go goroutine without blocking Swift's cooperative pool, and
//     tail-branch to swift_continuation_await(x22+16).
//   - When Go finishes (synchronously or from a goroutine), Go writes results
//     into Frame (including +1 NSError* into Frame.Err for async throws) and
//     calls swift_continuation_resume(task). Swift resumes
//     asyncClosureResumeTrampoline with x22 = cont (ourCtx + 16), which reloads
//     x0..x3, d0..d3, and x20 (async swifterror) from Frame and tail-branches
//     to ourCtx.ResumeParent with x22 = ourCtx so the caller deallocates ourCtx.
TEXT ·asyncClosureTrampoline(SB), NOSPLIT|NOFRAME, $0
	SUB   $32, RSP
	MOVD  R30, 0(RSP)
	MOVD  R27, 8(RSP)
	MOVD  R22, 16(RSP)
	MOVD  R29, 24(RSP)

	// Capture incoming registers into Frame at ourCtx + 80.
	MOVD  R0, 80(R22)
	MOVD  R1, 88(R22)
	MOVD  R2, 96(R22)
	MOVD  R3, 104(R22)
	MOVD  R4, 112(R22)
	MOVD  R5, 120(R22)
	MOVD  R6, 128(R22)
	MOVD  R7, 136(R22)
	MOVD  R8, 144(R22)
	MOVD  R20, 152(R22)
	FMOVD F0, 160(R22)
	FMOVD F1, 168(R22)
	FMOVD F2, 176(R22)
	FMOVD F3, 184(R22)
	FMOVD F4, 192(R22)
	FMOVD F5, 200(R22)
	FMOVD F6, 208(R22)
	FMOVD F7, 216(R22)
	MOVD  ZR, 224(R22)

	// Initialize embedded ContinuationAsyncContext at ourCtx + 16.
	MOVD  R22, 16(R22)
	MOVD  ·asyncClosureResumeAddr(SB), R10
	MOVD  R10, 24(R22)
	MOVD  ZR, 32(R22)
	MOVD  ZR, 40(R22)
	MOVD  ZR, 48(R22)
	ADD   $80, R22, R10
	MOVD  R10, 56(R22)
	MOVD  ZR, 64(R22)
	MOVD  ZR, 72(R22)

	// task = swift_continuation_init(ourCtx + 16, 0)
	ADD   $16, R22, R0
	MOVD  ZR, R1
	MOVD  ·swiftContinuationInitFn(SB), R9
	BL    (R9)

	// invokeEscapingAsync(task=R0, framePtr=ourCtx+80)
	MOVD  16(RSP), R22
	ADD   $80, R22, R1
	MOVD  ·asyncClosureCallback(SB), R9
	BL    (R9)

	// Tail-branch to swift_continuation_await(ourCtx + 16).
	// Load R9 before restoring R27 because global addressing clobbers R27.
	MOVD  ·swiftContinuationAwaitFn(SB), R9
	MOVD  16(RSP), R22
	ADD   $16, R22, R0
	MOVD  24(RSP), R29
	MOVD  8(RSP), R27
	MOVD  0(RSP), R30
	ADD   $32, RSP
	B     (R9)

// asyncClosureResumeTrampoline is cont.ResumeParent. Entered with x22 = cont
// (ourCtx + 16). Restores x22 = ourCtx, loads return registers x0..x3, d0..d3,
// and async error register x20 from Frame, and tail-branches to ourCtx.ResumeParent.
TEXT ·asyncClosureResumeTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD  (R22), R22
	MOVD  80(R22), R0
	MOVD  88(R22), R1
	MOVD  96(R22), R2
	MOVD  104(R22), R3
	FMOVD 160(R22), F0
	FMOVD 168(R22), F1
	FMOVD 176(R22), F2
	FMOVD 184(R22), F3
	MOVD  224(R22), R20
	MOVD  8(R22), R9
	B     (R9)

// func asyncClosureTrampolinePC() uintptr
TEXT ·asyncClosureTrampolinePC(SB), NOSPLIT, $0-8
	MOVD $·asyncClosureTrampoline(SB), R0
	MOVD R0, ret+0(FP)
	RET

// func asyncClosureResumeTrampolinePC() uintptr
TEXT ·asyncClosureResumeTrampolinePC(SB), NOSPLIT, $0-8
	MOVD $·asyncClosureResumeTrampoline(SB), R0
	MOVD R0, ret+0(FP)
	RET
