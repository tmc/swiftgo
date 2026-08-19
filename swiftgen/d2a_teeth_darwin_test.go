//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestD2aObjCSelectorMutationTeeth is D2a's gate over the placements that
// make a message send a message send.
//
// Every case here is invisible to a result comparison alone, which is the
// point the swiftobjc gates establish first: the Swift dispatch thunk and the
// Objective-C method are two addresses that return the same number for the
// same receiver. Nothing about 42 says which one ran. What distinguishes them
// is where the receiver, the selector and the argument sit, and each of these
// mutations moves exactly one of those.
func TestD2aObjCSelectorMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftobjc/", []treeMutation{
		{
			// THE ROADMAP'S NAMED MUTATION: "put self in x20".
			//
			// This is the mistake a binding makes when it reaches
			// the Objective-C entry point with Swift's habits. It
			// does not crash and it does not return nonsense:
			// objc_msgSend answers a nil receiver with zero, so the
			// call returns 0 and x20 is ignored by a C function.
			// A gate that only checked for an error, or that
			// treated any returned value as an answer, would pass.
			name: "the receiver sent in x20 as if the message were a Swift call",
			file: "swiftobjc/swiftobjc_darwin.go",
			gate: "TestD2aSelectorCallAgreesWithSwift",
			old: "\tregs[0] = recv\n\tregs[1] = sel\n\tcopy(regs[2:], args)\n" +
				"\tr, _, _, _, err := swiftcall.Call(msgSendFn, 0, &regs, 0)",
			new: "\tregs[0] = 0\n\tregs[1] = sel\n\tcopy(regs[2:], args)\n" +
				"\tr, _, _, _, err := swiftcall.Call(msgSendFn, recv, &regs, 0)",
		},
		{
			// The receiver and the selector exchanged. Both are
			// words the runtime is willing to load from, so this
			// is not rejected anywhere before the dispatch.
			name: "the receiver and the selector exchanged",
			file: "swiftobjc/swiftobjc_darwin.go",
			gate: "TestD2aSelectorCallAgreesWithSwift",
			old:  "\tregs[0] = recv\n\tregs[1] = sel\n",
			new:  "\tregs[0] = sel\n\tregs[1] = recv\n",
		},
		{
			// The explicit arguments placed from x1, which is the
			// arithmetic a binding does when it forgets that the
			// selector occupies a register. The selector is
			// overwritten by the integer, so the dispatch is on
			// whatever selector 41 names.
			name: "the explicit arguments placed from x1, over the selector",
			file: "swiftobjc/swiftobjc_darwin.go",
			gate: "TestD2aSelectorCallAgreesWithSwift",
			old:  "\tcopy(regs[2:], args)",
			new:  "\tcopy(regs[1:], args)",
		},
		{
			// The class name spelled with the mangled Swift prefix
			// rather than the Objective-C one. objc_getClass does
			// not answer to it, so the receiver identity gate
			// fails by an assertion and no message is ever sent —
			// which is the case that proves the name is measured
			// and not decorative.
			// D2b-1 moved SwiftClassName to swiftobjc/plan.go, which
			// is the derivation half of a plan and carries no build
			// tag, so a generator can spell a class name on any host.
			// The mutation is unchanged; only its file moved.
			name: "the Swift class's Objective-C name given the wrong prefix",
			file: "swiftobjc/plan.go",
			gate: "TestD2aTheObjCClassIsTheSwiftMetadata",
			old:  "\tb.WriteString(\"_TtC\")",
			new:  "\tb.WriteString(\"_TtCC\")",
		},
	})
}
