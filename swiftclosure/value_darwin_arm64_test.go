//go:build darwin && arm64

package swiftclosure

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

// The C1b probe is built separately from C1a's so that the two slices'
// declarations cannot be confused for one another by symbol.
var (
	valueOnceTest sync.Once
	valueLib      string
	valueBuildErr error
)

func valueProbe(t *testing.T) string {
	t.Helper()
	valueOnceTest.Do(func() {
		dir, err := fixture.BuildAs("c1bvalue", filepath.Join("testdata", "value.swift"))
		if err != nil {
			valueBuildErr = err
			return
		}
		valueLib = filepath.Join(dir, "libc1bvalue.dylib")
	})
	if valueBuildErr != nil {
		fixture.SkipOrFail(t, "value probe unavailable: %v", valueBuildErr)
	}
	return valueLib
}

// The mangled names of the four probe declarations, byte for byte as nm
// reports them without the leading underscore dlsym does not take.
const (
	applyPairSym   = "$s8c1bvalue12c1bApplyPairyAA03C1bD0VA2DXE_ADtF"
	applyStringSym = "$s8c1bvalue14c1bApplyStringyS3SXE_SStF"
	applyArraySym  = "$s8c1bvalue13c1bApplyArrayySaySiGA2CXE_ACtF"
	wrapSym        = "$s8c1bvalue7c1bWrapyS3SXE_SStF"
)

func valueSym(t *testing.T, name string) uintptr {
	t.Helper()
	lib := valueProbe(t)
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

// TestValueSymbolsAreTheMangledOnes fails if the probe stops exporting the
// exact symbols the tests below call, which is the only thing that makes
// those calls a measurement of these declarations rather than of some others.
func TestValueSymbolsAreTheMangledOnes(t *testing.T) {
	lib := valueProbe(t)
	out, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{applyPairSym, applyStringSym, applyArraySym, wrapSym} {
		if !strings.Contains(string(out), "_"+want) {
			t.Errorf("nm -gU does not report _%s:\n%s", want, out)
		}
	}
}

// callString calls a (String) -> String applier with a lent closure and reads
// the +1 String it returns.
func callString(t *testing.T, fn uintptr, l *Loan, in string) string {
	t.Helper()
	arg, err := swiftstring.FromUTF8(in)
	if err != nil {
		t.Fatal(err)
	}
	defer arg.Release()
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(l.Function()),
		swiftcall.Int(l.Context()),
		swiftcall.Int(uintptr(arg.CountAndFlags)),
		swiftcall.Int(arg.Object),
	})
	if err != nil {
		t.Fatal(err)
	}
	out := swiftstring.String{CountAndFlags: uint64(r.R1), Object: r.R2}
	s, err := out.UTF8()
	if err != nil {
		t.Fatal(err)
	}
	if err := out.Release(); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestStringValueRoundTrip is the (String) -> String measurement: the two
// argument words arrive in x0 and x1 and the two result words leave in x0 and
// x1. The text is long enough to be heap-backed in one direction and short
// enough to be inline in the other, so neither storage form is the only one
// exercised.
func TestStringValueRoundTrip(t *testing.T) {
	fn := valueSym(t, applyStringSym)
	for _, tt := range []struct {
		in, mid, want string
	}{
		{"ab", "AB", "AB!"},
		{"a string well past the fifteen byte inline limit", "short", "short!"},
		{"short", "a string well past the fifteen byte inline limit", "a string well past the fifteen byte inline limit!"},
		{"", "", "!"},
		{"héllo wörld ünicode", "héllo wörld ünicode", "héllo wörld ünicode!"},
	} {
		var got string
		l := LendStringMapFunc(func(s string) string {
			got = s
			return tt.mid
		})
		r := callString(t, fn, l, tt.in)
		if err := l.Err(); err != nil {
			t.Fatalf("%q: loan failed: %v", tt.in, err)
		}
		l.Return()
		if got != tt.in {
			t.Errorf("the closure received %q, want %q", got, tt.in)
		}
		if r != tt.want {
			t.Errorf("c1bApplyString(%q) = %q, want %q", tt.in, r, tt.want)
		}
	}
}

