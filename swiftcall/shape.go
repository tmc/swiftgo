package swiftcall

// SelfKind describes how a declaration receives its receiver or metatype.
type SelfKind int

const (
	// SelfNone means no self register assignment. Free functions.
	SelfNone SelfKind = iota

	// SelfPointer means x20 carries a pointer to the instance value.
	// Used by instance methods on resilient structs and classes.
	SelfPointer

	// SelfMetatype means x20 carries the type metadata pointer,
	// obtained from the metadata accessor ($sXXXVMa).
	// Used by static methods.
	SelfMetatype
)

// String returns the human-readable name of k ("none", "pointer", "metatype",
// or "unknown").
func (k SelfKind) String() string {
	switch k {
	case SelfNone:
		return "none"
	case SelfPointer:
		return "pointer"
	case SelfMetatype:
		return "metatype"
	default:
		return "unknown"
	}
}

// Shape describes the ABI requirements of a single Swift call that go beyond
// the C convention. Two declarations with the same Shape use the same stub.
type Shape struct {
	// Self is the kind of value x20 must carry. SelfNone means no assignment.
	Self SelfKind

	// IndirectIn contains parameter indices passed by address.
	IndirectIn []int

	// IndirectReturn is true when the result is written through a buffer
	// whose address the caller places in x8.
	IndirectReturn bool

	// Throws is true when x21 must be zeroed before the call and read after.
	Throws bool

	// Context is true when closure context is passed in x20.
	Context bool

	// StackArgs is true when arguments exceed the register files and spill
	// to the stack. Handled by [Invoke], not by [Call].
	StackArgs bool

	// InOut contains indices passed as addresses and written back.
	InOut []int

	// TupleResult is the count of result registers used (e.g. 2 for 2-element tuple).
	TupleResult int

	// Existential contains argument indices requiring metadata and a witness table.
	Existential []int

	// NeedsSIMD is true when arguments or results use the vector registers
	// (v0-v7). Handled by [Invoke], which is why such a shape still needs
	// the stub rather than a direct purego call.
	NeedsSIMD bool
}

// NeedsStub reports whether this shape requires a runtime stub. A shape
// with no self, no context, no indirect return, no indirect in, no throws,
// no inout, no stack args, no existential, and standard result uses purego directly.
func (s Shape) NeedsStub() bool {
	return s.Self != SelfNone || s.Context || s.IndirectReturn || s.Throws ||
		len(s.IndirectIn) > 0 || len(s.InOut) > 0 || s.StackArgs || len(s.Existential) > 0 || s.TupleResult > 1 || s.NeedsSIMD
}

// key returns a cache-suitable identifier for this shape.
func (s Shape) key() uint8 {
	var k uint8
	switch s.Self {
	case SelfPointer:
		k |= 1 << 0
	case SelfMetatype:
		k |= 1 << 1
	}
	if s.IndirectReturn {
		k |= 1 << 2
	}
	if s.Throws {
		k |= 1 << 3
	}
	if s.Context {
		k |= 1 << 4
	}
	if s.StackArgs {
		k |= 1 << 5
	}
	if len(s.IndirectIn) > 0 || len(s.InOut) > 0 || len(s.Existential) > 0 {
		k |= 1 << 6
	}
	if s.TupleResult > 1 {
		k |= 1 << 7
	}
	return k
}
