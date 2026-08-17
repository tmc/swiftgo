//go:build darwin && arm64

package swiftopaque_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftopaque"
	"github.com/tmc/swiftgo/swiftruntime"
)

// The fixture entry points this file measures against.
//
// The first three are the provenance trio: their signatures are identical
// apart from the name, and their underlying types are not.
const (
	symOpaqueDirect   = "$s12swiftfixture16t2bxOpaqueDirectyQrSiF"
	symOpaqueIndirect = "$s12swiftfixture18t2bxOpaqueIndirectyQrSiF"
	symOpaqueOwned    = "$s12swiftfixture15t2bxOpaqueOwnedyQrSiF"
	symOpaquePair     = "$s12swiftfixture14t2bxOpaquePairyQr_QR_tSiF"
	symOpaqueCode     = "$s12swiftfixture14t2bxOpaqueCodeySixAA19CustomValueProtocolRzlF"
	symOrderCode      = "$s12swiftfixture13t2bxOrderCodeyQrSi_S2itAA04T2bxC0RzAaCR_r0_lF"
	symEraseDirect    = "$s12swiftfixture15t2bxEraseDirectyAA12T2bxAnyValueVSiF"
	symEraseWide      = "$s12swiftfixture13t2bxEraseWideyAA12T2bxAnyValueVSiF"
	symAnyValueCode   = "$s12swiftfixture16t2bxAnyValueCodeySiAA04T2bxcD0VF"
	symGoneCount      = "$s12swiftfixture13t2axGoneCountSiyF"
	symResetCount     = "$s12swiftfixture14t2axResetCountSiyF"

	protoCustomValue = "$s12swiftfixture19CustomValueProtocolMp"
	protoOrder       = "$s12swiftfixture9T2bxOrderMp"

	nameOrderA   = "12swiftfixture10T2bxOrderAV"
	nameOrderB   = "12swiftfixture10T2bxOrderBV"
	nameAnyValue = "12swiftfixture12T2bxAnyValueV"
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

// A rig is the fixture, loaded twice: as an image, whose dlsym finds the
// function symbols and the opaque type descriptors beside them, and into the
// Swift runtime, whose metadata lookups answer everything else.
type rig struct {
	t     *testing.T
	image *swiftcall.Image
	rt    *swiftruntime.Runtime
}

func newRig(t *testing.T) *rig {
	t.Helper()
	// The image is opened globally and never closed: a descriptor address
	// and the metadata read through it are valid only while it is mapped.
	image, err := swiftcall.Open(libPath)
	if err != nil {
		t.Fatalf("open fixture image: %v", err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	t.Cleanup(rt.Close)
	if err := rt.Load(libPath); err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	return &rig{t: t, image: image, rt: rt}
}

func (r *rig) symbol(name string) uintptr {
	r.t.Helper()
	addr, err := r.image.Symbol(name)
	if err != nil {
		r.t.Fatalf("resolve %s: %v", name, err)
	}
	return addr
}

func (r *rig) open(symbol string, results int) *swiftopaque.Function {
	r.t.Helper()
	f, err := swiftopaque.Open(r.rt, r.image, symbol, results)
	if err != nil {
		r.t.Fatalf("Open %s: %v", symbol, err)
	}
	return f
}

func (r *rig) protocol(symbol string) swiftruntime.Protocol {
	r.t.Helper()
	p, err := r.rt.ProtocolBySymbol(symbol)
	if err != nil {
		r.t.Fatalf("protocol %s: %v", symbol, err)
	}
	return p
}

func (r *rig) typeNamed(mangled string) swiftruntime.Type {
	r.t.Helper()
	typ, err := r.rt.TypeByMangledName(mangled)
	if err != nil {
		r.t.Fatalf("metadata %s: %v", mangled, err)
	}
	return typ
}

// call1 calls a fixture function of one Int argument returning an Int.
func (r *rig) call1(symbol string, arg int) int {
	r.t.Helper()
	res, err := swiftcall.Invoke(r.symbol(symbol), 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(arg))})
	if err != nil {
		r.t.Fatalf("call %s: %v", symbol, err)
	}
	return int(res.R1)
}

// call0 calls a fixture function of no arguments returning an Int.
func (r *rig) call0(symbol string) int {
	r.t.Helper()
	res, err := swiftcall.Invoke(r.symbol(symbol), 0, 0, nil)
	if err != nil {
		r.t.Fatalf("call %s: %v", symbol, err)
	}
	return int(res.R1)
}

// code reads an opaque value back through CustomValueProtocol, using the
// metadata the descriptor supplied and the witness table a conformance query
// found. It is the only way the value's behaviour is observable: nothing here
// names its type.
func (r *rig) code(v *swiftopaque.Value) int {
	r.t.Helper()
	args, err := v.Arguments(r.protocol(protoCustomValue))
	if err != nil {
		r.t.Fatalf("arguments: %v", err)
	}
	res, err := swiftopaque.Call(r.symbol(symOpaqueCode), args, swiftcall.Int(uintptr(v.Pointer())))
	if err != nil {
		r.t.Fatalf("t2bxOpaqueCode: %v", err)
	}
	return int(res.R1)
}

// TestT2bUnderlyingComesFromTheDescriptor is the provenance gate.
//
// The three declarations below are spelled "(Swift.Int) -> some
// swiftfixture.CustomValueProtocol" and differ only in their names. Their
// underlying types differ in name, in size, in residency and in triviality, so
// no answer derived from the spelling — nor from the protocol's conformers,
// nor from a size rule — produces this table. Deleting the descriptor read and
// answering with the protocol's canonical conformer reddens two of the three
// rows.
func TestT2bUnderlyingComesFromTheDescriptor(t *testing.T) {
	r := newRig(t)
	cases := []struct {
		symbol  string
		name    string
		size    uintptr
		inline  bool
		trivial bool
		code    int
	}{
		{symOpaqueDirect, "swiftfixture.ConcreteCustomValue", 8, true, true, 105},
		{symOpaqueIndirect, "swiftfixture.T2bxWideValue", 40, false, true, 235},
		{symOpaqueOwned, "swiftfixture.T2bxOwnedValue", 8, true, false, 305},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := r.open(tc.symbol, 1)
			typ, err := f.Underlying(nil, 0)
			if err != nil {
				t.Fatalf("Underlying: %v", err)
			}
			layout := typ.Layout()
			if got := typ.Name(); got != tc.name {
				t.Errorf("underlying type = %q, want %q", got, tc.name)
			}
			if layout.Size != tc.size {
				t.Errorf("size = %d, want %d", layout.Size, tc.size)
			}
			if layout.Inline != tc.inline {
				t.Errorf("inline = %v, want %v", layout.Inline, tc.inline)
			}
			if layout.Trivial != tc.trivial {
				t.Errorf("trivial = %v, want %v", layout.Trivial, tc.trivial)
			}
			v, err := f.Call(nil, swiftcall.Int(5))
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			defer func() {
				if err := v.Destroy(); err != nil {
					t.Errorf("Destroy: %v", err)
				}
			}()
			if got := r.code(v); got != tc.code {
				t.Errorf("value read back through the protocol = %d, want %d", got, tc.code)
			}
		})
	}
}