// TestStringArgumentIsBorrowed is the ownership half of the String shape. The
// argument arrives at +0: the closure must not release it, and Swift's caller
// -- this test -- still owns it after the call. Reading it again after the
// call is what a use-after-free would fail.
func TestStringArgumentIsBorrowed(t *testing.T) {
	fn := valueSym(t, applyStringSym)
	const in = "a string well past the fifteen byte inline limit"
	arg, err := swiftstring.FromUTF8(in)
	if err != nil {
		t.Fatal(err)
	}
	l := LendStringMapFunc(strings.ToUpper)
	defer l.Return()
	for i := 0; i < 3; i++ {
		r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
			swiftcall.Int(l.Function()), swiftcall.Int(l.Context()),
			swiftcall.Int(uintptr(arg.CountAndFlags)), swiftcall.Int(arg.Object),
		})
		if err != nil {
			t.Fatal(err)
		}
		out := swiftstring.String{CountAndFlags: uint64(r.R1), Object: r.R2}
		if got, want := mustUTF8(t, out), strings.ToUpper(in)+"!"; got != want {
			t.Fatalf("pass %d = %q, want %q", i, got, want)
		}
		if err := out.Release(); err != nil {
			t.Fatal(err)
		}
		// The argument survived the callback, so nothing released it.
		if got := mustUTF8(t, arg); got != in {
			t.Fatalf("after pass %d the argument reads %q, want %q", i, got, in)
		}
	}
	if err := l.Err(); err != nil {
		t.Fatal(err)
	}
	if err := arg.Release(); err != nil {
		t.Fatal(err)
	}
}

func mustUTF8(t *testing.T, s swiftstring.String) string {
	t.Helper()
	got, err := s.UTF8()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestOpaqueValueRoundTrip is the aggregate measurement. Under library
// evolution C1bPair is address-only outside its module, so the closure
// receives the argument's address in x0 and the result's address in x8. Both
// buffers are Swift's; the loan copies through them.
func TestOpaqueValueRoundTrip(t *testing.T) {
	fn := valueSym(t, applyPairSym)
	l := LendOpaqueFunc(16, func(arg []byte) []byte {
		a := binary.LittleEndian.Uint64(arg[0:8])
		b := binary.LittleEndian.Uint64(arg[8:16])
		out := make([]byte, 16)
		binary.LittleEndian.PutUint64(out[0:8], a*10)
		binary.LittleEndian.PutUint64(out[8:16], b+a)
		return out
	})
	defer l.Return()

	for _, tt := range []struct{ a, b uint64 }{{3, 4}, {0, 0}, {1 << 40, 7}} {
		var in, res [16]byte
		binary.LittleEndian.PutUint64(in[0:8], tt.a)
		binary.LittleEndian.PutUint64(in[8:16], tt.b)
		if err := invokePair(fn, l, &in, &res); err != nil {
			t.Fatal(err)
		}
		wantA, wantB := tt.a*10+1, tt.b+tt.a
		gotA := binary.LittleEndian.Uint64(res[0:8])
		gotB := binary.LittleEndian.Uint64(res[8:16])
		if gotA != wantA || gotB != wantB {
			t.Fatalf("c1bApplyPair(%d,%d) = (%d,%d), want (%d,%d)", tt.a, tt.b, gotA, gotB, wantA, wantB)
		}
	}
	if err := l.Err(); err != nil {
		t.Fatal(err)
	}
}

// TestIntArrayRoundTrip is the Array measurement: one word in x0 at +0, one
// word out in x0 at +1, and the callee appends 99 to whatever the closure
// answered.
func TestIntArrayRoundTrip(t *testing.T) {
	fn := valueSym(t, applyArraySym)
	l := LendIntArrayFunc(func(in []int) []int {
		out := make([]int, 0, len(in)+1)
		for _, v := range in {
			out = append(out, v*2)
		}
		return append(out, len(in))
	})
	defer l.Return()

	for _, in := range [][]int{{1, 2, 3}, {}, {7}} {
		arg := buildIntArray(t, in)
		r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
			swiftcall.Int(l.Function()), swiftcall.Int(l.Context()),
			swiftcall.Int(arg.Word()),
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := l.Err(); err != nil {
			t.Fatalf("loan failed: %v", err)
		}
		got := readBackIntArray(t, r.R1)
		want := make([]int, 0, len(in)+2)
		for _, v := range in {
			want = append(want, v*2)
		}
		want = append(want, len(in), 99)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("c1bApplyArray(%v) = %v, want %v", in, got, want)
		}
		// The argument was borrowed at +0 and is still readable.
		if got := readIntArrayValue(t, arg.Word()); fmt.Sprint(got) != fmt.Sprint(in) {
			t.Errorf("after the call the argument reads %v, want %v", got, in)
		}
		if err := arg.Release(); err != nil {
			t.Fatal(err)
		}
		releaseIntArray(t, r.R1)
	}
}

