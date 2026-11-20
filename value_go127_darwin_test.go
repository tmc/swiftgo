//go:build darwin && arm64

package swiftgo_test

import (
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

func TestValueAs(t *testing.T) {
	libPath := buildFacadeFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	boxType, err := lib.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor: %v", err)
	}
	bpInit, err := lib.Bind(planBoxInit)
	if err != nil {
		t.Fatalf("Bind(init): %v", err)
	}
	bpTag, err := lib.Bind(planBoxTag)
	if err != nil {
		t.Fatalf("Bind(tag): %v", err)
	}
	bpChecked, err := lib.Bind(planChecked)
	if err != nil {
		t.Fatalf("Bind(checked): %v", err)
	}

	readTag := func(ptr unsafe.Pointer) (int, error) {
		res, err := bpTag.Execute(uintptr(ptr), 0, nil)
		if err != nil {
			return 0, err
		}
		return int(res.R1), nil
	}

	v := makeBox(t, lib, bpInit, boxType, 42)
	got, err := v.As(readTag)
	if err != nil {
		t.Fatalf("Value.As: %v", err)
	}
	if got != 42 {
		t.Fatalf("Value.As = %d, want 42", got)
	}

	if _, err := v.As[int](nil); err == nil {
		t.Fatal("Value.As(nil) = nil error, want error")
	}

	wantErr := errors.New("decode failed")
	if got, err := v.As(func(unsafe.Pointer) (int, error) {
		return 99, wantErr
	}); !errors.Is(err, wantErr) || got != 0 {
		t.Fatalf("Value.As(err) = (%d, %v), want (0, %v)", got, err, wantErr)
	}

	var nilVal *swiftgo.Value
	if _, err := nilVal.As(readTag); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("nil Value.As error = %v, want ErrClosed", err)
	}

	if err := v.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := v.As(readTag); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("closed Value.As error = %v, want ErrClosed", err)
	}

	// Verify Go 1.26+ errors.AsType extracts structured *swiftruntime.SwiftError.
	negFive := int64(-5)
	_, err = bpChecked.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(negFive))})
	if err == nil {
		t.Fatal("checked(-5) = nil error, want thrown Swift error")
	}
	se, ok := errors.AsType[*swiftruntime.SwiftError](err)
	if !ok {
		t.Fatalf("errors.AsType[*swiftruntime.SwiftError](%v) = false, want true", err)
	}
	if !strings.Contains(se.TypeName, "FacadeError") {
		t.Errorf("SwiftError.TypeName = %q, want substring %q", se.TypeName, "FacadeError")
	}

	// Closed library rejects As with ErrClosed.
	v2 := makeBox(t, lib, bpInit, boxType, 7)
	defer v2.Close()
	if err := lib.Close(); err != nil {
		t.Fatalf("lib.Close: %v", err)
	}
	if _, err := v2.As(readTag); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("Value.As after lib.Close = %v, want ErrClosed", err)
	}
}

type swiftOrderedBox struct {
	v     *swiftgo.Value
	bpTag *swiftgo.BoundPlan
}

func (b swiftOrderedBox) tag() (int, error) {
	return b.v.As(func(ptr unsafe.Pointer) (int, error) {
		res, err := b.bpTag.Execute(uintptr(ptr), 0, nil)
		if err != nil {
			return 0, err
		}
		return int(res.R1), nil
	})
}

func (b swiftOrderedBox) Equal(other swiftOrderedBox) (bool, error) {
	a, err := b.tag()
	if err != nil {
		return false, err
	}
	c, err := other.tag()
	if err != nil {
		return false, err
	}
	return a == c, nil
}

func (b swiftOrderedBox) LessThan(other swiftOrderedBox) (bool, error) {
	a, err := b.tag()
	if err != nil {
		return false, err
	}
	c, err := other.tag()
	if err != nil {
		return false, err
	}
	return a < c, nil
}

func (b swiftOrderedBox) HashValue() (int, error) {
	t, err := b.tag()
	if err != nil {
		return 0, err
	}
	return t * 31, nil
}

var (
	_ swiftgo.Equatable[swiftOrderedBox]  = swiftOrderedBox{}
	_ swiftgo.Comparable[swiftOrderedBox] = swiftOrderedBox{}
	_ swiftgo.Hashable[swiftOrderedBox]   = swiftOrderedBox{}
)

func areEqual[T swiftgo.Equatable[T]](a, b T) (bool, error) {
	return a.Equal(b)
}

func minOf[T swiftgo.Comparable[T]](a, b T) (T, error) {
	less, err := a.LessThan(b)
	if err != nil {
		var zero T
		return zero, err
	}
	if less {
		return a, nil
	}
	return b, nil
}

func hashOf[T swiftgo.Hashable[T]](v T) (int, error) {
	return v.HashValue()
}

