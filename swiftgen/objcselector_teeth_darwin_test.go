//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestD2bObjCSelectorDerivationTeeth is D2b-1's gate over the derivation.
//
// D2a's teeth were about PLACEMENT: where the receiver, the selector and the
// arguments sit. These are about NAMES, and they are invisible to the same
// thing D2a's were invisible to. A selector the generator got wrong still
// registers — sel_registerName interns any string — and a class name the
// generator got wrong still looks like a name. Nothing about the shape of the
// generated code says whether the strings in it were derived or copied.
//
// The first two mutations are caught by an address rather than by a value,
// because no value can catch them: the Swift dispatch thunk and the
// Objective-C method return the same number for the same receiver.
func TestD2bObjCSelectorDerivationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftgen/", []treeMutation{
		{
			// The first-argument-label fold dropped. This is the
			// mistake a generator makes when it treats the selector
			// as the base name with one colon per argument, which
			// is right for every unlabeled method and wrong here.
			// The derived string becomes d2bxAdd:by:, the class
			// does not implement it, and the runtime answers with
			// its forwarding trampoline rather than with nil.
			name: "the first argument label not folded into the selector",
			file: "swiftobjc/plan.go",
			gate: "TestD2bDerivedSelectorSelectsTheCompilerThunk",
			old:  "\tif labels[0] != \"\" {\n\t\tb.WriteString(upperFirst(labels[0]))\n\t}",
			new:  "\tif false {\n\t\tb.WriteString(upperFirst(labels[0]))\n\t}",
		},
		{
			// The fold performed without capitalizing. Swift
			// capitalizes the label it folds, so this produces
			// d2bxAddto:by: — one byte from correct, and a
			// selector no class implements. It is caught by the
			// differential, where the send reaches
			// doesNotRecognizeSelector and the child dies.
			name: "the folded argument label not capitalized",
			file: "swiftobjc/plan.go",
			gate: "TestD2bDerivedPlanAgreesWithSwift",
			old:  "b.WriteString(upperFirst(labels[0]))",
			new:  "b.WriteString(labels[0])",
		},
		{
			// The class named as the source spells it rather than
			// as the Objective-C runtime does. objc_getClass does
			// not answer to "D2bxObjCBox", so the plan cannot
			// resolve and no message is sent. This is distinct
			// from D2a's _TtC/_TtCC tooth: that one proved
			// SwiftClassName is measured, this one proves the
			// generator CALLS it rather than writing a name down.
			name: "the generated plan given the source class name",
			file: "swiftgen/objcselector.go",
			gate: "TestD2bSelectorIsDerivedNotEchoed",
			old:  "Class:    swiftobjc.SwiftClassName(module, class),",
			new:  "Class:    class,",
		},
		{
			// The precedence put back the way it was. Without the
			// Objective-C route taking the declaration first, the
			// non-final class refusal answers again and both @objc
			// methods leave the accepted set. It is caught by the
			// element-wise accepted-identity comparison, which is
			// the check a count would have let through.
			name: "the objc selector route not taken before the receiver route",
			file: "swiftgen/generate.go",
			gate: "TestGenerateFixture",
			old:  "\t\tif objcSelectorOwned(d) {",
			new:  "\t\tif false && objcSelectorOwned(d) {",
		},
	})
}
