//go:build darwin && arm64

package swiftobjc

import (
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"weak"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
)

var (
	sixArgsOnce sync.Once
	sixArgsLib  string
	sixArgsErr  error
)

func loadSixArgsFixture(t *testing.T) {
	t.Helper()
	sixArgsOnce.Do(func() {
		dir, err := fixture.BuildAs("swiftobjcsixargs", filepath.Join("testdata", "sixargs.swift"))
		if err != nil {
			sixArgsErr = err
			return
		}
		lib := filepath.Join(dir, "libswiftobjcsixargs.dylib")
		if _, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL); err != nil {
			sixArgsErr = err
			return
		}
		sixArgsLib = lib
	})
	if sixArgsErr != nil {
		fixture.SkipOrFail(t, "sixargs fixture unavailable: %v", sixArgsErr)
	}
	if sixArgsLib == "" {
		fixture.SkipOrFail(t, "sixargs fixture not built")
	}
}

// TestPlanSendSixArgs verifies Plan.Send delivers all six explicit arguments
// in x2..x7 (including the 6th argument in x7) to objc_msgSend.
func TestPlanSendSixArgs(t *testing.T) {
	loadSixArgsFixture(t)

	cls, err := Class("SwiftObjCSixArgs")
	if err != nil {
		t.Fatalf("Class(SwiftObjCSixArgs): %v", err)
	}
	allocPlan := Plan{Class: "SwiftObjCSixArgs", Selector: "alloc", Args: 0, Result: true}
	initPlan := Plan{Class: "SwiftObjCSixArgs", Selector: "init", Args: 0, Result: true}

	raw, err := allocPlan.Send(cls)
	if err != nil || raw == 0 {
		t.Fatalf("alloc: raw=%#x err=%v", raw, err)
	}
	obj, err := initPlan.Send(raw)
	if err != nil || obj == 0 {
		t.Fatalf("init: obj=%#x err=%v", obj, err)
	}
	defer func() {
		if err := Release(obj); err != nil {
			t.Errorf("Release: %v", err)
		}
	}()
	ref, err := Retain(obj)
	if err != nil || ref != obj {
		t.Fatalf("Retain(%#x) = (%#x, %v), want the same object", obj, ref, err)
	}
	if err := Release(ref); err != nil {
		t.Fatalf("Release retained reference: %v", err)
	}

	selSum6, err := SelectorName("sum6", []string{"", "b", "c", "d", "e", "f"})
	if err != nil {
		t.Fatalf("SelectorName(sum6): %v", err)
	}
	sumPlan := Plan{Class: "SwiftObjCSixArgs", Selector: selSum6, Args: 6, Result: true}
	got, err := sumPlan.Send(obj, 1, 2, 4, 8, 16, 1000)
	if err != nil {
		t.Fatalf("Plan.Send(sum6): %v", err)
	}
	const want = uintptr(1 + 2 + 4 + 8 + 16 + 1000)
	if got != want {
		t.Fatalf("sum6(1,2,4,8,16,1000) = %d, want %d", got, want)
	}

	selArg6, err := SelectorName("arg6Only", []string{"", "b", "c", "d", "e", "f"})
	if err != nil {
		t.Fatalf("SelectorName(arg6Only): %v", err)
	}
	arg6Plan := Plan{Class: "SwiftObjCSixArgs", Selector: selArg6, Args: 6, Result: true}
	gotArg6, err := arg6Plan.Send(obj, 11, 22, 33, 44, 55, 0x12345678)
	if err != nil {
		t.Fatalf("Plan.Send(arg6Only): %v", err)
	}
	if gotArg6 != 0x12345678 {
		t.Fatalf("arg6Only(..., 0x12345678) = %#x, want 0x12345678", gotArg6)
	}
}

// TestDelegateCloseClearsImpls verifies Delegate.Close releases references to
// its Go implementation closures even while the closed *Delegate remains live.
func TestDelegateCloseClearsImpls(t *testing.T) {
	type bigPayload struct{ data [1 << 20]byte }
	makeDelegate := func() (*Delegate, weak.Pointer[bigPayload]) {
		p := new(bigPayload)
		wp := weak.Make(p)
		plan := DelegatePlan{
			Class: "SwiftObjCCloseClearsImplsDelegate",
			Methods: []Method{
				{Selector: "ping", Args: 0, Result: true},
			},
		}
		d, err := plan.Realize(map[string]Impl{
			"ping": func(args []uintptr) uintptr {
				return uintptr(p.data[0])
			},
		})
		if err != nil {
			t.Fatalf("Realize: %v", err)
		}
		return d, wp
	}

	d, wp := makeDelegate()
	if err := d.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	for range 8 {
		runtime.GC()
	}
	if wp.Value() != nil {
		t.Fatal("Delegate.Close retained d.impls; captured payload was not collected while closed *Delegate is reachable")
	}
	runtime.KeepAlive(d)
}

// TestNilIntBlockMethodsSafe verifies all methods on a nil *IntBlock are safe.
func TestNilIntBlockMethodsSafe(t *testing.T) {
	var b *IntBlock
	b.Close()
	if ptr := b.Pointer(); ptr != 0 {
		t.Fatalf("(*IntBlock)(nil).Pointer() = %#x, want 0", ptr)
	}
	if w, ok := b.RetainWord(); w != 0 || ok {
		t.Fatalf("(*IntBlock)(nil).RetainWord() = (%d, %v), want (0, false)", w, ok)
	}
	if f, ok := b.Flags(); f != 0 || ok {
		t.Fatalf("(*IntBlock)(nil).Flags() = (%#x, %v), want (0, false)", f, ok)
	}
	if err := b.Err(); err != nil {
		t.Fatalf("(*IntBlock)(nil).Err() = %v, want nil", err)
	}
	if b.Disposed() {
		t.Fatal("(*IntBlock)(nil).Disposed() = true, want false")
	}
}
