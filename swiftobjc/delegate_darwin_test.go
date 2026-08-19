//go:build darwin && arm64

package swiftobjc

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// t2axCallObjCSymbol is the Swift entry taking `any T2axObjC` and returning Int.
const t2axCallObjCSymbol = "$s12swiftfixture12t2axCallObjCySiAA04T2axD1C_pF"

// delegateCode is what the Go implementation returns. It is not a round number,
// so a zero, a stray small integer, or a forwarded selector's answer cannot be
// mistaken for it.
const delegateCode = 424242

// openFixture loads the fixture image, skipping if it was not built.
func openFixture(t *testing.T) uintptr {
	t.Helper()
	if libPath == "" {
		t.Skipf("fixture unavailable: %v", fixtureErr)
	}
	h, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen: %v", err)
	}
	return h
}

// TestMethodEncodingAgainstCompiler is the tooth for [Method.Encoding].
//
// The roadmap's D2 row names "register the wrong method encoding" as a control.
// It cannot fail as stated: an ordinary objc_msgSend never consults the
// encoding, and a class built with "v@:" for a method returning Int returns the
// right Int anyway. That was measured, not assumed -- see
// TestD2b3WrongEncodingIsDetectable in d2b3probe_darwin_test.go.
//
// So the encoding is gated where it IS observable, against an oracle this
// package did not produce: the string the SWIFT COMPILER registered for its own
// @objc methods, read out of the class's method list. A derivation that gets the
// type letter, the frame size, or any offset wrong disagrees with it. Comparing
// the derivation against itself, or against a constant written next to it, would
// be the defect this test exists to avoid.
func TestMethodEncodingAgainstCompiler(t *testing.T) {
	openFixture(t)

	cases := []struct {
		class  string
		method Method
	}{
		{"ObjCBox", Method{Selector: "objcPing:", Args: 1, Result: true}},
		{"D2bxObjCBox", Method{Selector: "d2bxAddTo:by:", Args: 2, Result: true}},
	}
	for _, c := range cases {
		t.Run(c.method.Selector, func(t *testing.T) {
			cls, err := Class(SwiftClassName("swiftfixture", c.class))
			if err != nil {
				t.Fatalf("Class: %v", err)
			}
			sel, err := Selector(c.method.Selector)
			if err != nil {
				t.Fatal(err)
			}
			want, err := MethodEncoding(cls, sel)
			if err != nil {
				t.Fatalf("compiler encoding: %v", err)
			}
			// Control, asserted first. An empty or degenerate oracle
			// would make the comparison below pass for the wrong
			// reason, and MethodEncoding answers "" rather than an
			// error for a method whose encoding the runtime lost.
			if len(want) < 4 || !strings.Contains(want, "@0:8") {
				t.Fatalf("the compiler's encoding for %s is %q, which is not a "+
					"frame encoding; this test has no oracle", c.method.Selector, want)
			}
			got, err := c.method.Encoding()
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("Encoding() = %q, the compiler registered %q", got, want)
			}
		})
	}
}

// TestRealizedClassCarriesTheDerivedEncoding closes the other half: the
// derivation may be right and the class still be built with something else.
// This reads the encoding back out of the class Go registered.
func TestRealizedClassCarriesTheDerivedEncoding(t *testing.T) {
	openFixture(t)

	m := Method{Selector: "t2axObjCCode", Args: 0, Result: true}
	plan := DelegatePlan{
		Class:    "GoDelegate_encoding",
		Protocol: ObjCProtocolName("swiftfixture", "T2axObjC"),
		Methods:  []Method{m},
	}
	d, err := plan.Realize(map[string]Impl{
		m.Selector: func([]uintptr) uintptr { return delegateCode },
	})
	if err != nil {
		t.Fatalf("Realize: %v", err)
	}
	defer d.Close()

	cls, err := d.Class()
	if err != nil {
		t.Fatal(err)
	}
	sel, err := Selector(m.Selector)
	if err != nil {
		t.Fatal(err)
	}
	got, err := MethodEncoding(cls, sel)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	want, err := m.Encoding()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("the realized class carries encoding %q, the plan derived %q", got, want)
	}
}

