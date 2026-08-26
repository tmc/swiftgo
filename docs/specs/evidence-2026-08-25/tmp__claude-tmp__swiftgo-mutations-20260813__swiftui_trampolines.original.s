#include "textflag.h"

// vstackCopyTrampoline: x8 -> x0, x20 -> x1
TEXT ·vstackCopyTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R0
	MOVD R20, R1
	MOVD ·vstackCopyCallback(SB), R9
	JMP (R9)

// anyViewCallbackTrampoline: x8 -> x0, x20 -> x1
TEXT ·anyViewCallbackTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R0
	MOVD R20, R1
	MOVD ·anyViewCallbackFn(SB), R9
	JMP (R9)

// bindingGetTrampoline: x20 holds context, x8 holds out pointer
TEXT ·bindingGetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD 32(R20), R9
	CMP $0, R9
	BNE get_found
	MOVD 24(R20), R10
	MOVD 32(R10), R9
get_found:
	MOVD (R9), R9
	MOVD R9, (R8)
	RET

// bindingSetTrampoline: x0 holds new value pointer, x20 holds context
TEXT ·bindingSetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD 32(R20), R10
	CMP $0, R10
	BNE set_found
	MOVD 24(R20), R9
	MOVD 32(R9), R10
set_found:
	MOVD (R0), R9
	MOVD R9, (R10)
	MOVD $0, R0
	RET

// boolBindingGetTrampoline: x20 holds context, x8 holds out pointer
TEXT ·boolBindingGetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD 32(R20), R9
	CMP $0, R9
	BNE bool_get_found
	MOVD 24(R20), R10
	MOVD 32(R10), R9
bool_get_found:
	MOVBU 0(R9), R9
	MOVB R9, 0(R8)
	RET

// boolBindingSetTrampoline: x0 holds pointer to bool value, x20 holds context
TEXT ·boolBindingSetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD 32(R20), R10
	CMP $0, R10
	BNE bool_set_found
	MOVD 24(R20), R9
	MOVD 32(R9), R10
bool_set_found:
	MOVBU 0(R0), R9
	MOVB R9, 0(R10)
	MOVD $0, R0
	RET

// foreachContentTrampoline: x8 -> x1, x20 -> x2
TEXT ·foreachContentTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R1
	MOVD R20, R2
	MOVD ·foreachContentCb(SB), R9
	JMP (R9)

// foreachKeyedContentTrampoline: x8 -> x1, x20 -> x2
TEXT ·foreachKeyedContentTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R1
	MOVD R20, R2
	MOVD ·foreachKeyedContentCb(SB), R9
	JMP (R9)

// foreachContextDestroyTrampoline: x20 -> x0
TEXT ·foreachContextDestroyTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R0
	MOVD ·foreachContextDestroyCb(SB), R9
	JMP (R9)

// bindingContextDestroyTrampoline: context pointer in x0/x20, jump to swift_deallocObject(x0, 48, 7)
TEXT ·bindingContextDestroyTrampoline(SB), NOSPLIT|NOFRAME, $0
	CMP $0, R0
	BNE has_r0
	MOVD R20, R0
has_r0:
	MOVD $48, R1
	MOVD $7, R2
	MOVD ·bindingDeallocFn(SB), R3
	CBZ R3, done
	JMP (R3)
done:
	RET

TEXT ·getBindingContextDestroyAddr(SB), NOSPLIT|NOFRAME, $0
	MOVD $·bindingContextDestroyTrampoline(SB), R0
	RET

// buttonActionTrampoline: x20 -> x0
TEXT ·buttonActionTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R0
	MOVD ·buttonActionCallback(SB), R9
	JMP (R9)

// buttonContextDestroyTrampoline: x20 -> x0
TEXT ·buttonContextDestroyTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R0
	MOVD ·buttonContextDestroyCb(SB), R9
	JMP (R9)

TEXT ·noopDealloc(SB), NOSPLIT|NOFRAME, $0
	RET
