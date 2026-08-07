//go:build darwin

package swiftruntime_test

import (
	"testing"

	"github.com/tmc/swiftgo/swiftruntime"
)

func TestManagedValue(t *testing.T) {
	rt := open(t)

	// Test with a trivial type (Swift.Int)
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatalf("TypeByMangledName(Si): %v", err)
	}

	mvInt, err := swiftruntime.NewManagedValue(intType)
	if err != nil {
		t.Fatalf("NewManagedValue(Int): %v", err)
	}
	if mvInt.Pointer() == nil {
		t.Error("managed value pointer is nil")
	}
	if mvInt.Type().Pointer() != intType.Pointer() {
		t.Error("managed value type mismatch")
	}

	// Test explicit destroy
	if err := mvInt.Destroy(); err != nil {
		t.Errorf("Destroy: %v", err)
	}
	if mvInt.Pointer() != nil {
		t.Error("managed value pointer non-nil after destroy")
	}

	// Test with non-trivial type (Swift.String)
	strType, err := rt.TypeByMangledName("SS")
	if err != nil {
		t.Fatalf("TypeByMangledName(SS): %v", err)
	}

	mvStr, err := swiftruntime.NewManagedValue(strType)
	if err != nil {
		t.Fatalf("NewManagedValue(String): %v", err)
	}
	if mvStr.Pointer() == nil {
		t.Error("managed string pointer is nil")
	}

	// Explicit Destroy on managed string value
	if err := mvStr.Destroy(); err != nil {
		t.Errorf("mvStr.Destroy: %v", err)
	}
}

// TestARCNilPointers asserts only that the null guards short-circuit. It says
// nothing about whether retain and release reach the runtime; the reference
// counting itself is asserted in TestARCOperations, over an object whose deinit
// is observable.
func TestARCNilPointers(t *testing.T) {
	rt := open(t)

	if got, err := rt.Retain(0); got != 0 || err != nil {
		t.Errorf("Retain(0) = (%v, %v), want (0, nil)", got, err)
	}
	rt.Release(0)
	rt.ErrorRelease(0)
}

func TestExtractError(t *testing.T) {
	if err := swiftruntime.ExtractError(0); err != nil {
		t.Errorf("ExtractError(0) = %v, want nil", err)
	}

	err := swiftruntime.ExtractError(0x12345)
	if err == nil {
		t.Fatal("ExtractError(0x12345) returned nil, want error")
	}
	if got := err.Error(); got == "" {
		t.Error("empty error string")
	}
}

func TestManagedValueDestroyIsGuarded(t *testing.T) {
	rt := open(t)
	typ, err := rt.TypeByMangledName("SS")
	if err != nil {
		t.Fatalf("TypeByMangledName(SS): %v", err)
	}

	t.Run("uninitialized", func(t *testing.T) {
		// A fresh buffer holds zeroes, not a String. Running the
		// destroy witness over it hands the runtime a null reference
		// to release.
		mv, err := swiftruntime.NewManagedValue(typ)
		if err != nil {
			t.Fatalf("NewManagedValue: %v", err)
		}
		if mv.Initialized() {
			t.Error("a fresh buffer reports itself initialized")
		}
		if err := mv.Destroy(); err != nil {
			t.Errorf("Destroy: %v", err)
		}
	})

	// Repeated Destroy is asserted in the lifecycle test instead, over a
	// buffer Swift actually wrote to. Calling SetInitialized here would
	// claim a String that was never constructed, which is the invalid
	// destroy the contract exists to prevent; a test may not perform it to
	// reach the case it wants.
}

// TestManagedValueAlignment allocates over-aligned types and asserts the
// buffer honours the value witness table's alignment rather than Go's.
//
// This test cannot distinguish the aligned allocation from a plain
// make([]byte, stride): reverting to the plain one leaves it passing. Go hands
// out objects at multiples of a size class from a page-aligned span, so every
// alignment a Swift type asks for on arm64 is already satisfied by the raw
// allocation. The test is here to catch the case where that stops being true
// -- a wider vector type, a different allocator, another platform.
//
// The teeth are in TestNewManagedValueOverAllocates, which asserts the
// over-allocation itself rather than its usually-invisible effect.
func TestManagedValueAlignment(t *testing.T) {
	rt := open(t)
	for _, mangled := range []string{"s6SIMD16Vys5UInt8VG", "SS", "Si"} {
		typ, err := rt.TypeByMangledName(mangled)
		if err != nil {
			t.Fatalf("TypeByMangledName(%q): %v", mangled, err)
		}
		align := typ.Layout().Alignment
		// Many rounds: a single allocation can land on an aligned
		// address by luck, so one round proves nothing.
		for i := 0; i < 64; i++ {
			mv, err := swiftruntime.NewManagedValue(typ)
			if err != nil {
				t.Fatalf("NewManagedValue(%q): %v", mangled, err)
			}
			if got := uintptr(mv.Pointer()) % align; got != 0 {
				t.Fatalf("%s round %d: pointer %#x is %d past a %d-byte boundary",
					mangled, i, uintptr(mv.Pointer()), got, align)
			}
			if err := mv.Destroy(); err != nil {
				t.Fatalf("Destroy: %v", err)
			}
		}
	}
}
