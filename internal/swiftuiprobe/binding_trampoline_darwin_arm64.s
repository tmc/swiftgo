#include "textflag.h"

// bindingGetTrampoline is the entry point Swift calls for the Binding<Int> get
// closure.
//
// Measured rather than inherited from T23's or T29's shape, and it is NOT the
// same shape. With the callback entered through a diagnostic trampoline that
// reports x0, x1, x8 and x20:
//
//	DIAG t22get x0=0x1035fe5c0 x1=0x3 x8=0x16f5a23a0 x20=0x1035fe590
//	DIAG t22get x20+32=0x100c74510
//
// The getter takes no argument: x8 is the indirect Int result and x20 the
// closure context, whose capture at +32 is the cell. x0 is not the result
// pointer -- it is near the context and carries no meaning here. Registering
// the Go callback directly made it read x0 as the destination and x1 as the
// context, and x1 held 3, so it dereferenced 3+32 and faulted at 0x23. That is
// the addr=0x23 seen in the suite.
//
// Both arguments move, so this is a two-register shuffle like
// anyViewCallbackTrampoline in the production file, not T23's three.
//
// R27 is saved and restored rather than tail jumped through: the Go assembler
// materialises a Go global's address with ADRP into R27, which AAPCS64 makes
// callee-saved. Same shape as swiftui/swiftui_trampolines_darwin_arm64.s.
TEXT ·bindingGetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·bindingGetCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET

// bindingSetTrampoline is the entry point Swift calls for the Binding<Int> set
// closure.
//
// Measured, with the get closure already repaired so the setter is reachable:
//
//	DIAG t22set x0=0x646abac1e0f0 x1=0x0 x8=0x10256ebf0 x20=0x1048821d0
//	DIAG t22set x20+32=0x1027d8510
//
// Only one register moves here. x0 already carries the new value's address and
// the callback reads it correctly; the context is in x20, and the raw
// registration read x1, which held 0, so it dereferenced 0+32 and faulted at
// 0x20. Whether x0 is genuinely the value pointer is not asserted by this
// shuffle -- it is asserted by the round-trip check in TestT22BindingRoundTrip,
// which compares the cell against the value that was set.
TEXT ·bindingSetTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R20, R1
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·bindingSetCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET
