//go:build darwin && arm64

package swiftclosure

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

var (
	regOnce     sync.Once
	regHandle   uintptr
	regBuildErr error
)

func regSym(t *testing.T, name string) uintptr {
	t.Helper()
	regOnce.Do(func() {
		dir, err := fixture.BuildAs("closurebugreg", filepath.Join("testdata", "regression.swift"))
		if err != nil {
			regBuildErr = err
			return
		}
		h, err := dl.Dlopen(filepath.Join(dir, "libclosurebugreg.dylib"), dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			regBuildErr = err
			return
		}
		regHandle = h
	})
	if regBuildErr != nil {
		fixture.SkipOrFail(t, "regression fixture unavailable: %v", regBuildErr)
	}
	p, err := dl.Dlsym(regHandle, name)
	if err != nil {
		t.Fatalf("Dlsym(%s): %v", name, err)
	}
	return p
}

// regBigIndirect matches RegBigIndirect in testdata/regression.swift.
type regBigIndirect struct {
	a, b, c, d int64
	label      swiftstring.String
}

func writeZeroRegBigIndirect(f *Frame) {
	if f.X[0] == 0 {
		return
	}
	empty, _ := swiftstring.FromUTF8("")
	*(*regBigIndirect)(unsafe.Add(nil, f.X[0])) = regBigIndirect{
		a:     10,
		b:     20,
		c:     30,
		d:     40,
		label: empty,
	}
}

// TestAsyncIndirectZeroPreservesX0AndRecovers verifies invokeEscapingAsync
// preserves the indirect result buffer pointer in f.X[0] across callback error,
// subsequent prevErr, and revoked paths, and recovers panics in zero hooks.
func TestAsyncIndirectZeroPreservesX0AndRecovers(t *testing.T) {
	art, err := swiftasync.Open()
	if err != nil {
		t.Fatalf("swiftasync.Open: %v", err)
	}
	defer art.Close()

	afpAddr := regSym(t, "$s13closurebugreg20regCallAsyncIndirectySiAA06RegBigE0VyYaYbcYaFTu")
	fn, err := swiftasync.ReadFunction(afpAddr)
	if err != nil {
		t.Fatalf("ReadFunction: %v", err)
	}
	plan := swiftasync.Plan{
		Symbol: "regCallAsyncIndirect",
		Args:   2,
		Result: swiftasync.ResultWord,
	}

	t.Run("CallbackErrorAndPrevErr", func(t *testing.T) {
		var callSawX0 atomic.Uint64
		var zeroSawX0 atomic.Uint64
		var zeroCalls atomic.Int32
		esc, err := LendEscapingAsyncFrameFunc(
			false,
			func(f *Frame) error {
				callSawX0.Store(uint64(f.X[0]))
				// Clobber f.X[0] before returning an error to prove origX0 is restored.
				f.X[0] = 0
				return errors.New("intentional failure")
			},
			func(f *Frame) {
				zeroCalls.Add(1)
				zeroSawX0.Store(uint64(f.X[0]))
				writeZeroRegBigIndirect(f)
			},
		)
		if err != nil {
			t.Fatalf("LendEscapingAsyncFrameFunc: %v", err)
		}
		defer esc.Close()

		// First call: callback returns error.
		ctxBox := esc.RetainContext()
		got, err := art.CallWord(context.Background(), plan, fn, 0, esc.Function(), ctxBox)
		if err != nil {
			t.Fatalf("first CallWord: %v", err)
		}
		if callSawX0.Load() == 0 {
			t.Fatal("call(f) saw f.X[0] == 0")
		}
		if zeroSawX0.Load() != callSawX0.Load() {
			t.Fatalf("zero(f) saw f.X[0]=%#x, want %#x", zeroSawX0.Load(), callSawX0.Load())
		}
		if got != 100 {
			t.Fatalf("first CallWord = %d, want 100 from fallback struct", got)
		}

		// Second call: hits prevErr path without invoking call(f).
		zeroSawX0.Store(0)
		ctxBox2 := esc.RetainContext()
		got2, err := art.CallWord(context.Background(), plan, fn, 0, esc.Function(), ctxBox2)
		if err != nil {
			t.Fatalf("second CallWord (prevErr): %v", err)
		}
		if zeroSawX0.Load() == 0 {
			t.Fatal("prevErr path handed f.X[0] == 0 to zero(f)")
		}
		if got2 != 100 || zeroCalls.Load() != 2 {
			t.Fatalf("second CallWord = (%d, zeroCalls=%d), want (100, 2)", got2, zeroCalls.Load())
		}
	})

	t.Run("RevokedPath", func(t *testing.T) {
		var zeroSawX0 atomic.Uint64
		esc, err := LendEscapingAsyncFrameFunc(
			false,
			func(f *Frame) error { return nil },
			func(f *Frame) {
				zeroSawX0.Store(uint64(f.X[0]))
				writeZeroRegBigIndirect(f)
			},
		)
		if err != nil {
			t.Fatalf("LendEscapingAsyncFrameFunc: %v", err)
		}
		ctxBox := esc.RetainContext()
		esc.Close()

		got, err := art.CallWord(context.Background(), plan, fn, 0, esc.Function(), ctxBox)
		if err != nil {
			t.Fatalf("CallWord (revoked): %v", err)
		}
		if zeroSawX0.Load() == 0 {
			t.Fatal("revoked path handed f.X[0] == 0 to zero(f)")
		}
		if got != 100 {
			t.Fatalf("revoked CallWord = %d, want 100", got)
		}
	})

	t.Run("ZeroHookPanicRecovered", func(t *testing.T) {
		esc, err := LendEscapingAsyncFrameFunc(
			false,
			func(f *Frame) error { return errors.New("trigger zero") },
			func(f *Frame) {
				writeZeroRegBigIndirect(f)
				panic("zero hook boom")
			},
		)
		if err != nil {
			t.Fatalf("LendEscapingAsyncFrameFunc: %v", err)
		}
		defer esc.Close()

		ctxBox := esc.RetainContext()
		got, err := art.CallWord(context.Background(), plan, fn, 0, esc.Function(), ctxBox)
		if err != nil {
			t.Fatalf("CallWord (zero panic): %v", err)
		}
		if got != 100 {
			t.Fatalf("CallWord after recovered zero panic = %d, want 100", got)
		}
	})
}