// TestT2bDescriptorIndexIsBounded covers the runtime's silent index.
//
// swift_getOpaqueTypeMetadata neither bounds-checks the index nor type-checks
// what it returns: a single-result descriptor asked for index 1 hands back the
// conformance entry as though it were metadata, with no error. The bound comes
// from the signature, stated at Open, so the mistake is refused before the
// runtime is asked. The pair, which really does declare two, resolves both.
func TestT2bDescriptorIndexIsBounded(t *testing.T) {
	r := newRig(t)
	one := r.open(symOpaqueDirect, 1)
	if _, err := one.Underlying(nil, 1); err == nil {
		t.Fatal("index 1 of a single-result descriptor was accepted")
	} else {
		t.Logf("refused: %v", err)
	}
	if _, err := one.Underlying(nil, -1); err == nil {
		t.Fatal("index -1 was accepted")
	}
	pair := r.open(symOpaquePair, 2)
	want := []string{"swiftfixture.ConcreteCustomValue", "swiftfixture.T2bxWideValue"}
	for i, name := range want {
		typ, err := pair.Underlying(nil, i)
		if err != nil {
			t.Fatalf("pair index %d: %v", i, err)
		}
		if got := typ.Name(); got != name {
			t.Errorf("pair index %d = %q, want %q", i, got, name)
		}
	}
	if _, err := pair.Underlying(nil, 2); err == nil {
		t.Fatal("index 2 of a two-result descriptor was accepted")
	}
	// A tuple of opaque results is refused at the call, not half bound.
	if _, err := pair.Call(nil, swiftcall.Int(1)); err == nil {
		t.Fatal("a two-result opaque function was called")
	} else {
		t.Logf("refused: %v", err)
	}
}

