#include "textflag.h"

// foreachContentTrampoline is the entry point SwiftUI calls for the ForEach
// content closure over a Range<Int>.
//
// Measured rather than inherited from T29's shape. With the callback entered
// through a diagnostic trampoline that reports x0, x1, x8 and x20:
//
//	DIAG t23content x0=0x0 x1=0x1f7c21858 x8=0x16d194540 x20=0x75d002d80
//	DIAG t23content x20+16=0x1030809e0
//
// x0 is the Int element, passed directly, and was already correct. x8 is the
// indirect AnyView result and x20 the closure context, whose capture at +16 is
// the view table. purego hands a Go callback only x0-x7, so registering it
// directly made it read x1 and x2 for those two.
//
// R27 is saved and restored rather than tail jumped through: the Go assembler
// materialises a Go global's address with ADRP into R27, which AAPCS64 makes
// callee-saved. Same shape as swiftui/swiftui_trampolines_darwin_arm64.s.
TEXT ·foreachContentTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R1
	MOVD   R20, R2
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·foreachContentCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET
