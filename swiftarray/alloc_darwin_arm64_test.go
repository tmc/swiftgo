//go:build darwin && arm64

package swiftarray_test

import (
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// fixture resolves a symbol from the compiled Swift fixture. The handle is
// deliberately not closed; see TestReadHeaderNative.
func fixture(t *testing.T, symbol string) uintptr {
	t.Helper()
	handle, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen: %v", err)
	}
	sym, err := dl.Dlsym(handle, symbol)
	if err != nil {
		t.Fatalf("Dlsym %s: %v", symbol, err)
	}
	return sym
}

// call1 invokes a Swift function of up to seven word-sized arguments and
// returns its first two result words.
func call1(t *testing.T, fn uintptr, args ...uintptr) (uintptr, uintptr) {
	t.Helper()
	var block [7]uintptr
	copy(block[:], args)
	r1, r2, _, _, err := swiftcall.Call(fn, 0, &block, len(args))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	return r1, r2
}

// destroyArray releases an Array value at +1 through its own destroy witness.
func destroyArray(t *testing.T, rt *swiftruntime.Runtime, mangled string, array uintptr) {
	t.Helper()
	typ, err := rt.TypeByMangledName(mangled)
	if err != nil {
		t.Fatalf("TypeByMangledName(%s): %v", mangled, err)
	}
	word := array
	if err := typ.Destroy(unsafe.Pointer(&word)); err != nil {
		t.Fatalf("Destroy: %v", err)
	}
}

