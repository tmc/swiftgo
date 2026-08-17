//go:build darwin && arm64

package swiftexistential_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftexistential"
	"github.com/tmc/swiftgo/swiftruntime"
)

// The fixture's existential family. Each name is the runtime mangled name of a
// protocol type, not a symbol: it has no "$s" prefix because it names a type
// rather than an entry point.
const (
	anyT2axValue     = "12swiftfixture9T2axValue_p"
	anyT2axClassOnly = "12swiftfixture13T2axClassOnly_p"
	anyCustomValue   = "12swiftfixture19CustomValueProtocol_p"
)

// The fixture entry points this file measures against.
const (
	symMakeInline = "$s12swiftfixture14t2axMakeInlineyAA9T2axValue_pSiF"
	symMakeBoxed  = "$s12swiftfixture13t2axMakeBoxedyAA9T2axValue_pSiF"
	symMakeWeak   = "$s12swiftfixture12t2axMakeWeakyAA9T2axValue_pSiF"
	symCall       = "$s12swiftfixture8t2axCallySiAA9T2axValue_pF"
	symGoneCount  = "$s12swiftfixture13t2axGoneCountSiyF"
	symResetCount = "$s12swiftfixture14t2axResetCountSiyF"
)

var libPath string

func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "swiftfixture")
	if err != nil {
		fmt.Fprintf(os.Stderr, "temp dir: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	libPath = filepath.Join(tmpDir, "libswiftfixture.dylib")
	src := filepath.Join("..", "internal", "fixture", "fixture.swift")
	cmd := exec.Command("swiftc", "-language-mode", "5", "-emit-library",
		"-enable-library-evolution", "-module-name", "swiftfixture", "-o", libPath, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "swiftc: %v\n%s\n", err, out)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// open loads the fixture image into the Swift runtime. The handle is
// deliberately never closed: metadata and resolved symbols are valid only while
// the image is mapped.
func open(t *testing.T) *swiftruntime.Runtime {
	t.Helper()
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	if err := rt.Load(libPath); err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	return rt
}

func fixtureSymbol(t *testing.T, symbol string) uintptr {
	t.Helper()
	handle, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen: %v", err)
	}
	fn, err := dl.Dlsym(handle, symbol)
	if err != nil {
		t.Fatalf("Dlsym %s: %v", symbol, err)
	}
	return fn
}

// makePlan is how "any P" comes back from Swift: the container is written
// through the indirect-result register into storage the caller owns, and the
// caller owes the destroy.
var makePlan = swiftcall.Plan{
	Symbol:         "t2axMake",
	IndirectResult: true,
	Args:           []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
}

// callPlan is how "any P" goes in: one integer register holding the address of
// the container, +0 guaranteed.
var callPlan = swiftcall.Plan{
	Symbol: "t2axCall",
	Args:   []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
	Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
}

var readPlan = swiftcall.Plan{
	Symbol: "t2axGoneCount",
	Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
}

// harness holds everything the cases below share: the builder for
// any swiftfixture.T2axValue and the fixture's deinit counter.
type harness struct {
	t     *testing.T
	build *swiftexistential.Builder
	call  uintptr
	gone  uintptr
	reset uintptr
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	rt := open(t)
	b, err := swiftexistential.NewBuilder(rt, anyT2axValue)
	if err != nil {
		t.Fatalf("NewBuilder(%s): %v", anyT2axValue, err)
	}
	h := &harness{
		t:     t,
		build: b,
		call:  fixtureSymbol(t, symCall),
		gone:  fixtureSymbol(t, symGoneCount),
		reset: fixtureSymbol(t, symResetCount),
	}
	h.resetGone()
	return h
}

// make calls one of the fixture's factories, which returns "any T2axValue" at
// +1 into a container this harness owns.
func (h *harness) make(symbol string, code int) *swiftexistential.Value {
	h.t.Helper()
	v, err := h.build.New()
	if err != nil {
		h.t.Fatalf("New: %v", err)
	}
	if _, err := makePlan.Execute(fixtureSymbol(h.t, symbol), 0, uintptr(v.Pointer()),
		[]swiftcall.Arg{swiftcall.Int(uintptr(code))}); err != nil {
		h.t.Fatalf("%s: %v", symbol, err)
	}
	v.SetInitialized()
	return v
}

func (h *harness) swiftCall(v *swiftexistential.Value) int {
	h.t.Helper()
	r, err := callPlan.Execute(h.call, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(v.Pointer()))})
	if err != nil {
		h.t.Fatalf("t2axCall: %v", err)
	}
	return int(r.R1)
}

