//go:build darwin && arm64

package swiftarray_test

import (
	"math"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
)

// Fixture symbols B3c measures against. Each is a Swift function that reads or
// returns an Array, so what is checked is what Swift itself sees.
const (
	symSumInts       = "$s12swiftfixture18swiftarrayxSumIntsySiSaySiGF"
	symCountAndFirst = "$s12swiftfixture24swiftarrayxCountAndFirstySi_SitSaySiGF"
	symMakeIntArray  = "$s12swiftfixture12makeIntArrayySaySiGSiF"
	symMakeTracker   = "$s12swiftfixture22swiftarrayxMakeTrackeryAA011SwiftarrayxD0CSiF"
	symLiveTrackers  = "$s12swiftfixture23swiftarrayxLiveTrackersSiyF"
	symSumTrackerIDs = "$s12swiftfixture24swiftarrayxSumTrackerIDsySiSayAA011SwiftarrayxD0CGF"
	symEchoTrackers  = "$s12swiftfixture23swiftarrayxEchoTrackersySayAA18SwiftarrayxTrackerCGAEF"
	symSumDoubles    = "$s12swiftfixture14b3cxSumDoublesySdSaySdGF"
	symScaleFloats   = "$s12swiftfixture15b3cxScaleFloatsySaySfGACF"
)

// countOffset is where the element count sits in the buffer: past the two-word
// HeapObject header. It is written out here rather than taken from the Header
// type so that the offset itself is the thing under test.
const countOffset = 16

