//go:build darwin && arm64

package swiftcall

import (
	"fmt"
	"runtime"
	"strconv"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
)

// The measurements in this file answer the question
// docs/specs/property-accessors-2026-08-07.md left open: it read the export
// table and called nothing. Everything here calls.
//
// The symbols are assembled from the mangling rule rather than pasted in, so a
// name that drifts from the compiler fails here as a Dlsym error rather than
// resolving something else. What the strings are is proved separately, against
// the compiler's export table, by swiftmangle.TestMangleAccessorAgainstCompiler.

// accSelfMode is how a getter receives self.
type accSelfMode string

const (
	// selfIndirect: the self register x20 holds the address of the value,
	// and no argument register is used.
	selfIndirect accSelfMode = "indirect in x20"
	// selfExploded: the value's words arrive in the ordinary argument
	// registers x0 onwards and x20 is not read. This is not "direct in the
	// self register", which is what this file first assumed and what the
	// disassembly refuted.
	selfExploded accSelfMode = "exploded into x0 onwards"
)

// accFieldWeights are the values written into a fixture struct's fields. Each
// is a distinct power of ten so that a getter reading the neighbouring field,
// or a self pointer off by a word, is a wrong number rather than a plausible
// one, and none of them can be confused with a pointer.
var accFieldWeights = [5]int{1, 20, 300, 4000, 50000}

var accFieldNames = [5]string{"a", "b", "c", "d", "e"}

// accAccessorSymbol assembles the mangled symbol for an Int-typed property's
// accessor on a fixture type.
//
// swiftcall cannot import swiftmangle -- swiftmangle depends on swiftruntime,
// which depends on this package -- so the rule is spelled out again here. It is
// scaffolding and not a second implementation: the claim that these are the
// strings the compiler exports is proved in swiftmangle by
// TestMangleAccessorAgainstCompiler, against the compiler's own export table.
// Here the proof is weaker and sufficient: a wrong string does not resolve.
func accAccessorSymbol(nominal, kind, name, accessor string) string {
	return "$s12swiftfixture" + lengthPrefix(nominal) + kind +
		lengthPrefix(name) + "Si" + "v" + accessor
}

const (
	accGet    = "g"
	accSet    = "s"
	accModify = "M"

	accStruct = "V"
	accClass  = "C"
)

func accSymbol(t *testing.T, nominal, kind, name, accessor string) uintptr {
	t.Helper()
	return getSymbol(t, libPath, accAccessorSymbol(nominal, kind, name, accessor))
}

// accStructValue returns storage holding one of the fixture's Int-field structs
// with accFieldWeights in its fields.
//
// A resilient type is built by calling its initializer through the indirect
// result buffer, so its layout is Swift's own and not this test's assumption.
// A frozen type is written directly, because a frozen struct is returned in the
// argument registers and swiftcall reads back only three of them; the claim
// that its fields are those words in order is then proved separately, out of
// Swift's own setters, by TestAccessorFrozenLayout.
//
// The returned slice is heap memory the caller must pin for the duration of any
// call that takes its address.
func accStructValue(t *testing.T, typeName, initSym string, fields int) []int {
	t.Helper()
	buf := make([]int, fields)
	if initSym == "" {
		copy(buf, accFieldWeights[:fields])
		return buf
	}

	metaSym := getSymbol(t, libPath, "$s12swiftfixture"+lengthPrefix(typeName)+"VMa")
	var empty [7]uintptr
	meta, _, _, _, err := Call(metaSym, 0, &empty, 0)
	if err != nil {
		t.Fatalf("%s metadata accessor: %v", typeName, err)
	}

	var args [7]uintptr
	for i := 0; i < fields; i++ {
		args[i] = uintptr(accFieldWeights[i])
	}
	var pinner runtime.Pinner
	pinner.Pin(&buf[0])
	_, _, _, _, err = CallIndirect(getSymbol(t, libPath, initSym), meta,
		uintptr(unsafe.Pointer(&buf[0])), &args, fields)
	pinner.Unpin()
	if err != nil {
		t.Fatalf("%s init: %v", typeName, err)
	}
	for i := 0; i < fields; i++ {
		if buf[i] != accFieldWeights[i] {
			t.Fatalf("%s after its initializer = %v, want %v; a resilient type must "+
				"return through the indirect result buffer",
				typeName, buf, accFieldWeights[:fields])
		}
	}
	return buf
}

