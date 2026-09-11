#include "textflag.h"

// keyedContentTrampoline is the entry point SwiftUI calls for the keyed ForEach
// content closure.
//
// ForEach.init(_:id:content:) is generic over Element and Content, so Swift
// passes the element indirectly in x0, takes the AnyView result indirectly
// through x8, and hands the closure context in x20. A purego callback sees
// only x0-x7, so registering the Go callback directly made it read x1 and x2
// as the result pointer and the context. Those registers hold whatever
// SwiftUI's caller happened to leave there.
//
// R27 is saved and restored rather than tail jumped through: the Go assembler
// materialises the address of a Go global with ADRP into R27, which AAPCS64
// makes callee-saved. Copying the production shape at
// swiftui/swiftui_trampolines_darwin_arm64.s.
TEXT ·keyedContentTrampoline(SB), NOSPLIT|NOFRAME, $0
	MOVD   R8, R1
	MOVD   R20, R2
	MOVD.W R30, -32(RSP)
	MOVD   R27, 16(RSP)
	MOVD   ·keyedContentCb(SB), R9
	BL     (R9)
	MOVD   16(RSP), R27
	MOVD.P 32(RSP), R30
	RET
