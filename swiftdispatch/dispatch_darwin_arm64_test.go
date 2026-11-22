//go:build darwin && arm64

package swiftdispatch_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftdispatch"
	"github.com/tmc/swiftgo/swiftruntime"
)

// The fixture is built once and cached by content. Every slot index and entry
// point comes from the loaded dylib; nothing below writes down a slot number.
var (
	fixtureLib string
	fixtureErr error
)

func TestMain(m *testing.M) {
	dir, err := fixturebuild.Build()
	if err != nil {
		fixtureErr = err
		os.Exit(m.Run())
	}
	fixtureLib = filepath.Join(dir, "libswiftfixture.dylib")
	os.Exit(m.Run())
}

func open(t *testing.T) *swiftruntime.Runtime {
	t.Helper()
	if fixtureErr != nil {
		fixturebuild.SkipOrFail(t, "fixture build: %v", fixtureErr)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	// RTLD_GLOBAL, so the fixture's own symbols — the requirements base
	// descriptors, the method descriptors and the dispatch thunks — resolve
	// through dlsym. Runtime.Load maps the image RTLD_LOCAL, which registers
	// its conformances but leaves its symbols unreachable by name.
	if _, err := dl.Dlopen(fixtureLib, dl.RTLD_NOW|dl.RTLD_GLOBAL); err != nil {
		t.Fatalf("dlopen fixture: %v", err)
	}
	if err := rt.Load(fixtureLib); err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	return rt
}

var fixtureProtocols = map[string]swiftdispatch.ProtocolSpec{
	"SwiftwitnessyShapes": {
		Name: "SwiftwitnessyShapes",
		Requirements: []swiftdispatch.Requirement{
			{Kind: "func", Name: "nullary"},
			{Kind: "func", Name: "twoArgs"},
			{Kind: "func", Name: "bump"},
			{Kind: "func", Name: "fallible"},
			{Kind: "func", Name: "sevenArgs"},
			{Kind: "func", Name: "eightArgs"},
			{Kind: "func", Name: "chained"},
		},
	},
	"D1xInputs": {
		Name: "D1xInputs",
		Requirements: []swiftdispatch.Requirement{
			{Kind: "associatedtype", Name: "Element"},
			{Kind: "func", Name: "exchange"},
			{Kind: "func", Name: "fromElement"},
			{Kind: "func", Name: "origin"},
			{Kind: "func", Name: "fallible"},
			{Kind: "func", Name: "chained"},
		},
	},
	"T2axRefined": {
		Name:                "T2axRefined",
		RequirementOrderWhy: "protocol refines T2axValue; inherited requirements are not printed in this body",
	},
	"T2axMarker": {
		Name:                "T2axMarker",
		RequirementOrderWhy: "@_marker protocol has no runtime witness table",
	},
}

// protocolByName returns the fixture protocol's spec.
func protocolByName(t *testing.T, name string) swiftdispatch.ProtocolSpec {
	t.Helper()
	p, ok := fixtureProtocols[name]
	if !ok {
		t.Fatalf("protocol %s is not in fixtureProtocols", name)
	}
	return p
}

// callDirect invokes an exported symbol with self in the self register. It is
// how every oracle below is reached: the number a dispatch produces is
// compared against the number Swift's own compiled code produces for the same
// receiver, never against a constant written here.
func callDirect(t *testing.T, rt *swiftruntime.Runtime, symbol string, self uintptr, args ...int64) swiftcall.Result {
	t.Helper()
	fn, err := rt.Symbol(symbol)
	if err != nil {
		t.Fatalf("resolve %s: %v", symbol, err)
	}
	a := make([]swiftcall.Arg, len(args))
	for i, v := range args {
		a[i] = swiftcall.Int(uintptr(v))
	}
	res, err := swiftcall.Invoke(fn, self, 0, a)
	if err != nil {
		t.Fatalf("call %s: %v", symbol, err)
	}
	return res
}

// typeMetadata resolves a nominal type's metadata by its runtime mangled name.
func typeMetadata(t *testing.T, rt *swiftruntime.Runtime, mangled string) swiftruntime.Type {
	t.Helper()
	typ, err := rt.TypeByMangledName(mangled)
	if err != nil {
		t.Fatalf("metadata for %s: %v", mangled, err)
	}
	return typ
}

// The two protocols this file dispatches through, and the requirement symbols
// whose method descriptors give the slots. A symbol is written down; a slot
// never is.
const (
	shapesProtocol   = "$s12swiftfixture19SwiftwitnessyShapes"
	shapesNullary    = shapesProtocol + "P7nullarySiyF"
	shapesTwoArgs    = shapesProtocol + "P7twoArgsyS2i_SitF"
	shapesBump       = shapesProtocol + "P4bumpyySiF"
	shapesFallible   = shapesProtocol + "P8fallibleyS2iKF"
	shapesSevenArgs  = shapesProtocol + "P9sevenArgsyS2i_S6itF"
	shapesEightArgs  = shapesProtocol + "P9eightArgsyS2i_S7itF"
	shapesChained    = shapesProtocol + "P7chainedyS2iF"
	shapesImplType   = "12swiftfixture17SwiftwitnessyImplV"
	implNullary      = "$s12swiftfixture17SwiftwitnessyImplV7nullarySiyF"
	implTwoArgs      = "$s12swiftfixture17SwiftwitnessyImplV7twoArgsyS2i_SitF"
	implBump         = "$s12swiftfixture17SwiftwitnessyImplV4bumpyySiF"
	implFallible     = "$s12swiftfixture17SwiftwitnessyImplV8fallibleyS2iKF"
	implSevenArgs    = "$s12swiftfixture17SwiftwitnessyImplV9sevenArgsyS2i_S6itF"
	implEightArgs    = "$s12swiftfixture17SwiftwitnessyImplV9eightArgsyS2i_S7itF"
	implChainedOracl = "$s12swiftfixture17SwiftwitnessyImplV09chainedOnC0yS2i_SitFZ"

	inputsProtocol    = "$s12swiftfixture9D1xInputs"
	inputsExchange    = inputsProtocol + "P8exchangeyS2izF"
	inputsFromElement = inputsProtocol + "P11fromElementySi0E0QzF"
	inputsOrigin      = inputsProtocol + "P6originSiyFZ"
	inputsFallible    = inputsProtocol + "P8fallibleyS2iKF"
	inputsChained     = inputsProtocol + "P7chainedyS2iF"

	structImplType   = "12swiftfixture13D1xStructImplV"
	classImplType    = "12swiftfixture12D1xClassImplC"
	oracleExchange   = "$s12swiftfixture13D1xStructImplV14oracleExchangeySi_SitSi_SitFZ"
	oracleFromElem   = "$s12swiftfixture13D1xStructImplV17oracleFromElementyS2i_SitFZ"
	oracleChained    = "$s12swiftfixture13D1xStructImplV13oracleChainedyS2i_SitFZ"
	oracleFallible   = "$s12swiftfixture13D1xStructImplV14oracleFallibleyS2i_SitFZ"
	classFromElemOra = "$s12swiftfixture12D1xClassImplC17oracleFromElementyS2i_SitFZ"
	classChainedOra  = "$s12swiftfixture12D1xClassImplC13oracleChainedyS2i_SitFZ"
	classImplAlloc   = "$s12swiftfixture12D1xClassImplC4baseACSi_tcfC"

	finalBoxCode    = "$s12swiftfixture11D1xFinalBoxC4codeyS2iF"
	finalBoxAlloc   = "$s12swiftfixture11D1xFinalBoxC4seedACSi_tcfC"
	finalBoxOracle  = "$s12swiftfixture11D1xFinalBoxC10oracleCodeyS2i_SitFZ"
	finalBoxType    = "12swiftfixture11D1xFinalBoxC"
	thunkBaseCode   = "$s12swiftfixture12D1xThunkBaseC4codeyS2iF"
	thunkBaseMake   = "$s12swiftfixture12D1xThunkBaseC4makeyS2iFZ"
	thunkBaseType   = "12swiftfixture12D1xThunkBaseC"
	thunkSubType    = "12swiftfixture11D1xThunkSubC"
	thunkSubAlloc   = "$s12swiftfixture11D1xThunkSubC4seedACSi_tcfC"
	thunkCodeOracle = "$s12swiftfixture12D1xThunkBaseC10oracleCodeyS2i_SitFZ"
	thunkSubOracle  = "$s12swiftfixture12D1xThunkBaseC13oracleSubCodeyS2i_SitFZ"
	makeOracle      = "$s12swiftfixture12D1xThunkBaseC10oracleMakeyS2iFZ"
	makeSubOracle   = "$s12swiftfixture12D1xThunkBaseC13oracleSubMakeyS2iFZ"
)

// shapesConformance opens SwiftwitnessyShapes and SwiftwitnessyImpl's
// conformance to it.
func shapesConformance(t *testing.T, rt *swiftruntime.Runtime) (*swiftdispatch.Protocol, swiftdispatch.Conformance) {
	t.Helper()
	p, err := swiftdispatch.OpenProtocol(rt, shapesProtocol, protocolByName(t, "SwiftwitnessyShapes"))
	if err != nil {
		t.Fatalf("OpenProtocol SwiftwitnessyShapes: %v", err)
	}
	c, err := p.Conformance(typeMetadata(t, rt, shapesImplType))
	if err != nil {
		t.Fatalf("conformance: %v", err)
	}
	return p, c
}

func slot(t *testing.T, p *swiftdispatch.Protocol, requirement string) int {
	t.Helper()
	s, err := p.Slot(requirement)
	if err != nil {
		t.Fatalf("Slot(%s): %v", requirement, err)
	}
	return s
}

// TestD1NullaryWitnessAgreesWithSwift is the smallest witness gate there is:
// one requirement, one comparison, and no second call.
//
// It is separate from the six-shape gate below on purpose. A wrong slot is
// caught by a number here — nullary's neighbour is twoArgs, which reads two
// arguments nobody passed and answers with an integer — whereas in a gate that
// goes on to dispatch twelve requirements the run reaches a slot past the end
// of the table and the process dies before any assertion is reported. A tooth
// caught by a number is worth more than the same tooth caught by a fault, and
// this is where that one is collected.
func TestD1NullaryWitnessAgreesWithSwift(t *testing.T) {
	rt := open(t)
	p, c := shapesConformance(t, rt)

	self := int64(41)
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&self)
	selfAddr := uintptr(unsafe.Pointer(&self))

	got, err := c.Call(slot(t, p, shapesNullary), selfAddr, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := callDirect(t, rt, implNullary, selfAddr)
	if got.R1 != want.R1 {
		t.Fatalf("witness nullary = %d, Swift's own entry = %d", int64(got.R1), int64(want.R1))
	}
}

// TestD1WitnessCallsAgreeWithSwift is the D1 gate over the six shapes the
// roadmap names: nullary, arguments, mutation, throwing, stack spill, and the
// associated metadata and witness inputs.
//
// Every case dispatches the requirement through the witness table and compares
// against Swift's own compiled entry point for the same receiver. The oracle is
// Swift; no expected value is written here, so a wrong slot or a wrong
// register is a disagreement rather than a plausible number nobody checks.
func TestD1WitnessCallsAgreeWithSwift(t *testing.T) {
	rt := open(t)
	p, c := shapesConformance(t, rt)

	base := int64(41)
	var self int64 = base
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&self)
	selfAddr := uintptr(unsafe.Pointer(&self))

	t.Run("nullary", func(t *testing.T) {
		got, err := c.Call(slot(t, p, shapesNullary), selfAddr, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := callDirect(t, rt, implNullary, selfAddr)
		if got.R1 != want.R1 {
			t.Fatalf("witness nullary = %d, Swift's own entry = %d", int64(got.R1), int64(want.R1))
		}
	})

	t.Run("arguments", func(t *testing.T) {
		args := []swiftcall.Arg{swiftcall.Int(3), swiftcall.Int(5)}
		got, err := c.Call(slot(t, p, shapesTwoArgs), selfAddr, args)
		if err != nil {
			t.Fatal(err)
		}
		want := callDirect(t, rt, implTwoArgs, selfAddr, 3, 5)
		if got.R1 != want.R1 {
			t.Fatalf("witness twoArgs = %d, Swift's own entry = %d", int64(got.R1), int64(want.R1))
		}
	})

	t.Run("mutation", func(t *testing.T) {
		// bump is mutating: self is inout, and the witness writes
		// through the caller's own storage. Two identical receivers are
		// bumped, one through the witness and one through Swift's own
		// entry, and the storage is compared afterwards.
		var viaWitness, viaSwift int64 = base, base
		var p2 runtime.Pinner
		defer p2.Unpin()
		p2.Pin(&viaWitness)
		p2.Pin(&viaSwift)
		if _, err := c.Call(slot(t, p, shapesBump), uintptr(unsafe.Pointer(&viaWitness)),
			[]swiftcall.Arg{swiftcall.Int(6)}); err != nil {
			t.Fatal(err)
		}
		callDirect(t, rt, implBump, uintptr(unsafe.Pointer(&viaSwift)), 6)
		if viaWitness != viaSwift {
			t.Fatalf("after bump through the witness self = %d, through Swift's own entry = %d", viaWitness, viaSwift)
		}
		if viaWitness == base {
			t.Fatalf("bump left self unchanged at %d, so neither path wrote the caller's storage and the comparison above proves nothing", base)
		}
	})

	t.Run("throwing", func(t *testing.T) {
		s := slot(t, p, shapesFallible)
		ok, err := c.Call(s, selfAddr, []swiftcall.Arg{swiftcall.Int(4)})
		if err != nil {
			t.Fatal(err)
		}
		if ok.Err != 0 {
			t.Fatalf("fallible(4) through the witness reported an error box %#x on the success path", ok.Err)
		}
		want := callDirect(t, rt, implFallible, selfAddr, 4)
		if ok.R1 != want.R1 {
			t.Fatalf("witness fallible(4) = %d, Swift's own entry = %d", int64(ok.R1), int64(want.R1))
		}
		bad, err := c.Call(s, selfAddr, []swiftcall.Arg{swiftcall.Int(^uintptr(0))})
		if err != nil {
			t.Fatal(err)
		}
		if bad.Err == 0 {
			t.Fatal("fallible(-1) through the witness reported no error box, so the error register is not being read")
		}
		rt.ErrorRelease(bad.Err)
		wantBad := callDirect(t, rt, implFallible, selfAddr, -1)
		if wantBad.Err == 0 {
			t.Fatal("Swift's own entry did not throw for -1, so the fixture is not the control it is meant to be")
		}
		rt.ErrorRelease(wantBad.Err)
	})

	t.Run("stack spill", func(t *testing.T) {
		// sevenArgs fills x0-x6, so the Self metadata takes x7 and the
		// witness table is the first stack word. eightArgs fills the
		// integer file, so both spill. Nothing here names a register:
		// the two words are appended after the formals and swiftcall
		// places them.
		seven := []swiftcall.Arg{}
		vals := []int64{1, 2, 3, 4, 5, 6, 7}
		for _, v := range vals {
			seven = append(seven, swiftcall.Int(uintptr(v)))
		}
		got, err := c.Call(slot(t, p, shapesSevenArgs), selfAddr, seven)
		if err != nil {
			t.Fatal(err)
		}
		want := callDirect(t, rt, implSevenArgs, selfAddr, vals...)
		if got.R1 != want.R1 {
			t.Fatalf("witness sevenArgs = %d, Swift's own entry = %d", int64(got.R1), int64(want.R1))
		}

		vals8 := append(append([]int64{}, vals...), 8)
		eight := append(append([]swiftcall.Arg{}, seven...), swiftcall.Int(8))
		got8, err := c.Call(slot(t, p, shapesEightArgs), selfAddr, eight)
		if err != nil {
			t.Fatal(err)
		}
		want8 := callDirect(t, rt, implEightArgs, selfAddr, vals8...)
		if got8.R1 != want8.R1 {
			t.Fatalf("witness eightArgs = %d, Swift's own entry = %d", int64(got8.R1), int64(want8.R1))
		}
	})

	t.Run("associated metadata and witness inputs", func(t *testing.T) {
		// chained has no witness of SwiftwitnessyImpl's own: it is
		// satisfied by the protocol extension's generic body, which
		// re-dispatches through the Self witness table it was handed.
		// It is the only requirement of this protocol that reads either
		// trailing word.
		got, err := c.Call(slot(t, p, shapesChained), selfAddr, []swiftcall.Arg{swiftcall.Int(2)})
		if err != nil {
			t.Fatal(err)
		}
		want := callDirect(t, rt, implChainedOracl, 0, base, 2)
		if got.R1 != want.R1 {
			t.Fatalf("witness chained(2) = %d, Swift's own chainedOnImpl = %d", int64(got.R1), int64(want.R1))
		}
	})
}

// TestD1InOutAndAssociatedTypeInputs is the D1 gate over the two requirement
// shapes the Swiftwitnessy family does not contain: an inout parameter, and a
// parameter whose type is the protocol's own associated type.
//
// Measured: the associated-type parameter arrives by address even when the
// associated type is Swift.Int, because the requirement is lowered against the
// protocol's abstraction pattern. The witness's first instruction dereferences
// it. A caller that passed the value would hand the callee a wild pointer.
func TestD1InOutAndAssociatedTypeInputs(t *testing.T) {
	rt := open(t)
	p, err := swiftdispatch.OpenProtocol(rt, inputsProtocol, protocolByName(t, "D1xInputs"))
	if err != nil {
		t.Fatalf("OpenProtocol D1xInputs: %v", err)
	}
	c, err := p.Conformance(typeMetadata(t, rt, structImplType))
	if err != nil {
		t.Fatalf("conformance: %v", err)
	}

	base := int64(6)
	var pin runtime.Pinner
	defer pin.Unpin()

	t.Run("inout", func(t *testing.T) {
		self := base
		arg := int64(9)
		pin.Pin(&self)
		pin.Pin(&arg)
		got, err := c.Call(slot(t, p, inputsExchange), uintptr(unsafe.Pointer(&self)),
			[]swiftcall.Arg{swiftcall.Int(uintptr(unsafe.Pointer(&arg)))})
		if err != nil {
			t.Fatal(err)
		}
		// oracleExchange returns (result, the argument after the call).
		want := callDirect(t, rt, oracleExchange, 0, base, 9)
		if got.R1 != want.R1 {
			t.Fatalf("witness exchange returned %d, Swift returned %d", int64(got.R1), int64(want.R1))
		}
		if uintptr(arg) != want.R2 {
			t.Fatalf("witness exchange wrote %d back through the inout address, Swift wrote %d", arg, int64(want.R2))
		}
		if arg == 9 {
			t.Fatal("the inout argument is unchanged, so nothing was written back and the comparison above proves nothing")
		}
	})

	t.Run("associated type input", func(t *testing.T) {
		self := base
		elem := int64(4)
		pin.Pin(&self)
		pin.Pin(&elem)
		got, err := c.Call(slot(t, p, inputsFromElement), uintptr(unsafe.Pointer(&self)),
			[]swiftcall.Arg{swiftcall.Int(uintptr(unsafe.Pointer(&elem)))})
		if err != nil {
			t.Fatal(err)
		}
		want := callDirect(t, rt, oracleFromElem, 0, base, 4)
		if got.R1 != want.R1 {
			t.Fatalf("witness fromElement = %d, Swift = %d", int64(got.R1), int64(want.R1))
		}
	})

	t.Run("throwing", func(t *testing.T) {
		self := base
		pin.Pin(&self)
		got, err := c.Call(slot(t, p, inputsFallible), uintptr(unsafe.Pointer(&self)),
			[]swiftcall.Arg{swiftcall.Int(3)})
		if err != nil {
			t.Fatal(err)
		}
		if got.Err != 0 {
			t.Fatalf("D1xInputs.fallible(3) reported an error box %#x on the success path", got.Err)
		}
		want := callDirect(t, rt, oracleFallible, 0, base, 3)
		if got.R1 != want.R1 {
			t.Fatalf("witness fallible = %d, Swift = %d", int64(got.R1), int64(want.R1))
		}
	})

	t.Run("static requirement through the table", func(t *testing.T) {
		// origin's self register carries the conforming type's metadata
		// rather than a receiver. This is the metatype-self shape that
		// nothing in the tree called before D1.
		got, err := c.CallStatic(slot(t, p, inputsOrigin), nil)
		if err != nil {
			t.Fatal(err)
		}
		want := callDirect(t, rt, "$s12swiftfixture13D1xStructImplV6originSiyFZ", c.Metadata())
		if got.R1 != want.R1 {
			t.Fatalf("witness origin = %d, Swift's own entry = %d", int64(got.R1), int64(want.R1))
		}
	})

	t.Run("metadata and witness inputs", func(t *testing.T) {
		// chained's witness is the protocol extension's body, which
		// calls Self.origin() — so it reads the Self metadata for the
		// self register and the Self witness table for the slot. It is
		// the only requirement here that reads either.
		self := base
		pin.Pin(&self)
		got, err := c.Call(slot(t, p, inputsChained), uintptr(unsafe.Pointer(&self)),
			[]swiftcall.Arg{swiftcall.Int(7)})
		if err != nil {
			t.Fatal(err)
		}
		want := callDirect(t, rt, oracleChained, 0, base, 7)
		if got.R1 != want.R1 {
			t.Fatalf("witness chained = %d, Swift = %d", int64(got.R1), int64(want.R1))
		}
	})
}

// TestD1ClassConformerSelfIsTheAddressOfTheReference dispatches the same two
// requirements against a class conformer of the same, unconstrained protocol.
//
// The witness for a class conformer begins with an extra load of the self
// register, because the witness_method convention passes Self indirectly unless
// the protocol is AnyObject-constrained. A generator measured only against
// D1xStructImpl would not see it: for a struct the address of the value is the
// value's storage, so one indirection is right there and wrong here.
func TestD1ClassConformerSelfIsTheAddressOfTheReference(t *testing.T) {
	rt := open(t)
	p, err := swiftdispatch.OpenProtocol(rt, inputsProtocol, protocolByName(t, "D1xInputs"))
	if err != nil {
		t.Fatal(err)
	}
	typ := typeMetadata(t, rt, classImplType)
	c, err := p.Conformance(typ)
	if err != nil {
		t.Fatal(err)
	}

	base := int64(12)
	alloc := callDirect(t, rt, classImplAlloc, typ.Pointer(), base)
	obj := alloc.R1
	if obj == 0 {
		t.Fatal("allocating initializer returned nil")
	}
	defer rt.Release(obj)

	ref := obj
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&ref)
	selfAddr := uintptr(unsafe.Pointer(&ref))

	elem := int64(5)
	pin.Pin(&elem)
	got, err := c.Call(slot(t, p, inputsFromElement), selfAddr,
		[]swiftcall.Arg{swiftcall.Int(uintptr(unsafe.Pointer(&elem)))})
	if err != nil {
		t.Fatal(err)
	}
	want := callDirect(t, rt, classFromElemOra, typ.Pointer(), base, 5)
	if got.R1 != want.R1 {
		t.Fatalf("class conformer fromElement = %d, Swift = %d", int64(got.R1), int64(want.R1))
	}

	chained, err := c.Call(slot(t, p, inputsChained), selfAddr, []swiftcall.Arg{swiftcall.Int(3)})
	if err != nil {
		t.Fatal(err)
	}
	wantChained := callDirect(t, rt, classChainedOra, typ.Pointer(), base, 3)
	if chained.R1 != wantChained.R1 {
		t.Fatalf("class conformer chained = %d, Swift = %d", int64(chained.R1), int64(wantChained.R1))
	}
	runtime.KeepAlive(&ref)
}