// TestAccessorFrozenLayout proves out of Swift's own setters that a frozen
// struct of Int fields is those Ints in declaration order, which is what
// accStructValue assumes when it writes one directly.
//
// A setter's self is inout and so is an address whatever the getter's
// convention is, which is why this works where a getter would not: each setter
// writes at its own offset from that address, and the word it lands on is the
// field's position.
func TestAccessorFrozenLayout(t *testing.T) {
	for _, tt := range []struct {
		typeName string
		fields   int
	}{
		{"AccF1", 1}, {"AccF2", 2}, {"AccF3", 3}, {"AccF4", 4}, {"AccF5", 5},
	} {
		t.Run(tt.typeName, func(t *testing.T) {
			buf := make([]int, tt.fields)
			var pinner runtime.Pinner
			pinner.Pin(&buf[0])
			defer pinner.Unpin()
			ptr := uintptr(unsafe.Pointer(&buf[0]))

			for i := 0; i < tt.fields; i++ {
				setter := accSymbol(t, tt.typeName, accStruct, accFieldNames[i], accSet)
				args := [7]uintptr{uintptr(accFieldWeights[i])}
				if _, _, _, _, err := Call(setter, ptr, &args, 1); err != nil {
					t.Fatalf("%s.%s setter: %v", tt.typeName, accFieldNames[i], err)
				}
			}
			for i := 0; i < tt.fields; i++ {
				if buf[i] != accFieldWeights[i] {
					t.Errorf("%s after setting every field = %v, want %v",
						tt.typeName, buf, accFieldWeights[:tt.fields])
					break
				}
			}
		})
	}
}

// lengthPrefix returns the mangled length-prefixed form of an identifier, which
// is what a fixture metadata symbol is assembled from here.
func lengthPrefix(s string) string {
	return strconv.Itoa(len(s)) + s
}

// dlsymOptional resolves a symbol and reports the failure instead of ending the
// test. It exists for the two assertions that a symbol is absent, where a
// resolution is the finding.
func dlsymOptional(lib, name string) (uintptr, error) {
	handle, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		return 0, fmt.Errorf("dlopen %s: %w", lib, err)
	}
	sym, err := dl.Dlsym(handle, name)
	if err != nil {
		return 0, fmt.Errorf("dlsym %s: %w", name, err)
	}
	return sym, nil
}

// accGetterSelfMode reports how a getter receives self, from two calls that
// differ only in what the argument registers hold.
//
// Both calls put the address of the value in the self register, so neither can
// dereference anything wild. The first zeroes the argument registers: a getter
// that reads self out of x20 still answers with the field, while one that
// expects self exploded into x0 onwards answers with zero. The second fills the
// argument registers with the value's words, which the exploded convention
// answers correctly. The pair is a total discriminator, and a getter that
// answers neither way is a third convention this probe refuses to guess at.
func accGetterSelfMode(t *testing.T, getter, ptr uintptr, words []int) accSelfMode {
	t.Helper()
	want := words[0]

	var zeroed [7]uintptr
	blind, _, _, _, err := Call(getter, ptr, &zeroed, 0)
	if err != nil {
		t.Fatalf("getter with zeroed argument registers: %v", err)
	}
	if int(blind) == want {
		return selfIndirect
	}

	var filled [7]uintptr
	for i, w := range words {
		filled[i] = uintptr(w)
	}
	fed, _, _, _, err := Call(getter, ptr, &filled, len(words))
	if err != nil {
		t.Fatalf("getter with the value in the argument registers: %v", err)
	}
	if int(fed) == want && blind == 0 {
		return selfExploded
	}
	t.Fatalf("getter answered %#x with zeroed argument registers and %#x with the "+
		"value in them; want %d one way or the other, so self travels somewhere "+
		"neither convention this probe knows describes", blind, fed, want)
	return ""
}

