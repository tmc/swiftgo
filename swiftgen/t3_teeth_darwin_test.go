//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestT3KeyPathMutationTeeth is T3's gate over the key path pattern and over
// the ownership of the object the runtime builds from it.
//
// None of these can be run against the generated package: the pattern, the
// component and the release live in swiftkeypath, which nothing generated
// contains. So each case mutates a copy of the whole tree — a tar copy, never a
// checkout — and runs the swiftkeypath gates in that copy. The null control
// runs first: an unmutated copy must be green, or a red mutated one says
// nothing.
//
// The first three are caught by the calibration comparison against the
// compiler's own key path for the same property, before any value is read. That
// ordering is deliberate: a transposed Root and Value would otherwise have the
// runtime copy forty bytes into an eight-byte buffer.
func TestT3KeyPathMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftkeypath/", []treeMutation{
		{
			// The roadmap's root/value swap. The pattern's two type
			// fields are exchanged, so the runtime instantiates
			// KeyPath<Int, AccS5> where KeyPath<AccS5, Int> was
			// meant. swift_getKeyPath accepts it without complaint.
			name: "the root and value mangled names transposed in the pattern",
			file: "swiftkeypath/swiftkeypath.go",
			gate: "TestT3PairsExecuteAgainstTheCompiler",
			old:  "return b.instantiate(rootName, valueName, root, value, []uint32{component}, access)",
			new:  "return b.instantiate(valueName, rootName, root, value, []uint32{component}, access)",
		},
		{
			// The roadmap's changed component, in the flag half. The
			// component keeps its tag and its offset and loses the
			// mutable bit, which is enough to change the class the
			// runtime instantiates from WritableKeyPath to KeyPath.
			name: "the component's mutable flag dropped",
			file: "swiftkeypath/swiftkeypath.go",
			gate: "TestT3PairsExecuteAgainstTheCompiler",
			old:  "\tif access == Writable {\n\t\tcomponent |= componentMutable\n\t}\n",
			new:  "",
		},
		{
			// The roadmap's changed component, in the offset half.
			// Halving reaches a neighbouring field of AccS5, which is
			// a plausible integer and not a fault.
			name: "the component's byte offset halved",
			file: "swiftkeypath/swiftkeypath.go",
			gate: "TestT3PairsExecuteAgainstTheCompiler",
			old:  "component := uint32(componentStructTag) | uint32(offset)",
			new:  "component := uint32(componentStructTag) | uint32(offset/2)",
		},
		{
			// The offset computed rather than read. It agrees with the
			// metadata for every root whose fields are all words, so
			// only T3xPacked — two Bools and an Int at 0, 1 and 8 —
			// separates the two.
			name: "the field offset computed from the index instead of read from the metadata",
			file: "swiftkeypath/swiftkeypath.go",
			gate: "TestT3PairsExecuteAgainstTheCompiler",
			old:  "\toffset := offsets[index]\n",
			new:  "\toffset := uintptr(index) * 8\n",
		},
		{
			// The leak. A key path is a class instance, so the
			// reference this Path owns is given back by a release and
			// by nothing else; skipping it answers every call
			// correctly and moves only the count.
			name: "the key path's release dropped from Close",
			file: "swiftkeypath/swiftkeypath.go",
			gate: "TestT3OwnershipIsRetainRelease",
			old:  "\tp.b.rt.Release(p.obj)\n\tp.obj = 0",
			new:  "\tp.obj = 0 // the reference this Path owns is never given back",
		},
		{
			// The other half of the ownership ledger: the value a
			// read produced arrives at +1, and a buffer never marked
			// initialized is released without its destroy witness. The
			// read still answers correctly; only the fixture's deinit
			// counter is different.
			name: "the value a read produced never marked initialized",
			file: "swiftkeypath/swiftkeypath.go",
			gate: "TestT3OwnershipIsRetainRelease",
			old:  "\truntime.KeepAlive(p)\n\tmv.SetInitialized()\n\treturn mv, nil",
			new:  "\truntime.KeepAlive(p)\n\treturn mv, nil",
		},
		{
			// The class-root refusal. A ReferenceWritableKeyPath's
			// setter takes the reference rather than the storage, and
			// admitting a class root here would build a path whose
			// component is a struct-offset one over an object header.
			name: "the struct-root check dropped, admitting a class root",
			file: "swiftkeypath/swiftkeypath.go",
			gate: "TestT3Refusals",
			old:  "\tif kind := root.Kind(); kind != swiftruntime.KindStruct {",
			new:  "\tif kind := root.Kind(); false && kind != swiftruntime.KindStruct {",
		},
	})
}

