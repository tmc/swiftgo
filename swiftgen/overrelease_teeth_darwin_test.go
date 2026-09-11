//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestB3OverReleaseMutationTeeth is B3's named mutation, "double-destroy a
// copy", landed on the CODE rather than on the gate's own child.
//
// The gate deliberately over-releases in a child and requires a fault, so it
// would be easy -- and worthless -- to give it teeth by deleting a line from
// that child: a gate whose only tooth is editing its own test is testing the
// harness. Each mutation below instead makes the lowering release twice, which
// turns the gate's BALANCED null control into a fault. A correct single
// release stops surviving, and that is what reddens.
//
// Three mutations for four shapes, because there are three destroy sites:
// Dictionary and Set share swifthashed's swiftType.destroy, so one mutation
// covers both and neither shape has a tooth the other does not.
//
// [LIMIT] The oracle the gate reads is Go's own traceback FORMAT -- the exact
// line "SIGSEGV: segmentation violation" and "sigcode=2" -- and a format is
// not a contract. A Go release may reword either one, and if it does this gate
// goes red for a reason that has nothing to do with swiftgo. Read a format
// change as a format change, not as an over-release regression.
func TestB3OverReleaseMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/b3release/", []treeMutation{
		{
			name: "a heap String is released twice",
			file: "swiftstring/swiftstring.go",
			gate: "TestB3OverReleaseFaults",
			old:  "\treturn largeRelease(s)",
			new:  "\tlargeRelease(s)\n\treturn largeRelease(s)",
		},
		{
			name: "an Array's destroy witness runs twice",
			file: "swiftarray/value_darwin_arm64.go",
			gate: "TestB3OverReleaseFaults",
			old:  "\terr := v.typ.Destroy(unsafe.Pointer(&word))",
			new:  "\tv.typ.Destroy(unsafe.Pointer(&word))\n\terr := v.typ.Destroy(unsafe.Pointer(&word))",
		},
		{
			// Reddens both the Dictionary and the Set balanced case.
			name: "a hashed collection's destroy witness runs twice",
			file: "swifthashed/build_darwin_arm64.go",
			gate: "TestB3OverReleaseFaults",
			old:  "func (t swiftType) destroy(word *uintptr) error { return t.typ.Destroy(unsafe.Pointer(word)) }",
			new: "func (t swiftType) destroy(word *uintptr) error {\n" +
				"\tt.typ.Destroy(unsafe.Pointer(word))\n" +
				"\treturn t.typ.Destroy(unsafe.Pointer(word))\n}",
		},
	})
}
