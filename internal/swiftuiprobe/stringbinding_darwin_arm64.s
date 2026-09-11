//go:build darwin && arm64 && swiftuioracle

#include "textflag.h"

// Binding<String> get/set closures over one Go-owned 16-byte cell holding a
// Swift String in its inline (small) form.
//
// These are pure assembly and never enter Go, which is what T22's purego
// callbacks got wrong: a Swift closure receives its context in x20 and returns
// an indirect value through x8, and purego hands a Go function only x0 and x1.
// Copying the production shape at swiftui/swiftui_trampolines_darwin_arm64.s.
//
// The inline String form owns nothing, so moving both of its words needs no
// retain or release. A heap (large) String would need ARC and is out of scope
// here; the Go side refuses to store one.

// stringBindingGet: x20 holds the closure context, x8 the out pointer.
// The cell address is the context's single capture, at +32.
TEXT ·stringBindingGet(SB), NOSPLIT|NOFRAME, $0
	MOVD 32(R20), R9
	MOVD (R9), R10
	MOVD 8(R9), R11
	MOVD R10, (R8)
	MOVD R11, 8(R8)
	RET

// stringBindingSet: x0 holds the new value's address, x20 the context.
TEXT ·stringBindingSet(SB), NOSPLIT|NOFRAME, $0
	MOVD 32(R20), R9
	MOVD (R0), R10
	MOVD 8(R0), R11
	MOVD R10, (R9)
	MOVD R11, 8(R9)
	MOVD $0, R0
	RET