func (h *harness) goneCount() int {
	h.t.Helper()
	r, err := readPlan.Execute(h.gone, 0, 0, nil)
	if err != nil {
		h.t.Fatalf("t2axGoneCount: %v", err)
	}
	return int(r.R1)
}

func (h *harness) resetGone() {
	h.t.Helper()
	if _, err := readPlan.Execute(h.reset, 0, 0, nil); err != nil {
		h.t.Fatalf("t2axResetCount: %v", err)
	}
}

// residencies are the payloads the two-residency gate runs. They are a
// controlled set: every one is non-trivial and holds no more than one tracker,
// so the only thing that separates them is where the payload lives.
var residencies = []struct {
	name string
	// symbol is the factory that produces a container holding this payload.
	symbol string
	// payload is the dynamic type the container must report.
	payload string
	// boxed is the residency the payload's value witness flag must report.
	boxed bool
	// tracked says the payload holds a T2axTracker, so destroying it is
	// exactly one deinit. T2axWeak holds none.
	tracked bool
}{
	{name: "inline", symbol: symMakeInline, payload: "swiftfixture.T2axInline", boxed: false, tracked: true},
	{name: "boxed", symbol: symMakeBoxed, payload: "swiftfixture.T2axBoxed", boxed: true, tracked: true},
	{name: "boxed at the inline candidate's own size", symbol: symMakeWeak, payload: "swiftfixture.T2axWeak", boxed: true, tracked: false},
}

// TestT2aContainerShape measures the container this package writes into, and
// the two shapes it refuses.
//
// The size is not documentation here: NewBuilder reads it out of the
// existential type's own value witness table and refuses anything that is not
// the forty-byte opaque form. The class-constrained case is the one that
// matters, because its container is sixteen bytes and the opaque layout would
// write the metadata word twenty-four bytes past its end.
func TestT2aContainerShape(t *testing.T) {
	rt := open(t)
	b, err := swiftexistential.NewBuilder(rt, anyT2axValue)
	if err != nil {
		t.Fatalf("NewBuilder(%s): %v", anyT2axValue, err)
	}
	typ := b.Type()
	if got, want := typ.Kind(), swiftruntime.KindExistential; got != want {
		t.Errorf("kind = %v, want %v", got, want)
	}
	if got := typ.Layout().Size; got != swiftexistential.ContainerSize {
		t.Errorf("container size = %d, want %d", got, swiftexistential.ContainerSize)
	}
	if got, want := typ.Name(), "swiftfixture.T2axValue"; got != want {
		t.Errorf("name = %q, want %q", got, want)
	}

	// The whole family the fixture declares, printed so the container
	// sizes this slice is written against are produced by the tree that
	// ships rather than quoted from somewhere else.
	for _, mangled := range []string{
		anyT2axValue,
		anyCustomValue,
		"12swiftfixture18SwiftwitnessxThree_p",
		anyT2axClassOnly,
		"12swiftfixture9T2axAssoc_p",
	} {
		m, err := rt.TypeByMangledName(mangled)
		if err != nil {
			t.Fatalf("%s: %v", mangled, err)
		}
		l := m.Layout()
		t.Logf("%-40s kind=%v name=%q size=%d stride=%d align=%d", mangled, m.Kind(), m.Name(), l.Size, l.Stride, l.Alignment)
	}

	// The class-constrained refusal, backed by the measured number rather
	// than by a worry.
	classOnly, err := rt.TypeByMangledName(anyT2axClassOnly)
	if err != nil {
		t.Fatalf("class-constrained metadata: %v", err)
	}
	if got := classOnly.Layout().Size; got != 16 {
		t.Errorf("any T2axClassOnly is %d bytes; the refusal below is written against 16", got)
	}
	if _, err := swiftexistential.NewBuilder(rt, anyT2axClassOnly); err == nil {
		t.Fatal("NewBuilder accepted a class-constrained protocol, whose container is a different shape")
	} else if got, want := err.Error(),
		"swiftexistential: 12swiftfixture13T2axClassOnly_p has a 16-byte container; only the 40-byte single-protocol opaque container is measured"; got != want {
		t.Errorf("refusal = %q, want %q", got, want)
	}
}

