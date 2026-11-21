//go:build darwin && arm64

package swiftarray_test

import (
	"encoding/binary"
	"errors"
	"sync"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftarray"
)

func FuzzValueIterAndAccess(f *testing.F) {
	f.Add([]byte{}, -1, -1, false)
	f.Add([]byte{1, 0, 0, 0, 0, 0, 0, 0}, -1, -1, false)
	f.Add([]byte{1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0, 4, 0, 0, 0}, 2, -1, false)
	f.Add([]byte{1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0, 4, 0, 0, 0}, -1, 1, false)
	f.Add([]byte{1, 0, 0, 0, 2, 0, 0, 0}, -1, -1, true)

	intBuilder, err := swiftarray.NewBuilder("Si")
	if err != nil {
		f.Fatalf("NewBuilder(Si): %v", err)
	}
	floatBuilder, err := swiftarray.NewBuilder("Sf")
	if err != nil {
		f.Fatalf("NewBuilder(Sf): %v", err)
	}
	sentinel := errors.New("fuzz decode stop")

	f.Fuzz(func(t *testing.T, raw []byte, breakAt, failAt int, useFloat bool) {
		// Always verify nil and zero Value safety.
		var nilVal *swiftarray.Value
		if nilVal.Len() != 0 {
			t.Fatal("nil.Len() != 0")
		}
		if _, err := nilVal.At(0); err == nil {
			t.Fatal("nil.At(0) succeeded")
		}
		if _, err := nilVal.Take(); err == nil {
			t.Fatal("nil.Take() succeeded")
		}
		for range nilVal.All() {
			t.Fatal("nil.All() yielded")
		}
		for range nilVal.Each(func(p unsafe.Pointer) (int, error) { return 0, nil }) {
			t.Fatal("nil.Each() yielded")
		}

		var zero swiftarray.Value
		if zero.Len() != 0 {
			t.Fatal("zero.Len() != 0")
		}
		if _, err := zero.At(0); err == nil {
			t.Fatal("zero.At(0) succeeded")
		}
		if err := zero.Release(); err != nil {
			t.Fatalf("zero.Release() = %v", err)
		}

		if useFloat {
			count := len(raw) / 4
			if count > 64 {
				count = 64
			}
			want := make([]uint32, count)
			for i := range count {
				want[i] = binary.LittleEndian.Uint32(raw[i*4 : i*4+4])
			}
			arr, err := floatBuilder.Build(count, func(p unsafe.Pointer) {
				for i, bits := range want {
					*(*uint32)(swiftarray.ElementPointer(p, i, floatBuilder.Stride())) = bits
				}
			})
			if err != nil {
				t.Fatalf("Build(Float, %d): %v", count, err)
			}
			defer func() {
				if err := arr.Release(); err != nil {
					t.Errorf("Release: %v", err)
				}
			}()

			if arr.Len() != count {
				t.Fatalf("Len() = %d, want %d", arr.Len(), count)
			}
			if _, err := arr.At(-1); err == nil {
				t.Fatal("At(-1) succeeded")
			}
			if _, err := arr.At(count); err == nil {
				t.Fatalf("At(%d) succeeded", count)
			}
			visited := 0
			for i, p := range arr.All() {
				if i != visited {
					t.Fatalf("index = %d, want %d", i, visited)
				}
				if *(*uint32)(p) != want[i] {
					t.Fatalf("elem[%d] = %#x, want %#x", i, *(*uint32)(p), want[i])
				}
				visited++
				if breakAt >= 0 && i == breakAt {
					break
				}
			}
			wantVisited := count
			if breakAt >= 0 && breakAt < count {
				wantVisited = breakAt + 1
			}
			if visited != wantVisited {
				t.Fatalf("All visited %d, want %d", visited, wantVisited)
			}
			return
		}

		count := len(raw) / 8
		if count > 64 {
			count = 64
		}
		want := make([]int, count)
		for i := range count {
			want[i] = int(binary.LittleEndian.Uint64(raw[i*8 : i*8+8]))
		}
		arr, err := intBuilder.Build(count, func(p unsafe.Pointer) {
			for i, v := range want {
				*(*int)(swiftarray.ElementPointer(p, i, intBuilder.Stride())) = v
			}
		})
		if err != nil {
			t.Fatalf("Build(Int, %d): %v", count, err)
		}

		if arr.Len() != count {
			_ = arr.Release()
			t.Fatalf("Len() = %d, want %d", arr.Len(), count)
		}
		if _, err := arr.At(-1); err == nil {
			_ = arr.Release()
			t.Fatal("At(-1) succeeded")
		}
		if _, err := arr.At(count); err == nil {
			_ = arr.Release()
			t.Fatalf("At(%d) succeeded", count)
		}

		// Test Copy + All + Each (with optional failAt / breakAt).
		cp, err := arr.Copy()
		if err != nil {
			_ = arr.Release()
			t.Fatalf("Copy: %v", err)
		}

		idx := 0
		var sawErr error
		for v, err := range cp.Each(func(p unsafe.Pointer) (int, error) {
			if failAt >= 0 && idx == failAt {
				return 0, sentinel
			}
			return *(*int)(p), nil
		}) {
			if err != nil {
				sawErr = err
				break
			}
			if v != want[idx] {
				_ = cp.Release()
				_ = arr.Release()
				t.Fatalf("Each[%d] = %d, want %d", idx, v, want[idx])
			}
			idx++
			if breakAt >= 0 && idx-1 == breakAt {
				break
			}
		}
		if failAt >= 0 && failAt < count && (breakAt < 0 || failAt <= breakAt) {
			if !errors.Is(sawErr, sentinel) {
				_ = cp.Release()
				_ = arr.Release()
				t.Fatalf("Each error = %v, want %v", sawErr, sentinel)
			}
		} else if sawErr != nil {
			_ = cp.Release()
			_ = arr.Release()
			t.Fatalf("unexpected Each error: %v", sawErr)
		}

		// Nil decode on non-empty yields exactly one error; on empty yields nothing.
		nilCount := 0
		for _, err := range cp.Each[int](nil) {
			nilCount++
			if err == nil {
				_ = cp.Release()
				_ = arr.Release()
				t.Fatal("Each(nil) yielded nil error")
			}
		}
		if (count == 0 && nilCount != 0) || (count > 0 && nilCount != 1) {
			_ = cp.Release()
			_ = arr.Release()
			t.Fatalf("Each(nil) yielded %d times for count %d", nilCount, count)
		}

		if err := cp.Release(); err != nil {
			_ = arr.Release()
			t.Fatalf("cp.Release: %v", err)
		}

		// Move via Take and verify moved-from Value is empty/safe.
		moved, err := arr.Take()
		if err != nil {
			t.Fatalf("Take: %v", err)
		}
		if arr.Len() != 0 {
			_ = moved.Release()
			t.Fatal("taken arr.Len() != 0")
		}
		if _, err := arr.At(0); err == nil {
			_ = moved.Release()
			t.Fatal("taken arr.At(0) succeeded")
		}
		for range arr.All() {
			_ = moved.Release()
			t.Fatal("taken arr.All() yielded")
		}
		if err := moved.Release(); err != nil {
			t.Fatalf("moved.Release: %v", err)
		}
	})
}

