//go:build darwin && arm64

package swiftruntime_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

var fixtureLib string

func TestMain(m *testing.M) {
	// Cached by content; see internal/fixture.
	dir, err := fixturebuild.Build()
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixture: %v\n", err)
		os.Exit(1)
	}
	fixtureLib = filepath.Join(dir, "libswiftfixture.dylib")
	os.Exit(m.Run())
}

func fixtureSymbol(t *testing.T, name string) uintptr {
	t.Helper()
	// The handle is deliberately not closed: the resolved symbol stays valid
	// only while the library is mapped. See swiftcall's getSymbol.
	handle, err := dl.Dlopen(fixtureLib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen: %v", err)
	}
	sym, err := dl.Dlsym(handle, name)
	if err != nil {
		t.Fatalf("Dlsym(%s): %v", name, err)
	}
	return sym
}

// TestManagedValueDestroysSwiftInitializedValue proves the destroy witness runs
// over a value Swift wrote, rather than over zeroes.
//
// The tracker's deinit increments a counter the fixture exposes, so a destroy
// that quietly does nothing is distinguishable from one that works. Nothing
// else in the suite can tell those apart.
func TestManagedValueDestroysSwiftInitializedValue(t *testing.T) {
	rt := open(t)
	if err := rt.Load(fixtureLib); err != nil {
		t.Fatalf("Load fixture: %v", err)
	}

	makeTracker := fixtureSymbol(t, "$s12swiftfixture11makeTrackerAA07DestroyC0CyF")
	getCount := fixtureSymbol(t, "$s12swiftfixture15getDestroyCountSiyF")

	typ, err := rt.TypeByMangledName("12swiftfixture14DestroyTrackerC")
	if err != nil {
		t.Fatalf("TypeByMangledName(DestroyTracker): %v", err)
	}
	if typ.Layout().Trivial {
		t.Fatal("DestroyTracker reports itself trivial; the destroy would be a no-op")
	}

	count := func() int {
		var args [7]uintptr
		r1, _, _, _, err := swiftcall.Call(getCount, 0, &args, 0)
		if err != nil {
			t.Fatalf("getDestroyCount: %v", err)
		}
		return int(r1)
	}

	before := count()

	mv, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		t.Fatalf("NewManagedValue: %v", err)
	}

	// makeTracker returns the instance at +1. Moving those bits into the
	// buffer transfers that reference to the buffer, which the destroy
	// witness then consumes. The value is bitwise takable, so relocating
	// it is a move rather than a copy.
	var args [7]uintptr
	r1, _, _, _, err := swiftcall.Call(makeTracker, 0, &args, 0)
	if err != nil {
		t.Fatalf("makeTracker: %v", err)
	}
	if r1 == 0 {
		t.Fatal("makeTracker returned nil")
	}
	*(*uintptr)(mv.Pointer()) = r1
	mv.SetInitialized()

	if got := count(); got != before {
		t.Fatalf("destroy count moved to %d before Destroy; the instance died early", got)
	}

	if err := mv.Destroy(); err != nil {
		t.Fatalf("Destroy: %v", err)
	}
	if got := count(); got != before+1 {
		t.Errorf("destroy count = %d, want %d: the witness did not consume the reference", got, before+1)
	}

	// A second Destroy must not release again.
	if err := mv.Destroy(); err != nil {
		t.Fatalf("second Destroy: %v", err)
	}
	if got := count(); got != before+1 {
		t.Errorf("destroy count = %d after a second Destroy, want %d", got, before+1)
	}
}

