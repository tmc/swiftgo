//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestB4bResilientInOutTeeth gives B4's second pointee its tooth: the
// generated binding for an inout whose pointee is a resilient struct.
//
// ONE tooth, and the count is the finding rather than a shortfall.
//
// The mutation that is specific to this lowering -- restoring copy-in/copy-out
// for the new shape, by making bindingInOutCopied answer for every inout -- is
// NOT ADMISSIBLE and is not carried. It was written, run, and refused by the
// runner itself: "the mutated tree failed before TestGenerateFixture ran, so
// this is a build error rather than a caught mutation". The wrong lowering for
// this pointee emits "uintptr(*p0)" over a handle, which is not a Go
// expression, so the mutated generator cannot produce a package that builds
// and there is no assertion to redden. A build error is the same defect class
// as a red null control: the gate did not run, so it caught nothing, and
// counting it would be counting a test that never executed.
//
// The tooth that IS carried is behavioural, and it is not exclusive to the
// inout: offsetting the address handed to Swift by one word reddens every
// binding that passes a resilient struct, by value as well as by inout. It is
// named as shared rather than presented as B4's own. No mutation of this tree
// isolates the inout axis, because the inout and the by-value case emit the
// IDENTICAL argument word -- the handle's storage address -- and differ only
// in what the callee is permitted to do to what that address holds. The axis
// was searched for a tooth and none exists; what gates it instead is the
// differential, which reads the value back through the type's accessors after
// the call and compares it field by field against what Swift's own inout call
// produced.
func TestB4bResilientInOutTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftgen/", []treeMutation{
		{
			// The callee is handed an address one word past the
			// value's storage, so it reads and writes the second
			// field where the first belongs.
			name: "the resilient struct's address is offset by one word",
			file: "swiftgen/emit_shape.go",
			gate: "TestGenerateFixture",
			old: `	case shapeStruct:
		if !s.frozen {
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s.value.Pointer())))\n", name)`,
			new: `	case shapeStruct:
		if !s.frozen {
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s.value.Pointer())+8))\n", name)`,
		},
	})
}