func FuzzBuildOptionalObjCObjects(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0})
	f.Add([]byte{0, 0, 0, 0})
	f.Add([]byte{1})
	f.Add([]byte{0, 1, 2, 0, 1, 0})
	f.Add([]byte{1, 1, 2, 2, 1, 2})

	optBuilder, err := swiftarray.NewBuilder("So9NSLocking_pSg")
	if err != nil {
		f.Fatalf("NewBuilder(optional NSLocking): %v", err)
	}
	reqBuilder, err := swiftarray.NewBuilder("So9NSLocking_p")
	if err != nil {
		f.Fatalf("NewBuilder(NSLocking): %v", err)
	}

	var (
		symOnce     sync.Once
		newLock     uintptr
		releaseLock uintptr
		liveLocks   uintptr
		retainCount uintptr
	)

	f.Fuzz(func(t *testing.T, pattern []byte) {
		symOnce.Do(func() {
			newLock = fixture(t, "swiftarray_lock_new")
			releaseLock = fixture(t, "swiftarray_lock_release")
			liveLocks = fixture(t, "swiftarray_lock_live")
			cf, err := dl.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", dl.RTLD_NOW)
			if err != nil {
				t.Fatalf("Dlopen CoreFoundation: %v", err)
			}
			retainCount, err = dl.Dlsym(cf, "CFGetRetainCount")
			if err != nil {
				t.Fatalf("Dlsym CFGetRetainCount: %v", err)
			}
		})
		if len(pattern) > 48 {
			pattern = pattern[:48]
		}

		baseLive, _ := call1(t, liveLocks)
		first, _ := call1(t, newLock)
		second, _ := call1(t, newLock)
		defer func() {
			call1(t, releaseLock, first)
			call1(t, releaseLock, second)
			if live, _ := call1(t, liveLocks); live != baseLive {
				t.Errorf("liveLocks = %d, want %d", live, baseLive)
			}
		}()

		handles := make([]uintptr, len(pattern))
		wantFirst, wantSecond := 0, 0
		hasZero := false
		for i, b := range pattern {
			switch b % 3 {
			case 0:
				handles[i] = 0
				hasZero = true
			case 1:
				handles[i] = first
				wantFirst++
			case 2:
				handles[i] = second
				wantSecond++
			}
		}

		// Optional builder must accept any mix of 0, first, second.
		arr, err := optBuilder.BuildOptionalObjCObjects(handles)
		if err != nil {
			t.Fatalf("BuildOptionalObjCObjects(len=%d): %v", len(handles), err)
		}
		if arr.Len() != len(handles) {
			_ = arr.Release()
			t.Fatalf("Len() = %d, want %d", arr.Len(), len(handles))
		}
		for i, ptr := range arr.All() {
			got := *(*uintptr)(ptr)
			if got != handles[i] {
				_ = arr.Release()
				t.Fatalf("slot[%d] = %#x, want %#x", i, got, handles[i])
			}
		}

		// Retain count must equal 1 (caller) + number of occurrences in arr.
		if rc, _ := call1(t, retainCount, first); int(rc) != 1+wantFirst {
			_ = arr.Release()
			t.Fatalf("first retainCount = %d, want %d", rc, 1+wantFirst)
		}
		if rc, _ := call1(t, retainCount, second); int(rc) != 1+wantSecond {
			_ = arr.Release()
			t.Fatalf("second retainCount = %d, want %d", rc, 1+wantSecond)
		}
		if err := arr.Release(); err != nil {
			t.Fatalf("opt arr.Release: %v", err)
		}

		// Non-optional builder must reject any slice containing 0 and accept all-nonzero slices.
		reqArr, err := reqBuilder.BuildObjCObjects(handles)
		if hasZero {
			if err == nil || reqArr.Word() != 0 {
				_ = reqArr.Release()
				t.Fatalf("BuildObjCObjects accepted zero handle: word=%#x err=%v", reqArr.Word(), err)
			}
		} else {
			if err != nil {
				t.Fatalf("BuildObjCObjects(all nonzero, len=%d): %v", len(handles), err)
			}
			if reqArr.Len() != len(handles) {
				_ = reqArr.Release()
				t.Fatalf("reqArr.Len() = %d, want %d", reqArr.Len(), len(handles))
			}
			if err := reqArr.Release(); err != nil {
				t.Fatalf("reqArr.Release: %v", err)
			}
		}

		// After releasing both arrays, only caller's single retain on each object remains.
		if rc, _ := call1(t, retainCount, first); rc != 1 {
			t.Fatalf("first retainCount after release = %d, want 1", rc)
		}
		if rc, _ := call1(t, retainCount, second); rc != 1 {
			t.Fatalf("second retainCount after release = %d, want 1", rc)
		}
	})
}