// TestObjCProtocolNameResolves gates the protocol-name derivation against the
// runtime's own name table, which interned the name when the image loaded.
//
// The negative half is what makes it a gate. objc_getProtocol answers nil for a
// name nothing registered, so a derivation that produced anything at all would
// pass a test that only asserted the positive.
func TestObjCProtocolNameResolves(t *testing.T) {
	openFixture(t)

	name := ObjCProtocolName("swiftfixture", "T2axObjC")
	if _, err := Protocol(name); err != nil {
		t.Fatalf("Protocol(%q): %v", name, err)
	}

	// The class spelling of the same protocol, and the protocol spelling
	// without its terminating underscore. Both are one character from the
	// right answer and neither is registered.
	for _, wrong := range []string{
		SwiftClassName("swiftfixture", "T2axObjC"),
		strings.TrimSuffix(name, "_"),
	} {
		if wrong == name {
			t.Fatalf("the negative case %q is the positive one; it proves nothing", wrong)
		}
		if _, err := Protocol(wrong); err == nil {
			t.Errorf("Protocol(%q) resolved; the runtime answers to a name this "+
				"derivation did not have to get right", wrong)
		}
	}
}

// TestSwiftCallsAGoRealizedDelegate is the end-to-end. Swift's
// t2axCallObjC(_ v: any T2axObjC) receives an object Go built and returns what
// the Go implementation answered.
//
// The value is chosen by this test and computed by nothing here: Swift's
// compiled body is the only thing that can carry it back, so the number
// arriving is evidence that Swift reached the method rather than that Go
// agreed with itself.
func TestSwiftCallsAGoRealizedDelegate(t *testing.T) {
	h := openFixture(t)

	m := Method{Selector: "t2axObjCCode", Args: 0, Result: true}
	plan := DelegatePlan{
		Class:    "GoDelegate_call",
		Protocol: ObjCProtocolName("swiftfixture", "T2axObjC"),
		Methods:  []Method{m},
	}
	called := 0
	d, err := plan.Realize(map[string]Impl{
		m.Selector: func([]uintptr) uintptr { called++; return delegateCode },
	})
	if err != nil {
		t.Fatalf("Realize: %v", err)
	}
	defer d.Close()

	obj, err := d.Pointer()
	if err != nil {
		t.Fatal(err)
	}
	sym, err := dl.Dlsym(h, t2axCallObjCSymbol)
	if err != nil {
		t.Fatalf("dlsym %s: %v", t2axCallObjCSymbol, err)
	}
	args := [7]uintptr{obj}
	got, _, _, _, err := swiftcall.Call(sym, 0, &args, 0)
	if err != nil {
		t.Fatalf("t2axCallObjC: %v", err)
	}
	if called != 1 {
		t.Errorf("the Go implementation ran %d times, want 1; a value that came "+
			"back without it running is not this method's", called)
	}
	if int(got) != delegateCode {
		t.Errorf("t2axCallObjC returned %d, want %d", int(got), delegateCode)
	}
}

// TestRealizeRefusesAMissingImplementation is the control for the whole file.
// The runtime answers an unimplemented selector with its forwarding
// trampoline, which is a real address and returns a plausible value, so a plan
// that is short an implementation must be refused before the class is built
// rather than discovered when a message comes back wrong.
func TestRealizeRefusesAMissingImplementation(t *testing.T) {
	plan := DelegatePlan{
		Class:   "GoDelegate_missing",
		Methods: []Method{{Selector: "t2axObjCCode", Result: true}},
	}
	if _, err := plan.Realize(map[string]Impl{"other": func([]uintptr) uintptr { return 0 }}); err == nil {
		t.Fatal("Realize accepted a plan with no implementation for its method")
	}
}

// TestEncodingRefusesAnArityDisagreement pins the check that a selector's colon
// count and the method's argument count must agree. Without it the derivation
// would write an encoding for a frame the runtime will not pass.
func TestEncodingRefusesAnArityDisagreement(t *testing.T) {
	if _, err := (Method{Selector: "add:to:", Args: 1, Result: true}).Encoding(); err == nil {
		t.Fatal("Encoding accepted a two-colon selector declaring one argument")
	}
	if _, err := (Method{Selector: "ping", Args: 0, Result: true}).Encoding(); err != nil {
		t.Fatalf("Encoding refused a well-formed nullary method: %v", err)
	}
}