// accCallGetter calls a getter under an already-determined self convention.
func accCallGetter(t *testing.T, getter, ptr uintptr, words []int, mode accSelfMode) int {
	t.Helper()
	var args [7]uintptr
	n := 0
	if mode == selfExploded {
		for i, w := range words {
			args[i] = uintptr(w)
		}
		n = len(words)
	}
	r1, _, _, _, err := Call(getter, ptr, &args, n)
	if err != nil {
		t.Fatalf("getter: %v", err)
	}
	return int(r1)
}

// TestAccessorGetterSelfConvention bisects the fixture's struct family for the
// field count at which a getter's self stops travelling in the argument
// registers and starts travelling as an address, and varies resilience
// independently of size so that the two causes cannot be confused.
func TestAccessorGetterSelfConvention(t *testing.T) {
	tests := []struct {
		typeName string
		initSym  string // empty when the type is frozen; see accStructValue
		fields   int
		want     accSelfMode
	}{
		// Resilient. Every size is indirect, including the one-word
		// case, so resilience alone decides it and size never enters.
		{"AccS1", "$s12swiftfixture5AccS1V1aACSi_tcfC", 1, selfIndirect},
		{"AccS2", "$s12swiftfixture5AccS2V1a1bACSi_SitcfC", 2, selfIndirect},
		{"AccS3", "$s12swiftfixture5AccS3V1a1b1cACSi_S2itcfC", 3, selfIndirect},
		{"AccS4", "$s12swiftfixture5AccS4V1a1b1c1dACSi_S3itcfC", 4, selfIndirect},
		{"AccS5", "$s12swiftfixture5AccS5V1a1b1c1d1eACSi_S4itcfC", 5, selfIndirect},
		// Frozen. Here size decides, and the boundary is between four
		// words and five.
		{"AccF1", "", 1, selfExploded},
		{"AccF2", "", 2, selfExploded},
		{"AccF3", "", 3, selfExploded},
		{"AccF4", "", 4, selfExploded},
		{"AccF5", "", 5, selfIndirect},
	}

	for _, tt := range tests {
		t.Run(tt.typeName, func(t *testing.T) {
			buf := accStructValue(t, tt.typeName, tt.initSym, tt.fields)
			var pinner runtime.Pinner
			pinner.Pin(&buf[0])
			defer pinner.Unpin()
			ptr := uintptr(unsafe.Pointer(&buf[0]))

			got := accGetterSelfMode(t,
				accSymbol(t, tt.typeName, accStruct, accFieldNames[0], accGet),
				ptr, buf)
			if got != tt.want {
				t.Errorf("%s getter self travels %s, want %s", tt.typeName, got, tt.want)
			}

			// Field 0 decided the convention. The rest check that self
			// really is the whole value and not just its first word: a
			// getter reading the wrong offset returns a neighbour's
			// weight, which no two fields share.
			for i := 0; i < tt.fields; i++ {
				getter := accSymbol(t, tt.typeName, accStruct, accFieldNames[i], accGet)
				if v := accCallGetter(t, getter, ptr, buf, got); v != accFieldWeights[i] {
					t.Errorf("%s.%s getter = %d, want %d",
						tt.typeName, accFieldNames[i], v, accFieldWeights[i])
				}
			}
		})
	}
}

