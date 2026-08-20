//go:build darwin && arm64

package b3release

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unsafe"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// B3's fifth over-release shape: the indirect enum.
//
// It is in its own file because it is the only shape whose value comes from
// the fixture rather than from a hand-written package. The other four need no
// Swift compiler; this one does, and keeping it separate means a host without
// swiftc skips this shape alone instead of disarming the four that do not need
// it.
//
// What makes it a distinct shape rather than a fifth spelling of the same one:
// String, Array, Dictionary and Set all box through the standard library's own
// storage, which this repository binds by hand. `indirect` is the case where
// the ENUM LAYOUT owns the box. Measured on this host, swiftfixture.B3fList is
// size 8, stride 8, align 8, non-trivial and bitwise-takable -- one word
// holding one refcounted pointer, whatever the payload is.

// The mangled names. They are spelled out rather than derived because a
// derivation that produced the wrong name would fail identically to a symbol
// that was not exported, and these were read from the built dylib with nm.
const (
	b3fListMangled = "12swiftfixture7B3fListO"
	b3fxMakeList   = "$s12swiftfixture12b3fxMakeListyAA03B3fD0OSiF"
	b3fxSum        = "$s12swiftfixture7b3fxSumySiAA7B3fListOF"
	b3fxDepth      = "$s12swiftfixture9b3fxDepthySiAA7B3fListOF"
)

// b3fNodes is the chain length. More than one node on purpose: a single node
// would prove a box exists, and a chain proves the release is recursive, which
// is what the payload's own reference makes true.
const b3fNodes = 4

// b3fSum is 0+1+2+3, the values b3fxMakeList writes into a four-node chain.
const b3fSum = 6

// b3fRig is the fixture, opened once per process. The image is never closed:
// the metadata read through it is valid only while it is mapped, and a child
// case faults on purpose, so there is no orderly teardown to attach it to.
type b3fRig struct {
	typ   swiftruntime.Type
	rt    *swiftruntime.Runtime
	image *swiftcall.Image
}

var (
	b3fOnce sync.Once
	b3f     *b3fRig
	b3fErr  error
)

func b3fOpen(t *testing.T) *b3fRig {
	t.Helper()
	b3fOnce.Do(func() { b3f, b3fErr = openB3fRig() })
	if b3fErr != nil {
		t.Skipf("fixture unavailable, so this shape is not measured here: %v", b3fErr)
	}
	return b3f
}

func openB3fRig() (*b3fRig, error) {
	dir, err := fixturebuild.Build("-language-mode", "5")
	if err != nil {
		return nil, err
	}
	lib := filepath.Join(dir, "libswiftfixture.dylib")
	image, err := swiftcall.Open(lib)
	if err != nil {
		return nil, err
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		return nil, err
	}
	if err := rt.Load(lib); err != nil {
		return nil, err
	}
	typ, err := rt.TypeByMangledName(b3fListMangled)
	if err != nil {
		return nil, err
	}
	return &b3fRig{typ: typ, rt: rt, image: image}, nil
}

func (r *b3fRig) call(t *testing.T, symbol string, arg uintptr) uintptr {
	t.Helper()
	addr, err := r.image.Symbol(symbol)
	if err != nil {
		t.Fatalf("resolve %s: %v", symbol, err)
	}
	res, err := swiftcall.Invoke(addr, 0, 0, []swiftcall.Arg{swiftcall.Int(arg)})
	if err != nil {
		t.Fatalf("call %s: %v", symbol, err)
	}
	return res.R1
}

// indirectEnum returns a B3fList chain and the type that destroys it.
//
// The word is returned rather than a wrapper because that IS the value: an
// indirect enum is one word, so a Go variable holding it is a complete
// B3fList, and destroying it twice is the same double-destroy of a copy that
// the Dictionary and Set cases make.
func indirectEnum(t *testing.T) (swiftruntime.Type, uintptr) {
	t.Helper()
	r := b3fOpen(t)
	word := r.call(t, b3fxMakeList, b3fNodes)

	// Three separate refusals to proceed on a value that would measure
	// nothing. A null word is .end, which owns no box; a chain of the wrong
	// depth means the list was not built as this file believes; and a wrong
	// sum means the payload words are not the ones destroy will run over.
	if word == 0 {
		t.Fatal(".end: no box, so there is nothing to over-release")
	}
	if got := r.call(t, b3fxDepth, word); got != b3fNodes {
		t.Fatalf("b3fxDepth = %d, want %d: the value handed back does not hold the chain "+
			"this case believes it built", got, b3fNodes)
	}
	if got := r.call(t, b3fxSum, word); got != b3fSum {
		t.Fatalf("b3fxSum = %d, want %d: the chain's payload words are not the ones "+
			"destroy will run over", got, b3fSum)
	}
	return r.typ, word
}

