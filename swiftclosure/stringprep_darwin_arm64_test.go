//go:build darwin && arm64 && swiftstringprobe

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

// This private experiment adapts the integer registry's argument as a native
// frame address. It is not a production String API or generator admission.
var stringPrepCallback uintptr

func stringPrepTrampoline()

func stringPrepEnter(box, frame uintptr) {
	out := (*swiftstring.String)(unsafe.Pointer(frame))
	// Construct a valid fallback before dispatch: Close/panic must never return
	// arbitrary zero bits as a Swift String. The inline empty value owns no heap.
	empty, err := swiftstring.FromUTF8("")
	if err != nil {
		panic(err)
	}
	*out = empty
	dispatchEscaping(box, int64(frame))
}

func TestStringPreparation(t *testing.T) {
	mode := os.Getenv("SWIFTGO_STRING_MODE")
	if mode == "" {
		mode = "fixed"
	}
	if mode != "fixed" && mode != "null" && mode != "alternate" && mode != "omit-release" {
		t.Fatal("unknown mode", mode)
	}
	witness := stringOwnerProbe(t)
	calibrateStringOwner(t, witness)
	path := os.Getenv("SWIFTGO_STRING_LIBRARY")
	if path == "" {
		t.Fatal("SWIFTGO_STRING_LIBRARY must name the matched fixture dylib")
	}
	h, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	sym := func(name string) uintptr {
		t.Helper()
		p, err := dl.Dlsym(h, name)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	installA, installB := sym("$s10stringprep8installAyySSycF"), sym("$s10stringprep8installByySSycF")
	readA, readB := sym("$s10stringprep5readASSyF"), sym("$s10stringprep5readBSSyF")
	clearA, clearB := sym("$s10stringprep6clearAyyF"), sym("$s10stringprep6clearByyF")
	invoke := func(fn uintptr, args ...swiftcall.Arg) swiftcall.Result {
		t.Helper()
		r, err := swiftcall.Invoke(fn, 0, 0, args)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	stringPrepCallback = purego.NewCallback(stringPrepEnter)
	startContexts, startDestroyed := EscapingContextsLive(), EscapingDestroyed()
	calls, installed, reads, releases := 0, false, 0, 0
	lend := func(fn func() string) *Escaping {
		t.Helper()
		e, err := LendEscapingIntArgFunc(func(frame int) int {
			if !installed {
				panic("invoked before installation returned")
			}
			calls++
			value, err := swiftstring.FromUTF8(fn())
			if err != nil {
				panic(err)
			}
			*(*swiftstring.String)(unsafe.Pointer(uintptr(frame))) = value // transfer +1
			return 0
		})
		if err != nil {
			t.Fatal(err)
		}
		e.tramp = reflect.ValueOf(stringPrepTrampoline).Pointer()
		return e
	}
	a, b := "initial A", "initial B"
	ea := lend(func() string {
		if mode == "alternate" {
			return "alternate:" + a
		}
		return a
	})
	eb := lend(func() string { return b })
	invoke(installA, swiftcall.Int(ea.Function()), swiftcall.Int(ea.Context()))
	invoke(installB, swiftcall.Int(eb.Function()), swiftcall.Int(eb.Context()))
	if calls != 0 {
		t.Fatal("install invoked callback")
	}
	installed = true
	result := func(fn uintptr) swiftstring.String {
		t.Helper()
		r := invoke(fn)
		return swiftstring.String{CountAndFlags: uint64(r.R1), Object: r.R2}
	}
	release := func(s swiftstring.String) {
		t.Helper()
		if err := s.Release(); err != nil {
			t.Fatal(err)
		}
		releases++
	}
	check := func(s swiftstring.String, want string) {
		t.Helper()
		got, err := s.GoString()
		if err != nil {
			t.Fatal(err)
		}
		reads++
		if got != want {
			t.Errorf("semantic mismatch: got %q want %q", got, want)
		}
	}
	for _, value := range []string{"", "ascii", "héllø世界", "a\x00b", strings.Repeat("heap-🌍", 128), "changed after install"} {
		a = value
		b = "B:" + value
		runtime.GC()
		sa, sb := result(readA), result(readB)
		check(sa, a)
		check(sb, b)
		release(sa)
		release(sb)
	}
	// Observe actual returned storage independently of the closure contexts.
	// watchString borrows each live value; calibration proved its temporaries
	// and weak registry do not keep the native owner alive after final release.
	a = strings.Repeat("owner A-🌍", 128)
	b = strings.Repeat("owner B-世界", 128)
	first, second := result(readA), result(readB)
	check(first, a)
	check(second, b)
	firstID := witness.record(t, &first, 2)
	secondID := witness.record(t, &second, 3)
	if firstID == secondID {
		t.Fatal("HOLD: distinct callback results unexpectedly share an owner")
	}
	if !witness.live(t, 2) || !witness.live(t, 3) {
		t.Fatal("HOLD: callback result owner not live")
	}
	if mode != "omit-release" {
		release(first)
		first = swiftstring.String{}
	}
	firstStillLive := witness.live(t, 2)
	if firstStillLive {
		t.Error("ownership mismatch: A remains live at its required release boundary")
	}
	if !witness.live(t, 3) {
		t.Fatal("HOLD: releasing A destroyed independent B")
	}
	release(second)
	second = swiftstring.String{}
	if witness.live(t, 3) {
		t.Fatal("HOLD: B owner remains after release")
	}
	if mode == "omit-release" {
		if !firstStillLive || !witness.live(t, 2) {
			t.Fatal("HOLD: omitted release did not retain its owner")
		}
		release(first)
		first = swiftstring.String{}
	}
	if witness.live(t, 2) {
		t.Fatal("HOLD: A owner remains after final release or repair")
	}
	t.Logf("result owner work: distinct=2 A_at_boundary_live=%v B_after_A=live final=nil,nil", firstStillLive)

	// Swift still owns these contexts while revoked invocations are exercised.
	ea.Close()
	if ea.Destroyed() {
		t.Fatal("Close destroyed Swift-owned context")
	}
	sa := result(readA)
	check(sa, "")
	release(sa)
	if !errors.Is(ea.Err(), ErrRevoked) {
		t.Fatal("revocation error absent", ea.Err())
	}
	sb := result(readB)
	check(sb, b)
	release(sb)
	invoke(clearA)
	if !ea.Destroyed() {
		t.Error("ownership mismatch: final Swift clear did not destroy A")
	}
	invoke(clearB)
	eb.Close()
	ep := lend(func() string { panic("contained String probe panic") })
	invoke(installB, swiftcall.Int(ep.Function()), swiftcall.Int(ep.Context()))
	sp := result(readB)
	check(sp, "")
	release(sp)
	if ep.Err() == nil {
		t.Error("panic report absent")
	}
	ep.Close()
	if ep.Destroyed() {
		t.Fatal("panic context destroyed before Swift clear")
	}
	invoke(clearB)
	runtime.GC()
	if EscapingContextsLive() != startContexts || EscapingDestroyed()-startDestroyed != 3 {
		t.Errorf("ownership mismatch: context final counts live=%d destroyed=%d", EscapingContextsLive()-startContexts, EscapingDestroyed()-startDestroyed)
	}
	if reads != 17 || releases != 17 || calls != 16 {
		t.Errorf("work mismatch: reads=%d releases=%d callbacks=%d", reads, releases, calls)
	}
	t.Logf("String prep work: reads=%d releases=%d callbacks=%d contexts_destroyed=%d", reads, releases, calls, EscapingDestroyed()-startDestroyed)
}