// TestAllocateIntArray builds an Array<Int> from Go and hands it back to
// Swift. Only Swift reading its own count and elements shows the buffer is a
// real Array: Go reading back what Go wrote would pass over any layout.
func TestAllocateIntArray(t *testing.T) {
	alloc, err := swiftarray.NewAllocator()
	if err != nil {
		t.Fatalf("NewAllocator: %v", err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	defer rt.Close()
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatalf("TypeByMangledName(Int): %v", err)
	}

	sumInts := fixture(t, "$s12swiftfixture18swiftarrayxSumIntsySiSaySiGF")
	countAndFirst := fixture(t, "$s12swiftfixture24swiftarrayxCountAndFirstySi_SitSaySiGF")

	// One element and zero elements are the boundaries: zero takes the
	// stdlib's empty-singleton path inside the intrinsic rather than
	// allocating, and one is the smallest allocating case.
	for _, count := range []int{0, 1, 7} {
		array, elements, err := alloc.Allocate(intType, count)
		if err != nil {
			t.Fatalf("Allocate(%d): %v", count, err)
		}

		want := 0
		for i := range count {
			v := i*100 + 1
			want += v
			*(*int)(swiftarray.ElementPointer(elements, i, unsafe.Sizeof(int(0)))) = v
		}

		hdr, err := swiftarray.ReadHeader(rawPointer(array))
		if err != nil {
			t.Fatalf("ReadHeader: %v", err)
		}
		if hdr.Count != count {
			t.Errorf("count %d: header Count = %d", count, hdr.Count)
		}
		if hdr.Capacity() < count {
			t.Errorf("count %d: header Capacity() = %d, want at least %d", count, hdr.Capacity(), count)
		}
		// Allocate documents that elements point one Header past the
		// buffer. A returned pointer that did not would let a caller
		// write outside the elements.
		if count > 0 {
			if got := unsafe.Add(rawPointer(array), unsafe.Sizeof(swiftarray.Header{})); got != elements {
				t.Errorf("count %d: elements = %p, want %p", count, elements, got)
			}
		}

		if got, _ := call1(t, sumInts, array); int(got) != want {
			t.Errorf("count %d: Swift sum = %d, want %d", count, int(got), want)
		}
		gotCount, gotFirst := call1(t, countAndFirst, array)
		if int(gotCount) != count {
			t.Errorf("count %d: Swift count = %d", count, int(gotCount))
		}
		wantFirst := -1
		if count > 0 {
			wantFirst = 1
		}
		if int(gotFirst) != wantFirst {
			t.Errorf("count %d: Swift first = %d, want %d", count, int(gotFirst), wantFirst)
		}

		destroyArray(t, rt, "SaySiG", array)
	}
}

// TestAllocateClassArray builds an Array of class references. A class element
// tests two things an Array<Int> cannot: that the element stride is a pointer
// rather than whatever Int happens to share with it, and that releasing the
// Array releases each element. The live count makes the second observable —
// a destroy that only freed the buffer would leak every tracker.
func TestAllocateClassArray(t *testing.T) {
	alloc, err := swiftarray.NewAllocator()
	if err != nil {
		t.Fatalf("NewAllocator: %v", err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	defer rt.Close()

	// The fixture must be loaded before its class metadata can be found.
	makeTracker := fixture(t, "$s12swiftfixture22swiftarrayxMakeTrackeryAA011SwiftarrayxD0CSiF")
	liveTrackers := fixture(t, "$s12swiftfixture23swiftarrayxLiveTrackersSiyF")
	sumIDs := fixture(t, "$s12swiftfixture24swiftarrayxSumTrackerIDsySiSayAA011SwiftarrayxD0CGF")

	trackerType, err := rt.TypeBySymbol("$s12swiftfixture18SwiftarrayxTrackerCN")
	if err != nil {
		t.Fatalf("TypeBySymbol(SwiftarrayxTracker): %v", err)
	}

	before, _ := call1(t, liveTrackers)

	const count = 5
	array, elements, err := alloc.Allocate(trackerType, count)
	if err != nil {
		t.Fatalf("Allocate: %v", err)
	}

	// Each tracker arrives at +1 and that reference is handed to the
	// Array, which owns it from here: no retain, and no release except
	// through the Array's destroy.
	want := 0
	for i := range count {
		id := i + 1
		ref, _ := call1(t, makeTracker, uintptr(id))
		if ref == 0 {
			t.Fatal("makeTracker returned nil")
		}
		want += id
		*(*uintptr)(swiftarray.ElementPointer(elements, i, unsafe.Sizeof(uintptr(0)))) = ref
	}

	if live, _ := call1(t, liveTrackers); int(live)-int(before) != count {
		t.Fatalf("live trackers after filling = %d, want %d more than %d", live, count, before)
	}

	// Swift walking the Array proves the references sit at the pointer
	// stride the loop above assumed. At a wrong stride the ids would not
	// sum, and reading a misaligned element would more likely crash.
	if got, _ := call1(t, sumIDs, array); int(got) != want {
		t.Errorf("Swift sum of ids = %d, want %d", int(got), want)
	}

	hdr, err := swiftarray.ReadHeader(rawPointer(array))
	if err != nil {
		t.Fatalf("ReadHeader: %v", err)
	}
	if hdr.Count != count {
		t.Errorf("header Count = %d, want %d", hdr.Count, count)
	}
	// A class reference is already an AnyObject, so Swift marks the
	// element type bridged verbatim and sets the low bit of the capacity
	// word. This is the true branch of BridgedVerbatim; the Array<Int>
	// tests only reach the false one, and a Capacity() that forgot to
	// shift would read this array's capacity as an odd number.
	if !hdr.BridgedVerbatim() {
		t.Error("BridgedVerbatim() = false for an array of a Swift class")
	}
	if hdr.Capacity() < count {
		t.Errorf("header Capacity() = %d, want at least %d", hdr.Capacity(), count)
	}

	destroyArray(t, rt, "Say12swiftfixture18SwiftarrayxTrackerCG", array)

	if live, _ := call1(t, liveTrackers); live != before {
		t.Errorf("live trackers after destroy = %d, want %d: the Array's destroy did not release its elements", live, before)
	}
}

func TestAllocateErrors(t *testing.T) {
	alloc, err := swiftarray.NewAllocator()
	if err != nil {
		t.Fatalf("NewAllocator: %v", err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	defer rt.Close()
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatalf("TypeByMangledName(Int): %v", err)
	}

	if _, _, err := alloc.Allocate(intType, -1); err == nil {
		t.Error("Allocate(-1) = nil error, want one: a negative count reaches Swift as a huge unsigned length")
	}
	if _, _, err := alloc.Allocate(swiftruntime.Type{}, 4); err == nil {
		t.Error("Allocate with the zero Type = nil error, want one")
	}
	var nilAlloc *swiftarray.Allocator
	if _, _, err := nilAlloc.Allocate(intType, 4); err == nil {
		t.Error("nil Allocator: Allocate = nil error, want one")
	}
}

func TestNewAllocatorPathMissing(t *testing.T) {
	if _, err := swiftarray.NewAllocatorPath(t.TempDir() + "/absent.dylib"); err == nil {
		t.Error("NewAllocatorPath on a missing library = nil error, want one")
	}
}

func TestBuildArrayFromElementMetadata(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	elem, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	builder, err := swiftarray.NewBuilderWithElement(rt, elem)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Close()
	if got := builder.MangledName(); got != "SaySiG" {
		t.Fatalf("builder type = %q, want SaySiG", got)
	}
	sum := fixture(t, "$s12swiftfixture18swiftarrayxSumIntsySiSaySiGF")
	for _, values := range [][]int{nil, {3, 7, 11}} {
		array, err := builder.Build(len(values), func(elements unsafe.Pointer) {
			copy(unsafe.Slice((*int)(elements), len(values)), values)
		})
		if err != nil {
			t.Fatal(err)
		}
		var want int
		for _, value := range values {
			want += value
		}
		if got := array.MangledName(); got != "SaySiG" {
			t.Errorf("array mangled name = %q, want SaySiG", got)
		}
		got, _ := call1(t, sum, array.Word())
		if err := array.Close(); err != nil {
			t.Fatal(err)
		}
		if int(got) != want {
			t.Errorf("Swift sum(%v) = %d, want %d", values, got, want)
		}
	}
}
