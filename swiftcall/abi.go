package swiftcall

// This file holds the darwin/arm64 calling convention's measured vocabulary:
// register-file capacities and argument kinds. The declarations are
// unconstrained so the platform-neutral plan layer in plan.go compiles on any
// target, but they describe the darwin/arm64 ABI and only that ABI. The
// package still refuses to build anywhere else — see
// swiftcall_unsupported.go — because no carrier is measured for another
// target. Execution machinery lives in swiftcall_darwin_arm64.go.

// Register and stack capacities of the trampoline.
const (
	maxArguments = 7 // register words [Call] and [CallIndirect] accept

	numIntRegisters   = 8 // x0 through x7
	numFloatRegisters = 8 // v0 through v7
	numStackWords     = 8 // spill slots the trampoline frame reserves
	numResultVectors  = 4 // v0 through v3, read back after the call

	// MaxArguments is the number of arguments [Invoke] accepts. Integer
	// arguments beyond the eighth occupy stack slots, of which the
	// trampoline frame reserves eight.
	MaxArguments = numIntRegisters + numStackWords
)

// Kind says which register file an argument belongs to.
type Kind uint8

const (
	// KindInt is an integer or pointer word, passed in x0 through x7 and
	// then on the stack.
	KindInt Kind = iota

	// KindFloat is a floating-point bit pattern, passed in v0 through v7
	// and then on the stack. A Float occupies the low 32 bits of Lo, a
	// Double all 64; see [math.Float32bits] and [math.Float64bits].
	KindFloat

	// KindVector is a 128-bit vector such as SIMD4<Float>, passed whole in
	// v0 through v7. Lo is the low half, Hi the high half.
	KindVector
)