func TestHardeningAndOptionalObjCBalance(t *testing.T) {
	// Nil and zero Builder safety.
	var nilBuilder *swiftarray.Builder
	if nilBuilder.Stride() != 0 {
		t.Error("nilBuilder.Stride() != 0")
	}
	if v := nilBuilder.Wrap(0x1234); v.Word() != 0 {
		t.Errorf("nilBuilder.Wrap() = %#x, want 0", v.Word())
	}
	if _, err := nilBuilder.Build(1, func(unsafe.Pointer) {}); err == nil {
		t.Error("nilBuilder.Build succeeded")
	}
	if _, err := nilBuilder.BuildOptionalObjCObjects(nil); err == nil {
		t.Error("nilBuilder.BuildOptionalObjCObjects succeeded")
	}

	var zeroBuilder swiftarray.Builder
	if _, err := zeroBuilder.Build(1, func(unsafe.Pointer) {}); err == nil {
		t.Error("zeroBuilder.Build succeeded")
	}
	if _, err := zeroBuilder.BuildOptionalObjCObjects(nil); err == nil {
		t.Error("zeroBuilder.BuildOptionalObjCObjects succeeded")
	}

	// Non-empty Build with nil fill must be refused rather than returning uninitialized elements.
	intBuilder, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder(Si): %v", err)
	}
	if _, err := intBuilder.Build(1, nil); err == nil {
		t.Error("Builder.Build(1, nil) succeeded, want error")
	}

	// Ensure fixture image is loaded before resolving Swift class metadata.
	_ = fixture(t, "swiftarray_lock_live")
	for _, mangled := range []string{
		"Si", "SS", "SSSg", "So9NSLocking_p", "SiSg", "So9NSLocking_pSgSg",
		"12swiftfixture18SwiftarrayxTrackerC", "12swiftfixture18SwiftarrayxTrackerCSg",
	} {
		b, err := swiftarray.NewBuilder(mangled)
		if err != nil {
			t.Fatalf("NewBuilder(%s): %v", mangled, err)
		}
		if v, err := b.BuildOptionalObjCObjects([]uintptr{0}); err == nil || v.Word() != 0 {
			t.Errorf("BuildOptionalObjCObjects(%s) = (%#x, %v), want error", mangled, v.Word(), err)
		}
	}

	if testing.Short() {
		return
	}

	// Verify zero ARC/malloc leaks for BuildOptionalObjCObjects via fixture.Balance.
	optBuilder, err := swiftarray.NewBuilder("So9NSLocking_pSg")
	if err != nil {
		t.Fatalf("NewBuilder(optional NSLocking): %v", err)
	}
	newLock := fixture(t, "swiftarray_lock_new")
	releaseLock := fixture(t, "swiftarray_lock_release")
	liveLocks := fixture(t, "swiftarray_lock_live")

	first, _ := call1(t, newLock)
	second, _ := call1(t, newLock)
	defer func() {
		call1(t, releaseLock, first)
		call1(t, releaseLock, second)
	}()

	handles := []uintptr{0, first, second, 0, first, 0}
	// The leaking control uses all-nil optional slots so it leaks the exact same
	// Array buffer allocation without permanently retaining ArrayLock objects
	// and polluting the global ArrayLock.live counter checked by other tests.
	nilHandles := make([]uintptr, len(handles))
	liveBefore, _ := call1(t, liveLocks)

	fixturebuild.Balance(t, 2000, func(n int) {
		for range n {
			a, err := optBuilder.BuildOptionalObjCObjects(handles)
			if err != nil {
				t.Fatalf("BuildOptionalObjCObjects: %v", err)
			}
			if a.Len() != len(handles) {
				t.Fatalf("Len() = %d, want %d", a.Len(), len(handles))
			}
			if err := a.Release(); err != nil {
				t.Fatalf("Release: %v", err)
			}
		}
	}, func(n int) {
		for range n {
			a, err := optBuilder.BuildOptionalObjCObjects(nilHandles)
			if err != nil {
				t.Fatalf("BuildOptionalObjCObjects: %v", err)
			}
			_ = a.Len()
		}
	})

	if liveAfter, _ := call1(t, liveLocks); liveAfter != liveBefore {
		t.Errorf("liveLocks after balance = %d, want %d", liveAfter, liveBefore)
	}
}