// TestManagedValueDestroyBalance releases many Swift-initialized values and
// asserts every one was destroyed exactly once. A missing or doubled release
// is invisible in a single round trip.
func TestManagedValueDestroyBalance(t *testing.T) {
	rt := open(t)
	if err := rt.Load(fixtureLib); err != nil {
		t.Fatalf("Load fixture: %v", err)
	}
	makeTracker := fixtureSymbol(t, "$s12swiftfixture11makeTrackerAA07DestroyC0CyF")
	getCount := fixtureSymbol(t, "$s12swiftfixture15getDestroyCountSiyF")

	typ, err := rt.TypeByMangledName("12swiftfixture14DestroyTrackerC")
	if err != nil {
		t.Fatalf("TypeByMangledName: %v", err)
	}

	count := func() int {
		var args [7]uintptr
		r1, _, _, _, _ := swiftcall.Call(getCount, 0, &args, 0)
		return int(r1)
	}

	const rounds = 200
	before := count()
	for i := 0; i < rounds; i++ {
		mv, err := swiftruntime.NewManagedValue(typ)
		if err != nil {
			t.Fatalf("round %d: NewManagedValue: %v", i, err)
		}
		var args [7]uintptr
		r1, _, _, _, _ := swiftcall.Call(makeTracker, 0, &args, 0)
		*(*uintptr)(mv.Pointer()) = r1
		mv.SetInitialized()
		if err := mv.Destroy(); err != nil {
			t.Fatalf("round %d: Destroy: %v", i, err)
		}
	}
	if got := count(); got != before+rounds {
		t.Errorf("destroy count = %d, want %d after %d rounds", got, before+rounds, rounds)
	}
}

// TestARCOperations proves Retain and Release move a Swift object's reference
// count, rather than merely returning without panicking.
//
// makeTracker hands back a DestroyTracker at +1 whose deinit bumps a counter
// the fixture exposes. Retaining once takes it to +2, so the first Release must
// leave it alive and the second must run the deinit. A Retain that does nothing
// kills the object at the first Release; a Release that does nothing never
// kills it at all. Either shows up in the counter.
func TestARCOperations(t *testing.T) {
	rt := open(t)
	if err := rt.Load(fixtureLib); err != nil {
		t.Fatalf("Load fixture: %v", err)
	}
	makeTracker := fixtureSymbol(t, "$s12swiftfixture11makeTrackerAA07DestroyC0CyF")
	getCount := fixtureSymbol(t, "$s12swiftfixture15getDestroyCountSiyF")

	count := func() int {
		var args [7]uintptr
		r1, _, _, _, err := swiftcall.Call(getCount, 0, &args, 0)
		if err != nil {
			t.Fatalf("getDestroyCount: %v", err)
		}
		return int(r1)
	}

	before := count()

	var args [7]uintptr
	obj, _, _, _, err := swiftcall.Call(makeTracker, 0, &args, 0)
	if err != nil {
		t.Fatalf("makeTracker: %v", err)
	}
	if obj == 0 {
		t.Fatal("makeTracker returned nil")
	}

	got, err := rt.Retain(obj)
	if err != nil {
		t.Fatalf("Retain: %v", err)
	}
	if got != obj {
		t.Errorf("Retain(%#x) = %#x, want %#x", obj, got, obj)
	}

	rt.Release(obj)
	if n := count(); n != before {
		t.Fatalf("destroy count = %d after the first of two releases, want %d: the retain did not take", n, before)
	}

	rt.Release(obj)
	if n := count(); n != before+1 {
		t.Fatalf("destroy count = %d after the balancing release, want %d: the release did not take", n, before+1)
	}
}