// TestT2bOwnershipLedger is the destroy accounting.
//
// t2bxOpaqueOwned's underlying type holds a class reference whose deinit bumps
// T2axTracker's counter, so a value dropped without its destroy witness is a
// missing count rather than a wrong number. Every call in this package answers
// correctly either way.
func TestT2bOwnershipLedger(t *testing.T) {
	r := newRig(t)
	f := r.open(symOpaqueOwned, 1)
	r.call0(symResetCount)
	const rounds = 6
	for i := 0; i < rounds; i++ {
		v, err := f.Call(nil, swiftcall.Int(uintptr(i)))
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		if got, want := r.code(v), 300+i; got != want {
			t.Fatalf("code = %d, want %d", got, want)
		}
		if got := r.call0(symGoneCount); got != i {
			t.Fatalf("before destroy %d: %d deinits have run, want %d", i, got, i)
		}
		if err := v.Destroy(); err != nil {
			t.Fatalf("Destroy: %v", err)
		}
		if got := r.call0(symGoneCount); got != i+1 {
			t.Fatalf("after destroy %d: %d deinits have run, want %d", i, got, i+1)
		}
		// Destroy is idempotent: the second call must not release again.
		if err := v.Destroy(); err != nil {
			t.Fatalf("second Destroy: %v", err)
		}
		if got := r.call0(symGoneCount); got != i+1 {
			t.Fatalf("a second Destroy released the value again: %d deinits, want %d", got, i+1)
		}
	}
	if got := r.call0(symResetCount); got != rounds {
		t.Fatalf("%d deinits over %d rounds", got, rounds)
	}
}

// orderArguments builds the generic argument list for t2bxOrderCode<A, B>.
func (r *rig) orderArguments(first, second string) *swiftopaque.Arguments {
	r.t.Helper()
	p := r.protocol(protoOrder)
	args := new(swiftopaque.Arguments)
	for _, name := range []string{first, second} {
		typ := r.typeNamed(name)
		if err := args.AddType(typ); err != nil {
			r.t.Fatal(err)
		}
	}
	for _, name := range []string{first, second} {
		table, ok := r.typeNamed(name).Conformance(p)
		if !ok {
			r.t.Fatalf("%s does not conform to T2bxOrder", name)
		}
		if err := args.AddWitness(table); err != nil {
			r.t.Fatal(err)
		}
	}
	return args
}

// orderCode calls t2bxOrderCode<A, B>(p0, p1, p2) and reads the opaque result.
func (r *rig) orderCode(first, second string, p0, p1, p2 int) int {
	r.t.Helper()
	f := r.open(symOrderCode, 1)
	args := r.orderArguments(first, second)
	v, err := f.Call(args, swiftcall.Int(uintptr(p0)), swiftcall.Int(uintptr(p1)), swiftcall.Int(uintptr(p2)))
	if err != nil {
		r.t.Fatalf("t2bxOrderCode: %v", err)
	}
	defer func() {
		if err := v.Destroy(); err != nil {
			r.t.Errorf("Destroy: %v", err)
		}
	}()
	return r.code(v)
}

// TestT2bArgumentOrder is the argument-order gate.
//
// t2bxOrderCode's call carries every hidden word an opaque call can carry:
// three formal arguments, two type metadata words, two witness tables and an
// indirect result register. Each operand contributes its own decimal field —
// p0 the units, p1 the tens, p2 the hundreds, the two metadata the thousands
// and hundred-thousands through MemoryLayout, the two witness tables the ten
// millions and hundred millions through a static requirement — so a
// transposition changes a digit and cannot coincidentally agree.
//
// The two rows are the same call with the two type parameters exchanged, which
// exchanges the metadata fields (8 and 24) and the witness fields (3 and 7) at
// once. The trailing 100 is ConcreteCustomValue.getValue.
func TestT2bArgumentOrder(t *testing.T) {
	r := newRig(t)
	// Measured, and worth writing down because the opposite is the natural
	// guess: t2bxOrderCode is generic, but its underlying type is
	// ConcreteCustomValue, which mentions neither type parameter, so the
	// descriptor answers with no generic arguments at all. The generic
	// arguments matter to the call, not to this descriptor.
	if typ, err := r.open(symOrderCode, 1).Underlying(nil, 0); err != nil {
		t.Errorf("generic descriptor with no arguments: %v", err)
	} else if got, want := typ.Name(), "swiftfixture.ConcreteCustomValue"; got != want {
		t.Errorf("generic descriptor with no arguments = %q, want %q", got, want)
	}
	if got, want := r.orderCode(nameOrderA, nameOrderB, 1, 2, 3), 732408421; got != want {
		t.Errorf("t2bxOrderCode<A, B>(1, 2, 3) = %d, want %d", got, want)
	}
	if got, want := r.orderCode(nameOrderB, nameOrderA, 1, 2, 3), 370824421; got != want {
		t.Errorf("t2bxOrderCode<B, A>(1, 2, 3) = %d, want %d", got, want)
	}
}

