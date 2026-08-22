//go:build darwin && arm64

package swiftgen

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// A subscript's accessors are not a property's, and the difference is not only
// the symbol. The getter takes the indices; the setter takes the NEW VALUE
// FIRST and then the indices. The two argument lists are not a prefix of one
// another, they are shifted, so reaching one entry through the other's plan is
// a wrong answer rather than a fault — and for the setter it is a wrong answer
// that also writes.
//
// Every answer here is compared against Swift's own answer for the same
// operands. A Go-side constant would only prove that two pieces of Go agree.

// The subscript declarations of the fixture, and Swift's own oracles.
var (
	subIndexed = swiftmangle.Subscript{
		Module: "swiftfixture", Nominal: "T3xIndexed", NominalKind: swiftmangle.Struct,
		Indices: []string{"Swift.Int"}, Value: "Swift.Int",
	}
	subKeyed = swiftmangle.Subscript{
		Module: "swiftfixture", Nominal: "T3xIndexed", NominalKind: swiftmangle.Struct,
		Indices: []string{"Swift.Int"}, Labels: []string{"at"}, Value: "Swift.Int",
	}
	subPair = swiftmangle.Subscript{
		Module: "swiftfixture", Nominal: "T3xIndexed", NominalKind: swiftmangle.Struct,
		Indices: []string{"Swift.Int", "Swift.Int"}, Value: "Swift.Int",
	}
	subCoro = swiftmangle.Subscript{
		Module: "swiftfixture", Nominal: "T3xCoroSub", NominalKind: swiftmangle.Struct,
		Indices: []string{"Swift.Int"}, Value: "Swift.Int",
	}
	subReadOnly = swiftmangle.Subscript{
		Module: "swiftfixture", Nominal: "T3xReadOnlySub", NominalKind: swiftmangle.Struct,
		Indices: []string{"Swift.Int"}, Value: "Swift.Int",
	}
	subOpen = swiftmangle.Subscript{
		Module: "swiftfixture", Nominal: "T3xOpenSub", NominalKind: swiftmangle.Class,
		Indices: []string{"Swift.Int"}, Value: "Swift.Int",
	}
)

const (
	symT3xIndexedGet  = "$s12swiftfixture13t3xIndexedGetyS2i_SitF"
	symT3xIndexedSet  = "$s12swiftfixture13t3xIndexedSetyS2i_S2itF"
	symT3xKeyedGet    = "$s12swiftfixture11t3xKeyedGetyS2i_SitF"
	symT3xKeyedSet    = "$s12swiftfixture11t3xKeyedSetyS2i_S2itF"
	symT3xPairGet     = "$s12swiftfixture10t3xPairGetyS2i_S2itF"
	symT3xPairSet     = "$s12swiftfixture10t3xPairSetyS2i_S3itF"
	symT3xReadOnlyGet = "$s12swiftfixture14t3xReadOnlyGetyS2i_SitF"
)

// subscriptGetterPlan is the plan for an ordinary subscript getter: the
// receiver's address in x20 and the indices in the argument registers in
// declaration order, with the value returned in the first result register.
func subscriptGetterPlan(symbol string, indices int) swiftcall.Plan {
	return swiftcall.Plan{
		Symbol: symbol,
		Self:   swiftcall.SelfPointer,
		Args:   intWordPlacements(indices),
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
}

// subscriptSetterPlan is the plan for an ordinary subscript setter. The new
// value takes the first argument register and the indices follow it; the
// receiver is inout and is written through. There is no result.
func subscriptSetterPlan(symbol string, indices int) swiftcall.Plan {
	return swiftcall.Plan{
		Symbol: symbol,
		Self:   swiftcall.SelfPointer,
		Args:   intWordPlacements(indices + 1),
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultNone},
	}
}

func intWordPlacements(n int) []swiftcall.ArgSpec {
	out := make([]swiftcall.ArgSpec, n)
	for i := range out {
		out[i] = swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: i, Stack: -1}
	}
	return out
}

// t3Receiver is one T3xIndexed-shaped value: a resilient one-word struct whose
// address travels in the self register.
type t3Receiver struct {
	buf    []uintptr
	pinner runtime.Pinner
}

func newT3Receiver(t *testing.T, base uintptr) *t3Receiver {
	t.Helper()
	r := &t3Receiver{buf: []uintptr{base}}
	r.pinner.Pin(&r.buf[0])
	t.Cleanup(r.pinner.Unpin)
	return r
}