// TestB3IndirectEnumIsOneRefcountedWord is the layout statement the
// over-release case rests on, and it is separate so that a layout change is
// reported as a layout change rather than as a fault that did or did not
// happen.
//
// It is also the refutation of the generator's own refusal reason for this
// declaration. swiftgen refuses b3fxMakeList saying the payload's "layout is
// unmeasured", which is the same reason it gives B3aPayload -- and for a
// DIRECT payload that is true. For an indirect one it is not: the payload is
// behind a box, so the value is one refcounted word no matter what the payload
// contains, and this test is that measurement. The refusal is recorded in the
// ledger as it stands; nothing here changes it.
func TestB3IndirectEnumIsOneRefcountedWord(t *testing.T) {
	r := b3fOpen(t)
	l := r.typ.Layout()

	if l.Size != 8 || l.Stride != 8 || l.Alignment != 8 {
		t.Errorf("B3fList layout is size=%d stride=%d align=%d, want 8/8/8: an indirect "+
			"enum is a pointer to a box, so anything else means the payload is not boxed",
			l.Size, l.Stride, l.Alignment)
	}
	// Non-trivial is the half that makes an over-release possible at all. A
	// trivial type's destroy is a no-op, so a second one could not fault and
	// the over-release case below would pass while measuring nothing.
	if l.Trivial {
		t.Error("B3fList reports trivial, so destroy does nothing and the over-release " +
			"case cannot be a measurement of anything")
	}
	// Bitwise-takable is asserted in the same breath and is NOT implied by
	// the above: it is what says the word may be moved by copying it, which
	// is what makes a Go variable holding the word a complete value.
	if !l.BitwiseTakable {
		t.Error("B3fList reports not bitwise-takable, so a copied word is not a second " +
			"reference to the same box and the double-destroy below is not a double-destroy")
	}

	_, word := indirectEnum(t)
	n, err := r.rt.RetainCount(word)
	if err != nil {
		t.Fatalf("RetainCount: %v", err)
	}
	if n != 1 {
		t.Errorf("RetainCount(head box) = %d, want 1: the value Go holds is not the sole "+
			"owner of the chain, so a single destroy would not be the balanced case", n)
	}
}

// TestB3IndirectEnumOverReleaseFaults is the fifth shape's over-release, run
// the way the four are: a balanced null control that must survive, then the
// over case in a child process.
//
// The child cases are reached through the same childEnv switch the four use,
// so the harness that tells a verdict from a corpse is shared rather than
// reimplemented here.
func TestB3IndirectEnumOverReleaseFaults(t *testing.T) {
	// Establish the shape is available in THIS process before spawning a
	// child, so a missing fixture is a skip that names itself rather than a
	// dead child the parent has to interpret.
	b3fOpen(t)

	stdout, stderr, code := runCase(t, "indirect-enum-balanced")
	if code != 0 {
		t.Fatalf("the balanced null control exited %d, so this shape dies without an over-release "+
			"and the over case below would prove nothing\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, reached) {
		t.Fatalf("the balanced null control exited 0 without printing %q, so it never reached "+
			"the point the over case dies at\nstdout:\n%s", reached, stdout)
	}
	if strings.Contains(stderr, "SIGSEGV") {
		t.Fatalf("the balanced null control faulted, so a fault here says nothing about an "+
			"over-release\nstderr:\n%s", stderr)
	}

	stdout, stderr, code = runCase(t, "indirect-enum-over")
	assertOverReleaseFault(t, stdout, stderr, code)
}

// b3fRunChild is the child half for this shape. It is called from runChild's
// switch so that the four shapes and this one share one child entry point.
func b3fRunChild(t *testing.T, which string) bool {
	switch which {
	case "indirect-enum-balanced":
		typ, word := indirectEnum(t)
		must(t, typ.Destroy(unsafe.Pointer(&word)))
		fmt.Println(reached)
	case "indirect-enum-over":
		typ, word := indirectEnum(t)
		dup := word
		must(t, typ.Destroy(unsafe.Pointer(&word)))
		fmt.Println(reached)
		fmt.Println("second destroy returned", errString(typ.Destroy(unsafe.Pointer(&dup))), "-- survived")
	default:
		return false
	}
	return true
}

func errString(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}