// TestD1RouteComesFromTheSymbolTable is the gate over the direct and thunk
// routes.
//
// D1xFinalBox is final, so its method exports its direct symbol and no thunk.
// D1xThunkBase is not final — and not open either, which is the point: under
// -enable-library-evolution the compiler thunks it anyway — so its direct body
// is a local symbol and the only exported entry is the thunk. The route is read
// off the symbol table, and the thunk is then called on a subclass instance and
// must produce the subclass's answer.
func TestD1RouteComesFromTheSymbolTable(t *testing.T) {
	rt := open(t)

	direct, err := swiftdispatch.Resolve(rt, finalBoxCode, swiftcall.SelfPointer)
	if err != nil {
		t.Fatal(err)
	}
	if direct.Route != swiftdispatch.RouteDirect {
		t.Fatalf("D1xFinalBox.code resolved to %s; a final class method exports its direct symbol and no thunk", direct.Route)
	}
	thunked, err := swiftdispatch.Resolve(rt, thunkBaseCode, swiftcall.SelfPointer)
	if err != nil {
		t.Fatal(err)
	}
	if thunked.Route != swiftdispatch.RouteThunk {
		t.Fatalf("D1xThunkBase.code resolved to %s; only its dispatch thunk is exported", thunked.Route)
	}

	finalType := typeMetadata(t, rt, finalBoxType)
	box := callDirect(t, rt, finalBoxAlloc, finalType.Pointer(), 7).R1
	if box == 0 {
		t.Fatal("D1xFinalBox allocating initializer returned nil")
	}
	defer rt.Release(box)
	got, err := swiftdispatch.Call(direct, box, []swiftcall.Arg{swiftcall.Int(3)})
	if err != nil {
		t.Fatal(err)
	}
	want := callDirect(t, rt, finalBoxOracle, finalType.Pointer(), 7, 3)
	if got.R1 != want.R1 {
		t.Fatalf("direct D1xFinalBox.code = %d, Swift = %d", int64(got.R1), int64(want.R1))
	}

	subType := typeMetadata(t, rt, thunkSubType)
	sub := callDirect(t, rt, thunkSubAlloc, subType.Pointer(), 11).R1
	if sub == 0 {
		t.Fatal("D1xThunkSub allocating initializer returned nil")
	}
	defer rt.Release(sub)
	gotSub, err := swiftdispatch.Call(thunked, sub, []swiftcall.Arg{swiftcall.Int(3)})
	if err != nil {
		t.Fatal(err)
	}
	wantSub := callDirect(t, rt, thunkSubOracle, typeMetadata(t, rt, thunkBaseType).Pointer(), 11, 3)
	if gotSub.R1 != wantSub.R1 {
		t.Fatalf("D1xThunkBase.code thunk on a D1xThunkSub = %d, Swift = %d", int64(gotSub.R1), int64(wantSub.R1))
	}
	wantBase := callDirect(t, rt, thunkCodeOracle, typeMetadata(t, rt, thunkBaseType).Pointer(), 11, 3)
	if wantBase.R1 == wantSub.R1 {
		t.Fatal("D1xThunkBase and D1xThunkSub answer the same, so this pair cannot tell the thunk from the superclass body")
	}
}