// TestT3SubscriptMutationTeeth is T3's gate over the subscript entry points.
//
// The first case is the roadmap's setter-as-getter: exchanging the two accessor
// letters makes MangleSubscript hand back the setter's symbol where the getter
// was asked for, which is exactly the defect. It is a silent one — the setter
// entry called with the getter's argument list returns a plausible integer and
// corrupts the receiver — and TestT3SubscriptSetterCalledAsAGetter asserts that
// separately.
//
// The second is the label rule. A subscript index carries no argument label
// unless one is written, the opposite of a function parameter, and applying the
// function rule produces a well-formed symbol that no image exports.
func TestT3SubscriptMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftgen/", []treeMutation{
		{
			name: "the getter and setter accessor letters exchanged",
			file: "swiftmangle/accessor.go",
			gate: "TestT3SubscriptGetAndSetMatchSwift",
			old:  "\tGet Accessor = \"g\"\n\t// Set is the setter, mangled vs.\n\tSet Accessor = \"s\"",
			new:  "\tGet Accessor = \"s\"\n\t// Set is the setter, mangled vs.\n\tSet Accessor = \"g\"",
		},
		{
			name: "the subscript's index labels read with the function rule",
			file: "swiftinterface/swiftinterface.go",
			gate: "TestT3SubscriptSymbolsComeFromTheInterface",
			old:  "\t\t\t\t\t\td.Params = parseIndices(line[start+1 : end])",
			new:  "\t\t\t\t\t\td.Params = parseParams(line[start+1 : end])",
		},
	})
}

// TestT3InterfaceMutationTeeth is T3's gate over the coroutine refusal.
//
// The refusal is driven by the interface's own accessor lines and by nothing
// else, so the mutation is to stop reading them. The export table cannot stand
// in: swiftc emits working ordinary getter and setter thunks around a
// coroutine-only subscript, which TestT3CoroutineSubscriptIsNotRefusedByItsSymbols
// asserts.
func TestT3InterfaceMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftinterface/", []treeMutation{
		{
			name: "the coroutine accessors no longer refused",
			file: "swiftinterface/swiftinterface.go",
			gate: "TestT3SubscriptsAreClassified",
			old:  "\t\tcase \"_read\", \"_modify\":",
			new:  "\t\tcase \"_readNeverPrinted\", \"_modifyNeverPrinted\":",
		},
		{
			name: "the subscript declaration no longer parsed",
			file: "swiftinterface/swiftinterface.go",
			gate: "TestT3SubscriptsAreParsed",
			old:  "\t\t} else if declAt = keywordIndex(line, \"subscript\"); declAt != -1 {",
			new:  "\t\t} else if declAt = keywordIndex(line, \"subscriptNeverPrinted\"); declAt != -1 {",
		},
		{
			name: "the three key path refusals collapsed into one",
			file: "swiftinterface/swiftinterface.go",
			gate: "TestT3KeyPathReasonsAreSeparate",
			old:  "\t\tcase \"AnyKeyPath\", \"PartialKeyPath\":",
			new:  "\t\tcase \"AnyKeyPathNeverSpelled\", \"PartialKeyPathNeverSpelled\":",
		},
	})
}
