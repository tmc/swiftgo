//go:build darwin && arm64

package swiftclosure

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// The C2a probe is built separately from C1a's and C1b's so that the three
// slices' declarations cannot be confused for one another by symbol.
var (
	escOnceTest sync.Once
	escLib      string
	escBuildErr error
)

func escapingProbe(t *testing.T) string {
	t.Helper()
	escOnceTest.Do(func() {
		if _, err := exec.LookPath("swiftc"); err != nil {
			escBuildErr = err
			return
		}
		dir, err := os.MkdirTemp("", "swiftclosure-escaping")
		if err != nil {
			escBuildErr = err
			return
		}
		lib := filepath.Join(dir, "libc2aescaping.dylib")
		out, err := exec.Command("swiftc",
			"-language-mode", "5",
			"-emit-library", "-enable-library-evolution",
			"-module-name", "c2aescaping",
			"-o", lib, filepath.Join("testdata", "escaping.swift")).CombinedOutput()
		if err != nil {
			escBuildErr = errors.New("swiftc: " + err.Error() + ": " + string(out))
			return
		}
		escLib = lib
	})
	if escBuildErr != nil {
		t.Skipf("escaping probe unavailable: %v", escBuildErr)
	}
	return escLib
}

// The mangled names of the probe declarations, byte for byte as nm reports
// them without the leading underscore dlsym does not take.
const (
	installASym       = "$s11c2aescaping11c2aInstallAyySiycF"
	installBSym       = "$s11c2aescaping11c2aInstallByySiycF"
	callASym          = "$s11c2aescaping8c2aCallASiyF"
	callBSym          = "$s11c2aescaping8c2aCallBSiyF"
	clearASym         = "$s11c2aescaping9c2aClearAyyF"
	clearBSym         = "$s11c2aescaping9c2aClearByyF"
	installAndCallSym = "$s11c2aescaping17c2aInstallAndCallyS2iycF"
	pairIntoSym       = "$s11c2aescaping16c2aApplyPairIntoyyAA03C2aD0VADXE_A2DztF"
)

func escapingSym(t *testing.T, name string) uintptr {
	t.Helper()
	lib := escapingProbe(t)
	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := dl.Dlsym(h, name)
	if err != nil {
		t.Fatal(err)
	}
	return fn
}

// install passes the two words of the thick closure to a Swift function that
// stores it.
func install(t *testing.T, sym string, e *Escaping) {
	t.Helper()
	if _, err := swiftcall.Invoke(escapingSym(t, sym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(e.Function()), swiftcall.Int(e.Context()),
	}); err != nil {
		t.Fatal(err)
	}
}