type regTypedNilErr struct{ msg string }

func (e *regTypedNilErr) Error() string { return e.msg }

type regPanickingErr struct{}

func (regPanickingErr) Error() string { panic("Error() method boom") }

// TestThrowingTypedNilAndPanickingErrorSafe verifies newSwiftError safely
// handles typed-nil and panicking error implementations across nonescaping,
// escaping, and async throwing closures.
func TestThrowingTypedNilAndPanickingErrorSafe(t *testing.T) {
	env := openTAEnv(t)

	cases := []struct {
		name string
		err  error
	}{
		{"typed-nil", (*regTypedNilErr)(nil)},
		{"panicking-Error", regPanickingErr{}},
	}

	for _, tc := range cases {
		t.Run("nonescaping/"+tc.name, func(t *testing.T) {
			loan, err := LendThrowingIntFunc(func() (int, error) {
				return 0, tc.err
			})
			if err != nil {
				t.Fatalf("LendThrowingIntFunc: %v", err)
			}
			defer loan.Return()

			got := env.callString(t, taCallNoEscapeThrowIntSym, swiftcall.Int(loan.Function()), swiftcall.Int(loan.Context()))
			if !strings.HasPrefix(got, "err:invalid ") {
				t.Fatalf("callNoEscapeThrowInt = %q, want err:invalid ...", got)
			}
		})

		t.Run("escaping/"+tc.name, func(t *testing.T) {
			esc, err := LendEscapingThrowingIntFunc(func() (int, error) {
				return 0, tc.err
			})
			if err != nil {
				t.Fatalf("LendEscapingThrowingIntFunc: %v", err)
			}
			defer esc.Close()

			ctxBox := esc.RetainContext()
			env.callVoid(t, taInstallEscThrowIntASym, swiftcall.Int(esc.Function()), swiftcall.Int(ctxBox))
			defer env.callVoid(t, taClearEscThrowIntASym)

			got := env.callString(t, taCallEscThrowIntASym)
			if !strings.HasPrefix(got, "err:invalid ") {
				t.Fatalf("callEscThrowIntA = %q, want err:invalid ...", got)
			}
		})

		t.Run("async/"+tc.name, func(t *testing.T) {
			esc, err := LendEscapingAsyncThrowingIntFunc(func() (int, error) {
				return 0, tc.err
			})
			if err != nil {
				t.Fatalf("LendEscapingAsyncThrowingIntFunc: %v", err)
			}
			defer esc.Close()

			fn, err := swiftasync.ReadFunction(env.sym(t, taCallAsyncThrowIntTuSym))
			if err != nil {
				t.Fatalf("ReadFunction: %v", err)
			}
			plan := swiftasync.Plan{
				Symbol: "callAsyncThrowInt",
				Args:   2,
				Result: swiftasync.ResultString,
			}
			ctxBox := esc.RetainContext()
			got, err := env.asyncRT.CallString(context.Background(), plan, fn, 0, esc.Function(), ctxBox)
			if err != nil {
				t.Fatalf("CallString: %v", err)
			}
			if !strings.HasPrefix(got, "err:invalid ") {
				t.Fatalf("callAsyncThrowInt = %q, want err:invalid ...", got)
			}
		})
	}
}

