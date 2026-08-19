//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// D2b-2's teeth, in two families because they are caught in two places.
//
// The lifetime teeth are caught by swiftobjc's own gates, which read the
// Objective-C runtime's reference count and helper call counts directly. The
// lowering teeth are caught by ./swiftgen/, where the generated package is
// built and its differential and block gate run.
//
// Every one of these mutations leaves callObjCBlock returning the right
// number, which is the reason they exist. The block's invoke slot is entered
// directly by the compiled Swift, so the isa, the flags, the descriptor and
// the ownership are all invisible to the value that comes back.

// TestD2b2BlockLifetimeTeeth are the four the roadmap's D2 row names and the
// lifetime ones the measurement implies, each against the block swiftobjc
// fabricates.
func TestD2b2BlockLifetimeTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftobjc/", []treeMutation{
		{
			// The roadmap's "use a global-block ISA for a
			// capturing block", in the form that is only about the
			// isa. It is caught by a LAYOUT assertion rather than
			// by behaviour, and that is the measurement rather
			// than a weakness: BLOCK_NEEDS_FREE, not the isa, is
			// what _Block_copy tests, so a block wearing the
			// global class but declaring NEEDS_FREE still behaves
			// correctly. The isa is checked because it is wrong,
			// not because the runtime notices.
			name: "the global block class used as the isa",
			file: "swiftobjc/block_darwin.go",
			gate: "TestLentBlockIsTheHeapShape",
			old:  `{"_NSConcreteMallocBlock", &nsConcreteMallocBlock},`,
			new:  `{"_NSConcreteGlobalBlock", &nsConcreteMallocBlock},`,
		},
		{
			// The same roadmap tooth in the form the runtime DOES
			// notice: the literal declares itself global. Then
			// _Block_copy is a no-op, _Block_release is inert, the
			// reference count never moves and the dispose helper
			// never runs -- and every call still answers correctly.
			name: "the literal declared global instead of heap-resident",
			file: "swiftobjc/block_darwin.go",
			gate: "TestBlockCopyIsARetainInPlace",
			old:  "l.flags = blockNeedsFree | blockHasCopyDispose | blockHasSignature | blockRefCountStep",
			new:  "l.flags = blockIsGlobal | blockHasCopyDispose | blockHasSignature",
		},
		{
			// BLOCK_NEEDS_FREE omitted. The runtime promotes on the
			// first copy: it allocates a fresh block, copies the
			// literal in, and calls the copy helper. The callee
			// then holds a duplicate this package does not own,
			// whose eventual dispose deletes a registry token that
			// is still in use -- and the duplicate carries the same
			// capture word, so it answers the right number too.
			name: "BLOCK_NEEDS_FREE omitted from the literal",
			file: "swiftobjc/block_darwin.go",
			gate: "TestBlockCopyIsARetainInPlace",
			old:  "l.flags = blockNeedsFree | blockHasCopyDispose | blockHasSignature | blockRefCountStep",
			new:  "l.flags = blockHasCopyDispose | blockHasSignature | blockRefCountStep",
		},
		{
			// The roadmap's "drop the copy/dispose helpers", as the
			// runtime sees it: the flag that says the descriptor
			// holds them is cleared, so the runtime never consults
			// either slot. The dispose helper is this package's
			// only notice that a block is gone, so the registry
			// entry is never dropped and the slot is never
			// reissued.
			name: "the copy and dispose helpers not declared",
			file: "swiftobjc/block_darwin.go",
			gate: "TestLendAndCloseBalance",
			old:  "l.flags = blockNeedsFree | blockHasCopyDispose | blockHasSignature | blockRefCountStep",
			new:  "l.flags = blockNeedsFree | blockHasSignature | blockRefCountStep",
		},
		{
			// One release short of what is owed. A block a callee
			// copied owes two, the callee's and this package's;
			// Close is where the second comes from, and without it
			// the count never reaches zero, the dispose helper
			// never runs, and the block object and its registry
			// entry both outlive the program's interest in them.
			name: "the block's own release omitted from Close",
			file: "swiftobjc/block_darwin.go",
			gate: "TestLendAndCloseBalance",
			old:  "swiftcall.Invoke(blockReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(ptr)})",
			new:  "_ = ptr",
		},
		{
			// The capture word left zero. The invoke slot reads
			// offset 32 for its registry token, so a zero there
			// names slot 0 generation 0, which no lend ever
			// issues: every invocation is revoked and answers the
			// shape's zero value. This is the block tier's
			// equivalent of zeroing a closure's context.
			name: "the capture word not written into the literal",
			file: "swiftobjc/block_darwin.go",
			gate: "TestLentBlockInvokeCarriesItsCapture",
			old:  "l.capture = b.token",
			new:  "l.capture = 0",
		},
	})
}

// TestD2b2BlockLoweringTeeth are the generator's half: how wide the parameter
// is, and whether the declaration takes the route at all.
func TestD2b2BlockLoweringTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftgen/", []treeMutation{
		{
			// The block given the width of a thick Swift closure,
			// two words rather than one. This is the block tier's
			// x20 tooth: it is the specific conflation the
			// separate shape exists to prevent. The width lives in
			// the PLAN, not in the argument the generated code
			// builds -- the carrier reads as many words as the
			// plan's ArgSpec declares -- so this is where a
			// two-word block has to be written to take effect. The
			// extra word displaces the Int argument to the third
			// register, Swift reads the second, and the block is
			// called with a zero it was never given.
			name: "the block planned as a two-word closure value",
			file: "swiftgen/shape.go",
			gate: "TestGenerateFixture",
			old:  "kind: shapeBlock, width: 8, align: 8, words: 1,",
			new:  "kind: shapeBlock, width: 8, align: 8, words: 2,",
		},
		{
			// The route not taken. callObjCBlock goes back to
			// being refused, and what catches it is the
			// element-wise comparison of the accepted-identity
			// list -- not a count. A count of 268 passes when this
			// identity is lost and an unrelated one is gained.
			name: "the objc block route not taken for a callback-block declaration",
			file: "swiftgen/objcblock.go",
			gate: "TestGenerateFixture",
			old:  "if _, ok := blockShape(p.Type); ok {",
			new:  "if _, ok := blockShape(p.Type); ok && false {",
		},
	})
}