// TestT2aBothResidencies is the two-residency gate.
//
// It requires that the pair lands on opposite sides and that the side each one
// lands on is read from the value witness flag rather than from its size. The
// third row is what makes that distinction load-bearing: T2axWeak is exactly as
// wide as T2axInline and is boxed anyway.
func TestT2aBothResidencies(t *testing.T) {
	h := newHarness(t)

	sizes := map[string]uintptr{}
	seen := map[bool]string{}
	for _, c := range residencies {
		t.Run(c.name, func(t *testing.T) {
			v := h.make(c.symbol, 1)
			defer func() {
				if err := v.Destroy(); err != nil {
					t.Errorf("Destroy: %v", err)
				}
			}()
			payload, err := v.PayloadType()
			if err != nil {
				t.Fatalf("PayloadType: %v", err)
			}
			if got := payload.Name(); got != c.payload {
				t.Fatalf("payload type = %q, want %q", got, c.payload)
			}
			boxed, err := v.Boxed()
			if err != nil {
				t.Fatalf("Boxed: %v", err)
			}
			if boxed != c.boxed {
				t.Errorf("boxed = %v, want %v", boxed, c.boxed)
			}
			layout := payload.Layout()
			// The pair is controlled: every payload here is
			// non-trivial, so residency is the only difference
			// between them and a gate that passed for one because
			// the other was trivial is not possible.
			if layout.Trivial {
				t.Errorf("%s is trivial; it witnesses no ownership and does not belong in this pair", c.payload)
			}
			sizes[c.name] = layout.Size
			seen[boxed] = c.name
			vwt, ok := payload.VWT()
			if !ok {
				t.Fatalf("%s has no value witness table", c.payload)
			}
			t.Logf("%-24s size=%2d stride=%2d flags=%#08x pod=%v bwTake=%v inline=%v",
				c.payload, layout.Size, layout.Stride, vwt.Flags, layout.Trivial, layout.BitwiseTakable, layout.Inline)
		})
	}

	if len(seen) != 2 {
		t.Fatalf("every candidate is %v; a pair that shares a residency has tested one case", seen)
	}
	// The refutation of the size threshold, asserted rather than described:
	// two payloads of the same width on opposite sides of the decision.
	inline, boxed := sizes["inline"], sizes["boxed at the inline candidate's own size"]
	if inline == 0 || boxed == 0 {
		t.Fatal("a candidate did not run, so the size comparison below proves nothing")
	}
	if inline != boxed {
		t.Errorf("the inline candidate is %d bytes and the boxed-at-the-same-size one is %d; "+
			"they must be equal, or a size threshold would sort them correctly by accident", inline, boxed)
	}
}

// TestT2aPayloadIndirection is the section 3.2 gate: the one indirection that
// separates the value from the box, in both directions, with the wrong answers
// measured rather than imagined.
func TestT2aPayloadIndirection(t *testing.T) {
	h := newHarness(t)
	for _, c := range residencies {
		t.Run(c.name, func(t *testing.T) {
			const code = 0xC0FFEE
			v := h.make(c.symbol, code)
			defer v.Destroy()

			p, err := v.Payload()
			if err != nil {
				t.Fatalf("Payload: %v", err)
			}
			if got := *(*int)(p); got != code {
				t.Fatalf("the payload's first word is %d, want %d", got, code)
			}
			// The container's first word read as the value. For an
			// inline payload that is the value; for a boxed one it
			// is the box address, and the mistake returns a
			// plausible integer with no fault.
			word := *(*int)(v.Pointer())
			if c.boxed {
				if word == code {
					t.Fatal("the container's first word is the value, so this payload is not boxed after all " +
						"and the under-indirection below is not being measured")
				}
				t.Logf("under-indirected: the first word reads %d where the value is %d", word, code)
			} else if word != code {
				t.Fatalf("an inline payload's first word is %d, want %d", word, code)
			}

			if got, want := h.swiftCall(v), code*7+3; got != want {
				t.Errorf("t2axCall = %d, want %d", got, want)
			}
		})
	}
}