// TestLendOpaqueFuncNegativeSizeAndZeroPanicRecovery verifies LendOpaqueFunc
// rejects size < 0 without panicking and that panics inside loan zero hooks
// are recovered across both loanBody.run and revoked invokeValue paths.
func TestLendOpaqueFuncNegativeSizeAndZeroPanicRecovery(t *testing.T) {
	fn := valueSym(t, applyPairSym)

	before := Loans()
	loan := LendOpaqueFunc(-1, func(b []byte) []byte { return b })
	defer loan.Return()
	if loan.Err() == nil {
		t.Fatal("LendOpaqueFunc(-1, ...).Err() = nil, want error")
	}

	var inBuf, outBuf [16]byte
	var pin runtime.Pinner
	pin.Pin(&inBuf[0])
	pin.Pin(&outBuf[0])
	defer pin.Unpin()

	if _, err := swiftcall.Invoke(fn, 0, uintptr(unsafe.Pointer(&outBuf[0])), []swiftcall.Arg{
		swiftcall.Int(loan.Function()),
		swiftcall.Int(loan.Context()),
		swiftcall.Int(uintptr(unsafe.Pointer(&inBuf[0]))),
	}); err != nil {
		t.Fatalf("Invoke with negative-size LendOpaqueFunc: %v", err)
	}
	loan.Return()
	if got := Loans(); got != before {
		t.Fatalf("Loans() = %d after Return, want %d", got, before)
	}

	// Verify runLoanHook recovers panics inside zero(f) through the real Swift
	// trampoline on all three paths: call panic -> zero, prevErr -> zero, and
	// revoked -> zero.
	panickingZeroLoan := lend(&loanBody{
		call: func(f *Frame) error { panic("call boom") },
		zero: func(f *Frame) { panic("zero boom") },
	})
	invokePair := func(l *Loan) {
		t.Helper()
		if _, err := swiftcall.Invoke(fn, 0, uintptr(unsafe.Pointer(&outBuf[0])), []swiftcall.Arg{
			swiftcall.Int(l.Function()),
			swiftcall.Int(l.Context()),
			swiftcall.Int(uintptr(unsafe.Pointer(&inBuf[0]))),
		}); err != nil {
			t.Fatalf("Invoke panickingZeroLoan: %v", err)
		}
	}
	invokePair(panickingZeroLoan)
	if panickingZeroLoan.Err() == nil {
		t.Fatal("panicking call+zero loan did not record error")
	}
	// Second invocation takes the prevErr -> b.zero(f) path.
	invokePair(panickingZeroLoan)
	// Revoked invocation takes the body == nil -> zero(f) path.
	panickingZeroLoan.Return()
	invokePair(panickingZeroLoan)
}

// TestLendIntFuncPanicRecovered verifies invokeIntFunc recovers panics instead
// of unwinding into Swift frames.
func TestLendIntFuncPanicRecovered(t *testing.T) {
	fn := sym(t, "$s8c1aprobe11c1aApplyIntyS3iXE_SitF")
	c := LendIntFunc(func(v int) int {
		panic("boom inside LendIntFunc")
	})
	defer c.Return()

	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(c.Function()),
		swiftcall.Int(c.Context()),
		swiftcall.Int(10),
	})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	// c1aApplyInt returns f(x) + 1, so recovered 0 produces 1.
	if got := int(r.R1); got != 1 {
		t.Fatalf("c1aApplyInt after panic = %d, want 1", got)
	}
}

// TestLendIntFuncNilNotCountedLive verifies LendIntFunc(nil) does not store a
// nil entry counted live by Loans().
func TestLendIntFuncNilNotCountedLive(t *testing.T) {
	fn := sym(t, "$s8c1aprobe11c1aApplyIntyS3iXE_SitF")
	beforeLoans := Loans()
	beforeRevoked := Revoked()

	c := LendIntFunc(nil)
	defer c.Return()

	if got := Loans(); got != beforeLoans {
		t.Fatalf("Loans() after LendIntFunc(nil) = %d, want %d", got, beforeLoans)
	}
	if c.Context() != 0 {
		t.Fatalf("LendIntFunc(nil).Context() = %#x, want 0", c.Context())
	}
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(c.Function()),
		swiftcall.Int(c.Context()),
		swiftcall.Int(7),
	})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got := int(r.R1); got != 1 {
		t.Fatalf("c1aApplyInt with LendIntFunc(nil) = %d, want 1", got)
	}
	if got := Revoked(); got != beforeRevoked+1 {
		t.Fatalf("Revoked() = %d, want %d", got, beforeRevoked+1)
	}
	c.Return()
	if got := Loans(); got != beforeLoans {
		t.Fatalf("Loans() after Return = %d, want %d", got, beforeLoans)
	}
}