// TestD1StaticMetatypeCallSelectsTheOverride is the gate over the
// static-metatype route: an overridable class method, whose thunk indexes the
// vtable straight out of the self register.
//
// The register is confirmed here rather than assumed: the same thunk is called
// twice with nothing different but the metadata in the self register, and the
// two answers are the base's and the subclass's. A zero in that register is
// refused by name, because the fault it would otherwise produce is at whatever
// address the vtable slot happens to be.
func TestD1StaticMetatypeCallSelectsTheOverride(t *testing.T) {
	rt := open(t)
	e, err := swiftdispatch.Resolve(rt, thunkBaseMake, swiftcall.SelfMetatype)
	if err != nil {
		t.Fatal(err)
	}
	if e.Route != swiftdispatch.RouteThunk {
		t.Fatalf("D1xThunkBase.make resolved to %s; an overridable class method exports only its thunk", e.Route)
	}
	baseType := typeMetadata(t, rt, thunkBaseType)
	subType := typeMetadata(t, rt, thunkSubType)

	got, err := swiftdispatch.CallStatic(e, baseType.Pointer(), []swiftcall.Arg{swiftcall.Int(5)})
	if err != nil {
		t.Fatal(err)
	}
	want := callDirect(t, rt, makeOracle, baseType.Pointer(), 5)
	if got.R1 != want.R1 {
		t.Fatalf("make with D1xThunkBase metadata = %d, Swift = %d", int64(got.R1), int64(want.R1))
	}

	gotSub, err := swiftdispatch.CallStatic(e, subType.Pointer(), []swiftcall.Arg{swiftcall.Int(5)})
	if err != nil {
		t.Fatal(err)
	}
	wantSub := callDirect(t, rt, makeSubOracle, baseType.Pointer(), 5)
	if gotSub.R1 != wantSub.R1 {
		t.Fatalf("make with D1xThunkSub metadata = %d, Swift = %d", int64(gotSub.R1), int64(wantSub.R1))
	}
	if got.R1 == gotSub.R1 {
		t.Fatal("both metatypes gave the same answer, so the self register is not what selected the override")
	}

	if _, err := swiftdispatch.CallStatic(e, 0, []swiftcall.Arg{swiftcall.Int(5)}); err == nil {
		t.Fatal("a metatype call with a zero self register was made rather than refused")
	}
}