// TestNestedReentryKeepsEachLevelsContext is the reentry gate. Three loans are
// live at once and each level's Go func calls back into Swift with the next
// one, so the run is Go -> Swift -> Go -> Swift -> Go -> Swift -> Go. Each
// level brackets its own answer, so a level that resumed holding another
// level's context cannot produce this text.
func TestNestedReentryKeepsEachLevelsContext(t *testing.T) {
	wrap := valueSym(t, wrapSym)
	base := Loans()

	var inner, middle, outer *Loan
	inner = LendStringMapFunc(func(s string) string { return "c(" + s + ")" })
	defer inner.Return()
	middle = LendStringMapFunc(func(s string) string {
		return "b(" + callString(t, wrap, inner, s+"-b") + ")"
	})
	defer middle.Return()
	outer = LendStringMapFunc(func(s string) string {
		if n := Loans() - base; n != 3 {
			t.Errorf("%d loans live inside the nest, want 3", n)
		}
		return "a(" + callString(t, wrap, middle, s+"-a") + ")"
	})
	defer outer.Return()

	got := callString(t, wrap, outer, "v")
	const want = "<a(<b(<c(v-a-b)>)>)>"
	if got != want {
		t.Fatalf("nested reentry = %q, want %q", got, want)
	}
	for _, l := range []*Loan{inner, middle, outer} {
		if err := l.Err(); err != nil {
			t.Fatalf("a level failed: %v", err)
		}
	}
}

// TestNestedReentryMixesShapes nests a different value shape at each level:
// an indirect aggregate outside, a String in the middle, an Array inside. A
// register block shared between levels rather than built per frame would show
// up here as one level's words arriving at another.
func TestNestedReentryMixesShapes(t *testing.T) {
	pair := valueSym(t, applyPairSym)
	str := valueSym(t, applyStringSym)
	arr := valueSym(t, applyArraySym)

	elems := LendIntArrayFunc(func(in []int) []int {
		out := make([]int, len(in))
		for i, v := range in {
			out[i] = v + 1
		}
		return out
	})
	defer elems.Return()

	text := LendStringMapFunc(func(s string) string {
		a := buildIntArray(t, []int{1, 2})
		defer a.Release()
		r, err := swiftcall.Invoke(arr, 0, 0, []swiftcall.Arg{
			swiftcall.Int(elems.Function()), swiftcall.Int(elems.Context()),
			swiftcall.Int(a.Word()),
		})
		if err != nil {
			t.Fatal(err)
		}
		got := readBackIntArray(t, r.R1)
		releaseIntArray(t, r.R1)
		return s + fmt.Sprint(got)
	})
	defer text.Return()

	agg := LendOpaqueFunc(16, func(arg []byte) []byte {
		s := callString(t, str, text, "p")
		out := make([]byte, 16)
		binary.LittleEndian.PutUint64(out[0:8], binary.LittleEndian.Uint64(arg[0:8]))
		binary.LittleEndian.PutUint64(out[8:16], uint64(len(s)))
		return out
	})
	defer agg.Return()

	var in, res [16]byte
	binary.LittleEndian.PutUint64(in[0:8], 41)
	if err := invokePair(pair, agg, &in, &res); err != nil {
		t.Fatal(err)
	}
	// The inner Array answer is [2 3 99], so the String level answers
	// "p[2 3 99]!", ten bytes; the aggregate level answers (41+1, 10).
	if got, want := binary.LittleEndian.Uint64(res[0:8]), uint64(42); got != want {
		t.Errorf("the aggregate's first word = %d, want %d", got, want)
	}
	if got, want := binary.LittleEndian.Uint64(res[8:16]), uint64(len("p[2 3 99]!")); got != want {
		t.Errorf("the aggregate's second word = %d, want %d", got, want)
	}
	for _, l := range []*Loan{elems, text, agg} {
		if err := l.Err(); err != nil {
			t.Fatalf("a level failed: %v", err)
		}
	}
}

