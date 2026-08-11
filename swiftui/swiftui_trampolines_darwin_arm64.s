#include "textflag.h"

// vstackCopyTrampoline: x8 -> x0, x20 -> x1
TEXT ·vstackCopyTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R0
	MOVD R20, R1
	MOVD ·vstackCopyCallback(SB), R16
	JMP (R16)

// anyViewCallbackTrampoline: x8 -> x0, x20 -> x1
TEXT ·anyViewCallbackTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R0
	MOVD R20, R1
	MOVD ·anyViewCallbackFn(SB), R16
	JMP (R16)

// bindingGetTrampoline: x8 -> x0, x20 -> x1
TEXT ·bindingGetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R0
	MOVD R20, R1
	MOVD ·bindingGetCb(SB), R16
	JMP (R16)

// bindingSetTrampoline: x20 -> x1
TEXT ·bindingSetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R1
	MOVD ·bindingSetCb(SB), R16
	JMP (R16)

// boolBindingGetTrampoline: x8 -> x0, x20 -> x1
TEXT ·boolBindingGetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R0
	MOVD R20, R1
	MOVD ·boolBindingGetCb(SB), R16
	JMP (R16)

// boolBindingSetTrampoline: x20 -> x1
TEXT ·boolBindingSetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R1
	MOVD ·boolBindingSetCb(SB), R16
	JMP (R16)

// foreachContentTrampoline: x8 -> x1, x20 -> x2
TEXT ·foreachContentTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R1
	MOVD R20, R2
	MOVD ·foreachContentCb(SB), R16
	JMP (R16)

// foreachKeyedContentTrampoline: x8 -> x1, x20 -> x2
TEXT ·foreachKeyedContentTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R8, R1
	MOVD R20, R2
	MOVD ·foreachKeyedContentCb(SB), R16
	JMP (R16)

// foreachContextDestroyTrampoline: x20 -> x0
TEXT ·foreachContextDestroyTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R0
	MOVD ·foreachContextDestroyCb(SB), R16
	JMP (R16)

// bindingContextDestroyTrampoline: x20 -> x0
TEXT ·bindingContextDestroyTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R0
	MOVD ·bindingContextDestroyCb(SB), R16
	JMP (R16)

// buttonActionTrampoline: x20 -> x0
TEXT ·buttonActionTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R0
	MOVD ·buttonActionCallback(SB), R16
	JMP (R16)

// buttonContextDestroyTrampoline: x20 -> x0
TEXT ·buttonContextDestroyTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD R20, R0
	MOVD ·buttonContextDestroyCb(SB), R16
	JMP (R16)