// TestD1RequirementOrderIsRetainedAndIsNotAnIndex checks the two halves of the
// order contract: the printed order is retained, and it is not what the slots
// come from.
func TestD1RequirementOrderIsRetainedAndIsNotAnIndex(t *testing.T) {
	rt := open(t)
	p, err := swiftdispatch.OpenProtocol(rt, inputsProtocol, protocolByName(t, "D1xInputs"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range p.Requirements() {
		names = append(names, string(r.Kind)+" "+r.Name)
	}
	want := []string{
		"associatedtype Element",
		"func exchange",
		"func fromElement",
		"func origin",
		"func fallible",
		"func chained",
	}
	if len(names) != len(want) {
		t.Fatalf("retained requirement order = %v, printed order = %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("retained requirement order = %v, printed order = %v", names, want)
		}
	}

	// The printed position of chained is 5 counting from one, or 4 among
	// the value requirements. Its slot is neither: the associated type
	// takes a slot of its own ahead of every value requirement. So a slot
	// derived from a printed position would be wrong here, and is not.
	got := slot(t, p, inputsChained)
	if got == 5 || got == 4 {
		t.Fatalf("chained's slot is %d, which is its printed position; the slot must come from (Tq-TL)/8", got)
	}
	seen := map[int]string{}
	for _, r := range []string{inputsExchange, inputsFromElement, inputsOrigin, inputsFallible, inputsChained} {
		s := slot(t, p, r)
		if s < 1 {
			t.Fatalf("%s has slot %d; slot 0 is the conformance descriptor", r, s)
		}
		if prev, ok := seen[s]; ok {
			t.Fatalf("%s and %s both compute slot %d", prev, r, s)
		}
		seen[s] = r
	}
}

// TestD1UnrecoverableRequirementOrderIsRefusedByName is the refusal side. A
// refining protocol's table leads with a slot holding the inherited protocol's
// witness table, and the inherited requirements are printed in the other
// protocol's body, so the printed body here is not the requirement list.
func TestD1UnrecoverableRequirementOrderIsRefusedByName(t *testing.T) {
	rt := open(t)
	refined := protocolByName(t, "T2axRefined")
	if refined.RequirementOrderWhy == "" {
		t.Fatal("T2axRefined refines T2axValue and its requirement order was recorded as recoverable")
	}
	_, err := swiftdispatch.OpenProtocol(rt, "$s12swiftfixture11T2axRefined", refined)
	if err == nil {
		t.Fatal("a protocol whose requirement order is not recoverable was opened rather than refused")
	}
	if got := err.Error(); !contains(got, "refines") {
		t.Fatalf("the refusal does not name the shape: %s", got)
	}
	marker := protocolByName(t, "T2axMarker")
	if marker.RequirementOrderWhy == "" {
		t.Fatal("T2axMarker is a @_marker protocol and its requirement order was recorded as recoverable")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestProtocolSlotAndConformanceEntryRejectOutOfBounds(t *testing.T) {
	rt := open(t)
	eqProto, err := swiftdispatch.OpenProtocol(rt, "$sSQ", swiftdispatch.ProtocolSpec{Name: "Equatable"})
	if err != nil {
		t.Fatalf("OpenProtocol(Equatable): %v", err)
	}

	// CustomStringConvertible.description is a requirement of a different
	// protocol and computes an out-of-bounds slot relative to Equatable's TL.
	if slot, err := eqProto.Slot("$ss23CustomStringConvertibleP11descriptionSSvg"); err == nil {
		t.Fatalf("Equatable.Slot(CustomStringConvertible.description) = %d, want error", slot)
	}

	intT := typeMetadata(t, rt, "Si")
	conf, err := eqProto.Conformance(intT)
	if err != nil {
		t.Fatalf("Equatable.Conformance(Int): %v", err)
	}
	if _, err := conf.Entry(1); err != nil {
		t.Fatalf("Equatable.Entry(1): %v", err)
	}

	var x int64 = 42
	var pin runtime.Pinner
	pin.Pin(&x)
	defer pin.Unpin()
	for _, badSlot := range []int{0, -1, 2, 1073} {
		if _, err := conf.Entry(badSlot); err == nil {
			t.Errorf("Equatable.Entry(%d) succeeded, want out-of-bounds error", badSlot)
		}
		if _, err := conf.Call(badSlot, uintptr(unsafe.Pointer(&x)), nil); err == nil {
			t.Errorf("Equatable.Call(%d) succeeded, want out-of-bounds error", badSlot)
		}
		if _, err := conf.CallStatic(badSlot, nil); err == nil {
			t.Errorf("Equatable.CallStatic(%d) succeeded, want out-of-bounds error", badSlot)
		}
	}

	// Fixture protocol SwiftwitnessyShapes has 12 requirements: slot 12 is
	// valid and slot 13 must be rejected.
	_, shapesConf := shapesConformance(t, rt)
	if _, err := shapesConf.Entry(12); err != nil {
		t.Errorf("SwiftwitnessyShapes.Entry(12): %v", err)
	}
	if _, err := shapesConf.Entry(13); err == nil {
		t.Error("SwiftwitnessyShapes.Entry(13) succeeded, want out-of-bounds error")
	}
}
