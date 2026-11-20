package swiftcall

// This file holds the darwin/arm64 calling convention's measured vocabulary:
// register-file capacities and argument kinds. The declarations are
// unconstrained so the platform-neutral plan layer in plan.go compiles on any
// target, but they describe the darwin/arm64 ABI and only that ABI. The
// package still refuses to build anywhere else — see
// swiftcall_unsupported.go — because no carrier is measured for another
// target. Execution machinery lives in swiftcall_darwin_arm64.go.

import "fmt"

// Register and stack capacities of the trampoline.
const (
	maxArguments = 7 // register words [Call] and [CallIndirect] accept

	numIntRegisters   = 8  // x0 through x7
	numFloatRegisters = 8  // v0 through v7
	numStackWords     = 64 // spill slots the trampoline frame supports (512 bytes)
	numResultVectors  = 4  // v0 through v3, read back after the call

	// MaxStackBytes is the maximum byte size of the stack argument area
	// [Invoke] and [Plan.Execute] support.
	MaxStackBytes = numStackWords * 8

	// MaxArguments is the maximum number of arguments [Invoke] and [Plan]
	// accept. Register files hold up to eight integer and eight
	// floating-point or vector arguments; overflow arguments pack onto the
	// stack up to [MaxStackBytes].
	MaxArguments = numIntRegisters + numFloatRegisters + numStackWords
)

// Kind says which register file an argument belongs to.
type Kind uint8

const (
	// KindInt is an integer, boolean, or pointer value (1, 2, 4, or 8 bytes),
	// passed in x0 through x7 and then packed at natural alignment on the stack.
	KindInt Kind = iota

	// KindFloat is a floating-point bit pattern (4 or 8 bytes), passed in
	// v0 through v7 and then packed at natural alignment on the stack. A
	// Float (float32) occupies the low 32 bits of Lo, a Double (float64) all
	// 64; see [Float32], [Float64], [math.Float32bits], and [math.Float64bits].
	KindFloat

	// KindVector is a 128-bit vector (16 bytes, 16-byte aligned) such as
	// SIMD4<Float>, passed whole in v0 through v7 and then at a 16-byte
	// aligned offset on the stack. Lo is the low half, Hi the high half.
	KindVector
)

// alignUp rounds n up to the next multiple of align, which must be a power of 2.
func alignUp(n, align int) int {
	return (n + align - 1) &^ (align - 1)
}

// validateArgLayout checks that width and align match the darwin/arm64 ABI
// rules for kind.
func validateArgLayout(kind Kind, width, align int) error {
	switch kind {
	case KindInt:
		switch width {
		case 1, 2, 4, 8:
		default:
			return fmt.Errorf("integer width %d not in {1, 2, 4, 8}", width)
		}
		if align != width {
			return fmt.Errorf("integer width %d requires alignment %d, got %d", width, width, align)
		}
	case KindFloat:
		switch width {
		case 4, 8:
		default:
			return fmt.Errorf("float width %d not in {4, 8}", width)
		}
		if align != width {
			return fmt.Errorf("float width %d requires alignment %d, got %d", width, width, align)
		}
	case KindVector:
		if width != 16 {
			return fmt.Errorf("vector width %d must be 16", width)
		}
		if align != 16 {
			return fmt.Errorf("vector alignment %d must be 16", align)
		}
	default:
		return fmt.Errorf("invalid kind %d", kind)
	}
	return nil
}