// TestAccessorAgainstSwiftsOwnValue compares a getter reached from Go with the
// same property read by Swift itself. A Go-side constant would only prove that
// two pieces of Go agree.
func TestAccessorAgainstSwiftsOwnValue(t *testing.T) {
	tests := []struct {
		typeName string
		initSym  string
		fields   int
		field    string
		readSym  string
	}{
		{"AccS1", "$s12swiftfixture5AccS1V1aACSi_tcfC", 1, "a",
			"$s12swiftfixture16swiftaccxReadS1aySiAA5AccS1VF"},
		{"AccS2", "$s12swiftfixture5AccS2V1a1bACSi_SitcfC", 2, "b",
			"$s12swiftfixture16swiftaccxReadS2bySiAA5AccS2VF"},
		{"AccS3", "$s12swiftfixture5AccS3V1a1b1cACSi_S2itcfC", 3, "c",
			"$s12swiftfixture16swiftaccxReadS3cySiAA5AccS3VF"},
		{"AccS4", "$s12swiftfixture5AccS4V1a1b1c1dACSi_S3itcfC", 4, "d",
			"$s12swiftfixture16swiftaccxReadS4dySiAA5AccS4VF"},
		{"AccS5", "$s12swiftfixture5AccS5V1a1b1c1d1eACSi_S4itcfC", 5, "e",
			"$s12swiftfixture16swiftaccxReadS5eySiAA5AccS5VF"},
		{"AccF5", "$s12swiftfixture5AccF5V1a1b1c1d1eACSi_S4itcfC", 5, "e",
			"$s12swiftfixture16swiftaccxReadF5eySiAA5AccF5VF"},
	}

	for _, tt := range tests {
		t.Run(tt.typeName+"."+tt.field, func(t *testing.T) {
			buf := accStructValue(t, tt.typeName, tt.initSym, tt.fields)
			var pinner runtime.Pinner
			pinner.Pin(&buf[0])
			defer pinner.Unpin()
			ptr := uintptr(unsafe.Pointer(&buf[0]))

			// Swift's own answer. A struct of this size is passed to
			// an ordinary function indirectly, so the argument is the
			// same address the self register receives.
			argsRead := [7]uintptr{ptr}
			swiftVal, _, _, _, err := Call(getSymbol(t, libPath, tt.readSym), 0, &argsRead, 1)
			if err != nil {
				t.Fatalf("%s: %v", tt.readSym, err)
			}

			var args [7]uintptr
			goVal, _, _, _, err := Call(
				accSymbol(t, tt.typeName, accStruct, tt.field, accGet), ptr, &args, 0)
			if err != nil {
				t.Fatalf("%s.%s getter: %v", tt.typeName, tt.field, err)
			}
			if goVal != swiftVal {
				t.Errorf("%s.%s: getter from Go = %d, Swift reading the same property = %d",
					tt.typeName, tt.field, int(goVal), int(swiftVal))
			}
		})
	}
}

// TestAccessorComputedGetterAndSetter calls a getter with a body no field
// offset could stand in for, then calls the setter and confirms the mutation is
// visible to Swift afterwards rather than only to the getter that made it.
//
// AccComputed.v is base*3 on the way out and base = newValue*5 on the way in,
// so a setter that wrote the raw word, or a getter that read the wrong field,
// gives a number that is not a multiple of the other's factor.
func TestAccessorComputedGetterAndSetter(t *testing.T) {
	const base = 7
	buf := []int{base}
	var pinner runtime.Pinner
	pinner.Pin(&buf[0])
	defer pinner.Unpin()
	ptr := uintptr(unsafe.Pointer(&buf[0]))

	getter := accSymbol(t, "AccComputed", accStruct, "v", accGet)
	setter := accSymbol(t, "AccComputed", accStruct, "v", accSet)
	readV := getSymbol(t, libPath, "$s12swiftfixture22swiftaccxReadComputedVySiAA03AccD0VF")
	readBase := getSymbol(t, libPath, "$s12swiftfixture25swiftaccxReadComputedBaseySiAA03AccD0VF")

	var none [7]uintptr
	gotGet, _, _, _, err := Call(getter, ptr, &none, 0)
	if err != nil {
		t.Fatalf("AccComputed.v getter: %v", err)
	}
	argsRead := [7]uintptr{ptr}
	wantGet, _, _, _, err := Call(readV, 0, &argsRead, 1)
	if err != nil {
		t.Fatalf("swiftaccxReadComputedV: %v", err)
	}
	if gotGet != wantGet {
		t.Errorf("AccComputed.v getter = %d, Swift reading v = %d", int(gotGet), int(wantGet))
	}
	if int(gotGet) != base*3 {
		t.Errorf("AccComputed.v getter = %d, want %d; the getter's body did not run",
			int(gotGet), base*3)
	}

	// The setter takes newValue in the first argument register and self in
	// the self register. self is inout here, so it is an address whatever
	// the getter's convention turned out to be.
	const newValue = 11
	argsSet := [7]uintptr{newValue}
	if _, _, _, _, err := Call(setter, ptr, &argsSet, 1); err != nil {
		t.Fatalf("AccComputed.v setter: %v", err)
	}

	// Swift's own view of the mutation, read through a function that never
	// touched the setter.
	gotBase, _, _, _, err := Call(readBase, 0, &argsRead, 1)
	if err != nil {
		t.Fatalf("swiftaccxReadComputedBase: %v", err)
	}
	if int(gotBase) != newValue*5 {
		t.Errorf("after the setter, Swift reads base = %d, want %d", int(gotBase), newValue*5)
	}
	if buf[0] != newValue*5 {
		t.Errorf("after the setter, the Go buffer holds %d, want %d", buf[0], newValue*5)
	}
}

