//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestC1PanicEscapeMutationTeeth is C1's named mutation, "allow a panic to
// escape", which had no instance anywhere until now. The containment gates
// existed and the recovers they rest on were one deletion away from being
// untested; a row read closed by counting mutations would have counted these.
//
// Two mutations, not one, because there are two recovers. Containment at the
// value shape and containment at the escaping shape are separate code with
// separate gates, and a tooth on one says nothing about the other.
//
// Each mutation removes only the recover, leaving the deferred function, its
// error wrapping and the zeroing in place, so the file still builds and the
// only thing that changes is whether the panic is caught. Both gates run their
// panicking case in a SUBPROCESS for the reason C1 recorded: above the callback
// is a Swift frame carrying no Go unwind information, so an escaping panic is
// not a failed test, it is a dead process -- which the parent then reports.
func TestC1PanicEscapeMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftclosure/", []treeMutation{
		{
			name: "a panic escapes a lent value closure",
			file: "swiftclosure/value_darwin_arm64.go",
			gate: "TestPanicIsContained",
			old:  "\tdefer func() {\n\t\tif v := recover(); v != nil {\n\t\t\t// A panic whose value is an error keeps that error",
			new:  "\tdefer func() {\n\t\tif v := interface{}(nil); v != nil {\n\t\t\t// A panic whose value is an error keeps that error",
		},
		{
			name: "a panic escapes an escaping closure",
			file: "swiftclosure/escaping_darwin_arm64.go",
			gate: "TestEscapingPanicIsContained",
			old:  "\tdefer func() {\n\t\tif v := recover(); v != nil {\n\t\t\tif err, ok := v.(error); ok {\n\t\t\t\te.fail(fmt.Errorf(\"panic in an escaping closure: %w\", err))",
			new:  "\tdefer func() {\n\t\tif v := interface{}(nil); v != nil {\n\t\t\tif err, ok := v.(error); ok {\n\t\t\t\te.fail(fmt.Errorf(\"panic in an escaping closure: %w\", err))",
		},
	})
}
