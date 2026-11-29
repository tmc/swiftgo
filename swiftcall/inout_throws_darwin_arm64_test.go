//go:build darwin && arm64

package swiftcall

import (
	"runtime"
	"testing"
	"unsafe"
)

// This file is B4's gate at the carrier level: the two facts the generated
// bindings rest on, established where they can be established rather than
// inferred from a binding that happened to return the right number.
//
// The generated side is gated by the differential against Swift, which is the
// stronger comparison for anything Swift can print. What it cannot reach is
// here: the non-trivial inout, whose pointee the generator refuses because a
// caller cannot lay one out, and the plan-level rules that decide whether a
// plan is executed at all.

// b4Meta is the type metadata of a nominal type in the fixture.
func b4Meta(t *testing.T, symbol string) uintptr {
	t.Helper()
	var none [7]uintptr
	r1, _, _, _, err := Call(getSymbol(t, libPath, symbol), 0, &none, 0)
	if err != nil {
		t.Fatalf("metadata accessor %s: %v", symbol, err)
	}
	return r1
}

// TestB4NonTrivialInOutDestroysTheOldValueExactlyOnce is the non-trivial half
// of B4's inout matrix.
//
// A trivial inout cannot witness the fact this is about. incrementScalarInout
// writes a word over a word and there is nothing to destroy, so a caller that
// got the ownership wrong would still read back 42. NonTrivialValue holds a
// DestroyTracker class reference, so assigning a whole new value through the
// inout address must release the old tracker: the fixture's destroy counter
// moves by exactly one per call, and both neighbouring counts are wrong.
//
// The storage is Swift's own — makeNonTrivialValue writes it through x8 — and
// stays this frame's for the duration, pinned, because the callee writes
// through the address it is handed and Go's collector must not move it under
// the write.
func TestB4NonTrivialInOutDestroysTheOldValueExactlyOnce(t *testing.T) {
	makeSym := getSymbol(t, libPath, "$s12swiftfixture19makeNonTrivialValueyAA0cdE0VSiF")
	countSym := getSymbol(t, libPath, "$s12swiftfixture15getDestroyCountSiyF")
	inoutSym := getSymbol(t, libPath, "$s12swiftfixture25swiftinoutxReplaceTracker_3valyAA15NonTrivialValueVz_SitF")

	// Two words: the tracker reference and the Int.
	buf := make([]byte, 16)
	ptr := uintptr(unsafe.Pointer(&buf[0]))
	initArgs := [7]uintptr{7}
	if _, _, _, _, err := CallIndirect(makeSym, 0, ptr, &initArgs, 1); err != nil {
		t.Fatalf("makeNonTrivialValue: %v", err)
	}
	if got := *(*int)(unsafe.Pointer(&buf[8])); got != 7 {
		t.Fatalf("makeNonTrivialValue(7) laid out val = %d, want 7", got)
	}

	var none [7]uintptr
	destroys := func() int {
		r1, _, _, _, err := Call(countSym, 0, &none, 0)
		if err != nil {
			t.Fatalf("getDestroyCount: %v", err)
		}
		return int(r1)
	}

	const calls = 8
	before := destroys()
	var pinner runtime.Pinner
	pinner.Pin(&buf[0])
	for i := 0; i < calls; i++ {
		args := [7]uintptr{ptr, uintptr(100 + i)}
		if _, _, _, _, err := Call(inoutSym, 0, &args, 2); err != nil {
			pinner.Unpin()
			t.Fatalf("swiftinoutxReplaceTracker: %v", err)
		}
		if got := *(*int)(unsafe.Pointer(&buf[8])); got != 100+i {
			pinner.Unpin()
			t.Fatalf("call %d wrote val = %d, want %d", i, got, 100+i)
		}
	}
	pinner.Unpin()
	if after := destroys(); after-before != calls {
		t.Errorf("%d assignments through an inout address destroyed %d old values, want %d",
			calls, after-before, calls)
	}

	// The value the loop left behind is this frame's to destroy, and
	// destroying it is what keeps the count above about the writebacks
	// rather than about the leak.
	meta := b4Meta(t, "$s12swiftfixture15NonTrivialValueVMa")
	vwt := *(*uintptr)(rawPointer(meta - 8))
	destroyFn := *(*uintptr)(rawPointer(vwt + 8))
	last := destroys()
	destroyArgs := [7]uintptr{ptr}
	if _, _, _, _, err := Call(destroyFn, 0, &destroyArgs, 1); err != nil {
		t.Fatalf("value witness destroy: %v", err)
	}
	if after := destroys(); after-last != 1 {
		t.Errorf("destroying the final value ran %d deinits, want 1", after-last)
	}
}