// TestAccessorStoredSetterRoundTrip sets a stored property of a resilient
// struct and reads it back through Swift.
func TestAccessorStoredSetterRoundTrip(t *testing.T) {
	buf := accStructValue(t, "AccS3", "$s12swiftfixture5AccS3V1a1b1cACSi_S2itcfC", 3)
	var pinner runtime.Pinner
	pinner.Pin(&buf[0])
	defer pinner.Unpin()
	ptr := uintptr(unsafe.Pointer(&buf[0]))

	const newValue = 987654
	argsSet := [7]uintptr{newValue}
	if _, _, _, _, err := Call(accSymbol(t, "AccS3", accStruct, "c", accSet),
		ptr, &argsSet, 1); err != nil {
		t.Fatalf("AccS3.c setter: %v", err)
	}

	argsRead := [7]uintptr{ptr}
	got, _, _, _, err := Call(getSymbol(t, libPath,
		"$s12swiftfixture16swiftaccxReadS3cySiAA5AccS3VF"), 0, &argsRead, 1)
	if err != nil {
		t.Fatalf("swiftaccxReadS3c: %v", err)
	}
	if int(got) != newValue {
		t.Errorf("after the setter, Swift reads AccS3.c = %d, want %d", int(got), newValue)
	}
	// The neighbours must be untouched: a setter given the wrong self or the
	// wrong offset writes somewhere, and writing the right value to the
	// wrong word is the failure a single-field check misses.
	if buf[0] != accFieldWeights[0] || buf[1] != accFieldWeights[1] {
		t.Errorf("the setter disturbed its neighbours: %v", buf)
	}
}