// TestT2bFormalOrderIsObservable proves the formal arguments are individually
// distinguishable, which is what makes the gate above able to see a
// transposition among them at all.
//
// Three same-typed Int arguments are the classic silent case: transposing them
// is invisible unless each contributes a distinct field. All six permutations
// of (1, 2, 3) must produce six distinct answers, so no permutation agrees
// with another.
func TestT2bFormalOrderIsObservable(t *testing.T) {
	r := newRig(t)
	perms := [][3]int{{1, 2, 3}, {1, 3, 2}, {2, 1, 3}, {2, 3, 1}, {3, 1, 2}, {3, 2, 1}}
	seen := make(map[int][3]int, len(perms))
	for _, p := range perms {
		got := r.orderCode(nameOrderA, nameOrderB, p[0], p[1], p[2])
		if other, ok := seen[got]; ok {
			t.Fatalf("permutations %v and %v both answer %d, so a transposition between them is invisible", other, p, got)
		}
		seen[got] = p
	}
	if len(seen) != len(perms) {
		t.Fatalf("%d distinct answers over %d permutations", len(seen), len(perms))
	}
}

// TestT2bOpaqueAndErasureTakeDifferentPaths is the gate that keeps the two
// mechanisms apart.
//
// An opaque result is resolved statically: a descriptor exists beside the
// function, the underlying type is recovered from it, and the value comes back
// through the indirect-result register into a buffer whose size the underlying
// type's value witness table decides — eight bytes for one of these functions
// and forty for the other.
//
// An erasing box is resolved at run time and by nothing: no descriptor exists,
// the result is one word returned directly in the first result register, and
// the child's type is gone. Both erase functions return the same box holding
// the same storage class, so the two different children are no longer
// distinguishable from the value.
func TestT2bOpaqueAndErasureTakeDifferentPaths(t *testing.T) {
	r := newRig(t)

	// The erasing side first. There is no descriptor to read, and that is
	// asserted before anything opens an opaque descriptor: a change that
	// broke the descriptor symbol rule would otherwise fault on the opaque
	// side and never reach this claim.
	for _, symbol := range []string{symEraseDirect, symEraseWide} {
		if _, err := r.image.Symbol(swiftopaque.DescriptorSymbol(symbol)); err == nil {
			t.Fatalf("%s has an opaque type descriptor, so it is not an erasing box", symbol)
		}
		if _, err := swiftopaque.Open(r.rt, r.image, symbol, 1); err == nil {
			t.Fatalf("swiftopaque opened %s, which returns a nominal struct rather than an opaque type", symbol)
		}
	}

	// The opaque side.
	sizes := map[string]uintptr{}
	for _, symbol := range []string{symOpaqueDirect, symOpaqueIndirect} {
		f := r.open(symbol, 1)
		typ, err := f.Underlying(nil, 0)
		if err != nil {
			t.Fatalf("Underlying: %v", err)
		}
		sizes[typ.Name()] = typ.Layout().Size
	}
	if len(sizes) != 2 || sizes["swiftfixture.ConcreteCustomValue"] != 8 || sizes["swiftfixture.T2bxWideValue"] != 40 {
		t.Fatalf("opaque underlying sizes = %v, want two entries of 8 and 40", sizes)
	}

	// The box is one word, returned directly, holding a retained reference.
	box := r.typeNamed(nameAnyValue)
	layout := box.Layout()
	if layout.Size != 8 || layout.Stride != 8 || layout.Alignment != 8 {
		t.Errorf("T2bxAnyValue layout = %d/%d/%d, want 8/8/8", layout.Size, layout.Stride, layout.Alignment)
	}
	if layout.Trivial {
		t.Error("T2bxAnyValue is trivial, so it holds no reference to release")
	}
	if !layout.Inline {
		t.Error("T2bxAnyValue is not inline, so it is not the one-word wrapper AnyView is")
	}

	// Both children erase to the same storage class, and only the code they
	// left behind tells them apart.
	r.call0(symResetCount)
	for _, tc := range []struct {
		symbol string
		code   int
	}{
		{symEraseDirect, 105},
		{symEraseWide, 235},
	} {
		res, err := swiftcall.Invoke(r.symbol(tc.symbol), 0, 0, []swiftcall.Arg{swiftcall.Int(5)})
		if err != nil {
			t.Fatalf("%s: %v", tc.symbol, err)
		}
		word := res.R1
		if word == 0 {
			t.Fatalf("%s returned a nil box in the first result register", tc.symbol)
		}
		// The word is the storage reference. Its isa is the same class for
		// both children: the erased type is not in the box.
		isa := *(*uintptr)(unsafe.Add(nil, word))
		storage, err := r.rt.TypeFromPointer(isa)
		if err != nil {
			t.Fatalf("storage metadata: %v", err)
		}
		if got, want := storage.Name(), "swiftfixture.T2bxAnyValueStorage"; got != want {
			t.Errorf("%s box holds a %s, want %s", tc.symbol, got, want)
		}
		if got := r.call1(symAnyValueCode, int(word)); got != tc.code {
			t.Errorf("%s erased child's code = %d, want %d", tc.symbol, got, tc.code)
		}
		// The box arrives at +1 and the destroy is the caller's, run
		// through the box type's own witness over the one word.
		mv, err := swiftruntime.NewManagedValue(box)
		if err != nil {
			t.Fatal(err)
		}
		*(*uintptr)(mv.Pointer()) = word
		mv.SetInitialized()
		if err := mv.Destroy(); err != nil {
			t.Fatalf("destroy box: %v", err)
		}
	}
	if got := r.call0(symResetCount); got != 2 {
		t.Fatalf("%d storage deinits over two erasures, want 2", got)
	}
}