func (r *t3Receiver) addr() uintptr { return uintptr(unsafe.Pointer(&r.buf[0])) }

// t3Image is the fixture, opened once per test for symbol resolution.
func t3Image(t *testing.T) *swiftcall.Image {
	t.Helper()
	im, err := swiftcall.Open(fixtureLib)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	return im
}

func t3Symbol(t *testing.T, name string) uintptr {
	t.Helper()
	addr, err := t3Image(t).Symbol(name)
	if err != nil {
		t.Fatalf("resolve %s: %v", name, err)
	}
	return addr
}

func t3Absent(t *testing.T, name string) bool {
	t.Helper()
	_, err := t3Image(t).Symbol(name)
	return err != nil
}

// t3Call invokes a fixture function of integer arguments returning an Int.
func t3Call(t *testing.T, symbol string, args ...uintptr) uintptr {
	t.Helper()
	list := make([]swiftcall.Arg, len(args))
	for i, a := range args {
		list[i] = swiftcall.Int(a)
	}
	res, err := swiftcall.Invoke(t3Symbol(t, symbol), 0, 0, list)
	if err != nil {
		t.Fatalf("call %s: %v", symbol, err)
	}
	return res.R1
}

// TestT3SubscriptGetAndSetMatchSwift is the subscript convention gate.
//
// Three declarations are covered, and they are three because the symbol is not
// the same for all three: an unlabelled index mangles yS2icig, a labelled one
// 2atS2i_tcig and two indices yS2i_Sitcig. The label is the only axis the ABI
// exposes for what a caller might call a keyed subscript — array-backed and
// dictionary-backed storage produce letter-for-letter the same accessor symbols
// and the same register shape, so those two would be one case tested twice.
//
// Every index is weighted by a distinct power of ten in the fixture, so a
// transposition between two indices is a different decimal rather than a
// plausible integer.
func TestT3SubscriptGetAndSetMatchSwift(t *testing.T) {
	const base = 100
	cases := []struct {
		name    string
		sub     swiftmangle.Subscript
		indices []uintptr
		getOr   string
		setOr   string
	}{
		{"unlabelled", subIndexed, []uintptr{7}, symT3xIndexedGet, symT3xIndexedSet},
		{"labelled", subKeyed, []uintptr{7}, symT3xKeyedGet, symT3xKeyedSet},
		{"two indices", subPair, []uintptr{7, 3}, symT3xPairGet, symT3xPairSet},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			getter, err := swiftmangle.MangleSubscript(tc.sub, swiftmangle.Get)
			if err != nil {
				t.Fatal(err)
			}
			setter, err := swiftmangle.MangleSubscript(tc.sub, swiftmangle.Set)
			if err != nil {
				t.Fatal(err)
			}
			if getter == setter {
				t.Fatalf("the getter and the setter are the same symbol %q", getter)
			}

			self := newT3Receiver(t, base)
			args := make([]swiftcall.Arg, len(tc.indices))
			for i, ix := range tc.indices {
				args[i] = swiftcall.Int(ix)
			}
			got, err := subscriptGetterPlan(getter, len(tc.indices)).
				Execute(t3Symbol(t, getter), self.addr(), 0, args)
			if err != nil {
				t.Fatalf("getter: %v", err)
			}
			oracle := t3Call(t, tc.getOr, append([]uintptr{base}, tc.indices...)...)
			if got.R1 != oracle {
				t.Errorf("getter = %d, Swift's own answer = %d", got.R1, oracle)
			}
			if self.buf[0] != base {
				t.Errorf("the getter wrote %d into the receiver, which held %d", self.buf[0], base)
			}

			// Writing. The new value goes first and the indices follow.
			const newValue = 500
			setArgs := append([]swiftcall.Arg{swiftcall.Int(newValue)}, args...)
			if _, err := subscriptSetterPlan(setter, len(tc.indices)).
				Execute(t3Symbol(t, setter), self.addr(), 0, setArgs); err != nil {
				t.Fatalf("setter: %v", err)
			}
			setOracle := t3Call(t, tc.setOr, append(append([]uintptr{base}, tc.indices...), newValue)...)
			if self.buf[0] != setOracle {
				t.Errorf("after the setter the receiver holds %d, Swift's own answer = %d", self.buf[0], setOracle)
			}
		})
	}
}