func TestProtocolConstraints(t *testing.T) {
	libPath := buildFacadeFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	boxType, err := lib.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor: %v", err)
	}
	bpInit, err := lib.Bind(planBoxInit)
	if err != nil {
		t.Fatalf("Bind(init): %v", err)
	}
	bpTag, err := lib.Bind(planBoxTag)
	if err != nil {
		t.Fatalf("Bind(tag): %v", err)
	}

	v1 := makeBox(t, lib, bpInit, boxType, 10)
	defer v1.Close()
	v2 := makeBox(t, lib, bpInit, boxType, 20)
	defer v2.Close()
	v3 := makeBox(t, lib, bpInit, boxType, 10)
	defer v3.Close()

	b1 := swiftOrderedBox{v: v1, bpTag: bpTag}
	b2 := swiftOrderedBox{v: v2, bpTag: bpTag}
	b3 := swiftOrderedBox{v: v3, bpTag: bpTag}

	eq, err := areEqual(b1, b3)
	if err != nil || !eq {
		t.Fatalf("areEqual(10, 10) = (%v, %v), want (true, nil)", eq, err)
	}
	eq, err = areEqual(b1, b2)
	if err != nil || eq {
		t.Fatalf("areEqual(10, 20) = (%v, %v), want (false, nil)", eq, err)
	}

	m, err := minOf(b2, b1)
	if err != nil {
		t.Fatalf("minOf: %v", err)
	}
	gotTag, err := m.tag()
	if err != nil || gotTag != 10 {
		t.Fatalf("minOf(20, 10).tag() = (%d, %v), want (10, nil)", gotTag, err)
	}

	h, err := hashOf(b2)
	if err != nil || h != 620 {
		t.Fatalf("hashOf(20) = (%d, %v), want (620, nil)", h, err)
	}
}

//go:noinline
func createAndDropBox(t *testing.T, lib *swiftgo.Library, bpInit, bpTag *swiftgo.BoundPlan, boxType swiftruntime.Type, tag int) {
	v := makeBox(t, lib, bpInit, boxType, tag)
	got, err := v.As(func(ptr unsafe.Pointer) (int, error) {
		res, err := bpTag.Execute(uintptr(ptr), 0, nil)
		if err != nil {
			return 0, err
		}
		return int(res.R1), nil
	})
	if err != nil || got != tag {
		t.Errorf("Box.As = (%d, %v), want (%d, nil)", got, err, tag)
	}
	// Intentionally omit v.Close() to exercise WithAutoClose().
}

//go:noinline
func createCloneAndDrop(t *testing.T, v *swiftgo.Value) {
	clone, err := v.Clone()
	if err != nil {
		t.Errorf("Clone: %v", err)
		return
	}
	if clone.Closed() {
		t.Error("fresh clone unexpectedly closed")
	}
	// Intentionally omit clone.Close() to verify Clone inherits WithAutoClose().
}

func waitForDeinit(t *testing.T, bpDeinit *swiftgo.BoundPlan, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		if readCounter(t, bpDeinit) >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("deinit count = %d after GC wait, want >= %d", readCounter(t, bpDeinit), want)
}

func TestWithAutoClose(t *testing.T) {
	libPath := buildFacadeFixture(t)
	lib, err := swiftgo.Open(libPath, swiftgo.WithAutoClose())
	if err != nil {
		t.Fatalf("Open(WithAutoClose): %v", err)
	}
	defer lib.Close()

	boxType, err := lib.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor: %v", err)
	}
	bpInit, err := lib.Bind(planBoxInit)
	if err != nil {
		t.Fatalf("Bind(init): %v", err)
	}
	bpTag, err := lib.Bind(planBoxTag)
	if err != nil {
		t.Fatalf("Bind(tag): %v", err)
	}
	bpDeinit, err := lib.Bind(planGetDeinitCount)
	if err != nil {
		t.Fatalf("Bind(deinit): %v", err)
	}

	t.Run("gc-cleanup-fires", func(t *testing.T) {
		before := readCounter(t, bpDeinit)
		createAndDropBox(t, lib, bpInit, bpTag, boxType, 101)
		waitForDeinit(t, bpDeinit, before+1)
		if got := readCounter(t, bpDeinit); got != before+1 {
			t.Fatalf("deinit count = %d, want %d", got, before+1)
		}
	})

	t.Run("clone-inherits-auto-close", func(t *testing.T) {
		before := readCounter(t, bpDeinit)
		orig := makeBox(t, lib, bpInit, boxType, 202)
		createCloneAndDrop(t, orig)
		// Closing orig leaves the dropped clone holding the last ref until GC runs.
		if err := orig.Close(); err != nil {
			t.Fatalf("orig.Close: %v", err)
		}
		waitForDeinit(t, bpDeinit, before+1)
	})

	t.Run("explicit-close-stops-cleanup", func(t *testing.T) {
		before := readCounter(t, bpDeinit)
		func() {
			v := makeBox(t, lib, bpInit, boxType, 303)
			if err := v.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
		}()
		if got := readCounter(t, bpDeinit); got != before+1 {
			t.Fatalf("deinit count right after Close = %d, want %d", got, before+1)
		}
		for range 3 {
			runtime.GC()
			time.Sleep(5 * time.Millisecond)
		}
		if got := readCounter(t, bpDeinit); got != before+1 {
			t.Fatalf("deinit count after GC = %d, want %d (cleanup should be stopped)", got, before+1)
		}
	})

	t.Run("discard-stops-cleanup", func(t *testing.T) {
		intType, err := lib.TypeByMangledName("Si")
		if err != nil {
			t.Fatalf("TypeByMangledName(Si): %v", err)
		}
		func() {
			v, err := lib.NewValue(intType, func(dst unsafe.Pointer) error {
				*(*int64)(dst) = 77
				return nil
			})
			if err != nil {
				t.Fatalf("NewValue(Si): %v", err)
			}
			v.Discard()
		}()
		for range 3 {
			runtime.GC()
			time.Sleep(5 * time.Millisecond)
		}
	})
}