// TestT2aOwnershipLedger is the lifetime-count gate, and it is the reason this
// slice has one at all: every operation below returns the right answer whether
// or not the ownership is right. Only the counter can tell a leak from a
// correct release, and only a fault can tell a double free — sometimes.
//
// The ledger is five checkpoints per residency. A copy is a second owned
// container, so it moves nothing; a take moves the obligation rather than
// duplicating it; and the deinit lands on the second destroy, not the first.
func TestT2aOwnershipLedger(t *testing.T) {
	for _, c := range residencies {
		if !c.tracked {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.resetGone()
			if got := h.goneCount(); got != 0 {
				t.Fatalf("the counter starts at %d, so nothing below is arithmetic", got)
			}

			src := h.make(c.symbol, 5)
			if got := h.goneCount(); got != 0 {
				t.Fatalf("after make: gone = %d, want 0", got)
			}

			cp, err := src.Copy()
			if err != nil {
				t.Fatalf("Copy: %v", err)
			}
			if got := h.goneCount(); got != 0 {
				t.Fatalf("after copy: gone = %d, want 0", got)
			}
			// A copy is a container of its own and Swift must accept
			// it as one: a copy that shared the source's box without
			// retaining it would answer correctly here and be a
			// double free at the second destroy.
			if got, want := h.swiftCall(cp), 5*7+3; got != want {
				t.Errorf("t2axCall(copy) = %d, want %d", got, want)
			}

			moved, err := cp.Take()
			if err != nil {
				t.Fatalf("Take: %v", err)
			}
			if got := h.goneCount(); got != 0 {
				t.Fatalf("after take: gone = %d, want 0", got)
			}
			if got, want := h.swiftCall(moved), 5*7+3; got != want {
				t.Errorf("t2axCall(taken) = %d, want %d", got, want)
			}
			// The source of a take holds nothing. Destroying it is a
			// no-op, and if it were not, the count below would be 2.
			if err := cp.Destroy(); err != nil {
				t.Fatalf("Destroy of a taken-from container: %v", err)
			}

			if err := moved.Destroy(); err != nil {
				t.Fatalf("Destroy: %v", err)
			}
			if got := h.goneCount(); got != 0 {
				t.Fatalf("after destroying one of the two owned containers: gone = %d, want 0", got)
			}

			if err := src.Destroy(); err != nil {
				t.Fatalf("Destroy: %v", err)
			}
			if got := h.goneCount(); got != 1 {
				t.Fatalf("after destroying both: gone = %d, want 1", got)
			}
		})
	}
}

// TestT2aArgumentIsGuaranteed measures the convention an "any P" parameter
// travels under. The callee does not consume the container: it can be called
// twice and the caller still owes exactly one destroy.
//
// A binding written against the other convention would be a double free if the
// callee did consume it, or a leak if it did not, and neither shows up in the
// value the call returns.
func TestT2aArgumentIsGuaranteed(t *testing.T) {
	for _, c := range residencies {
		if !c.tracked {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.resetGone()
			v := h.make(c.symbol, 11)
			want := 11*7 + 3
			for i := range 2 {
				if got := h.swiftCall(v); got != want {
					t.Fatalf("call %d = %d, want %d", i+1, got, want)
				}
				if got := h.goneCount(); got != 0 {
					t.Fatalf("after call %d: gone = %d, want 0; the callee consumed the container", i+1, got)
				}
			}
			if err := v.Destroy(); err != nil {
				t.Fatalf("Destroy: %v", err)
			}
			if got := h.goneCount(); got != 1 {
				t.Fatalf("after the caller's destroy: gone = %d, want 1", got)
			}
		})
	}
}

