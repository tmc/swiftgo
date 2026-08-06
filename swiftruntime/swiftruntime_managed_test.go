//go:build darwin

package swiftruntime_test

import (
	"runtime"
	"testing"
	"time"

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

	// Force GC to run finalizer cleanup test path without crashing
	runtime.GC()
	time.Sleep(10 * time.Millisecond)
}

func TestARCOperations(t *testing.T) {
	rt := open(t)

	// nil pointers should handle gracefully without panic
	if got := rt.Retain(0); got != 0 {
		t.Errorf("Retain(0) = %v, want 0", got)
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
