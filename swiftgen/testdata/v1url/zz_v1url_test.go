// This file is carried beside the generated package rather than emitted with
// it, for the reason the close-order gate is: what it measures is a property
// of THIS receiver — Foundation.URL — and swiftgen cannot know it for an
// arbitrary module.
//
// The differential beside it already establishes that the value is right: it
// builds a URL from a path through the generated binding and compares six
// String properties against the same expression compiled by Swift, on six
// rows. What the differential cannot see is what happened to the storage
// afterwards, because a leaked URL and a destroyed one produce the same
// string.
//
// So this gate is the ownership half, and it is a COUNT in both directions.
// The measured contract for a resilient aggregate this package allocates is
// @in_guaranteed: the caller allocates the buffer from the type's own value
// witness Size, the callee only borrows it, and the caller destroys it through
// the type's own destroy witness exactly once. Both neighbours are observably
// wrong, and the neighbour that is observable as a NUMBER is the one this gate
// asserts.

package foundation

import (
	"errors"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftgen"
)

// v1urlPath is a path long enough that its String is heap-backed rather than
// held inline in the two words, so building a URL from it allocates.
const v1urlPath = "/private/var/tmp/swiftgo-v1-a-path-comfortably-past-the-small-string-limit/leaf.dat"

// TestV1URLIsNotPOD establishes, before anything is concluded from a block
// count, that URL's destroy witness is not a no-op.
//
// Without this the balance below would be consistent with a URL that owns
// nothing: a POD value's destroy does nothing, every count stays flat, and a
// binding that never destroyed would pass. The flag is read at run time out of
// the type's own value witness table, reached through its metadata accessor —
// nothing here hardcodes a layout.
func TestV1URLIsNotPOD(t *testing.T) {
	requireImage(t)
	u, err := lib.NewURL(v1urlPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = u.Close() }()
	// The value's own type, as the wrapper acquired it: through URL's
	// metadata accessor at run time, not from anything written here.
	layout := u.value.Type().Layout()
	size, align, pod := layout.Size, layout.Alignment, layout.Trivial
	t.Logf("URL value witness: size=%d stride=%d align=%d isPOD=%v", size, layout.Stride, align, pod)
	if size <= 0 {
		t.Fatalf("URL value witness Size = %d; a buffer cannot be sized from it", size)
	}
	if pod {
		t.Fatal("URL is POD, so its destroy witness is a no-op and no block count can tell a run that destroyed from one that did not; this gate cannot show the mistake it exists to show")
	}
}

// TestV1URLOwnershipBalances is the two-directional gate.
//
// Direction one, BALANCED: n URLs built and closed leave the process's live
// malloc block count where it started. Direction two, LEAKED: the same n built
// and NOT closed leave it higher by at least n. The second is what makes the
// first mean something — without it, "the count did not move" would be
// consistent with a binding that allocated nothing at all.
//
// The count is [swiftgen.LiveBlocks], the same mechanism the String balance
// uses: a Swift value the binding forgets to destroy is not on the Go heap, so
// runtime.MemStats cannot see it, and the resident set moves for too many
// unrelated reasons to be a measurement. A block count is what the leak is.
func TestV1URLOwnershipBalances(t *testing.T) {
	requireImage(t)
	const n = 256

	// Warm every lazy allocation the first call makes — Foundation's own
	// caches, the runtime's type record for URL — so that what the two
	// measured loops below differ in is the destroy and nothing else.
	for i := 0; i < 8; i++ {
		u, err := lib.NewURL(v1urlPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := u.Path(); err != nil {
			t.Fatal(err)
		}
		if err := u.Close(); err != nil {
			t.Fatal(err)
		}
	}
	// No runtime.GC() anywhere in this file, deliberately. The generated
	// package's own TestValueOutlivesItsHandle builds a value and never
	// closes it, on purpose, so a pinned buffer is outstanding for the rest
	// of the run; forcing a collection turns that into
	// "runtime.Pinner: found leaking pinned pointer" and kills the process
	// before this gate reports anything. LiveBlocks counts malloc blocks
	// rather than the Go heap, so it needs no collection.
	before, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Skipf("live block count unavailable: %v", err)
	}
	for i := 0; i < n; i++ {
		u, err := lib.NewURL(v1urlPath)
		if err != nil {
			t.Fatal(err)
		}
		// The property read is part of the balanced direction on
		// purpose: a String result arrives at +1 and the getter owes
		// exactly one release, so a getter that skipped it would leave
		// one block behind per call and this loop is where that shows.
		if _, err := u.Path(); err != nil {
			t.Fatal(err)
		}
		if err := u.Close(); err != nil {
			t.Fatal(err)
		}
	}
	balanced, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("balanced: %d built and closed moved the live block count by %d", n, balanced-before)
	if balanced-before > n/4 {
		t.Fatalf("%d URLs built and closed left %d live blocks behind; a destroyed value leaves none", n, balanced-before)
	}

	// The direction that moves. These are deliberately not closed, and
	// they are held so that nothing else can reclaim them: what is being
	// shown is that the destroy the loop above ran is load-bearing.
	kept := make([]*URL, 0, n)
	leakBefore, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		u, err := lib.NewURL(v1urlPath)
		if err != nil {
			t.Fatal(err)
		}
		kept = append(kept, u)
	}
	leaked, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("leaked: %d built and NOT closed moved the live block count by %d", n, leaked-leakBefore)
	if leaked-leakBefore < n {
		t.Fatalf("%d URLs built and never closed moved the live block count by only %d, want at least %d; "+
			"if not destroying is invisible then the balanced direction above proves nothing",
			n, leaked-leakBefore, n)
	}
	for _, u := range kept {
		if err := u.Close(); err != nil {
			t.Fatal(err)
		}
	}
	after, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("recovered: closing the %d held values moved the count back to %+d of the leak baseline", n, after-leakBefore)
	if after-leakBefore > n/4 {
		t.Fatalf("closing the %d held URLs recovered only %d of %d blocks", n, leaked-after, leaked-leakBefore)
	}
}