// TestT3SubscriptSymbolsComeFromTheInterface joins the two halves: the labels
// and types the parser read out of the .swiftinterface, and the symbol
// swiftmangle builds from them, which must be one the fixture exports.
//
// The argument label is the load-bearing part. A subscript index carries no
// label unless one is written — the opposite of a function parameter — so a
// parser that applied the function rule would hand the mangler "i" as a label
// and produce 1iS2i_tcig, which does not exist. Nothing but dlsym can catch
// that: the string is well formed and demangles to a plausible declaration.
func TestT3SubscriptSymbolsComeFromTheInterface(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	seen := map[string]string{}
	found := 0
	for i := range fixtureDecls {
		d := &fixtureDecls[i]
		if d.Kind != swiftinterface.KindSubscript || d.ParentKind != swiftinterface.KindStruct {
			continue
		}
		if d.ParentGeneric || len(d.Results) != 1 {
			continue
		}
		sub := swiftmangle.Subscript{
			Module: "swiftfixture", Nominal: d.ParentType, NominalKind: swiftmangle.Struct,
			Value: d.Results[0],
		}
		for _, p := range d.Params {
			sub.Indices = append(sub.Indices, p.Type)
			sub.Labels = append(sub.Labels, p.Label)
		}
		getter, err := swiftmangle.MangleSubscript(sub, swiftmangle.Get)
		if err != nil {
			// The variadic index is refused by the mangler by name.
			t.Logf("%s%v: %v", d.ParentType, sub.Indices, err)
			continue
		}
		found++
		if t3Absent(t, getter) {
			t.Errorf("%s%v: the fixture does not export %s, so the labels the parser read are not the ones the compiler mangled",
				d.ParentType, sub.Indices, getter)
		}
		if prev, dup := seen[getter]; dup {
			t.Errorf("%s and %s mangle to the same symbol %s", prev, d.ParentType, getter)
		}
		seen[getter] = d.ParentType
	}
	if found < 5 {
		t.Fatalf("only %d subscript getters were mangled from the interface; the fixture declares more", found)
	}
}

// TestT3SubscriptSetterCalledAsAGetter is the tooth the roadmap names.
//
// The setter entry called with the getter's argument list is not a fault. It
// returns a plausible integer and it corrupts the receiver, which is the
// specification's section 3.2 failure exactly: the caller gets an answer and
// the value it was reading is gone.
//
// The defect is asserted here, so that the gate above is known to be watching
// something that happens rather than something imagined.
func TestT3SubscriptSetterCalledAsAGetter(t *testing.T) {
	const base = 100
	const index = 7

	setter, err := swiftmangle.MangleSubscript(subIndexed, swiftmangle.Set)
	if err != nil {
		t.Fatal(err)
	}
	getter, err := swiftmangle.MangleSubscript(subIndexed, swiftmangle.Get)
	if err != nil {
		t.Fatal(err)
	}
	right := t3Call(t, symT3xIndexedGet, base, index)

	// The setter entry, reached through the getter's plan: one argument
	// where the setter expects the new value, and the index nowhere.
	self := newT3Receiver(t, base)
	wrong, err := subscriptGetterPlan(setter, 1).
		Execute(t3Symbol(t, setter), self.addr(), 0, []swiftcall.Arg{swiftcall.Int(index)})
	if err != nil {
		t.Fatalf("the setter reached through the getter's plan faulted: %v", err)
	}
	if wrong.R1 == right {
		t.Fatalf("the setter called as a getter answered %d, the same as the getter; "+
			"the two entries are not distinguishable by their answers", wrong.R1)
	}
	if self.buf[0] == base {
		t.Fatalf("the setter called as a getter left the receiver at %d; a getter that "+
			"does not write is not the hazard this gate is for", base)
	}
	t.Logf("the setter entry called as a getter returned %d where %d was correct, and wrote %d into a receiver holding %d",
		wrong.R1, right, self.buf[0], base)

	// The mirror image: the getter entry reached through the setter's plan
	// answers with the new value folded in and writes nothing.
	self2 := newT3Receiver(t, base)
	mirror, err := subscriptSetterPlan(getter, 1).
		Execute(t3Symbol(t, getter), self2.addr(), 0, []swiftcall.Arg{swiftcall.Int(500), swiftcall.Int(index)})
	if err != nil {
		t.Fatalf("the getter reached through the setter's plan faulted: %v", err)
	}
	setOracle := t3Call(t, symT3xIndexedSet, base, index, 500)
	if self2.buf[0] == setOracle {
		t.Fatalf("the getter called as a setter left the receiver at Swift's own answer %d", setOracle)
	}
	t.Logf("the getter entry called as a setter returned %d and left the receiver at %d, where a correct set leaves %d",
		mirror.R1, self2.buf[0], setOracle)
}

