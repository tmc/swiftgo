//go:build darwin && arm64

package swiftarray_test

import (
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftarray"
)

// Fixture symbols for the copy-on-write measurements. The mangled names are
// the ones nm -gU reports for the fixture library, byte for byte.
const (
	symAppendedCopy      = "$s12swiftfixture16b3cxAppendedCopyySaySiGAC_SitF"
	symUniqueAppend      = "$s12swiftfixture27b3cxUniqueAppendKeepsBufferySbSiF"
	symSharedAppendMoves = "$s12swiftfixture27b3cxSharedAppendMovesBufferySbSiF"
)

// refCountOffset is where the buffer's refcount word sits: one word past the
// metadata pointer of the HeapObject. It is written out here rather than taken
// from Header so that the offset is what is under test.
const refCountOffset = 8

// TestB3cCopyIsARetain measures what a copy of an Array is. Array<Element>'s
// copy witness is run over the word and the result is compared with the
// original: the same buffer, one more reference, and no element duplicated.
//
// This is the first half of copy-on-write. A copy that allocated would make
// the second half — mutation of a shared buffer — unobservable, because no
// buffer would ever be shared.
func TestB3cCopyIsARetain(t *testing.T) {
	b, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder(Si): %v", err)
	}
	v, err := b.Build(3, func(p unsafe.Pointer) {
		for i, x := range []int{7, 8, 9} {
			*(*int)(swiftarray.ElementPointer(p, i, b.Stride())) = x
		}
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	before := *(*uintptr)(unsafe.Add(unsafe.Add(nil, v.Word()), refCountOffset))

	c, err := v.Copy()
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if c.Word() != v.Word() {
		t.Errorf("copy word = %#x, original %#x; a copy shares the buffer", c.Word(), v.Word())
	}
	after := *(*uintptr)(unsafe.Add(unsafe.Add(nil, v.Word()), refCountOffset))
	if after == before {
		// Fatal rather than an error: with no second reference taken,
		// releasing the copy below frees the buffer the original still
		// names, and the rest of this test is a use-after-free.
		t.Fatalf("refcount word at buffer+%d is %#x before and after the copy; the copy retained nothing", refCountOffset, before)
	}
	if got, _ := call1(t, fixture(t, symSumInts), c.Word()); int(got) != 24 {
		t.Errorf("Swift sum through the copy = %d, want 24", int(got))
	}

	// Releasing the copy leaves the original usable, which is what having
	// taken a reference rather than a snapshot means.
	if err := c.Release(); err != nil {
		t.Fatalf("Release copy: %v", err)
	}
	if got := *(*uintptr)(unsafe.Add(unsafe.Add(nil, v.Word()), refCountOffset)); got != before {
		t.Errorf("refcount word after releasing the copy = %#x, want %#x", got, before)
	}
	if got, _ := call1(t, fixture(t, symSumInts), v.Word()); int(got) != 24 {
		t.Errorf("Swift sum after releasing the copy = %d, want 24", int(got))
	}
	if err := v.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
}

// TestB3cCopyDoesNotDuplicateElements says the same thing where duplication
// would be visible: an Array of reference-counted trackers. A deep copy would
// retain every element; a copy that is one retain of the buffer does not touch
// them, and one release of each of the two Values is what frees them.
func TestB3cCopyDoesNotDuplicateElements(t *testing.T) {
	live := fixture(t, symLiveTrackers)
	b, err := swiftarray.NewBuilder("12swiftfixture18SwiftarrayxTrackerC")
	if err != nil {
		t.Fatalf("NewBuilder(SwiftarrayxTracker): %v", err)
	}
	base, _ := call1(t, live)

	v, _ := buildTrackers(t, b, 3)
	c, err := v.Copy()
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if got, _ := call1(t, live); int(got)-int(base) != 3 {
		t.Errorf("live trackers after the copy = %d, want %d more than %d: the copy duplicated elements", got, 3, base)
	}
	if err := c.Release(); err != nil {
		t.Fatalf("Release copy: %v", err)
	}
	if got, _ := call1(t, live); int(got)-int(base) != 3 {
		t.Errorf("live trackers after releasing the copy = %d, want %d more than %d: one release freed a buffer two Values held", got, 3, base)
	}
	if err := v.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if got, _ := call1(t, live); got != base {
		t.Errorf("live trackers after both releases = %d, want %d", got, base)
	}
}

// TestB3cTakeMovesWithoutRetaining measures take, the other half of the pair.
// A take moves the reference: the word is unchanged, nothing is retained, and
// exactly one release is still owed — by the Value the reference moved into.
func TestB3cTakeMovesWithoutRetaining(t *testing.T) {
	live := fixture(t, symLiveTrackers)
	b, err := swiftarray.NewBuilder("12swiftfixture18SwiftarrayxTrackerC")
	if err != nil {
		t.Fatalf("NewBuilder(SwiftarrayxTracker): %v", err)
	}
	base, _ := call1(t, live)

	v, _ := buildTrackers(t, b, 2)
	word := v.Word()
	before := *(*uintptr)(unsafe.Add(unsafe.Add(nil, word), refCountOffset))

	moved, err := v.Take()
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if moved.Word() != word {
		t.Errorf("taken word = %#x, want %#x", moved.Word(), word)
	}
	if got := *(*uintptr)(unsafe.Add(unsafe.Add(nil, word), refCountOffset)); got != before {
		t.Errorf("refcount word after the take = %#x, want %#x: a take must not retain", got, before)
	}
	// The source no longer names the buffer, so releasing it is a no-op
	// rather than the second half of a double free.
	if v.Word() != 0 {
		// Fatal rather than an error: releasing both Values from here
		// would be the double free this check exists to rule out.
		t.Fatalf("source word after the take = %#x, want 0", v.Word())
	}
	if err := v.Release(); err != nil {
		t.Fatalf("Release source: %v", err)
	}
	if got, _ := call1(t, live); int(got)-int(base) != 2 {
		t.Fatalf("live trackers after releasing the moved-from Value = %d, want %d more than %d", got, 2, base)
	}
	if err := moved.Release(); err != nil {
		t.Fatalf("Release moved: %v", err)
	}
	if got, _ := call1(t, live); got != base {
		t.Errorf("live trackers after releasing the taken Value = %d, want %d", got, base)
	}
}

// TestB3cMutationOfASharedBufferCopies is the second half of copy-on-write and
// the one that decides whether a buffer this package built can be handed to
// Swift at all.
//
// Go holds a reference to the buffer and Swift is given the Array at +0.
// b3cxAppendedCopy copies the value and appends to the copy. Because the
// caller's reference is still alive, the buffer is not uniquely referenced and
// the append must allocate: the returned word differs, and the buffer Go holds
// is untouched.
func TestB3cMutationOfASharedBufferCopies(t *testing.T) {
	b, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder(Si): %v", err)
	}
	in := []int{2, 4, 6}
	v, err := b.Build(len(in), func(p unsafe.Pointer) {
		for i, x := range in {
			*(*int)(swiftarray.ElementPointer(p, i, b.Stride())) = x
		}
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer func() {
		if err := v.Release(); err != nil {
			t.Errorf("Release: %v", err)
		}
	}()

	word, _ := call1(t, fixture(t, symAppendedCopy), v.Word(), 11)
	appended := b.Wrap(word)
	defer appended.Release()

	if word == v.Word() {
		t.Fatalf("the appended Array is the same buffer %#x; a mutation of a shared buffer must copy", word)
	}
	if got, err := appended.Count(); err != nil || got != len(in)+1 {
		t.Errorf("appended Count() = %d, %v, want %d, nil", got, err, len(in)+1)
	}
	// The buffer Go holds still has its own count and its own elements.
	if got, err := v.Count(); err != nil || got != len(in) {
		t.Errorf("original Count() = %d, %v, want %d, nil", got, err, len(in))
	}
	for i, x := range in {
		p, err := v.Element(i)
		if err != nil {
			t.Fatalf("Element(%d): %v", i, err)
		}
		if got := *(*int)(p); got != x {
			t.Errorf("original element %d = %d, want %d: Swift mutated a buffer it shared", i, got, x)
		}
	}
	if got, _ := call1(t, fixture(t, symSumInts), v.Word()); int(got) != 12 {
		t.Errorf("Swift sum of the original = %d, want 12", int(got))
	}
}

// TestB3cUniqueBufferIsMutatedInPlace is the other fork, and it has to be
// measured inside Swift: only Swift can hold the sole reference to a buffer it
// is about to mutate, and a reference held from Go is exactly what makes the
// buffer shared.
//
// The two fixture functions differ in one line — whether a second reference is
// alive — so the pair is a control rather than one observation.
func TestB3cUniqueBufferIsMutatedInPlace(t *testing.T) {
	unique, _ := call1(t, fixture(t, symUniqueAppend), 4)
	if unique&1 != 1 {
		t.Errorf("appending to a uniquely referenced Array with spare capacity moved the buffer; copy-on-write copies only when the buffer is shared")
	}
	shared, _ := call1(t, fixture(t, symSharedAppendMoves), 4)
	if shared&1 != 1 {
		t.Errorf("appending to a shared Array with spare capacity kept the buffer; a shared buffer must be copied before it is mutated")
	}
}