// TestT2aWitnessTableIsTheProtocolsOwn checks the third word of the container.
// It is what the callee dispatches through, and two containers holding
// different payloads must carry different tables: one table for both would mean
// the container is not carrying the payload's conformance at all.
func TestT2aWitnessTableIsTheProtocolsOwn(t *testing.T) {
	h := newHarness(t)
	tables := map[string]uintptr{}
	for _, c := range residencies {
		v := h.make(c.symbol, 1)
		wt, err := v.WitnessTable()
		if err != nil {
			t.Fatalf("%s: WitnessTable: %v", c.name, err)
		}
		if wt == 0 {
			t.Fatalf("%s: the container carries a nil witness table", c.name)
		}
		for other, seen := range tables {
			if seen == wt {
				t.Errorf("%s and %s carry the same witness table %#x", c.name, other, wt)
			}
		}
		tables[c.name] = wt
		v.Destroy()
	}
}

// TestT2aTheLedgerMoversCarryTrivialInlinePayloads is the honesty gate on the
// two declarations T2a moves from refused to accepted.
//
// callExistential and swiftwitnessxCallThree are the ledger movement, and their
// containers work. But both payloads are trivial and inline, so neither
// witnesses any ownership at all: there is no deinit to count and no box to
// leak. The ownership evidence is t2axCall over T2axInline and T2axBoxed, and
// this gate exists so that nobody later reads the movers' green as the
// ownership gate's green. It fails if either payload ever becomes non-trivial,
// which is the point at which that reading would silently become true.
func TestT2aTheLedgerMoversCarryTrivialInlinePayloads(t *testing.T) {
	rt := open(t)
	for _, c := range []struct {
		mangled, symbol, payload string
	}{
		{anyCustomValue, "$s12swiftfixture14t2axMakeCustomyAA0D13ValueProtocol_pSiF", "swiftfixture.ConcreteCustomValue"},
		{"12swiftfixture18SwiftwitnessxThree_p", "$s12swiftfixture20t2axMakeWitnessThreeyAA013SwiftwitnessxE0_pSiF", "swiftfixture.SwiftwitnessxImpl"},
	} {
		t.Run(c.payload, func(t *testing.T) {
			b, err := swiftexistential.NewBuilder(rt, c.mangled)
			if err != nil {
				t.Fatalf("NewBuilder(%s): %v", c.mangled, err)
			}
			v, err := b.New()
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			if _, err := makePlan.Execute(fixtureSymbol(t, c.symbol), 0, uintptr(v.Pointer()),
				[]swiftcall.Arg{swiftcall.Int(7)}); err != nil {
				t.Fatalf("%s: %v", c.symbol, err)
			}
			v.SetInitialized()
			defer v.Destroy()

			payload, err := v.PayloadType()
			if err != nil {
				t.Fatalf("PayloadType: %v", err)
			}
			if got := payload.Name(); got != c.payload {
				t.Fatalf("payload type = %q, want %q", got, c.payload)
			}
			l := payload.Layout()
			if !l.Trivial {
				t.Errorf("%s is non-trivial; it now witnesses ownership, and the record's claim that these two movers do not is stale", c.payload)
			}
			if !l.Inline {
				t.Errorf("%s is boxed; the record describes both movers as inline", c.payload)
			}
			t.Logf("%-34s size=%d stride=%d trivial=%v inline=%v", c.payload, l.Size, l.Stride, l.Trivial, l.Inline)
		})
	}
}

// TestT2aBuilderRefusesAMismatch covers the guards NewBuilder makes that no
// fixture protocol reaches: a name that resolves to something that is not an
// existential at all.
func TestT2aBuilderRefusesAMismatch(t *testing.T) {
	rt := open(t)
	if _, err := swiftexistential.NewBuilder(rt, "Si"); err == nil {
		t.Fatal("NewBuilder accepted Swift.Int as an existential")
	}
	if _, err := swiftexistential.NewBuilder(rt, ""); err == nil {
		t.Fatal("NewBuilder accepted an empty mangled name")
	}
	if _, err := swiftexistential.NewBuilder(nil, anyT2axValue); err == nil {
		t.Fatal("NewBuilder accepted a nil runtime")
	}
	// A protocol the fixture declares and this file does not otherwise use,
	// so the accepted path is exercised for more than one protocol.
	if _, err := swiftexistential.NewBuilder(rt, anyCustomValue); err != nil {
		t.Errorf("NewBuilder(%s): %v", anyCustomValue, err)
	}
}
