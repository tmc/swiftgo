//go:build darwin && arm64

package swiftruntime_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

func TestExtractErrorStructuredFields(t *testing.T) {
	t.Run("LocalizedError", func(t *testing.T) {
		errBox := throwFixture(t, "$s12swiftfixture20swifterrorxLocalizedyS2iKF", 9)
		defer errorRelease(t, errBox)

		err := swiftruntime.ExtractError(errBox)
		var se *swiftruntime.SwiftError
		if !errors.As(err, &se) {
			t.Fatalf("ExtractError returned %T, want *swiftruntime.SwiftError", err)
		}
		if se.Ptr != errBox {
			t.Errorf("Ptr = %#x, want %#x", se.Ptr, errBox)
		}
		if se.TypeName != "swiftfixture.SwifterrorxLocalizedError" {
			t.Errorf("TypeName = %q, want %q", se.TypeName, "swiftfixture.SwifterrorxLocalizedError")
		}
		if se.Domain == "" {
			t.Error("Domain is empty")
		}
		if se.Description != "swifterrorx failed with code 9" {
			t.Errorf("Description = %q, want %q", se.Description, "swifterrorx failed with code 9")
		}
		if got := se.Error(); !strings.Contains(got, se.TypeName) || !strings.Contains(got, se.Description) {
			t.Errorf("Error() = %q, want it to contain TypeName and Description", got)
		}
	})

	t.Run("NativeStructError", func(t *testing.T) {
		errBox := throwFixture(t, "$s12swiftfixture17swifterrorxNativeyS2iKF", 4)
		defer errorRelease(t, errBox)

		err := swiftruntime.ExtractError(errBox)
		var se *swiftruntime.SwiftError
		if !errors.As(err, &se) {
			t.Fatalf("ExtractError returned %T, want *swiftruntime.SwiftError", err)
		}
		if se.TypeName != "swiftfixture.SwifterrorxNativeError" {
			t.Errorf("TypeName = %q, want %q", se.TypeName, "swiftfixture.SwifterrorxNativeError")
		}
		if !strings.Contains(se.Domain, "SwifterrorxNativeError") {
			t.Errorf("Domain = %q, want it to name SwifterrorxNativeError", se.Domain)
		}
		if se.Description == "" {
			t.Error("Description is empty")
		}
	})

	t.Run("PureNSError", func(t *testing.T) {
		metaSym := fixtureSymbol(t, "$s12swiftfixture7CounterCMa")
		initSym := fixtureSymbol(t, "$s12swiftfixture7CounterCACycfC")
		bumpSym := fixtureSymbol(t, "$s12swiftfixture7CounterC4bump_4failS2i_SbtKFTj")

		var empty [7]uintptr
		meta, _, _, _, err := swiftcall.Call(metaSym, 0, &empty, 0)
		if err != nil {
			t.Fatalf("metadata accessor: %v", err)
		}
		inst, _, _, _, err := swiftcall.Call(initSym, meta, &empty, 0)
		if err != nil || inst == 0 {
			t.Fatalf("Counter init: %v inst=%#x", err, inst)
		}
		defer func() {
			release := coreSymbol(t, "swift_release")
			args := [7]uintptr{inst}
			swiftcall.Call(release, 0, &args, 1)
		}()

		args := [7]uintptr{5, 1}
		_, _, _, errBox, err := swiftcall.Call(bumpSym, inst, &args, 2)
		if err != nil || errBox == 0 {
			t.Fatalf("Counter.bump(fail: true): err=%v errBox=%#x", err, errBox)
		}
		defer errorRelease(t, errBox)

		extracted := swiftruntime.ExtractError(errBox)
		var se *swiftruntime.SwiftError
		if !errors.As(extracted, &se) {
			t.Fatalf("ExtractError returned %T, want *swiftruntime.SwiftError", extracted)
		}
		if !strings.Contains(se.TypeName, "NSError") {
			t.Errorf("TypeName = %q, want it to mention NSError", se.TypeName)
		}
		if se.Domain == "" {
			t.Error("Domain is empty")
		}
		if se.Description == "" {
			t.Error("Description is empty")
		}
	})
}

func TestExtractErrorBalance(t *testing.T) {
	fn := fixtureSymbol(t, "$s12swiftfixture20swifterrorxLocalizedyS2iKF")
	releaseFn := coreSymbol(t, "swift_errorRelease")

	fixture.Balance(t, 400,
		func(n int) {
			for i := 0; i < n; i++ {
				args := [7]uintptr{uintptr(i + 1)}
				_, _, _, errBox, err := swiftcall.Call(fn, 0, &args, 1)
				if err != nil || errBox == 0 {
					t.Fatalf("throw failed: err=%v errBox=%#x", err, errBox)
				}
				_ = swiftruntime.ExtractError(errBox)
				rel := [7]uintptr{errBox}
				_, _, _, _, _ = swiftcall.Call(releaseFn, 0, &rel, 1)
			}
		},
		func(n int) {
			for i := 0; i < n; i++ {
				args := [7]uintptr{uintptr(i + 1)}
				_, _, _, errBox, err := swiftcall.Call(fn, 0, &args, 1)
				if err != nil || errBox == 0 {
					t.Fatalf("throw failed: err=%v errBox=%#x", err, errBox)
				}
				_ = swiftruntime.ExtractError(errBox)
				// Deliberately leak errBox as the balance control.
			}
		},
	)
}