// TestEscapingIntNullContextRevoked verifies dispatchEscaping guards box == 0
// instead of dereferencing box + boxPayload.
func TestEscapingIntNullContextRevoked(t *testing.T) {
	fn0 := regSym(t, "$s13closurebugreg18regCallEscapingIntyS2iycF")
	fn1 := regSym(t, "$s13closurebugreg21regCallEscapingIntArgyS2i_S2ictF")

	esc0, err := LendEscapingIntFunc(func() int { return 42 })
	if err != nil {
		t.Fatalf("LendEscapingIntFunc: %v", err)
	}
	esc0.Close()
	if esc0.Context() != 0 {
		t.Fatalf("esc0.Context() after Close = %#x, want 0", esc0.Context())
	}
	before := EscapingRevoked()
	r0, err := swiftcall.Invoke(fn0, 0, 0, []swiftcall.Arg{
		swiftcall.Int(esc0.Function()),
		swiftcall.Int(0),
	})
	if err != nil {
		t.Fatalf("Invoke regCallEscapingInt(null ctx): %v", err)
	}
	if r0.R1 != 0 {
		t.Fatalf("regCallEscapingInt(null ctx) = %d, want 0", r0.R1)
	}

	esc1, err := LendEscapingIntArgFunc(func(x int) int { return x + 1 })
	if err != nil {
		t.Fatalf("LendEscapingIntArgFunc: %v", err)
	}
	esc1.Close()
	r1, err := swiftcall.Invoke(fn1, 0, 0, []swiftcall.Arg{
		swiftcall.Int(99),
		swiftcall.Int(esc1.Function()),
		swiftcall.Int(0),
	})
	if err != nil {
		t.Fatalf("Invoke regCallEscapingIntArg(null ctx): %v", err)
	}
	if r1.R1 != 0 {
		t.Fatalf("regCallEscapingIntArg(null ctx) = %d, want 0", r1.R1)
	}
	if got := EscapingRevoked() - before; got != 2 {
		t.Fatalf("EscapingRevoked advanced by %d, want 2", got)
	}
}

// TestNilReceiversSafe verifies nil receivers on Escaping, EscapingString,
// EscapingStringArg, Loan, and IntFunc never panic.
func TestNilReceiversSafe(t *testing.T) {
	var (
		esc       *Escaping
		escStr    *EscapingString
		escStrArg *EscapingStringArg
		zeroStr   EscapingString
		zeroArg   EscapingStringArg
		loan      *Loan
		intFn     *IntFunc
	)

	if esc.Function() != 0 || esc.Context() != 0 || esc.RetainContext() != 0 || esc.Err() != nil || esc.Destroyed() {
		t.Fatal("nil *Escaping returned non-zero state")
	}
	esc.Close()

	if escStr.Function() != 0 || escStr.Context() != 0 || escStr.RetainContext() != 0 || escStr.Err() != nil || escStr.Destroyed() {
		t.Fatal("nil *EscapingString returned non-zero state")
	}
	escStr.Close()
	if zeroStr.Function() != 0 || zeroStr.Context() != 0 || zeroStr.RetainContext() != 0 || zeroStr.Err() != nil || zeroStr.Destroyed() {
		t.Fatal("zero EscapingString returned non-zero state")
	}
	zeroStr.Close()

	if escStrArg.Function() != 0 || escStrArg.Context() != 0 || escStrArg.RetainContext() != 0 || escStrArg.Err() != nil || escStrArg.Destroyed() {
		t.Fatal("nil *EscapingStringArg returned non-zero state")
	}
	escStrArg.Close()
	if zeroArg.Function() != 0 || zeroArg.Context() != 0 || zeroArg.RetainContext() != 0 || zeroArg.Err() != nil || zeroArg.Destroyed() {
		t.Fatal("zero EscapingStringArg returned non-zero state")
	}
	zeroArg.Close()

	if loan.Function() != 0 || loan.Context() != 0 || loan.Err() != nil {
		t.Fatal("nil *Loan returned non-zero state")
	}
	loan.Return()

	if intFn.Function() != 0 || intFn.Context() != 0 {
		t.Fatal("nil *IntFunc returned non-zero state")
	}
	intFn.Return()
}
