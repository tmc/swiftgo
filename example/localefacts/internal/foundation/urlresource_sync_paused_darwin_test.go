//go:build darwin && arm64

package foundation

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

func TestURLResourceValuesUbiquitousItemIsSyncPaused(t *testing.T) {
	lib, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	for i := 0; i < 256; i++ {
		v, err := lib.NewURLResourceValues()
		if err != nil {
			t.Fatal(err)
		}
		got, err := v.UbiquitousItemIsSyncPaused()
		if err != nil {
			t.Fatalf("cycle %d: %v", i, err)
		}
		if got.Some {
			t.Fatalf("cycle %d: local empty values unexpectedly returned %v", i, got)
		}
		if err := v.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := v.UbiquitousItemIsSyncPaused(); !errors.Is(err, swiftcall.ErrClosed) {
			t.Fatalf("closed cycle %d: %v", i, err)
		}
	}

	foreignLib, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := foreignLib.NewURLResourceValues()
	if err != nil {
		t.Fatal(err)
	}
	if err := foreign.check(lib); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Fatalf("foreign value check: %v", err)
	}
	_ = foreign.Close()
	if err := foreignLib.Close(); err != nil {
		t.Fatal(err)
	}

	missingLib, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	missing, err := missingLib.NewURLResourceValues()
	if err != nil {
		t.Fatal(err)
	}
	missingLib.symURLResourceValuesUbiquitousItemIsSyncPausedGetter = 0
	if _, err := missing.UbiquitousItemIsSyncPaused(); err == nil {
		t.Fatal("getter succeeded with missing symbol")
	}
	_ = missing.Close()
	if err := missingLib.Close(); err != nil {
		t.Fatal(err)
	}
}
