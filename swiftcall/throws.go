package swiftcall

// ThrowKind describes how a Swift callee reports thrown errors on darwin/arm64.
type ThrowKind uint8

const (
	// ThrowNone means the callee does not throw.
	ThrowNone ThrowKind = iota

	// ThrowUntyped is the Swift untyped throw convention (throws / throws(any Error)).
	// The caller zeroes x21 before the call; on throw, x21 holds an owned Swift
	// error box pointer that the caller releases with swift_errorRelease.
	ThrowUntyped

	// ThrowTypedDirect is Swift 6 typed throws (throws(E)) where E is returned
	// directly in integer result registers (x0..x3) when thrown. The caller
	// zeroes x21 before the call; on throw, x21 is non-zero (1) and the thrown
	// value occupies Result.R1..R4 instead of the normal return value.
	ThrowTypedDirect

	// ThrowTypedIndirect is Swift 6 typed throws (throws(E)) where E is written
	// into a caller-supplied buffer whose address is passed as a trailing
	// pointer argument after all explicit and hidden arguments (in the next
	// available integer register x0..x7, or packed at 8-byte alignment on the
	// stack when x0..x7 are full). The caller zeroes x21 before the call; on
	// throw, x21 is non-zero (1) and the caller's error buffer holds the
	// initialized error value.
	ThrowTypedIndirect
)

// String returns the human-readable name of k ("none", "untyped",
// "typed-direct", "typed-indirect", or "unknown").
func (k ThrowKind) String() string {
	switch k {
	case ThrowNone:
		return "none"
	case ThrowUntyped:
		return "untyped"
	case ThrowTypedDirect:
		return "typed-direct"
	case ThrowTypedIndirect:
		return "typed-indirect"
	default:
		return "unknown"
	}
}

// Threw reports whether the callee returned a non-zero x21 error indicator.
//
// For untyped throws (throws / throws(any Error)), Err holds an owned Swift
// error box pointer. For Swift 6 typed throws (throws(E)), Err is 1 when an
// error was thrown; the thrown value is in R1..R4 (direct) or in the
// caller-supplied error buffer (indirect).
func (r Result) Threw() bool {
	return r.Err != 0
}
