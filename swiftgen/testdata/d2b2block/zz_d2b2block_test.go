// Copied into the generated package by the swiftgen tests. It is not
// generated: it is the fixture's gate over the generated Objective-C block
// API, and it reads the Objective-C runtime's own reference count on a block
// this package fabricated, which swiftgen cannot know about for an arbitrary
// module.
//
// The differential cannot see any of this. callObjCBlock returns b(x) whatever
// the block's isa, flags or ownership are: the invoke slot is entered directly,
// so a block the runtime treats as global, a block that was promoted behind
// this package's back, and a block whose helpers were never installed all
// return the right number. What tells them apart is the reference count and
// the helper call counts, and that is what this file asserts.

package swiftfixture

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftobjc"
)

// The reference count the Objective-C runtime keeps in the low half of a
// block's flags word, in the runtime's own units. It steps by two, because the
// bottom bit of that half is a deallocating flag rather than part of the
// count, so one reference reads 2.
//
// swiftRetains is what callObjCBlock's compiled body does to its parameter,
// and it is measured rather than assumed. Disassembling
// $s12swiftfixture13callObjCBlockyS3iXB_SitF on the fixture dylib shows two
// calls to the __Block_copy stub and two to the __Block_release stub around
// the blr through the invoke slot. So inside the block, three references are
// live -- this package's one and Swift's two -- and the word reads 6.
const (
	blockOneReference = 2
	blockInsideCall   = 6
)

// TestD2b2BlockRetainTrajectory is D2b-2's discriminating control.
//
// The observable is the runtime's own reference count on the block, read from
// inside the lent func's own frame -- the only moment at which Swift's copies
// are in force. A wrong answer looks like one of these, and each returns the
// right number:
//
//   - the count never moves. The literal declared BLOCK_IS_GLOBAL, or lost
//     BLOCK_NEEDS_FREE and so was promoted, so _Block_copy did not retain THIS
//     object. Caught by the count read inside the call, and by BlockPromoted.
//   - the count moves and never comes back. Swift's releases reached a
//     different object, or the count is not where this package reads it.
//     Caught by the count read after the call.
//   - the copy helper runs. The runtime made a duplicate this package does not
//     own, whose dispose will delete a registry token that is still in use.
//     Caught by BlockPromoted and by Err.
//   - the dispose helper never runs. The block object leaks and the registry
//     slot is never reissued. Caught by BlockDisposed after Close.
func TestD2b2BlockRetainTrajectory(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	promotedBefore := swiftobjc.BlockPromoted()
	disposedBefore := swiftobjc.BlockDisposed()
	objectsBefore := swiftobjc.BlockObjectsLive()

	var blk *BlockIntInt
	var ran int
	var insideCount uint32
	var insideOK bool
	blk, err = h.NewBlockIntInt(func(v int) int {
		ran++
		insideCount, insideOK = blk.blk.RetainWord()
		return v*7 + 1
	})
	if err != nil {
		t.Fatal(err)
	}

	if got, ok := blk.blk.RetainWord(); !ok || got != blockOneReference {
		t.Fatalf("as lent, the reference count is %d (ok=%v), want %d: one reference, this package's",
			got, ok, blockOneReference)
	}

	got, err := h.CallObjCBlock(blk, 6)
	if err != nil {
		t.Fatal(err)
	}
	if want := 6*7 + 1; got != want {
		t.Fatalf("CallObjCBlock(_, 6) = %d, want %d", got, want)
	}
	if ran != 1 {
		t.Fatalf("the lent func ran %d times, want 1", ran)
	}

	if !insideOK {
		t.Fatal("the block was disposed while Swift was calling it")
	}
	if insideCount <= blockOneReference {
		t.Errorf("inside the call the reference count is %d, no more than the %d it was lent with: the runtime did not retain THIS object, so the literal is being treated as global or was promoted",
			insideCount, blockOneReference)
	}
	if insideCount != blockInsideCall {
		t.Errorf("inside the call the reference count is %d, want %d: callObjCBlock's compiled body issues two _Block_copy calls around the invoke, so three references are live. A different number is a toolchain difference and belongs in the record rather than in this constant",
			insideCount, blockInsideCall)
	}

	if got, ok := blk.blk.RetainWord(); !ok || got != blockOneReference {
		t.Errorf("after the call the reference count is %d (ok=%v), want %d: Swift's two releases did not reach this object",
			got, ok, blockOneReference)
	}
	if got := swiftobjc.BlockPromoted() - promotedBefore; got != 0 {
		t.Errorf("the copy helper ran %d times, want 0: a block declaring BLOCK_NEEDS_FREE is retained in place and never promoted", got)
	}
	if got := swiftobjc.BlockDisposed() - disposedBefore; got != 0 {
		t.Errorf("the dispose helper ran %d times while this package still held a reference, want 0", got)
	}
	if err := blk.Err(); err != nil {
		t.Errorf("Err after one call = %v, want nil", err)
	}
	if blk.Disposed() {
		t.Error("Disposed is true while this package still holds a reference")
	}

	if err := blk.Close(); err != nil {
		t.Fatal(err)
	}
	if got := swiftobjc.BlockDisposed() - disposedBefore; got != 1 {
		t.Errorf("the dispose helper ran %d times after the last reference went away, want 1", got)
	}
	if !blk.Disposed() {
		t.Error("Disposed is false after Close released the last reference")
	}
	if got := swiftobjc.BlockObjectsLive(); got != objectsBefore {
		t.Errorf("BlockObjectsLive = %d, want %d: the block object was not freed", got, objectsBefore)
	}
}

