//go:build darwin && arm64

package foundation

import (
	"errors"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

func TestCalendarRecurrenceRuleEndDescription(t *testing.T) {
	lib, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	for i := 0; i < 32; i++ {
		v, err := lib.CalendarRecurrenceRuleEndNever()
		if err != nil {
			t.Fatal(err)
		}
		got, err := v.Description()
		if err != nil || strings.TrimSpace(got) == "" {
			t.Fatalf("description cycle %d: %q, %v", i, got, err)
		}
		if err := v.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := v.Description(); !errors.Is(err, swiftcall.ErrClosed) {
			t.Fatalf("closed description cycle %d: %v", i, err)
		}
	}

	foreignLib, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := foreignLib.CalendarRecurrenceRuleEndNever()
	if err != nil {
		t.Fatal(err)
	}
	if err := foreign.check(lib); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Fatalf("foreign value check: %v", err)
	}
	if err := foreign.Close(); err != nil {
		t.Fatal(err)
	}
	if err := foreignLib.Close(); err != nil {
		t.Fatal(err)
	}

	missingLib, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	missing, err := missingLib.CalendarRecurrenceRuleEndNever()
	if err != nil {
		t.Fatal(err)
	}
	missingLib.symCalendarRecurrenceRuleEndDescriptionGetter = 0
	if _, err := missing.Description(); err == nil {
		t.Fatal("description succeeded with missing symbol")
	}
	_ = missing.Close()
	if err := missingLib.Close(); err != nil {
		t.Fatal(err)
	}
}
