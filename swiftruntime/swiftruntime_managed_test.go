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

func TestARCOperations(t *testing.T) {
	rt := open(t)

	// nil pointers should handle gracefully without panic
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

	t.Run("repeated", func(t *testing.T) {
		mv, err := swiftruntime.NewManagedValue(typ)
		if err != nil {
			t.Fatalf("NewManagedValue: %v", err)
		}
		mv.SetInitialized()
		if err := mv.Destroy(); err != nil {
			t.Fatalf("Destroy: %v", err)
		}
		// The second call must not run the witness again over a
		// buffer already destroyed and unpinned.
		if err := mv.Destroy(); err != nil {
			t.Errorf("second Destroy: %v", err)
		}
		if mv.Initialized() {
			t.Error("still initialized after Destroy")
		}
	})
}