// TestT2bRefusals holds the package's refusals to their exact strings. A
// refusal no input can produce is worse than none, so every string here is
// produced by a call this test makes.
func TestT2bRefusals(t *testing.T) {
	r := newRig(t)
	cases := []struct {
		name string
		call func() error
		want string
	}{
		{
			name: "a descriptor symbol offered as a function symbol",
			call: func() error {
				_, err := swiftopaque.Open(r.rt, r.image, swiftopaque.DescriptorSymbol(symOpaqueDirect), 1)
				return err
			},
			want: "swiftopaque: $s12swiftfixture16t2bxOpaqueDirectyQrSiFQOMQ is a descriptor symbol, not a function symbol",
		},
		{
			name: "a function with no opaque result",
			call: func() error {
				_, err := swiftopaque.Open(r.rt, r.image, symOpaqueDirect, 0)
				return err
			},
			want: "swiftopaque: $s12swiftfixture16t2bxOpaqueDirectyQrSiF declares 0 opaque results",
		},
		{
			name: "a nominal result has no descriptor",
			call: func() error {
				_, err := swiftopaque.Open(r.rt, r.image, symEraseDirect, 1)
				return err
			},
			want: "swiftopaque: resolve opaque type descriptor for " + symEraseDirect + ": ",
		},
		{
			name: "the conformance entry asked for as a type",
			call: func() error {
				_, err := r.open(symOpaqueDirect, 1).Underlying(nil, 1)
				return err
			},
			want: "swiftopaque: $s12swiftfixture16t2bxOpaqueDirectyQrSiF declares 1 opaque results; index 1 names a conformance entry rather than a type",
		},
		{
			name: "a tuple of opaque results",
			call: func() error {
				_, err := r.open(symOpaquePair, 2).Call(nil)
				return err
			},
			want: "swiftopaque: " + symOpaquePair + " returns 2 opaque results; only a single opaque result is measured",
		},
		{
			name: "a nil witness table",
			call: func() error { return new(swiftopaque.Arguments).AddWitness(0) },
			want: "swiftopaque: nil witness table argument",
		},
		{
			name: "invalid type metadata",
			call: func() error { return new(swiftopaque.Arguments).AddType(swiftruntime.Type{}) },
			want: "swiftopaque: invalid type metadata argument",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatal("no error")
			}
			got := err.Error()
			if len(got) < len(tc.want) || got[:len(tc.want)] != tc.want {
				t.Fatalf("error = %q, want it to begin %q", got, tc.want)
			}
			t.Log(got)
		})
	}
}