func call0(t *testing.T, sym string) int {
	t.Helper()
	r, err := swiftcall.Invoke(escapingSym(t, sym), 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	return int(r.R1)
}

// retainCount reads the Swift runtime's strong reference count of an object.
// It is how this slice measures a retain rather than inferring one from the
// @escaping annotation.
func retainCount(t *testing.T, obj uintptr) int {
	t.Helper()
	h, err := dl.Dlopen(corePath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := dl.Dlsym(h, "swift_retainCount")
	if err != nil {
		t.Fatal(err)
	}
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{swiftcall.Int(obj)})
	if err != nil {
		t.Fatal(err)
	}
	return int(r.R1)
}

func lendEscaping(t *testing.T, fn func() int) *Escaping {
	t.Helper()
	e, err := LendEscapingIntFunc(fn)
	if err != nil {
		t.Skipf("escaping closures unavailable: %v", err)
	}
	return e
}

// TestEscapingSymbolsAreTheMangledOnes fails if the probe stops exporting the
// exact symbols the tests below call, which is the only thing that makes
// those calls a measurement of these declarations rather than of some others.
func TestEscapingSymbolsAreTheMangledOnes(t *testing.T) {
	lib := escapingProbe(t)
	out, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{installASym, installBSym, callASym, callBSym, clearASym, clearBSym, installAndCallSym, pairIntoSym, copyABSym} {
		if !strings.Contains(string(out), "_"+want) {
			t.Errorf("nm -gU does not report _%s:\n%s", want, out)
		}
	}
}

// TestEscapingCalleeRetainsTheContext is the measurement the slice turns on.
// The refusal this replaces said the callee retains the context and that the
// context must therefore be a reference-counted heap box. That is checked
// here rather than inferred from the @escaping annotation: the strong count
// of the exact box this package handed Swift is read before the install, after
// it, and after Swift drops the closure.
func TestEscapingCalleeRetainsTheContext(t *testing.T) {
	e := lendEscaping(t, func() int { return 7 })
	defer e.Close()
	box := e.Context()

	if got := retainCount(t, box); got != 1 {
		t.Fatalf("the box's strong count before the install = %d, want 1 (this package's own reference)", got)
	}
	install(t, installASym, e)
	if got := retainCount(t, box); got != 2 {
		t.Fatalf("the box's strong count after the install = %d, want 2: the callee did not retain the context", got)
	}
	// What it retains is this box and nothing else: clearing the stored
	// closure gives the count back.
	call0(t, clearASym)
	if got := retainCount(t, box); got != 1 {
		t.Fatalf("the box's strong count after the callee dropped the closure = %d, want 1", got)
	}
}

// TestEscapingRetainBalance is the balance half, and it catches an unbalanced
// release in either direction. With the closure installed, Close gives up
// this package's reference and Swift's remains, so the count must be exactly
// one: a Close that forgets to release leaves two, and a Close that releases
// twice leaves none.
func TestEscapingRetainBalance(t *testing.T) {
	e := lendEscaping(t, func() int { return 11 })
	box := e.Context()
	install(t, installASym, e)
	if got := retainCount(t, box); got != 2 {
		t.Fatalf("the box's strong count with the closure installed = %d, want 2", got)
	}
	e.Close()
	if got := retainCount(t, box); got != 1 {
		t.Fatalf("the box's strong count after Close = %d, want 1: the release is unbalanced", got)
	}
	call0(t, clearASym) // Swift's reference, the last one, goes here
}

// TestEscapingClosureSurvivesTheInstallingCall is the behaviour the slice is
// for: the closure is invoked from calls that are not the one it was given
// to, and each invocation reaches the same Go func.
func TestEscapingClosureSurvivesTheInstallingCall(t *testing.T) {
	n := 0
	e := lendEscaping(t, func() int { n++; return n * 10 })
	defer e.Close()

	r, err := swiftcall.Invoke(escapingSym(t, installAndCallSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(e.Function()), swiftcall.Int(e.Context()),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := int(r.R1); got != 10 {
		t.Fatalf("the answer from inside the installing call = %d, want 10", got)
	}
	for i, want := range []int{20, 30} {
		if got := call0(t, callASym); got != want {
			t.Fatalf("the answer from later call %d = %d, want %d", i, got, want)
		}
	}
	if err := e.Err(); err != nil {
		t.Fatalf("the closure failed: %v", err)
	}
	call0(t, clearASym)
}

// TestEscapingClosureAfterCloseIsRevoked is the G2h contract at the escaping
// shape. The closure belongs to a handle; Close revokes it; an invocation
// after that is a named error and not a crash and not silence.
func TestEscapingClosureAfterCloseIsRevoked(t *testing.T) {
	runs := 0
	e := lendEscaping(t, func() int { runs++; return 5 })
	install(t, installASym, e)
	if got := call0(t, callASym); got != 5 {
		t.Fatalf("the first call = %d, want 5", got)
	}

	before := EscapingRevoked()
	e.Close()
	if got := call0(t, callASym); got != 0 {
		t.Fatalf("the call after Close = %d, want 0", got)
	}
	if got := EscapingRevoked() - before; got != 1 {
		t.Fatalf("EscapingRevoked advanced by %d, want 1", got)
	}
	if err := e.Err(); !errors.Is(err, ErrRevoked) {
		t.Fatalf("Err after Close = %v, want ErrRevoked", err)
	}
	if err := e.Err(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("Err after Close = %v, want it to answer to swiftcall.ErrClosed", err)
	}
	if runs != 1 {
		t.Fatalf("the func ran %d times, want 1: a revoked closure ran its func", runs)
	}
	call0(t, clearASym)
}

// TestRevokedContextIsNotConfusedWithItsSuccessor is the generation gate. The
// first closure's slot is reused by the second -- the test requires that,
// because a reuse is what makes the confusion possible at all -- while Swift
// still holds the first one's context box. Invoking the stale context must
// find nothing: it must not reach the second closure's Go func.
func TestRevokedContextIsNotConfusedWithItsSuccessor(t *testing.T) {
	firstRuns, secondRuns := 0, 0

	first := lendEscaping(t, func() int { firstRuns++; return 1 })
	install(t, installASym, first) // Swift keeps the first context alive
	if got := call0(t, callASym); got != 1 {
		t.Fatalf("the first closure answered %d, want 1", got)
	}
	first.Close()

	second := lendEscaping(t, func() int { secondRuns++; return 2 })
	defer second.Close()
	if a, b := first.token>>32, second.token>>32; a != b {
		t.Skipf("the second closure took slot %d, not the first's slot %d: this run cannot witness a reuse", b, a)
	}
	if first.token == second.token {
		t.Fatalf("the reissued slot answered the same token %#x: the generation did not move", first.token)
	}
	install(t, installBSym, second)

	before := EscapingRevoked()
	if got := call0(t, callASym); got != 0 {
		t.Fatalf("the stale context answered %d, want 0", got)
	}
	if secondRuns != 0 {
		t.Fatalf("the stale context reached the reissued closure's func %d times, want 0", secondRuns)
	}
	if got := EscapingRevoked() - before; got != 1 {
		t.Fatalf("EscapingRevoked advanced by %d, want 1", got)
	}
	if err := first.Err(); !errors.Is(err, ErrRevoked) {
		t.Fatalf("the revoked closure's Err = %v, want ErrRevoked", err)
	}
	if got := call0(t, callBSym); got != 2 || secondRuns != 1 {
		t.Fatalf("the live context answered %d after %d runs, want 2 after 1", got, secondRuns)
	}
	if firstRuns != 1 {
		t.Fatalf("the revoked closure's func ran %d times, want 1", firstRuns)
	}
	call0(t, clearASym)
	call0(t, clearBSym)
}

// TestEscapingLiveReturnsToZero is the lifetime accounting: what is lent is
// closed, and the registry is left where it was found.
func TestEscapingLiveReturnsToZero(t *testing.T) {
	before := EscapingLive()
	e := lendEscaping(t, func() int { return 3 })
	if got := EscapingLive() - before; got != 1 {
		t.Fatalf("EscapingLive advanced by %d, want 1", got)
	}
	e.Close()
	if got := EscapingLive(); got != before {
		t.Fatalf("EscapingLive = %d after Close, want %d", got, before)
	}
	e.Close() // idempotent
	if got := EscapingLive(); got != before {
		t.Fatalf("EscapingLive = %d after a second Close, want %d", got, before)
	}
}

// TestEscapingPanicIsContained is C1b's containment rule at the escaping
// shape, and it is a subprocess gate for C1b's reason: with the recover
// removed the child dies inside a Swift frame rather than failing a test.
func TestEscapingPanicIsContained(t *testing.T) {
	if os.Getenv("SWIFTCLOSURE_ESCAPING_PANIC") == "1" {
		containEscapingPanic(t)
		return
	}
	if escapingProbe(t) == "" {
		t.Skip("escaping probe unavailable")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestEscapingPanicIsContained$", "-test.v")
	cmd.Env = append(os.Environ(), "SWIFTCLOSURE_ESCAPING_PANIC=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the panicking escaping closure was not contained: %v\n%s", err, out)
	}
}

func containEscapingPanic(t *testing.T) {
	e := lendEscaping(t, func() int { panic("the lent func panics") })
	defer e.Close()
	install(t, installASym, e)
	if got := call0(t, callASym); got != 0 {
		t.Fatalf("the panicking closure answered %d, want 0", got)
	}
	if err := e.Err(); err == nil || !strings.Contains(err.Error(), "the lent func panics") {
		t.Fatalf("Err = %v, want the contained panic", err)
	}
	call0(t, clearASym)
}

// TestReissuedSlotAfterAnInterveningLendIsNotConfused is the generation gate
// written against the case the clean two-call sequence hides. Slots come off
// a free list last-in-first-out, so a close immediately followed by a lend
// exercises only the window it set up: the same slot, taken back the instant
// it was released. Here another lend of the same class happens first and
// stays live, so the closed slot is not the only one the registry has seen,
// and the reissue reaches it through the free list rather than through the
// pair of calls that made it.
//
// The reuse is required, not skipped: the intervening lend takes its slot
// before the close, so the closed slot is the last one pushed and the next
// lend must pop it.
func TestReissuedSlotAfterAnInterveningLendIsNotConfused(t *testing.T) {
	firstRuns, interveningRuns, secondRuns := 0, 0, 0

	first := lendEscaping(t, func() int { firstRuns++; return 1 })
	install(t, installASym, first)
	if got := call0(t, callASym); got != 1 {
		t.Fatalf("the first closure answered %d, want 1", got)
	}

	// The intervening operation of the same class. It stays live, so the
	// registry holds a lend that is neither the revoked one nor the
	// reissued one.
	intervening := lendEscaping(t, func() int { interveningRuns++; return 9 })
	defer intervening.Close()

	first.Close()
	second := lendEscaping(t, func() int { secondRuns++; return 2 })
	defer second.Close()

	if a, b := first.token>>32, second.token>>32; a != b {
		t.Fatalf("the reissued lend took slot %d, not the closed slot %d: the free list is not what this gate is written against", b, a)
	}
	if first.token == second.token {
		t.Fatalf("the reissued slot answered the same token %#x: the generation did not move", first.token)
	}
	install(t, installBSym, second)

	before := EscapingRevoked()
	if got := call0(t, callASym); got != 0 {
		t.Fatalf("the stale context answered %d, want 0", got)
	}
	if secondRuns != 0 {
		t.Fatalf("the stale context reached the reissued closure's func %d times, want 0", secondRuns)
	}
	if interveningRuns != 0 {
		t.Fatalf("the stale context reached the intervening closure's func %d times, want 0", interveningRuns)
	}
	if firstRuns != 1 {
		t.Fatalf("the revoked closure's func ran %d times, want 1", firstRuns)
	}
	if got := EscapingRevoked() - before; got != 1 {
		t.Fatalf("EscapingRevoked advanced by %d, want 1", got)
	}
	if err := first.Err(); !errors.Is(err, ErrRevoked) {
		t.Fatalf("the revoked closure's Err = %v, want ErrRevoked", err)
	}
	if got := call0(t, callBSym); got != 2 || secondRuns != 1 {
		t.Fatalf("the live context answered %d after %d runs, want 2 after 1", got, secondRuns)
	}
	call0(t, clearASym)
	call0(t, clearBSym)
}