// TestD2b2BlockRepeatedCallsBalance requires a loop of calls to leave the
// runtime's count where it found it. One call that leaked a reference returns
// the right number and is invisible in every other test here; a hundred of
// them are not.
func TestD2b2BlockRepeatedCallsBalance(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	blk, err := h.NewBlockIntInt(func(v int) int { return v + 1 })
	if err != nil {
		t.Fatal(err)
	}
	defer blk.Close()

	const n = 100
	for i := range n {
		got, err := h.CallObjCBlock(blk, i)
		if err != nil {
			t.Fatal(err)
		}
		if got != i+1 {
			t.Fatalf("round %d answered %d, want %d", i, got, i+1)
		}
	}
	if got, ok := blk.blk.RetainWord(); !ok || got != blockOneReference {
		t.Fatalf("after %d calls the reference count is %d (ok=%v), want %d: each call leaked or dropped one",
			n, got, ok, blockOneReference)
	}
	if err := blk.Err(); err != nil {
		t.Fatalf("Err after %d calls = %v, want nil", n, err)
	}
}

// TestD2b2BlockAfterCloseIsRefused states the post-close rule the roadmap's D2
// row names. A closed block is refused BEFORE the call enters Swift: the
// generated binding checks it the way it checks an escaping callback, so
// nothing is handed to Objective-C and the lent func does not run.
func TestD2b2BlockAfterCloseIsRefused(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	ran := 0
	blk, err := h.NewBlockIntInt(func(v int) int { ran++; return v })
	if err != nil {
		t.Fatal(err)
	}
	if err := blk.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.CallObjCBlock(blk, 3); !errors.Is(err, ErrBlockRevoked) {
		t.Fatalf("CallObjCBlock with a closed block = %v, want ErrBlockRevoked", err)
	}
	if ran != 0 {
		t.Fatalf("the lent func ran %d times after Close, want 0", ran)
	}
}

// TestD2b2BlockFromAnotherHandleIsRefused states the ownership rule: a block
// belongs to the handle that issued it. Passing one to another handle's call
// is refused with ErrForeignHandle, not silently accepted -- the two handles
// resolved their symbols separately and neither owns the other's values.
func TestD2b2BlockFromAnotherHandleIsRefused(t *testing.T) {
	one, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer one.Close()
	two, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer two.Close()

	blk, err := one.NewBlockIntInt(func(v int) int { return v })
	if err != nil {
		t.Fatal(err)
	}
	defer blk.Close()
	if _, err := two.CallObjCBlock(blk, 3); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Fatalf("CallObjCBlock with another handle's block = %v, want ErrForeignHandle", err)
	}
}

// TestD2b2HandleCloseRevokesItsBlocks is the other half of the lifetime rule.
// A block outlives the call it was passed to, so nothing but the handle can
// end one the caller forgot; Close revokes every block it issued, and a block
// revoked that way is refused rather than left dangling.
func TestD2b2HandleCloseRevokesItsBlocks(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	disposedBefore := swiftobjc.BlockDisposed()

	blk, err := h.NewBlockIntInt(func(v int) int { return v })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.CallObjCBlock(blk, 1); err != nil {
		t.Fatal(err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if got := swiftobjc.BlockDisposed() - disposedBefore; got != 1 {
		t.Errorf("the handle's Close disposed %d blocks, want 1", got)
	}
	if !blk.Disposed() {
		t.Error("the block was not disposed by the handle's Close")
	}
	if _, err := h.CallObjCBlock(blk, 1); err == nil {
		t.Error("a call on a closed handle succeeded")
	}
}