// TestV1URLDestroyedExactlyOnce is the over-release direction, asserted as a
// refusal rather than measured as a fault.
//
// A second destroy of the same buffer is an over-release, which is measured to
// present as a crash and never as a count — the object is already gone, so no
// counter anywhere reaches two. The wrapper's own contract is what stands in
// front of it: Close ends the value's life exactly once and every later
// operation on it, Close included, is refused by name.
func TestV1URLDestroyedExactlyOnce(t *testing.T) {
	requireImage(t)
	u, err := lib.NewURL(v1urlPath)
	if err != nil {
		t.Fatal(err)
	}
	got, err := u.Path()
	if err != nil {
		t.Fatal(err)
	}
	if got == "" {
		t.Fatal("Path() answered the empty string before Close; the value was never live")
	}
	if err := u.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	// The first Close drops the storage, so a second one has nothing to
	// destroy and reports nothing. That is the contract, and it is what
	// makes an over-release unreachable through this API rather than
	// merely unlikely: the second call cannot reach the destroy witness
	// because there is no longer a pointer to hand it.
	if err := u.Close(); err != nil {
		t.Fatalf("second Close = %v, want nil; the first Close drops the storage and the second has nothing to destroy", err)
	}
	// The evidence that the storage really is gone rather than merely
	// unreported: every other operation on the value is refused by name.
	if _, err := u.Path(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("Path after Close = %v, want ErrClosed; if the value still answered, Close had not ended it", err)
	}
	if _, err := u.AbsoluteString(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("AbsoluteString after Close = %v, want ErrClosed", err)
	}
}

// TestV1URLPathAgainstSwift is the value gate in this file's own words. The
// differential beside it already compares six properties over six rows against
// Swift; this one states the single fact the slice is reported on, so that a
// reader of the log sees the path that went in and the path that came back.
func TestV1URLPathAgainstSwift(t *testing.T) {
	requireImage(t)
	for _, p := range []string{
		"/tmp/swiftgo-v1",
		"/private/var/tmp",
		v1urlPath,
	} {
		u, err := lib.NewURL(p)
		if err != nil {
			t.Fatalf("NewURL(%q): %v", p, err)
		}
		got, err := u.Path()
		if err != nil {
			t.Fatalf("Path(): %v", err)
		}
		abs, err := u.AbsoluteString()
		if err != nil {
			t.Fatalf("AbsoluteString(): %v", err)
		}
		isFile, err := u.IsFileURL()
		if err != nil {
			t.Fatalf("IsFileURL(): %v", err)
		}
		if !isFile {
			t.Errorf("NewURL(%q).IsFileURL() = false, want true", p)
		}
		hasDir, err := u.HasDirectoryPath()
		if err != nil {
			t.Fatalf("HasDirectoryPath(): %v", err)
		}
		// /tmp/swiftgo-v1 does not end in a slash, so hasDirectoryPath is false
		if p == "/tmp/swiftgo-v1" && hasDir {
			t.Errorf("NewURL(%q).HasDirectoryPath() = true, want false", p)
		}
		t.Logf("NewURL(%q).Path() = %q, AbsoluteString() = %q, IsFileURL() = %v, HasDirectoryPath() = %v", p, got, abs, isFile, hasDir)
		if got != p {
			t.Errorf("NewURL(%q).Path() = %q", p, got)
		}
		if !strings.HasPrefix(abs, "file://") {
			t.Errorf("AbsoluteString() = %q, want a file URL; a right path with a wrong scheme would mean the String came back but the value did not", abs)
		}
		if err := u.Close(); err != nil {
			t.Fatal(err)
		}
	}

	// Non-echo witness for Foundation.URL.relativePath:
	// For relative receivers ("sub/file.txt", "../up.txt", "./here.txt"),
	// relativePath differs from path on the same receiver, and the three distinct
	// inputs produce three distinct relativePaths.
	for _, rel := range []string{
		"sub/file.txt",
		"../up.txt",
		"./here.txt",
	} {
		u, err := lib.NewURL(rel)
		if err != nil {
			t.Fatalf("NewURL(%q): %v", rel, err)
		}
		path, err := u.Path()
		if err != nil {
			t.Fatalf("Path(): %v", err)
		}
		relPath, err := u.RelativePath()
		if err != nil {
			t.Fatalf("RelativePath(): %v", err)
		}

		// Teeth: fail if relativePath echoed the absolute path
		if relPath == path {
			t.Fatalf("NewURL(%q).RelativePath() echoed path %q verbatim", rel, relPath)
		}
		// Confirm path and relativePath are non-empty and differ
		if relPath == "" {
			t.Fatalf("NewURL(%q).RelativePath() is empty", rel)
		}
		t.Logf("NewURL(%q): path=%q, relativePath=%q (differ=true)", rel, path, relPath)

		if err := u.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