// TestT3SubscriptReadOnlyHasNoSetter covers the shape whose setter does not
// exist. A read-only subscript exports the getter and nothing else, so the
// setter symbol a caller would mangle resolves to nothing: a missing entry
// point, not a wrong one.
func TestT3SubscriptReadOnlyHasNoSetter(t *testing.T) {
	getter, err := swiftmangle.MangleSubscript(subReadOnly, swiftmangle.Get)
	if err != nil {
		t.Fatal(err)
	}
	self := newT3Receiver(t, 100)
	got, err := subscriptGetterPlan(getter, 1).
		Execute(t3Symbol(t, getter), self.addr(), 0, []swiftcall.Arg{swiftcall.Int(7)})
	if err != nil {
		t.Fatalf("getter: %v", err)
	}
	if oracle := t3Call(t, symT3xReadOnlyGet, 100, 7); got.R1 != oracle {
		t.Errorf("read-only getter = %d, Swift's own answer = %d", got.R1, oracle)
	}
	setter, err := swiftmangle.MangleSubscript(subReadOnly, swiftmangle.Set)
	if err != nil {
		t.Fatal(err)
	}
	if !t3Absent(t, setter) {
		t.Errorf("%s resolves, so a read-only subscript does export a setter", setter)
	}
}

// TestT3CoroutineSubscriptIsNotRefusedByItsSymbols is the measured fact the
// coroutine refusal must not be worded against.
//
// A coroutine-only subscript declares _read and _modify and nothing else, yet
// swiftc still exports ordinary cig and cis entry points wrapping the
// coroutine. So "a coroutine accessor cannot be called as an ordinary function"
// is false about those two symbols, and a refusal resting on the export table
// would have no ground to stand on. What separates the two declarations there
// is the read accessor: cir exists for the coroutine subscript and for nothing
// else among the fixture's subscripts.
//
// The refusal is therefore driven by the interface, which declares no ordinary
// accessor to bind. See TestT3SubscriptsAreClassified.
func TestT3CoroutineSubscriptIsNotRefusedByItsSymbols(t *testing.T) {
	for _, a := range []swiftmangle.Accessor{swiftmangle.Get, swiftmangle.Set, swiftmangle.Modify} {
		sym, err := swiftmangle.MangleSubscript(subCoro, a)
		if err != nil {
			t.Fatal(err)
		}
		if t3Absent(t, sym) {
			t.Errorf("a coroutine-only subscript does not export %s (%s)", string(a), sym)
		}
	}
	coroRead, err := swiftmangle.MangleSubscript(subCoro, swiftmangle.Read)
	if err != nil {
		t.Fatal(err)
	}
	if t3Absent(t, coroRead) {
		t.Errorf("the coroutine subscript's read accessor %s is absent", coroRead)
	}
	ordinaryRead, err := swiftmangle.MangleSubscript(subIndexed, swiftmangle.Read)
	if err != nil {
		t.Fatal(err)
	}
	if !t3Absent(t, ordinaryRead) {
		t.Errorf("the ordinary subscript exports a read accessor %s, so cir does not discriminate after all", ordinaryRead)
	}
}

// TestT3NonFinalClassSubscriptHasOnlyAThunk covers the entry point that is
// absent rather than wrong. A non-final class subscript exports its dispatch
// thunks and no direct accessor at all.
func TestT3NonFinalClassSubscriptHasOnlyAThunk(t *testing.T) {
	direct, err := swiftmangle.MangleSubscript(subOpen, swiftmangle.Get)
	if err != nil {
		t.Fatal(err)
	}
	if !t3Absent(t, direct) {
		t.Errorf("%s resolves, so a non-final class subscript does have a direct getter", direct)
	}
	thunk, err := swiftmangle.MangleSubscriptThunk(subOpen, swiftmangle.Get)
	if err != nil {
		t.Fatal(err)
	}
	if t3Absent(t, thunk) {
		t.Errorf("%s does not resolve, so the thunk is not the entry point either", thunk)
	}
}
