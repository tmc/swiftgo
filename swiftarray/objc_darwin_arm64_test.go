//go:build darwin && arm64

package swiftarray_test

import (
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftarray"
)

func TestBuildObjCObjects(t *testing.T) {
	testObjectArray(t, "So9NSLocking_p",
		"$s12swiftfixture19swiftarrayLockCheckySbSaySo9NSLocking_pG_S2utF",
		(*swiftarray.Builder).BuildObjCObjects,
		func(first, second uintptr) []uintptr { return []uintptr{first, second, first} })
}

func TestBuildOptionalObjCObjects(t *testing.T) {
	testObjectArray(t, "So9NSLocking_pSg",
		"$s12swiftfixture27swiftarrayOptionalLockCheckySbSaySo9NSLocking_pSgG_S2utF",
		(*swiftarray.Builder).BuildOptionalObjCObjects,
		func(first, second uintptr) []uintptr { return []uintptr{0, first, second, 0, first, 0} })
}

func testObjectArray(t *testing.T, mangled, checkSymbol string,
	build func(*swiftarray.Builder, []uintptr) (swiftarray.Value, error),
	handles func(first, second uintptr) []uintptr,
) {
	t.Helper()
	b, err := swiftarray.NewBuilder(mangled)
	if err != nil {
		t.Fatal(err)
	}
	newLock := fixture(t, "swiftarray_lock_new")
	releaseLock := fixture(t, "swiftarray_lock_release")
	liveLocks := fixture(t, "swiftarray_lock_live")
	check := fixture(t, checkSymbol)
	empty, err := build(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := call1(t, check, empty.Word(), 0, 0); got&1 == 0 {
		t.Error("Swift did not see an empty array")
	}
	if err := empty.Release(); err != nil {
		t.Fatal(err)
	}

	cf, err := dl.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", dl.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	defer dl.Dlclose(cf)
	retainCount, err := dl.Dlsym(cf, "CFGetRetainCount")
	if err != nil {
		t.Fatal(err)
	}

	first, _ := call1(t, newLock)
	second, _ := call1(t, newLock)
	t.Cleanup(func() {
		if first != 0 {
			call1(t, releaseLock, first)
			call1(t, releaseLock, second)
		}
	})
	if a, err := b.BuildObjCObjects([]uintptr{first, 0, second}); err == nil || a.Word() != 0 {
		t.Fatalf("BuildObjCObjects with a nil element = (%#x, %v)", a.Word(), err)
	}
	a, err := build(b, handles(first, second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if a.Word() != 0 {
			if err := a.Release(); err != nil {
				t.Error(err)
			}
		}
	})
	call1(t, releaseLock, first)
	call1(t, releaseLock, second)
	wantFirst, wantSecond := first, second
	first, second = 0, 0
	if count, _ := call1(t, retainCount, wantFirst); count != 2 {
		t.Errorf("retain count for repeated object = %d, want 2", count)
	}
	if count, _ := call1(t, retainCount, wantSecond); count != 1 {
		t.Errorf("retain count for single object = %d, want 1", count)
	}
	if live, _ := call1(t, liveLocks); live != 2 {
		t.Fatalf("live objects after releasing caller references = %d, want 2", live)
	}
	if got, _ := call1(t, check, a.Word(), wantFirst, wantSecond); got&1 == 0 {
		t.Error("Swift saw incorrect object identities or order")
	}
	err = a.Release()
	a = swiftarray.Value{}
	if err != nil {
		t.Fatal(err)
	}
	if live, _ := call1(t, liveLocks); live != 0 {
		t.Errorf("live objects after array release = %d, want 0", live)
	}
}

func TestBuildObjCObjectsRejectsInt(t *testing.T) {
	b, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []*swiftarray.Builder{b, nil, {}} {
		if a, err := b.BuildObjCObjects(nil); err == nil || a.Word() != 0 {
			t.Errorf("BuildObjCObjects with builder %p = (%#x, %v)", b, a.Word(), err)
		}
	}
}

func TestBuildOptionalObjCObjectsRejectsWrongElement(t *testing.T) {
	for _, mangled := range []string{"So9NSLocking_p", "SiSg", "So9NSLocking_pSgSg", "s5ErrorPSg"} {
		b, err := swiftarray.NewBuilder(mangled)
		if err != nil {
			t.Fatal(err)
		}
		if a, err := b.BuildOptionalObjCObjects([]uintptr{0}); err == nil || a.Word() != 0 {
			t.Errorf("BuildOptionalObjCObjects with %s = (%#x, %v)", mangled, a.Word(), err)
		}
	}
}

func TestBuildObjCObjectsRejectsSwiftError(t *testing.T) {
	b, err := swiftarray.NewBuilder("s5ErrorP")
	if err != nil {
		t.Fatalf("NewBuilder(s5ErrorP): %v", err)
	}
	if a, err := b.BuildObjCObjects(nil); err == nil || a.Word() != 0 {
		t.Fatalf("BuildObjCObjects(s5ErrorP) = (%#x, %v), want error", a.Word(), err)
	}
	newLock := fixture(t, "swiftarray_lock_new")
	releaseLock := fixture(t, "swiftarray_lock_release")
	obj, _ := call1(t, newLock)
	defer call1(t, releaseLock, obj)
	if a, err := b.BuildObjCObjects([]uintptr{obj}); err == nil || a.Word() != 0 {
		t.Fatalf("BuildObjCObjects(s5ErrorP, [obj]) = (%#x, %v), want error", a.Word(), err)
	}
}
