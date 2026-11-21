package swiftcall

import "math"

// Arg is one positional argument.
//
// On arm64 the two register files are consumed independently and each densely, in
// argument order, which is what AAPCS64 and the Swift convention prescribe.
// Arguments that overflow their register file pack onto the stack at their
// natural alignment per Apple's darwin/arm64 ABI.
type Arg struct {
	Lo, Hi uintptr
	// W3 and W4 are the third and fourth words of a multi-word aggregate
	// value; a scalar or two-word value leaves them zero.
	W3, W4 uintptr
	Kind   Kind
	// Width is the byte width of the value when spilled to the stack:
	// 1, 2, 4, or 8 for KindInt; 4 or 8 for KindFloat; 16 for KindVector.
	// Zero selects the default width for Kind (8 for KindInt and KindFloat,
	// 16 for KindVector).
	Width uint8
	// Align is the natural byte alignment of the value on the stack.
	// Zero selects the natural alignment equal to Width.
	Align uint8
}

// Int returns a word-sized integer or pointer argument (8 bytes).
func Int(v uintptr) Arg { return Arg{Lo: v, Kind: KindInt} }

// Bool returns a 1-byte boolean argument.
func Bool(v bool) Arg {
	var lo uintptr
	if v {
		lo = 1
	}
	return Arg{Lo: lo, Kind: KindInt, Width: 1, Align: 1}
}

// Int8 returns a 1-byte signed integer argument.
func Int8(v int8) Arg { return Arg{Lo: uintptr(uint64(int64(v))), Kind: KindInt, Width: 1, Align: 1} }

// Uint8 returns a 1-byte unsigned integer argument.
func Uint8(v uint8) Arg { return Arg{Lo: uintptr(v), Kind: KindInt, Width: 1, Align: 1} }

// Int16 returns a 2-byte signed integer argument.
func Int16(v int16) Arg { return Arg{Lo: uintptr(uint64(int64(v))), Kind: KindInt, Width: 2, Align: 2} }

// Uint16 returns a 2-byte unsigned integer argument.
func Uint16(v uint16) Arg { return Arg{Lo: uintptr(v), Kind: KindInt, Width: 2, Align: 2} }

// Int32 returns a 4-byte signed integer argument.
func Int32(v int32) Arg { return Arg{Lo: uintptr(uint64(int64(v))), Kind: KindInt, Width: 4, Align: 4} }

// Uint32 returns a 4-byte unsigned integer argument.
func Uint32(v uint32) Arg { return Arg{Lo: uintptr(v), Kind: KindInt, Width: 4, Align: 4} }

// Float returns an 8-byte floating-point argument from its bit pattern.
// For a 4-byte Float (float32) that may spill to the stack, use [Float32].
func Float(bits uint64) Arg { return Arg{Lo: uintptr(bits), Kind: KindFloat} }

// Float32 returns a 4-byte floating-point argument.
func Float32(v float32) Arg {
	return Arg{Lo: uintptr(math.Float32bits(v)), Kind: KindFloat, Width: 4, Align: 4}
}

// Float64 returns an 8-byte floating-point argument.
func Float64(v float64) Arg {
	return Arg{Lo: uintptr(math.Float64bits(v)), Kind: KindFloat, Width: 8, Align: 8}
}

// Vector returns a 128-bit (16-byte, 16-byte aligned) vector argument from its two halves.
func Vector(lo, hi uint64) Arg {
	return Arg{Lo: uintptr(lo), Hi: uintptr(hi), Kind: KindVector, Width: 16, Align: 16}
}

// Result holds the registers the trampoline reads after the call.
type Result struct {
	// R1 through R4 are x0 through x3 on arm64. On amd64 only the
	// declared word result in R1 is available from Plan.Execute.
	R1, R2, R3, R4 uintptr

	// F holds v0 through v3, each as its low and high 64 bits. A Double
	// result is F[0][0]; a Float result its low 32 bits; a SIMD4<Float>
	// result the whole of F[0].
	F [numResultVectors][2]uintptr

	// Err is x21 on arm64, non-zero when a throwing call threw.
	Err uintptr
}