// TestB3cRepresentation measures what an Array value is: one word addressing a
// buffer, with the element count inside that buffer rather than in a second
// register.
func TestB3cRepresentation(t *testing.T) {
	b, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder(Si): %v", err)
	}
	if got, want := b.Stride(), unsafe.Sizeof(int(0)); got != want {
		t.Errorf("Stride() = %d, want %d", got, want)
	}

	const count = 5
	v, err := b.Build(count, func(p unsafe.Pointer) {
		for i := range count {
			*(*int)(swiftarray.ElementPointer(p, i, b.Stride())) = i*3 + 1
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

	// One word. Swift is handed exactly this and nothing else: no count
	// register, no capacity register.
	sumInts := fixture(t, symSumInts)
	countAndFirst := fixture(t, symCountAndFirst)
	if got, _ := call1(t, sumInts, v.Word()); int(got) != 1+4+7+10+13 {
		t.Errorf("Swift sum = %d, want %d", int(got), 1+4+7+10+13)
	}
	gotCount, gotFirst := call1(t, countAndFirst, v.Word())
	if int(gotCount) != count {
		t.Errorf("Swift count = %d, want %d", int(gotCount), count)
	}
	if int(gotFirst) != 1 {
		t.Errorf("Swift first = %d, want 1", int(gotFirst))
	}

	// The count Swift reported is the word at countOffset in the buffer,
	// not a number this package kept alongside the pointer.
	raw := *(*int)(unsafe.Add(unsafe.Add(nil, v.Word()), countOffset))
	if raw != int(gotCount) {
		t.Errorf("word at buffer+%d = %d, but Swift reports count %d", countOffset, raw, int(gotCount))
	}
	if got, err := v.Count(); err != nil || got != count {
		t.Errorf("Count() = %d, %v, want %d, nil", got, err, count)
	}
}

// TestB3cEmptySingleton pins the empty Array. Swift has one shared, immortal
// empty-array storage, so an implementation that allocates for a count of zero
// is producing a different value from the one Swift produces.
func TestB3cEmptySingleton(t *testing.T) {
	b, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder(Si): %v", err)
	}
	first, err := b.Build(0, nil)
	if err != nil {
		t.Fatalf("Build(0): %v", err)
	}
	second, err := b.Build(0, nil)
	if err != nil {
		t.Fatalf("Build(0): %v", err)
	}
	if first.Word() == 0 {
		t.Fatal("the empty Array word is 0; it is a pointer to shared storage, not nil")
	}
	if first.Word() != second.Word() {
		t.Errorf("two empty Arrays have words %#x and %#x; the empty storage is shared", first.Word(), second.Word())
	}

	// Swift's own empty Array is the same storage, which is what makes this
	// a singleton rather than two implementations agreeing on emptiness.
	swiftEmpty, _ := call1(t, fixture(t, symMakeIntArray), 0)
	if swiftEmpty != first.Word() {
		t.Errorf("Swift's empty Array word is %#x, the one built here is %#x", swiftEmpty, first.Word())
	}
	// A non-empty Array is allocated storage, so it is a different word.
	nonEmpty, err := b.Build(1, func(p unsafe.Pointer) { *(*int)(p) = 9 })
	if err != nil {
		t.Fatalf("Build(1): %v", err)
	}
	if nonEmpty.Word() == first.Word() {
		t.Error("a one-element Array has the empty singleton's word")
	}
	if got, err := first.Count(); err != nil || got != 0 {
		t.Errorf("empty Count() = %d, %v, want 0, nil", got, err)
	}
	if got, _ := call1(t, fixture(t, symSumInts), first.Word()); got != 0 {
		t.Errorf("Swift sum of the empty Array = %d, want 0", got)
	}

	// Releasing the singleton is allowed and frees nothing: it stays usable
	// afterwards, which no allocated buffer would.
	if err := first.Release(); err != nil {
		t.Fatalf("Release(empty): %v", err)
	}
	if err := second.Release(); err != nil {
		t.Fatalf("Release(empty): %v", err)
	}
	if got, _ := call1(t, fixture(t, symSumInts), first.Word()); got != 0 {
		t.Errorf("the empty singleton did not survive two releases: Swift sum = %d", got)
	}
	if err := nonEmpty.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
}

// TestB3cParameterIsBorrowed proves the +0 convention for an Array argument:
// the callee neither retains nor releases it, so the caller still owns exactly
// one reference when the call returns. The trackers make that observable —
// a callee that consumed the reference would free them here.
func TestB3cParameterIsBorrowed(t *testing.T) {
	// The fixture image is resolved first: the tracker class metadata is
	// only in a loaded image, and NewBuilder looks it up by mangled name.
	// Building the Builder first passes only when some earlier test in the
	// package happened to load the image.
	live := fixture(t, symLiveTrackers)
	b, err := swiftarray.NewBuilder("12swiftfixture18SwiftarrayxTrackerC")
	if err != nil {
		t.Fatalf("NewBuilder(SwiftarrayxTracker): %v", err)
	}
	base, _ := call1(t, live)

	v, want := buildTrackers(t, b, 4)
	if got, _ := call1(t, live); int(got)-int(base) != 4 {
		t.Fatalf("live trackers after building = %d, want %d more than %d", got, 4, base)
	}
	if got, _ := call1(t, fixture(t, symSumTrackerIDs), v.Word()); int(got) != want {
		t.Fatalf("Swift sum of ids = %d, want %d", int(got), want)
	}
	// The call is over and nothing has been released here, so a callee that
	// consumed its argument would already have destroyed the trackers.
	if got, _ := call1(t, live); int(got)-int(base) != 4 {
		t.Errorf("live trackers after the call = %d, want %d more than %d: the Array parameter is not +0", got, 4, base)
	}
	if err := v.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if got, _ := call1(t, live); got != base {
		t.Errorf("live trackers after release = %d, want %d", got, base)
	}
}

// TestB3cResultIsOwned proves the +1 convention for an Array result: the callee
// retains before returning, so the word handed back carries a reference of its
// own and the caller owes a second release.
func TestB3cResultIsOwned(t *testing.T) {
	// The fixture image is resolved first, as above.
	live := fixture(t, symLiveTrackers)
	b, err := swiftarray.NewBuilder("12swiftfixture18SwiftarrayxTrackerC")
	if err != nil {
		t.Fatalf("NewBuilder(SwiftarrayxTracker): %v", err)
	}
	base, _ := call1(t, live)

	v, _ := buildTrackers(t, b, 3)
	echoed, _ := call1(t, fixture(t, symEchoTrackers), v.Word())
	if echoed != v.Word() {
		t.Fatalf("echo returned %#x, want the same buffer %#x", echoed, v.Word())
	}
	ret := b.Wrap(echoed)

	// Release the argument. If the result were +0 the buffer would be gone
	// here and the second release below would be a double free; the
	// trackers staying alive is what says it is not.
	if err := v.Release(); err != nil {
		t.Fatalf("Release argument: %v", err)
	}
	if got, _ := call1(t, live); int(got)-int(base) != 3 {
		t.Errorf("live trackers after releasing the argument = %d, want %d more than %d: the result is not +1", got, 3, base)
	}
	if err := ret.Release(); err != nil {
		t.Fatalf("Release result: %v", err)
	}
	if got, _ := call1(t, live); got != base {
		t.Errorf("live trackers after both releases = %d, want %d", got, base)
	}
}

// TestB3cDoubleElements checks an element type whose register file is not the
// one the Array word travels in, and whose stride the value witness table
// reports rather than the Go type.
func TestB3cDoubleElements(t *testing.T) {
	b, err := swiftarray.NewBuilder("Sd")
	if err != nil {
		t.Fatalf("NewBuilder(Sd): %v", err)
	}
	if got, want := b.Stride(), uintptr(8); got != want {
		t.Errorf("Double stride = %d, want %d", got, want)
	}
	v, err := b.Build(3, func(p unsafe.Pointer) {
		for i, x := range []float64{1.5, 2.25, 4.0} {
			*(*float64)(swiftarray.ElementPointer(p, i, b.Stride())) = x
		}
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer v.Release()
	// b3cxSumDoubles takes the Array word in x0 and returns a Double in d0,
	// which is a plan rather than a bare integer call.
	plan := swiftcall.Plan{
		Symbol: symSumDoubles,
		Args:   []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 1}},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultFloat, Reg: 0, Count: 1},
	}
	res, err := plan.Execute(fixture(t, symSumDoubles), 0, 0, []swiftcall.Arg{swiftcall.Int(v.Word())})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := math.Float64frombits(uint64(res.F[0][0])); got != 7.75 {
		t.Errorf("Swift sum = %v, want 7.75", got)
	}
}