// TestAccessorClassDispatchThunk calls both entry points a class property can
// have: the direct accessor symbol a final property exports, and the dispatch
// thunk a non-final one exports in its place. Section 4 of
// docs/specs/dispatch.md says a thunk may take its arguments indirectly where
// the direct entry takes them in registers; both are called here with the
// register convention and the answers compared against Swift's own.
func TestAccessorClassDispatchThunk(t *testing.T) {
	const openVal, sealedVal = 1234, 5678
	initSym := getSymbol(t, libPath, "$s12swiftfixture8AccClassC4open6sealedACSi_SitcfC")
	metaSym := getSymbol(t, libPath, "$s12swiftfixture8AccClassCMa")
	var none [7]uintptr
	meta, _, _, _, err := Call(metaSym, 0, &none, 0)
	if err != nil {
		t.Fatalf("AccClass metadata accessor: %v", err)
	}
	argsInit := [7]uintptr{openVal, sealedVal}
	inst, _, _, errSlot, err := Call(initSym, meta, &argsInit, 2)
	if err != nil || errSlot != 0 || inst == 0 {
		t.Fatalf("AccClass init: %v errSlot %#x inst %#x", err, errSlot, inst)
	}

	// A class reference is a pointer, so self is the instance itself for
	// both entry points; there is no direct-versus-indirect question here.
	// A dispatch thunk is the direct symbol with Tj appended.
	directOpen := accAccessorSymbol("AccClass", accClass, "open", accGet)
	thunkSym := directOpen + "Tj"

	// The direct entry of a non-final property is not exported; only the
	// thunk is. Asserting that is the point: a generator that mangles the
	// direct symbol for this declaration gets nothing to call.
	if sym, err := dlsymOptional(libPath, directOpen); err == nil {
		t.Errorf("a non-final class property exported a direct getter symbol %q at %#x; "+
			"the thunk is no longer the only entry point", directOpen, sym)
	}

	gotThunk, _, _, _, err := Call(getSymbol(t, libPath, thunkSym), inst, &none, 0)
	if err != nil {
		t.Fatalf("AccClass.open getter thunk: %v", err)
	}
	argsRead := [7]uintptr{inst}
	wantOpen, _, _, _, err := Call(getSymbol(t, libPath,
		"$s12swiftfixture22swiftaccxReadClassOpenySiAA03AccD0CF"), 0, &argsRead, 1)
	if err != nil {
		t.Fatalf("swiftaccxReadClassOpen: %v", err)
	}
	if gotThunk != wantOpen || int(gotThunk) != openVal {
		t.Errorf("AccClass.open through the dispatch thunk = %d; Swift reads %d, want %d",
			int(gotThunk), int(wantOpen), openVal)
	}

	gotDirect, _, _, _, err := Call(
		accSymbol(t, "AccClass", accClass, "sealed", accGet), inst, &none, 0)
	if err != nil {
		t.Fatalf("AccClass.sealed getter: %v", err)
	}
	if int(gotDirect) != sealedVal {
		t.Errorf("AccClass.sealed direct getter = %d, want %d", int(gotDirect), sealedVal)
	}

	// The setter thunk takes newValue in the first argument register, the
	// same place the direct setter takes it. A thunk that took its argument
	// indirectly would read the value 4321 as an address.
	const setVal = 4321
	argsSet := [7]uintptr{setVal}
	setThunk := accAccessorSymbol("AccClass", accClass, "open", accSet) + "Tj"
	if _, _, _, _, err := Call(getSymbol(t, libPath, setThunk), inst, &argsSet, 1); err != nil {
		t.Fatalf("AccClass.open setter thunk: %v", err)
	}
	gotAfter, _, _, _, err := Call(getSymbol(t, libPath,
		"$s12swiftfixture22swiftaccxReadClassOpenySiAA03AccD0CF"), 0, &argsRead, 1)
	if err != nil {
		t.Fatalf("swiftaccxReadClassOpen: %v", err)
	}
	if int(gotAfter) != setVal {
		t.Errorf("after the setter thunk, Swift reads AccClass.open = %d, want %d",
			int(gotAfter), setVal)
	}
}

// TestAccessorCoroutineIsNotCallable records the modify accessor's verdict as a
// fact about the image rather than as a comment.
//
// A yield-once coroutine is entered at its vM symbol and continued at a resume
// entry point. The resume entry is emitted as a local symbol, so it cannot be
// resolved by name, and swiftcall has no way to receive the continuation
// pointer the entry returns and call back into it under the coroutine's own
// convention. The accessor is therefore refused rather than approximated; the
// getter and setter are what a caller uses instead, and they are measured
// above.
func TestAccessorCoroutineIsNotCallable(t *testing.T) {
	// The modify accessor resolves: refusing it is a decision, not a
	// symbol that happens to be missing.
	modify := accAccessorSymbol("AccCoro", accStruct, "r", accModify)
	getSymbol(t, libPath, modify)

	// Its resume entry point does not. This is the reason the coroutine
	// cannot be driven from Go by name.
	if sym, err := dlsymOptional(libPath, modify+".resume.0"); err == nil {
		t.Errorf("the modify accessor's resume entry resolved at %#x; it is no longer "+
			"a local symbol and the refusal in this test needs revisiting", sym)
	}

	// A property declared with only _read and _modify still exports an
	// ordinary getter and setter, so refusing the coroutines does not
	// refuse the property.
	buf := []int{4242}
	var pinner runtime.Pinner
	pinner.Pin(&buf[0])
	defer pinner.Unpin()
	ptr := uintptr(unsafe.Pointer(&buf[0]))
	var none [7]uintptr
	got, _, _, _, err := Call(accSymbol(t, "AccCoro", accStruct, "r", accGet), ptr, &none, 0)
	if err != nil {
		t.Fatalf("AccCoro.r getter: %v", err)
	}
	if int(got) != buf[0] {
		t.Errorf("AccCoro.r getter = %d, want %d", int(got), buf[0])
	}
}
