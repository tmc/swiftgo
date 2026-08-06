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

	// IndirectReturn is true when the result is written through a buffer
	// whose address the caller places in x8.
	IndirectReturn bool

	// Throws is true when x21 must be zeroed before the call and read after.
	Throws bool
}

// NeedsStub reports whether this shape requires a runtime stub. A shape
// with no self, no indirect return, and no throws can be called directly
// through purego without a stub.
func (s Shape) NeedsStub() bool {
	return s.Self != SelfNone || s.IndirectReturn || s.Throws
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
	return k
}