// TestB3cFloatStride checks the element type whose stride is not a word, in
// both directions. An implementation that laid Float out eight bytes apart
// would hand Swift the elements it wrote interleaved with uninitialized
// storage, and would read a returned Array back at the wrong positions.
func TestB3cFloatStride(t *testing.T) {
	b, err := swiftarray.NewBuilder("Sf")
	if err != nil {
		t.Fatalf("NewBuilder(Sf): %v", err)
	}
	// Fatal rather than an error. Everything below writes elements at this
	// stride and hands the buffer to Swift, so a wrong stride here is a
	// corrupt Array, and whether the corruption produces a wrong number or
	// a segmentation fault is a property of the process's memory layout
	// rather than of the mistake. Stopping here makes the mutation tooth
	// that changes the stride report an assertion with a number in it,
	// which is stronger evidence than a fault; see the A1 record's
	// "## Changed expectations".
	if got, want := b.Stride(), uintptr(4); got != want {
		t.Fatalf("Float stride = %d, want %d", got, want)
	}

	in := []float32{1, 2.5, 3, 4.25}
	v, err := b.Build(len(in), func(p unsafe.Pointer) {
		for i, x := range in {
			*(*float32)(swiftarray.ElementPointer(p, i, b.Stride())) = x
		}
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer v.Release()

	word, _ := call1(t, fixture(t, symScaleFloats), v.Word())
	out := b.Wrap(word)
	defer out.Release()

	count, err := out.Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != len(in) {
		t.Fatalf("Swift returned %d elements, want %d", count, len(in))
	}
	for i, x := range in {
		p, err := out.Element(i)
		if err != nil {
			t.Fatalf("Element(%d): %v", i, err)
		}
		if got := *(*float32)(p); got != x*2 {
			t.Errorf("element %d = %v, want %v", i, got, x*2)
		}
	}
}

// buildTrackers builds an Array of freshly made trackers and returns it with
// the sum of their ids. Each tracker arrives at +1 and that reference is handed
// to the Array, which owns it from then on.
func buildTrackers(t *testing.T, b *swiftarray.Builder, count int) (swiftarray.Value, int) {
	t.Helper()
	makeTracker := fixture(t, symMakeTracker)
	want := 0
	v, err := b.Build(count, func(p unsafe.Pointer) {
		for i := range count {
			id := i + 1
			ref, _ := call1(t, makeTracker, uintptr(id))
			if ref == 0 {
				t.Fatal("makeTracker returned nil")
			}
			want += id
			*(*uintptr)(swiftarray.ElementPointer(p, i, b.Stride())) = ref
		}
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return v, want
}
