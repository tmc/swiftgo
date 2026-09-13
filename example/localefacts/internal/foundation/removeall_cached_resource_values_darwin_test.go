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
// so this deliberately checks callability and the closed-receiver guard only.
func TestRemoveAllCachedResourceValuesCallSurvives(t *testing.T) {
	u, err := lib.NewURLWithFileURLWithPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := u.RemoveAllCachedResourceValues(); err != nil {
		t.Fatal(err)
	}
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}
	if err := u.RemoveAllCachedResourceValues(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed receiver error = %v, want %v", err, swiftcall.ErrClosed)
	}
}
