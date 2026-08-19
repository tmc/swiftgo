//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestD2ForeignThreadMutationTeeth gives D2's foreign-thread gate its teeth.
//
// BOTH of these are ROUTING teeth, and that is a finding rather than an
// omission. Each was run before it was written down, and each reddens the
// gate's SAME-THREAD CONTROL first -- the message never reaches the Go
// implementation, or reaches it somewhere else, and that is as true on the
// parent's thread as on a foreign one.
//
// No mutation of swiftgo isolates the THREAD axis, because swiftgo contains no
// line that implements foreign-thread entry. The implementation runs wherever
// it is called from; attaching an unknown thread is the Go runtime's own
// cgocallback and needm, not our code, so there is nothing here to break that
// only breaks off-thread. The second mutation is included precisely to
// demonstrate that: it is the plausible regression -- someone serializing
// delegate calls onto a pinned worker, the shape the @MainActor row will
// tempt -- and it still reddens the control. A tooth was looked for on the
// thread axis and none exists.
//
// What gates the thread axis instead is the gate's own three-part conjunction:
// the answer must equal the id the PARENT measured from the pthread_t and must
// differ from the parent's own thread. Neither can be satisfied by a call that
// stayed home.
func TestD2ForeignThreadMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftobjc/", []treeMutation{
		{
			// The receiver is what selects the instance's
			// implementation out of a shared class. Dropping it
			// leaves an unknown receiver, which answers zero.
			name: "the delegate callback drops its receiver",
			file: "swiftobjc/delegate_darwin.go",
			gate: "TestDelegateOnAForeignThread",
			old:  "\t\t\treturn dispatch(self, nil)",
			new:  "\t\t\treturn dispatch(0, nil)",
		},
		{
			// Reddens the control, not only the foreign cases. See
			// the doc comment: this is the demonstration that the
			// thread axis has no tooth of its own.
			name: "delegate calls are serialized onto a pinned worker",
			file: "swiftobjc/delegate_darwin.go",
			gate: "TestDelegateOnAForeignThread",
			old:  "\t\treturn impls[idx](args)",
			new: "\t\tdone := make(chan uintptr, 1)\n" +
				"\t\tgo func() { runtime.LockOSThread(); done <- impls[idx](args) }()\n" +
				"\t\treturn <-done",
		},
	})
}