// TestReturnedValueLoanIsNotInvoked is the lifetime rule for the value
// shapes: after Return the loan is gone, and a callee that kept the words
// gets no Go call.
func TestReturnedValueLoanIsNotInvoked(t *testing.T) {
	fn := valueSym(t, applyStringSym)
	ran := false
	l := LendStringMapFunc(func(s string) string { ran = true; return s })
	l.Return()
	before := Revoked()
	if got := callString(t, fn, l, "x"); got != "!" {
		t.Fatalf("a returned loan answered %q, want the empty String", got)
	}
	if ran {
		t.Fatal("a returned loan ran")
	}
	if got := Revoked() - before; got != 1 {
		t.Fatalf("Revoked advanced by %d, want 1", got)
	}
}

// TestValueClosureAfterHandleClosed is the G2h contract at the value shapes.
// A generated binding's closure re-checks the handle's generation on every
// invocation, because Swift calls back into Go and Go may close the handle
// from inside the closure. The check is modelled here: once the handle is
// closed the closure answers the zero value, and the lender reports
// swiftcall.ErrClosed rather than a wrong answer.
func TestValueClosureAfterHandleClosed(t *testing.T) {
	fn := valueSym(t, wrapSym)
	closed := false
	runs := 0
	l := LendStringMapFunc(func(s string) string {
		runs++
		if closed {
			panic(swiftcall.ErrClosed)
		}
		closed = true // the handle closes from inside the first callback
		return s
	})
	defer l.Return()

	if got := callString(t, fn, l, "one"); got != "<one>" {
		t.Fatalf("the first call = %q, want %q", got, "<one>")
	}
	if err := l.Err(); err != nil {
		t.Fatalf("the first call failed: %v", err)
	}
	if got := callString(t, fn, l, "two"); got != "<>" {
		t.Fatalf("the call after Close = %q, want the empty String bracketed", got)
	}
	if err := l.Err(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("Err after Close = %v, want swiftcall.ErrClosed", err)
	}
	if runs != 2 {
		t.Fatalf("the closure ran %d times up to the failure, want 2", runs)
	}
	// A failed loan stays failed: it answers zero without running the func
	// again, so the count does not move.
	if got := callString(t, fn, l, "three"); got != "<>" {
		t.Fatalf("the call after the failure = %q, want the empty String bracketed", got)
	}
	if runs != 2 {
		t.Fatalf("the closure ran %d times after the loan failed, want 2", runs)
	}
}