// TestB4PlanThrowsGatesTheErrorRegister requires the error register to be
// reported for a plan that declares a throw and withheld for one that does
// not.
//
// The trampoline zeroes x21 before every call and reads it back after every
// call, so both plans below carry the same register through the same code. The
// difference is whether Plan.Execute says the value means anything, and that
// is a fact about the callee's convention rather than about the carrier.
func TestB4PlanThrowsGatesTheErrorRegister(t *testing.T) {
	sym := getSymbol(t, libPath, "$s12swiftfixture17swifterrorxNativeyS2iKF")
	base := Plan{
		Symbol: "$s12swiftfixture17swifterrorxNativeyS2iKF",
		Args:   []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}
	declared := base
	declared.Throws = true

	thrown, err := declared.Execute(sym, 0, 0, []Arg{Int(5)})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if thrown.Err == 0 {
		t.Fatal("a throwing plan reported no error for a call that threw")
	}
	release(t, thrown.Err)

	silent, err := base.Execute(sym, 0, 0, []Arg{Int(5)})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if silent.Err != 0 {
		t.Errorf("a plan that declares no throw reported Err = %#x", silent.Err)
	}
	// The box is still the caller's whatever the plan said; the register is
	// simply not reported. Releasing it through the throwing plan's reading
	// of the same call keeps this test from leaking one per run.
	again, err := declared.Execute(sym, 0, 0, []Arg{Int(5)})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	release(t, again.Err)

	ok, err := declared.Execute(sym, 0, 0, []Arg{Int(0)})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if ok.Err != 0 {
		t.Errorf("a call that did not throw reported Err = %#x", ok.Err)
	}
	if ok.R1 != 0 {
		t.Errorf("swifterrorxNative(0) = %d, want 0", ok.R1)
	}
}

// release drops one reference on an error box, so that the tests above do not
// leak one per row. It is the same swift_errorRelease the generated bindings
// call.
func release(t *testing.T, box uintptr) {
	t.Helper()
	if box == 0 {
		return
	}
	fn := getSymbol(t, libPath, "swift_errorRelease")
	args := [7]uintptr{box}
	if _, _, _, _, err := Call(fn, 0, &args, 1); err != nil {
		t.Fatalf("swift_errorRelease: %v", err)
	}
}

// TestB4InOutPlanRules requires the placements the inout marker admits to be
// exactly the measured ones.
//
// Each row is a shape no fixture answered. Refusing them is not caution: an
// address in the float file, an address split over two registers and an
// address spilled to the stack are three different calls, and executing any of
// them would be guessing which one the callee makes.
func TestB4InOutPlanRules(t *testing.T) {
	arg := func(f func(*ArgSpec)) Plan {
		a := ArgSpec{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, InOut: true}
		f(&a)
		return Plan{Symbol: "s", Args: []ArgSpec{a}, Result: ResultSpec{Kind: ResultNone}}
	}
	for _, tc := range []struct {
		name string
		plan Plan
		want bool // want an error
	}{
		{"one whole word in an argument register", arg(func(*ArgSpec) {}), false},
		{"one whole word spilled to the stack", arg(func(a *ArgSpec) { a.Reg, a.Stack = -1, 0 }), false},
		{"the float file", arg(func(a *ArgSpec) { a.Kind = KindFloat }), true},
		{"a sub-word address", arg(func(a *ArgSpec) { a.Width = 4 }), true},
		{"two registers", arg(func(a *ArgSpec) { a.Count = 2 }), true},
		{"misaligned stack spill", arg(func(a *ArgSpec) { a.Reg, a.Stack, a.StackByte = -1, 0, 4 }), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.plan.Validate()
			if (err != nil) != tc.want {
				t.Errorf("Validate = %v, want an error = %v", err, tc.want)
			}
		})
	}

	// A nil address is refused at execution rather than at validation: the
	// plan is the placement and the value is the caller's.
	p := arg(func(*ArgSpec) {})
	p.Symbol = "$s12swiftfixture20incrementScalarInoutyySizF"
	sym := getSymbol(t, libPath, p.Symbol)
	if _, err := p.Execute(sym, 0, 0, []Arg{Int(0)}); err == nil {
		t.Error("Execute accepted a nil inout address")
	}

	// And the same plan with real storage makes the call.
	v := uintptr(41)
	var pinner runtime.Pinner
	pinner.Pin(&v)
	_, err := p.Execute(sym, 0, 0, []Arg{Int(uintptr(unsafe.Pointer(&v)))})
	pinner.Unpin()
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if v != 42 {
		t.Errorf("incrementScalarInout(&41) left %d, want 42", v)
	}
}
