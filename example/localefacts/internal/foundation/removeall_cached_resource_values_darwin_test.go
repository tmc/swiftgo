//go:build darwin

package foundation

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestRemoveAllCachedResourceValuesCallSurvives records the narrow evidence
// currently available for this census-admitted mutating method. The method's
// effect is not observable through the present Go resource-key/value surface,
// so this checks the direct call, receiver guards, and owned-value lifetime.
func TestRemoveAllCachedResourceValuesCallSurvives(t *testing.T) {
	u, err := lib.NewURLWithFileURLWithPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := u.RemoveAllCachedResourceValues(); err != nil {
		t.Fatal(err)
	}
	// The operation is idempotent at the URL API boundary. Calling it twice
	// also keeps this gate tied to the mutating symbol rather than only to
	// receiver validation.
	if err := u.RemoveAllCachedResourceValues(); err != nil {
		t.Fatal(err)
	}
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}
	if err := u.RemoveAllCachedResourceValues(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed receiver error = %v, want %v", err, swiftcall.ErrClosed)
	}

	for i := 0; i < 256; i++ {
		v, err := lib.NewURLWithFileURLWithPath(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := v.RemoveAllCachedResourceValues(); err != nil {
			t.Fatalf("cycle %d: %v", i, err)
		}
		if err := v.Close(); err != nil {
			t.Fatalf("cycle %d close: %v", i, err)
		}
	}

	foreignLib, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := foreignLib.NewURLWithFileURLWithPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := foreign.check(lib); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Fatalf("foreign receiver check = %v, want %v", err, swiftcall.ErrForeignHandle)
	}
	if err := foreign.Close(); err != nil {
		t.Fatal(err)
	}
	if err := foreignLib.Close(); err != nil {
		t.Fatal(err)
	}
}