// TestPanicIsContained is the panic rule. A Go panic inside a lent closure
// has a Swift frame above it, which carries no Go unwind information, so a
// panic that escapes the callback is not an error the program can report: it
// is a dead process. The rule for this package is containment -- the closure
// answers the shape's zero value and the loan reports through Err.
//
// The gate runs in a subprocess because the defect it discriminates kills the
// process rather than failing a test: with the recover removed from
// loanBody.run the child dies and the parent reports it.
func TestPanicIsContained(t *testing.T) {
	if os.Getenv("SWIFTCLOSURE_PANIC") == "1" {
		containPanic(t)
		return
	}
	if valueProbe(t) == "" {
		t.Skip("value probe unavailable")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestPanicIsContained$", "-test.v")
	cmd.Env = append(os.Environ(), "SWIFTCLOSURE_PANIC=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the panicking closure was not contained: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "--- SKIP") {
		t.Fatalf("the child skipped rather than containing a panic:\n%s", out)
	}
	if !strings.Contains(string(out), "contained the panic") {
		t.Fatalf("the child did not report containment:\n%s", out)
	}
}

// containPanic is the child half of TestPanicIsContained.
func containPanic(t *testing.T) {
	fn := valueSym(t, wrapSym)
	l := LendStringMapFunc(func(s string) string {
		panic("the lent func panicked on " + s)
	})
	defer l.Return()

	if got := callString(t, fn, l, "boom"); got != "<>" {
		t.Fatalf("the panicking closure answered %q, want the empty String bracketed", got)
	}
	err := l.Err()
	if err == nil {
		t.Fatal("Err is nil after a contained panic")
	}
	if !strings.Contains(err.Error(), "the lent func panicked on boom") {
		t.Fatalf("Err = %v, want the panic's value", err)
	}
	// The Go side is still running, and so is Swift: a second call
	// answers zero without running the func again.
	if got := callString(t, fn, l, "again"); got != "<>" {
		t.Fatalf("the second call = %q, want the empty String bracketed", got)
	}
	// A different, healthy loan still works, so containment did not
	// poison the trampoline.
	ok := LendStringMapFunc(strings.ToUpper)
	defer ok.Return()
	if got := callString(t, fn, ok, "fine"); got != "<FINE>" {
		t.Fatalf("a healthy loan after a contained panic = %q", got)
	}
	t.Log("contained the panic")
}

// TestPanicInsideNestIsContainedAtItsOwnLevel panics at the inner level of a
// nest. The inner level answers zero, the outer level's own callback still
// resumes and finishes, and only the inner loan is failed.
func TestPanicInsideNestIsContainedAtItsOwnLevel(t *testing.T) {
	if os.Getenv("SWIFTCLOSURE_PANIC_NEST") == "1" {
		containNestedPanic(t)
		return
	}
	if valueProbe(t) == "" {
		t.Skip("value probe unavailable")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestPanicInsideNestIsContainedAtItsOwnLevel$", "-test.v")
	cmd.Env = append(os.Environ(), "SWIFTCLOSURE_PANIC_NEST=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("a panic at the inner level was not contained: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "--- SKIP") {
		t.Fatalf("the child skipped:\n%s", out)
	}
	if !strings.Contains(string(out), "contained the nested panic") {
		t.Fatalf("the child did not report containment:\n%s", out)
	}
}

func containNestedPanic(t *testing.T) {
	wrap := valueSym(t, wrapSym)
	inner := LendStringMapFunc(func(s string) string { panic("inner " + s) })
	defer inner.Return()
	outer := LendStringMapFunc(func(s string) string {
		return "a(" + callString(t, wrap, inner, s) + ")"
	})
	defer outer.Return()

	// The inner level answers the empty String, which Swift brackets, and
	// the outer level resumes and brackets that.
	if got, want := callString(t, wrap, outer, "v"), "<a(<>)>"; got != want {
		t.Fatalf("nested panic = %q, want %q", got, want)
	}
	if err := inner.Err(); err == nil || !strings.Contains(err.Error(), "inner v") {
		t.Fatalf("the inner loan's Err = %v, want the panic's value", err)
	}
	if err := outer.Err(); err != nil {
		t.Fatalf("the outer loan was failed by the inner level's panic: %v", err)
	}
	t.Log("contained the nested panic")
}

// TestOpaqueWrongSizeIsContained is the other contained failure: a lent func
// that answers the wrong number of bytes must not write past Swift's result
// buffer.
func TestOpaqueWrongSizeIsContained(t *testing.T) {
	fn := valueSym(t, applyPairSym)
	l := LendOpaqueFunc(16, func([]byte) []byte { return make([]byte, 8) })
	defer l.Return()
	var in, res [16]byte
	for i := range res {
		res[i] = 0xff
	}
	if err := invokePair(fn, l, &in, &res); err != nil {
		t.Fatal(err)
	}
	// The zero value went into Swift's buffer, and Swift added one to the
	// first word.
	if got := binary.LittleEndian.Uint64(res[0:8]); got != 1 {
		t.Errorf("the first word = %d, want 1", got)
	}
	if got := binary.LittleEndian.Uint64(res[8:16]); got != 0 {
		t.Errorf("the second word = %d, want 0", got)
	}
	if err := l.Err(); err == nil || !strings.Contains(err.Error(), "answered 8 bytes, want 16") {
		t.Fatalf("Err = %v, want the wrong-size failure", err)
	}
}

// lendPairFunc lends a closure over a 16-byte address-only value that answers
// b in every byte.
func lendPairFunc(b byte) *Loan {
	return LendOpaqueFunc(16, func(arg []byte) []byte {
		out := make([]byte, 16)
		for i := range out {
			out[i] = b
		}
		return out
	})
}

// applyPairInto invokes the loan through c2aApplyPairInto and answers the
// result buffer, which the caller owns. The buffer arrives holding a sentinel,
// so a callee that writes nothing is told apart from one that writes zeroes.
func applyPairInto(t *testing.T, l *Loan) [2]uint64 {
	t.Helper()
	fn := escapingSym(t, pairIntoSym)
	var in, out [2]uint64
	in[0], in[1] = 5, 6
	out[0], out[1] = 0x1111, 0x2222
	var p runtime.Pinner
	p.Pin(&in)
	p.Pin(&out)
	defer p.Unpin()
	if _, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(l.Function()), swiftcall.Int(l.Context()),
		swiftcall.Int(uintptr(unsafe.Pointer(&in))),
		swiftcall.Int(uintptr(unsafe.Pointer(&out))),
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestReturnedOpaqueLoanZeroesTheResultBuffer closes a path C1b disclosed and
// did not gate: an invocation of a returned loan answered zero words but left
// an indirect result buffer untouched, so the callee read whatever was on its
// stack. The registry now keeps a returned loan's zero closure for the life of
// the process, which is what makes the shape's zero value reachable after the
// return.
//
// The buffer is observed through c2aApplyPairInto, whose result the caller
// owns: nothing in a nonescaping probe lets the caller see the buffer the
// closure writes, because there it is the callee's own temporary.
func TestReturnedOpaqueLoanZeroesTheResultBuffer(t *testing.T) {
	l := lendPairFunc(0xAB)
	if got := applyPairInto(t, l); got[0] != 0xABABABABABABABAB || got[1] != 0xABABABABABABABAB {
		t.Fatalf("the live call answered %#x, want the closure's bytes", got)
	}

	before := Revoked()
	l.Return()
	got := applyPairInto(t, l)
	if n := Revoked() - before; n != 1 {
		t.Fatalf("Revoked advanced by %d, want 1", n)
	}
	if got[0] != 0 || got[1] != 0 {
		t.Fatalf("the call after Return answered %#x, want zeroes: the result buffer was not zeroed", got)
	}
}

// TestReturnedLoanStillZeroesAfterALaterLend is the gate the test above cannot
// be: it returns the loan and then lends another one before invoking. A
// registry that recycled the returned loan's token would hand the successor
// the predecessor's name, the lookup would miss, and the result buffer would
// be left as the callee found it -- which is exactly the C1b hazard, only
// displaced by one Lend. Tokens are not recycled, so the window is the whole
// life of the process rather than the gap before the next Lend.
func TestReturnedLoanStillZeroesAfterALaterLend(t *testing.T) {
	l := lendPairFunc(0xAB)
	l.Return()

	next := lendPairFunc(0xCD)
	defer next.Return()

	before := Revoked()
	got := applyPairInto(t, l)
	if got[0] != 0 || got[1] != 0 {
		t.Fatalf("the returned loan answered %#x after a later Lend, want zeroes", got)
	}
	if n := Revoked() - before; n != 1 {
		t.Fatalf("Revoked advanced by %d, want 1", n)
	}
}

// TestReturnedValueLoanIsNotConfusedWithALaterLoan is the value registry's
// reuse witness, the counterpart of
// TestRevokedContextIsNotConfusedWithItsSuccessor on the escaping side. A
// returned loan's context word must never reach a later loan's Go func: the
// successor answers 0xCD, so 0xCD in the predecessor's result buffer is the
// confusion, and the predecessor's own Revoked report is what must happen
// instead.
func TestReturnedValueLoanIsNotConfusedWithALaterLoan(t *testing.T) {
	l := lendPairFunc(0xAB)
	l.Return()

	next := lendPairFunc(0xCD)
	defer next.Return()
	if got := applyPairInto(t, next); got[0] != 0xCDCDCDCDCDCDCDCD || got[1] != 0xCDCDCDCDCDCDCDCD {
		t.Fatalf("the successor answered %#x, want its own bytes: it is not the live loan", got)
	}
	before := Revoked()
	got := applyPairInto(t, l)
	if got[0] == 0xCDCDCDCDCDCDCDCD || got[1] == 0xCDCDCDCDCDCDCDCD {
		t.Fatalf("the returned loan answered %#x: its context reached the successor's func", got)
	}
	if l.Context() == next.Context() {
		t.Fatalf("the returned loan and its successor share context %#x", l.Context())
	}
	if got[0] != 0 || got[1] != 0 {
		t.Fatalf("the returned loan answered %#x, want zeroes", got)
	}
	if n := Revoked() - before; n != 1 {
		t.Fatalf("Revoked advanced by %d, want 1", n)
	}
}

// TestLoansDoesNotCountReturnedLoans verifies [Loans] counts only live loans
// and drops returned entries immediately.
func TestLoansDoesNotCountReturnedLoans(t *testing.T) {
	base := Loans()
	l := lendPairFunc(0xAB)
	if n := Loans() - base; n != 1 {
		t.Fatalf("%d loans live after Lend, want 1", n)
	}
	l.Return()
	if n := Loans() - base; n != 0 {
		t.Fatalf("%d loans live after Return, want 0: a returned loan is still counted", n)
	}
}

// TestValueLoansMapRemovedOnReturn verifies Return removes entries from
// valueLoans.m so the registry map does not grow unboundedly over process
// lifetime, and that LendIntArrayFunc reuses a single shared builder.
func TestValueLoansMapRemovedOnReturn(t *testing.T) {
	valueLoansLen := func() int {
		valueLoans.Lock()
		defer valueLoans.Unlock()
		return len(valueLoans.m)
	}
	if got := valueLoansLen(); got != 0 {
		t.Fatalf("initial valueLoans.m size = %d, want 0", got)
	}

	loans := []*Loan{
		lendPairFunc(0xAB),
		LendStringMapFunc(func(s string) string { return s }),
		LendIntArrayFunc(func(in []int) []int { return in }),
	}
	throwLoan, err := LendThrowingIntFunc(func() (int, error) { return 1, nil })
	if err != nil {
		t.Fatalf("LendThrowingIntFunc: %v", err)
	}
	loans = append(loans, throwLoan)

	if got := valueLoansLen(); got != len(loans) {
		t.Fatalf("valueLoans.m size while live = %d, want %d", got, len(loans))
	}
	for _, l := range loans {
		l.Return()
	}
	if got := valueLoansLen(); got != 0 {
		t.Fatalf("valueLoans.m size after Return = %d, want 0", got)
	}

	b1, err1 := getIntArrayBuilder()
	b2, err2 := getIntArrayBuilder()
	if err1 != nil || err2 != nil {
		t.Fatalf("getIntArrayBuilder errors: %v, %v", err1, err2)
	}
	if b1 == nil || b1 != b2 {
		t.Fatalf("getIntArrayBuilder returned distinct builders: %p vs %p", b1, b2)
	}
}

// TestFailedIntArrayLoanAnswersTheEmptyArray closes the other path C1b
// disclosed and did not gate: LendIntArrayFunc's zero value, the empty Array,
// was built by no test. A contained failure is what asks for it, and the
// callee then appends 99 to it, so an answer of exactly [99] is the empty
// Array observed from Swift.
func TestFailedIntArrayLoanAnswersTheEmptyArray(t *testing.T) {
	fn := valueSym(t, applyArraySym)
	l := LendIntArrayFunc(func(in []int) []int {
		panic("the lent func panics")
	})
	defer l.Return()

	arg := buildIntArray(t, []int{1, 2, 3})
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(l.Function()), swiftcall.Int(l.Context()),
		swiftcall.Int(arg.Word()),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Err(); err == nil || !strings.Contains(err.Error(), "the lent func panics") {
		t.Fatalf("Err = %v, want the contained panic", err)
	}
	if got := fmt.Sprint(readBackIntArray(t, r.R1)); got != "[99]" {
		t.Fatalf("the failed loan answered %s, want [99]: the empty Array is not what reached Swift", got)
	}
}