// TestTwoDelegatesOfOnePlanAnswerSeparately is the tooth for the instance
// table.
//
// A class name may be registered once per process, so the second Realize of a
// plan reuses the class the first one built -- and with it the callbacks
// installed then. An implementation captured in the callback would make the
// second delegate answer with the FIRST one's function, silently and with a
// plausible number. Two delegates of one plan returning different values is
// what tells them apart; one delegate cannot.
func TestTwoDelegatesOfOnePlanAnswerSeparately(t *testing.T) {
	h := openFixture(t)

	m := Method{Selector: "t2axObjCCode", Args: 0, Result: true}
	plan := DelegatePlan{
		Class:    "GoDelegate_two",
		Protocol: ObjCProtocolName("swiftfixture", "T2axObjC"),
		Methods:  []Method{m},
	}
	sym, err := dl.Dlsym(h, t2axCallObjCSymbol)
	if err != nil {
		t.Fatalf("dlsym %s: %v", t2axCallObjCSymbol, err)
	}

	call := func(d *Delegate) int {
		t.Helper()
		obj, err := d.Pointer()
		if err != nil {
			t.Fatal(err)
		}
		args := [7]uintptr{obj}
		got, _, _, _, err := swiftcall.Call(sym, 0, &args, 0)
		if err != nil {
			t.Fatalf("t2axCallObjC: %v", err)
		}
		return int(got)
	}

	want := []int{delegateCode, delegateCode + 1}
	var ds []*Delegate
	for _, v := range want {
		v := v
		d, err := plan.Realize(map[string]Impl{
			m.Selector: func([]uintptr) uintptr { return uintptr(v) },
		})
		if err != nil {
			t.Fatalf("Realize: %v", err)
		}
		defer d.Close()
		ds = append(ds, d)
	}
	// Control: two delegates of one plan must be two objects. If they
	// were the same object the answers below would agree for a reason
	// that has nothing to do with the dispatch under test.
	p0, _ := ds[0].Pointer()
	p1, _ := ds[1].Pointer()
	if p0 == p1 {
		t.Fatalf("both delegates are object %#x; this test has nothing to compare", p0)
	}
	for i, d := range ds {
		if got := call(d); got != want[i] {
			t.Errorf("delegate %d answered %d, want %d; the class is shared and the "+
				"implementation was not selected by receiver", i, got, want[i])
		}
	}
}

// TestClosedDelegateAnswersZero pins what happens when a callee holds the
// object past Close. The instance is gone from the table, and an invocation
// that arrives afterwards runs no Go func rather than dereferencing one.
//
// The callee is modelled by an explicit retain, which is not decoration: Close
// gives up this package's one reference, and without another the object is
// deallocated and the message below is a use after free rather than a
// revocation. That was measured -- the first version of this test, without the
// retain, faulted.
func TestClosedDelegateAnswersZero(t *testing.T) {
	h := openFixture(t)

	m := Method{Selector: "t2axObjCCode", Args: 0, Result: true}
	plan := DelegatePlan{Class: "GoDelegate_closed", Methods: []Method{m}}
	d, err := plan.Realize(map[string]Impl{
		m.Selector: func([]uintptr) uintptr { return delegateCode },
	})
	if err != nil {
		t.Fatalf("Realize: %v", err)
	}
	obj, err := d.Pointer()
	if err != nil {
		t.Fatal(err)
	}
	sym, err := dl.Dlsym(h, t2axCallObjCSymbol)
	if err != nil {
		t.Fatal(err)
	}
	args := [7]uintptr{obj}
	got, _, _, _, err := swiftcall.Call(sym, 0, &args, 0)
	if err != nil {
		t.Fatalf("t2axCallObjC before Close: %v", err)
	}
	// Control: the live call must answer, or the post-Close zero below
	// proves nothing about Close.
	if int(got) != delegateCode {
		t.Fatalf("before Close the delegate answered %d, want %d", int(got), delegateCode)
	}
	retain, err := Selector("retain")
	if err != nil {
		t.Fatal(err)
	}
	regs := [7]uintptr{obj, retain}
	if _, _, _, _, err := swiftcall.Call(msgSendFn, 0, &regs, 0); err != nil {
		t.Fatalf("retain: %v", err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	args = [7]uintptr{obj}
	got, _, _, _, err = swiftcall.Call(sym, 0, &args, 0)
	if err != nil {
		t.Fatalf("t2axCallObjC after Close: %v", err)
	}
	if int(got) != 0 {
		t.Errorf("after Close the delegate answered %d, want 0", int(got))
	}
}