// TestManagedValueDisown verifies that Disown releases Go-side pinned storage
// of an initialized ManagedValue without invoking the Swift destroy witness,
// is safe on nil and repeated calls, and leaves subsequent Destroy a no-op.
func TestManagedValueDisown(t *testing.T) {
	// Safe on nil receiver.
	var nilMV *swiftruntime.ManagedValue
	nilMV.Discard()

	rt := open(t)
	if err := rt.Load(fixtureLib); err != nil {
		t.Fatalf("Load fixture: %v", err)
	}
	makeTracker := fixtureSymbol(t, "$s12swiftfixture11makeTrackerAA07DestroyC0CyF")
	getCount := fixtureSymbol(t, "$s12swiftfixture15getDestroyCountSiyF")

	typ, err := rt.TypeByMangledName("12swiftfixture14DestroyTrackerC")
	if err != nil {
		t.Fatalf("TypeByMangledName(DestroyTracker): %v", err)
	}

	count := func() int {
		var args [7]uintptr
		r1, _, _, _, err := swiftcall.Call(getCount, 0, &args, 0)
		if err != nil {
			t.Fatalf("getDestroyCount: %v", err)
		}
		return int(r1)
	}

	before := count()
	mv, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		t.Fatalf("NewManagedValue: %v", err)
	}
	var args [7]uintptr
	obj, _, _, _, err := swiftcall.Call(makeTracker, 0, &args, 0)
	if err != nil || obj == 0 {
		t.Fatalf("makeTracker = (%#x, %v)", obj, err)
	}
	*(*uintptr)(mv.Pointer()) = obj
	mv.SetInitialized()

	// Disown transfers ownership away from mv without calling Swift Destroy.
	mv.Discard()
	if mv.Pointer() != nil {
		t.Fatal("Pointer() != nil after Disown")
	}
	if mv.Initialized() {
		t.Fatal("Initialized() == true after Disown")
	}
	if got := count(); got != before {
		t.Fatalf("destroy count = %d after Disown, want %d (Disown must not run Destroy witness)", got, before)
	}

	// Idempotent: second Disown and subsequent Destroy are no-ops.
	mv.Discard()
	if err := mv.Destroy(); err != nil {
		t.Fatalf("Destroy after Disown: %v", err)
	}
	if got := count(); got != before {
		t.Fatalf("destroy count = %d after Destroy-post-Disown, want %d", got, before)
	}

	// Release the disowned +1 reference explicitly so the test does not leak.
	rt.Release(obj)
	if got := count(); got != before+1 {
		t.Fatalf("destroy count = %d after balancing Release, want %d", got, before+1)
	}
}

func TestTypeAssignDestroysOldValue(t *testing.T) {
	rt := open(t)
	if err := rt.Load(fixtureLib); err != nil {
		t.Fatal(err)
	}
	typ, err := rt.TypeByMangledName("12swiftfixture15NonTrivialValueV")
	if err != nil {
		t.Fatal(err)
	}
	makeValue := fixtureSymbol(t, "$s12swiftfixture19makeNonTrivialValueyAA0cdE0VSiF")
	getCount := fixtureSymbol(t, "$s12swiftfixture15getDestroyCountSiyF")
	count := func() uintptr {
		t.Helper()
		n, _, _, _, err := swiftcall.Call(getCount, 0, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	makeManaged := func(n uintptr) *swiftruntime.ManagedValue {
		t.Helper()
		mv, err := swiftruntime.NewManagedValue(typ)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := mv.Destroy(); err != nil {
				t.Error(err)
			}
		})
		args := [7]uintptr{n}
		if _, _, _, _, err := swiftcall.CallIndirect(makeValue, 0, uintptr(mv.Pointer()), &args, 1); err != nil {
			t.Fatal(err)
		}
		mv.SetInitialized()
		return mv
	}

	before := count()
	dst, src := makeManaged(11), makeManaged(29)
	if err := typ.Assign(nil, src.Pointer()); err == nil {
		t.Fatal("Assign accepted nil destination")
	}
	if err := typ.Assign(dst.Pointer(), nil); err == nil {
		t.Fatal("Assign accepted nil source")
	}
	if err := typ.Assign(src.Pointer(), src.Pointer()); err != nil || count() != before {
		t.Fatalf("self assignment error = %v, deinit delta = %d", err, count()-before)
	}
	if err := typ.Assign(dst.Pointer(), src.Pointer()); err != nil {
		t.Fatal(err)
	}
	if got := count(); got != before+1 {
		t.Fatalf("deinit count after assignment = %d, want %d", got, before+1)
	}
	if got, want := *(*[2]uintptr)(dst.Pointer()), *(*[2]uintptr)(src.Pointer()); got != want || got[1] != 29 {
		t.Fatalf("destination = %v, source = %v", got, want)
	}
	if err := dst.Destroy(); err != nil {
		t.Fatal(err)
	}
	if got := count(); got != before+1 {
		t.Fatalf("destroying destination reclaimed live source storage, count = %d", got)
	}
	if got := (*[2]uintptr)(src.Pointer())[1]; got != 29 {
		t.Fatalf("source value after destination destroy = %d, want 29", got)
	}
	if err := src.Destroy(); err != nil {
		t.Fatal(err)
	}
	if got := count(); got != before+2 {
		t.Fatalf("deinit count after destroying both values = %d, want %d", got, before+2)
	}
}
