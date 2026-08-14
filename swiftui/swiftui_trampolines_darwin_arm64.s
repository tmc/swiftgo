#include "textflag.h"

// These trampolines are the entry points Swift calls: closure invocation
// functions, closure copy helpers, and heap metadata destroy functions. Swift
// hands the closure context in R20 and an indirect result in R8, neither of
// which is where a Go function looks, so each trampoline shuffles registers
// and then calls the Go callback that does the work.
//
// R27 needs care. AAPCS64, which Swift follows, makes R19 through R28
// callee-saved, but the Go assembler materialises the address of a Go global
// through R27: MOVD ·sym(SB), R9 assembles to ADRP into R27 and a load. A
// trampoline that tail jumps to the callback therefore returns to Swift with
// R27 holding a Go address. Swift's own code keeps live values there --
// _DictionaryStorage.deinit holds its bucket cursor in R27 across the destroy
// witness it calls -- so the clobber lands as a wild pointer walk inside the
// Swift runtime, far from here, whenever a released object's destroy runs
// under such a loop.
//
// CALLBACK saves R27, calls rather than jumps, and restores it before
// returning. Do not turn the call back into a tail jump: the restore is only
// reachable on the return path. Trampolines below that shuffle registers
// without naming a Go global never touch R27 and need no frame.
#define CALLBACK(sym)     \
	MOVD.W R30, -32(RSP) \
	MOVD   R27, 16(RSP)  \
	MOVD   sym, R9       \
	BL     (R9)          \
	MOVD   16(RSP), R27  \
	MOVD.P 32(RSP), R30  \
	RET

// vstackCopyTrampoline: x8 -> x0, x20 -> x1
TEXT ·vstackCopyTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R0
	MOVD R20, R1
	CALLBACK(·vstackCopyCallback(SB))

// anyViewCallbackTrampoline: x8 -> x0, x20 -> x1
TEXT ·anyViewCallbackTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R0
	MOVD R20, R1
	CALLBACK(·anyViewCallbackFn(SB))

// bindingGetTrampoline: x20 holds context, x8 holds out pointer
TEXT ·bindingGetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD 32(R20), R9
	MOVD (R9), R9
	MOVD R9, (R8)
	RET

// bindingSetTrampoline: x0 holds new value pointer, x20 holds context
TEXT ·bindingSetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD 32(R20), R10
	MOVD (R0), R9
	MOVD R9, (R10)
	MOVD $0, R0
	RET

// boolBindingGetTrampoline: x20 holds context, x8 holds out pointer
TEXT ·boolBindingGetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD 32(R20), R9
	MOVBU 0(R9), R9
	MOVB R9, 0(R8)
	RET

// boolBindingSetTrampoline: x0 holds pointer to bool value, x20 holds context
TEXT ·boolBindingSetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD 24(R20), R9
	ADD $1, R9, R9
	MOVD R9, 24(R20)
	MOVD 32(R20), R10
	MOVBU 0(R0), R9
	MOVB R9, 0(R10)
	MOVD $0, R0
	RET

// foreachContentTrampoline: x8 -> x1, x20 -> x2
TEXT ·foreachContentTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R1
	MOVD R20, R2
	CALLBACK(·foreachContentCb(SB))

// foreachKeyedContentTrampoline: x8 -> x1, x20 -> x2
TEXT ·foreachKeyedContentTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R1
	MOVD R20, R2
	CALLBACK(·foreachKeyedContentCb(SB))

// foreachContextDestroyTrampoline: x20 -> x0
TEXT ·foreachContextDestroyTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R0
	CALLBACK(·foreachContextDestroyCb(SB))

// bindingContextDestroyTrampoline: context pointer in x0/x20, call
// swift_deallocObject(x0, 48, 7)
TEXT ·bindingContextDestroyTrampoline(SB), NOSPLIT|NOFRAME, $0
	CMP  $0, R0
	BNE  has_r0
	MOVD R20, R0

has_r0:
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·bindingDeallocFn(SB), R3
	CBZ    R3, done
	MOVD   $48, R1
	MOVD   $7, R2
	BL     (R3)

done:
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

TEXT ·getBindingContextDestroyAddr(SB), NOSPLIT|NOFRAME, $0
	MOVD $·bindingContextDestroyTrampoline(SB), R0
	RET

// buttonActionTrampoline: x20 -> x0
TEXT ·buttonActionTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD 24(R20), R9
	ADD  $1, R9, R9
	MOVD R9, 24(R20)
	MOVD R20, R0
	CALLBACK(·buttonActionCallback(SB))

// buttonContextDestroyTrampoline: x20 -> x0
TEXT ·buttonContextDestroyTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R0
	CALLBACK(·buttonContextDestroyCb(SB))

TEXT ·noopDealloc(SB), NOSPLIT|NOFRAME, $0
	RET

// callWithX27 is a C-ABI shim: fn in x0, closure context in x1, a sentinel in
// x2. It puts the sentinel in R27 and the context in R20, where Swift leaves
// them, calls fn, and returns R27 as it stands afterwards. It is here so a
// test can assert what no Go-level call can -- that a trampoline hands R27
// back to its caller unchanged -- and it is reached through purego so the
// callback inside runs on a real C-to-Go transition, as in production.
TEXT ·callWithX27(SB), NOSPLIT|NOFRAME, $0
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   R0, R9
	MOVD   R1, R20
	MOVD   R2, R27
	BL     (R9)
	MOVD   R27, R0
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET
