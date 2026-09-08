//go:build darwin && arm64 && swiftsetterprobe

package swiftclosure

import (
	"errors"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

var setterPrepCallback uintptr

func setterPrepTrampoline()

func setterPrepEnter(box, frame uintptr) { dispatchEscaping(box, int64(frame)) }

// This probe borrows the integer registry's private argument as a frame address.
// It adds no production setter entry or generated calling support.
func TestSetterPreparation(t *testing.T) {
	mode := os.Getenv("SWIFTGO_SETTER_MODE")
	if mode == "" {
		mode = "fixed"
	}
	if mode != "fixed" && mode != "null" && mode != "wrong-state" {
		t.Fatal("unknown setter mode", mode)
	}
	path := os.Getenv("SWIFTGO_SETTER_LIBRARY")
	if path == "" {
		t.Fatal("SWIFTGO_SETTER_LIBRARY must name the matched fixture dylib")
	}
	h, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	symbol := func(name string) uintptr {
		t.Helper()
		p, err := dl.Dlsym(h, name)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	installA := symbol("$s10setterprep8installAyyySScF")
	installB := symbol("$s10setterprep8installByyySScF")
	writeA := symbol("$s10setterprep6writeAyySSF")
	writeB := symbol("$s10setterprep6writeByySSF")
	clearA := symbol("$s10setterprep6clearAyyF")
	clearB := symbol("$s10setterprep6clearByyF")
	null := symbol("$s10setterprep11installNullyyF")
	invoke := func(t *testing.T, fn uintptr, args ...swiftcall.Arg) {
		t.Helper()
		if _, err := swiftcall.Invoke(fn, 0, 0, args); err != nil {
			t.Fatal(err)
		}
	}
	setterPrepCallback = purego.NewCallback(setterPrepEnter)
	live, destroyed := EscapingContextsLive(), EscapingDestroyed()
	var a, b string
	installed := false
	copies, writes, releases := 0, 0, 0
	lend := func(store func(string)) *Escaping {
		t.Helper()
		e, err := LendEscapingIntArgFunc(func(frame int) int {
			if !installed {
				panic("setter entered before installation returned")
			}
			// Borrow while Swift's call is active. GoString copies the bytes;
			// neither this value nor its Object word may escape or be released.
			s := *(*swiftstring.String)(unsafe.Pointer(uintptr(frame)))
			value, err := s.GoString()
			if err != nil {
				panic(err)
			}
			copies++
			store(value)
			return 0 // ignored: the actual Swift closure returns Void
		})
		if err != nil {
			t.Fatal(err)
		}
		e.tramp = reflect.ValueOf(setterPrepTrampoline).Pointer()
		return e
	}
	ea := lend(func(value string) {
		if mode == "wrong-state" {
			b = value
		} else {
			a = value
		}
	})
	eb := lend(func(value string) { b = value })
	defer ea.Close()
	defer eb.Close()
	invoke(t, installA, swiftcall.Int(ea.Function()), swiftcall.Int(ea.Context()))
	invoke(t, installB, swiftcall.Int(eb.Function()), swiftcall.Int(eb.Context()))
	defer invoke(t, clearA)
	defer invoke(t, clearB)
	if copies != 0 {
		t.Fatal("installation invoked setter")
	}
	installed = true
	if mode == "null" {
		invoke(t, null)
	}
	write := func(t *testing.T, fn uintptr, value string) {
		t.Helper()
		s, err := swiftstring.FromUTF8(value)
		if err != nil {
			t.Fatal(err)
		}
		invoke(t, fn, swiftcall.Int(uintptr(s.CountAndFlags)), swiftcall.Int(s.Object))
		writes++
		// The caller owns this input. Release only after the borrowed call ends.
		if err := s.Release(); err != nil {
			t.Fatal(err)
		}
		releases++
		runtime.GC()
	}
	check := func(t *testing.T, wantA, wantB string) {
		t.Helper()
		if mode == "null" {
			wantA, wantB = "", ""
		}
		if a != wantA || b != wantB {
			t.Errorf("setter state mismatch: A=%q B=%q want A=%q B=%q", a, b, wantA, wantB)
		}
	}
	previousB := ""
	for _, tc := range []struct{ name, value string }{
		{"empty", ""}, {"ascii", "first write"}, {"unicode", "héllø世界"},
		{"nul", "a\x00b"}, {"heap", strings.Repeat("owned-🌍", 256)},
		{"second", "changed after installation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write(t, writeA, tc.value)
			check(t, tc.value, previousB)
			write(t, writeB, "B:"+tc.value)
			check(t, tc.value, "B:"+tc.value)
		})
		previousB = "B:" + tc.value
	}
	beforeA, beforeB, beforeCopies := a, b, copies
	ea.Close()
	if mode != "null" && ea.Destroyed() {
		t.Fatal("Close destroyed a Swift-owned setter context")
	}
	write(t, writeA, "revoked must not mutate")
	if a != beforeA || b != beforeB || copies != beforeCopies {
		t.Error("revoked Void setter mutated user state")
	}
	if mode != "null" && !errors.Is(ea.Err(), ErrRevoked) {
		t.Error("missing revoked setter error", ea.Err())
	}
	write(t, writeB, "B remains live")
	if mode != "null" && (a != beforeA || b != "B remains live") {
		t.Error("independent B context did not survive A revocation")
	}
	if mode != "null" && eb.Err() != nil {
		t.Error("setter conversion failed", eb.Err())
	}
	invoke(t, clearA)
	invoke(t, clearB)
	eb.Close()
	if EscapingContextsLive() != live || EscapingDestroyed()-destroyed != 2 {
		t.Error("setter context cleanup mismatch")
	}
	wantCopies := 13
	if mode == "null" {
		wantCopies = 0
	}
	if copies != wantCopies || writes != 14 || releases != 14 {
		t.Errorf("setter work mismatch: copies=%d writes=%d releases=%d", copies, writes, releases)
	}
	t.Logf("setter work: mode=%s copies=%d writes=%d releases=%d contexts_destroyed=%d", mode, copies, writes, releases, EscapingDestroyed()-destroyed)
}
