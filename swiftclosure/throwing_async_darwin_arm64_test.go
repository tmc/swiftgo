//go:build darwin && arm64

package swiftclosure

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

var (
	taOnce     sync.Once
	taLib      string
	taBuildErr error
)

func taProbe(t *testing.T) string {
	t.Helper()
	taOnce.Do(func() {
		dir, err := fixture.BuildAs("taprobe", filepath.Join("testdata", "throwing_async.swift"))
		if err != nil {
			taBuildErr = err
			return
		}
		taLib = filepath.Join(dir, "libtaprobe.dylib")
	})
	if taBuildErr != nil {
		fixture.SkipOrFail(t, "throwing/async probe unavailable: %v", taBuildErr)
	}
	return taLib
}

const (
	taResilientValMaSym = "$s7taprobe12ResilientValVMa"
	taMakeValSym        = "$s7taprobe16makeResilientValyAA0cD0VSS_SitF"
	taReadValSym        = "$s7taprobe16readResilientValySSAA0cD0VF"

	taCallNoEscapeThrowIntSym        = "$s7taprobe20callNoEscapeThrowIntySSSiyKXEF"
	taCallNoEscapeThrowIntArgSym     = "$s7taprobe23callNoEscapeThrowIntArgySSSi_S2iKXEtF"
	taCallNoEscapeThrowStringSym     = "$s7taprobe23callNoEscapeThrowStringyS2SyKXEF"
	taCallNoEscapeThrowStringMapSym  = "$s7taprobe26callNoEscapeThrowStringMapyS2S_S2SKXEtF"
	taCallNoEscapeThrowStrConsumeSym = "$s7taprobe33callNoEscapeThrowStringConsumeMapyS2Sn_S2SnKXEtF"
	taCallNoEscapeThrowValSym        = "$s7taprobe20callNoEscapeThrowValySSAA09ResilientF0V_A2DKXEtF"
	taCallNoEscapeThrowValConsumeSym = "$s7taprobe27callNoEscapeThrowValConsumeySSAA09ResilientF0Vn_A2DnKXEtF"
	taCallNoEscapeThrowNSErrorSym    = "$s7taprobe28callNoEscapeThrowNSErrorInfoySSSiyKXEF"

	taLoopNoEscapeThrowIntNoDescSym  = "$s7taprobe020loopNoEscapeThrowIntC4DescyS2i_S2iKXEtF"
	taLoopNoEscapeThrowIntSym        = "$s7taprobe20loopNoEscapeThrowIntyS2i_S2iKXEtF"
	taLoopNoEscapeThrowValConsumeSym = "$s7taprobe27loopNoEscapeThrowValConsumeyS2i_AA09ResilientF0VADnKXEtF"
	taLoopLeakControlSym             = "$s7taprobe15loopLeakControlyS2iF"

	taInstallEscThrowIntASym      = "$s7taprobe19installEscThrowIntAyySiyKcF"
	taCopyEscThrowIntAToBSym      = "$s7taprobe19copyEscThrowIntAToByyF"
	taClearEscThrowIntASym        = "$s7taprobe17clearEscThrowIntAyyF"
	taClearEscThrowIntBSym        = "$s7taprobe17clearEscThrowIntByyF"
	taCallEscThrowIntASym         = "$s7taprobe16callEscThrowIntASSyF"
	taCallEscThrowIntBSym         = "$s7taprobe16callEscThrowIntBSSyF"
	taCallEscThrowIntAForeignSym  = "$s7taprobe31callEscThrowIntAOnForeignThreadSSyF"
	taInstallEscThrowIntArgSym    = "$s7taprobe21installEscThrowIntArgyyS2iKcF"
	taClearEscThrowIntArgSym      = "$s7taprobe19clearEscThrowIntArgyyF"
	taCallEscThrowIntArgSym       = "$s7taprobe18callEscThrowIntArgySSSiF"
	taInstallEscThrowStrSym       = "$s7taprobe18installEscThrowStryySSyKcF"
	taClearEscThrowStrSym         = "$s7taprobe16clearEscThrowStryyF"
	taCallEscThrowStrSym          = "$s7taprobe15callEscThrowStrSSyF"
	taInstallEscThrowStrConsSym   = "$s7taprobe25installEscThrowStrConsumeyyS2SnKcF"
	taClearEscThrowStrConsSym     = "$s7taprobe23clearEscThrowStrConsumeyyF"
	taCallEscThrowStrConsSym      = "$s7taprobe22callEscThrowStrConsumeyS2SnF"
	taInstallEscThrowValConsSym   = "$s7taprobe25installEscThrowValConsumeyyAA09ResilientE0VADnKcF"
	taClearEscThrowValConsSym     = "$s7taprobe23clearEscThrowValConsumeyyF"
	taCallEscThrowValConsSym      = "$s7taprobe22callEscThrowValConsumeySSAA09ResilientE0VnF"

	taInstallEscAsyncIntASym     = "$s7taprobe19installEscAsyncIntAyySiyYaYbcF"
	taCopyEscAsyncIntAToBSym     = "$s7taprobe19copyEscAsyncIntAToByyF"
	taClearEscAsyncIntASym       = "$s7taprobe17clearEscAsyncIntAyyF"
	taClearEscAsyncIntBSym       = "$s7taprobe17clearEscAsyncIntByyF"
	taCallEscAsyncIntATuSym      = "$s7taprobe16callEscAsyncIntASiyYaFTu"
	taCallEscAsyncIntBTuSym      = "$s7taprobe16callEscAsyncIntBSiyYaFTu"
	taInstallEscAsyncThrowIntSym = "$s7taprobe23installEscAsyncThrowIntyySiyYaYbKcF"
	taClearEscAsyncThrowIntSym   = "$s7taprobe21clearEscAsyncThrowIntyyF"
	taCallEscAsyncThrowIntTuSym  = "$s7taprobe20callEscAsyncThrowIntSSyYaFTu"

	taCallAsyncIntTuSym         = "$s7taprobe12callAsyncIntyS2iyYaYbcYaFTu"
	taCallAsyncIntArgTuSym      = "$s7taprobe15callAsyncIntArgyS2i_S2iYaYbctYaFTu"
	taCallAsyncThrowIntTuSym    = "$s7taprobe17callAsyncThrowIntySSSiyYaYbKcYaFTu"
	taCallAsyncThrowIntArgTuSym = "$s7taprobe20callAsyncThrowIntArgySSSi_S2iYaYbKctYaFTu"
	taCallAsyncStringTuSym      = "$s7taprobe15callAsyncStringyS2SyYaYbcYaFTu"
	taCallAsyncThrowStringTuSym = "$s7taprobe20callAsyncThrowStringyS2SyYaYbKcYaFTu"
	taCallAsyncConcurrentTuSym  = "$s7taprobe19callAsyncConcurrentyS2i_S2iYaYbctYaFTu"
	taLoopAsyncThrowIntTuSym    = "$s7taprobe17loopAsyncThrowIntyS2i_S2iYaYbKctYaFTu"

	taInstallEscAsyncVoidASym         = "$s7taprobe20installEscAsyncVoidAyyyyYaYbcF"
	taCopyEscAsyncVoidAToBSym         = "$s7taprobe20copyEscAsyncVoidAToByyF"
	taClearEscAsyncVoidASym           = "$s7taprobe18clearEscAsyncVoidAyyF"
	taClearEscAsyncVoidBSym           = "$s7taprobe18clearEscAsyncVoidByyF"
	taCallEscAsyncVoidATuSym          = "$s7taprobe17callEscAsyncVoidAyyYaFTu"
	taCallEscAsyncVoidBTuSym          = "$s7taprobe17callEscAsyncVoidByyYaFTu"
	taInstallEscAsyncThrowVoidSym     = "$s7taprobe24installEscAsyncThrowVoidyyyyYaYbKcF"
	taClearEscAsyncThrowVoidSym       = "$s7taprobe22clearEscAsyncThrowVoidyyF"
	taCallEscAsyncThrowVoidTuSym      = "$s7taprobe21callEscAsyncThrowVoidSSyYaFTu"
	taCallAsyncVoidTuSym              = "$s7taprobe13callAsyncVoidyyyyYaYbcYaFTu"
	taCallAsyncVoidInTaskSym          = "$s7taprobe19callAsyncVoidInTaskySSyyYaYbcF"
	taCallAsyncVoidMainActorIsoSym    = "$s7taprobe30callAsyncVoidMainActorIsolatedySbyyYaYbYAXEF"
	taCallAsyncVoidConcurrentTuSym    = "$s7taprobe23callAsyncVoidConcurrentyySi_yyYaYbctYaFTu"
	taCallAsyncThrowVoidTuSym         = "$s7taprobe18callAsyncThrowVoidySSyyYaYbKcYaFTu"
	taCallAsyncThrowVoidInTaskSym     = "$s7taprobe24callAsyncThrowVoidInTaskySSyyYaYbKcF"
	taLoopAsyncVoidTuSym              = "$s7taprobe13loopAsyncVoidyS2i_yyYaYbctYaFTu"
	taLoopAsyncThrowVoidTuSym         = "$s7taprobe18loopAsyncThrowVoidyS2i_yyYaYbKctYaFTu"
)

type taEnv struct {
	rt      *swiftruntime.Runtime
	asyncRT *swiftasync.Runtime
	handle  uintptr
	valType swiftruntime.Type
}

func openTAEnv(t *testing.T) *taEnv {
	t.Helper()
	lib := taProbe(t)
	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Load(lib); err != nil {
		rt.Close()
		t.Fatal(err)
	}
	conc, err := swiftruntime.OpenConcurrency()
	if err != nil {
		rt.Close()
		t.Fatal(err)
	}
	art, err := swiftasync.New(rt, conc)
	if err != nil {
		rt.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = art.Close()
		rt.Close()
	})
	env := &taEnv{rt: rt, asyncRT: art, handle: h}
	r, err := swiftcall.Invoke(env.sym(t, taResilientValMaSym), 0, 0, []swiftcall.Arg{swiftcall.Int(0)})
	if err != nil {
		t.Fatal(err)
	}
	env.valType, err = rt.TypeFromPointer(r.R1)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func (e *taEnv) sym(t *testing.T, name string) uintptr {
	t.Helper()
	p, err := dl.Dlsym(e.handle, name)
	if err != nil {
		t.Fatalf("dlsym %s: %v", name, err)
	}
	return p
}

func (e *taEnv) callString(t *testing.T, sym string, args ...swiftcall.Arg) string {
	t.Helper()
	r, err := swiftcall.Invoke(e.sym(t, sym), 0, 0, args)
	if err != nil {
		t.Fatalf("call %s: %v", sym, err)
	}
	out := swiftstring.String{CountAndFlags: uint64(r.R1), Object: r.R2}
	defer out.Release()
	s, err := out.GoString()
	if err != nil {
		t.Fatalf("decode string from %s: %v", sym, err)
	}
	return s
}

func (e *taEnv) callVoid(t *testing.T, sym string, args ...swiftcall.Arg) {
	t.Helper()
	if _, err := swiftcall.Invoke(e.sym(t, sym), 0, 0, args); err != nil {
		t.Fatalf("call %s: %v", sym, err)
	}
}

func (e *taEnv) makeVal(t *testing.T, dst unsafe.Pointer, label string, count int) {
	t.Helper()
	s, err := swiftstring.FromUTF8(label)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Release()
	_, err = swiftcall.Invoke(e.sym(t, taMakeValSym), 0, uintptr(dst), []swiftcall.Arg{
		swiftcall.Int(uintptr(s.CountAndFlags)),
		swiftcall.Int(s.Object),
		swiftcall.Int(uintptr(count)),
	})
	if err != nil {
		t.Fatalf("makeResilientVal: %v", err)
	}
}

func (e *taEnv) readVal(t *testing.T, p unsafe.Pointer) string {
	t.Helper()
	return e.callString(t, taReadValSym, swiftcall.Int(uintptr(p)))
}

func TestThrowingNoEscapeBasic(t *testing.T) {
	env := openTAEnv(t)
	startLoans := Loans()
	t.Cleanup(func() {
		if got := Loans(); got != startLoans {
			t.Errorf("Loans() = %d, want %d", got, startLoans)
		}
	})

	// () throws -> Int: success, error, NSError inspection, then success again (not poisoned).
	var mode int
	cInt, err := LendThrowingIntFunc(func() (int, error) {
		switch mode {
		case 0:
			return 42, nil
		case 1:
			return 0, errors.New("go int failure")
		default:
			return 99, nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cInt.Return()

	if got := env.callString(t, taCallNoEscapeThrowIntSym, swiftcall.Int(cInt.Function()), swiftcall.Int(cInt.Context())); got != "ok:42" {
		t.Fatalf("() throws -> Int success = %q, want ok:42", got)
	}
	mode = 1
	if got := env.callString(t, taCallNoEscapeThrowIntSym, swiftcall.Int(cInt.Function()), swiftcall.Int(cInt.Context())); got != "err:go int failure" {
		t.Fatalf("() throws -> Int error = %q, want err:go int failure", got)
	}
	if got := env.callString(t, taCallNoEscapeThrowNSErrorSym, swiftcall.Int(cInt.Function()), swiftcall.Int(cInt.Context())); got != "nserr:swiftgo:1:go int failure" {
		t.Fatalf("NSError bridge info = %q, want nserr:swiftgo:1:go int failure", got)
	}
	if err := cInt.Err(); err != nil {
		t.Fatalf("normal throw poisoned Loan.Err: %v", err)
	}
	mode = 2
	if got := env.callString(t, taCallNoEscapeThrowIntSym, swiftcall.Int(cInt.Function()), swiftcall.Int(cInt.Context())); got != "ok:99" {
		t.Fatalf("() throws -> Int after throw = %q, want ok:99", got)
	}

	// (Int) throws -> Int
	cArg, err := LendThrowingIntArgFunc(func(x int) (int, error) {
		if x < 0 {
			return 0, fmt.Errorf("negative input %d", x)
		}
		return x * 10, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cArg.Return()

	if got := env.callString(t, taCallNoEscapeThrowIntArgSym, swiftcall.Int(7), swiftcall.Int(cArg.Function()), swiftcall.Int(cArg.Context())); got != "ok:70" {
		t.Fatalf("(Int) throws -> Int ok = %q, want ok:70", got)
	}
	neg := -3
	if got := env.callString(t, taCallNoEscapeThrowIntArgSym, swiftcall.Int(uintptr(int64(neg))), swiftcall.Int(cArg.Function()), swiftcall.Int(cArg.Context())); got != "err:negative input -3" {
		t.Fatalf("(Int) throws -> Int err = %q, want err:negative input -3", got)
	}

	// () throws -> String (heap-backed >15-byte string)
	shouldFail := false
	cStr, err := LendThrowingStringFunc(func() (string, error) {
		if shouldFail {
			return "", errors.New("string build aborted")
		}
		return "heap-backed-throwing-string-result", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cStr.Return()

	if got := env.callString(t, taCallNoEscapeThrowStringSym, swiftcall.Int(cStr.Function()), swiftcall.Int(cStr.Context())); got != "ok:heap-backed-throwing-string-result" {
		t.Fatalf("() throws -> String ok = %q", got)
	}
	shouldFail = true
	if got := env.callString(t, taCallNoEscapeThrowStringSym, swiftcall.Int(cStr.Function()), swiftcall.Int(cStr.Context())); got != "err:string build aborted" {
		t.Fatalf("() throws -> String err = %q", got)
	}

	// (String) throws -> String with Borrow and Consume
	cMapBorrow, err := LendThrowingStringMapFunc(Borrow, func(s string) (string, error) {
		if strings.HasPrefix(s, "bad") {
			return "", errors.New("rejected:" + s)
		}
		return "mapped:" + s, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cMapBorrow.Return()

	inOK, err := swiftstring.FromUTF8("heap-backed-input-string-ok")
	if err != nil {
		t.Fatal(err)
	}
	defer inOK.Release()
	if got := env.callString(t, taCallNoEscapeThrowStringMapSym,
		swiftcall.Int(uintptr(inOK.CountAndFlags)), swiftcall.Int(inOK.Object),
		swiftcall.Int(cMapBorrow.Function()), swiftcall.Int(cMapBorrow.Context()),
	); got != "ok:mapped:heap-backed-input-string-ok" {
		t.Fatalf("(String) throws -> String borrow ok = %q", got)
	}

	cMapConsume, err := LendThrowingStringMapFunc(Consume, func(s string) (string, error) {
		if strings.HasPrefix(s, "bad") {
			return "", errors.New("consumed-and-threw:" + s)
		}
		return "consumed:" + s, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cMapConsume.Return()

	// consuming parameter takes +1 ownership from caller; Swift transfers it to closure, which releases it on throw too.
	inBad, err := swiftstring.FromUTF8("bad-heap-backed-consuming-string")
	if err != nil {
		t.Fatal(err)
	}
	if got := env.callString(t, taCallNoEscapeThrowStrConsumeSym,
		swiftcall.Int(uintptr(inBad.CountAndFlags)), swiftcall.Int(inBad.Object),
		swiftcall.Int(cMapConsume.Function()), swiftcall.Int(cMapConsume.Context()),
	); got != "err:consumed-and-threw:bad-heap-backed-consuming-string" {
		t.Fatalf("(consuming String) throws -> String err = %q", got)
	}

	// Panic containment in throwing nonescaping loan.
	var panicCalls int
	cPanic, err := LendThrowingIntFunc(func() (int, error) {
		panicCalls++
		panic("unexpected throwing panic")
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cPanic.Return()

	got1 := env.callString(t, taCallNoEscapeThrowIntSym, swiftcall.Int(cPanic.Function()), swiftcall.Int(cPanic.Context()))
	if !strings.Contains(got1, "err:panic in a lent closure: unexpected throwing panic") {
		t.Fatalf("panic first call = %q", got1)
	}
	if cPanic.Err() == nil || !strings.Contains(cPanic.Err().Error(), "unexpected throwing panic") {
		t.Fatalf("Loan.Err() = %v, want panic error", cPanic.Err())
	}
	got2 := env.callString(t, taCallNoEscapeThrowIntSym, swiftcall.Int(cPanic.Function()), swiftcall.Int(cPanic.Context()))
	if !strings.Contains(got2, "err:panic in a lent closure: unexpected throwing panic") {
		t.Fatalf("panic second call = %q", got2)
	}
	if panicCalls != 1 {
		t.Fatalf("panic closure ran %d times, want 1", panicCalls)
	}
}

func TestThrowingNoEscapeResilientValue(t *testing.T) {
	env := openTAEnv(t)

	for _, own := range []Ownership{Borrow, Consume} {
		name := "borrow"
		sym := taCallNoEscapeThrowValSym
		if own == Consume {
			name = "consume"
			sym = taCallNoEscapeThrowValConsumeSym
		}
		t.Run(name, func(t *testing.T) {
			shouldThrow := false
			c, err := LendThrowingValueFunc(env.valType, env.valType, own, func(dst, arg unsafe.Pointer) error {
				s := env.readVal(t, arg)
				if shouldThrow {
					return errors.New("val-rejected:" + s)
				}
				env.makeVal(t, dst, "out:"+s, 77)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Return()

			// Success path
			mv, err := swiftruntime.NewManagedValue(env.valType)
			if err != nil {
				t.Fatal(err)
			}
			env.makeVal(t, mv.Pointer(), "heap-backed-resilient-ok", 5)
			mv.SetInitialized()
			got := env.callString(t, sym,
				swiftcall.Int(uintptr(mv.Pointer())),
				swiftcall.Int(c.Function()), swiftcall.Int(c.Context()),
			)
			if own == Consume {
				mv.Discard()
			} else {
				mv.Destroy()
			}
			if got != "ok:out:heap-backed-resilient-ok:5:77" {
				t.Fatalf("success = %q", got)
			}

			// Throw path (dst left uninitialized, consumed arg still destroyed!)
			shouldThrow = true
			mv2, err := swiftruntime.NewManagedValue(env.valType)
			if err != nil {
				t.Fatal(err)
			}
			env.makeVal(t, mv2.Pointer(), "heap-backed-resilient-throw", 9)
			mv2.SetInitialized()
			got2 := env.callString(t, sym,
				swiftcall.Int(uintptr(mv2.Pointer())),
				swiftcall.Int(c.Function()), swiftcall.Int(c.Context()),
			)
			if own == Consume {
				mv2.Discard()
			} else {
				mv2.Destroy()
			}
			if got2 != "err:val-rejected:heap-backed-resilient-throw:9" {
				t.Fatalf("throw = %q", got2)
			}
		})
	}
}

func TestThrowingBalanceZeroLeak(t *testing.T) {
	env := openTAEnv(t)

	cInt, err := LendThrowingIntArgFunc(func(i int) (int, error) {
		if i%2 == 0 {
			return i, nil
		}
		return 0, fmt.Errorf("balanced-error-message-number-%d", i)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cInt.Return()

	loopNoDescSym := env.sym(t, taLoopNoEscapeThrowIntNoDescSym)
	loopIntSym := env.sym(t, taLoopNoEscapeThrowIntSym)
	leakSym := env.sym(t, taLoopLeakControlSym)

	// 1. Without any autorelease pool: proves newSwiftError itself produces
	//    zero autoreleased objects and swift_errorRelease frees every block.
	fixture.Balance(t, 1600,
		func(n int) {
			if _, err := swiftcall.Invoke(loopNoDescSym, 0, 0, []swiftcall.Arg{
				swiftcall.Int(uintptr(n)),
				swiftcall.Int(cInt.Function()),
				swiftcall.Int(cInt.Context()),
			}); err != nil {
				t.Fatal(err)
			}
		},
		func(n int) {
			if _, err := swiftcall.Invoke(leakSym, 0, 0, []swiftcall.Arg{
				swiftcall.Int(uintptr(n)),
			}); err != nil {
				t.Fatal(err)
			}
		},
	)

	// 2. With Foundation's error.localizedDescription (which returns an
	//    autoreleased NSString in ObjC), drained per window.
	fixture.Balance(t, 1600,
		func(n int) {
			if err := swiftruntime.WithAutoreleasePool(func() error {
				_, err := swiftcall.Invoke(loopIntSym, 0, 0, []swiftcall.Arg{
					swiftcall.Int(uintptr(n)),
					swiftcall.Int(cInt.Function()),
					swiftcall.Int(cInt.Context()),
				})
				return err
			}); err != nil {
				t.Fatal(err)
			}
		},
		func(n int) {
			if _, err := swiftcall.Invoke(leakSym, 0, 0, []swiftcall.Arg{
				swiftcall.Int(uintptr(n)),
			}); err != nil {
				t.Fatal(err)
			}
		},
	)

	// 3. Throwing with a consumed heap-backed ResilientVal: proves both NSError
	//    and the consumed ResilientVal are released/destroyed with zero leaks.
	cVal, err := LendThrowingValueFunc(env.valType, env.valType, Consume, func(dst, arg unsafe.Pointer) error {
		return errors.New("always-throw-after-consume-resilient")
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cVal.Return()

	loopValSym := env.sym(t, taLoopNoEscapeThrowValConsumeSym)
	fixture.Balance(t, 1600,
		func(n int) {
			if err := swiftruntime.WithAutoreleasePool(func() error {
				_, err := swiftcall.Invoke(loopValSym, 0, 0, []swiftcall.Arg{
					swiftcall.Int(uintptr(n)),
					swiftcall.Int(cVal.Function()),
					swiftcall.Int(cVal.Context()),
				})
				return err
			}); err != nil {
				t.Fatal(err)
			}
		},
		func(n int) {
			if _, err := swiftcall.Invoke(leakSym, 0, 0, []swiftcall.Arg{
				swiftcall.Int(uintptr(n)),
			}); err != nil {
				t.Fatal(err)
			}
		},
	)
}

func TestEscapingThrowingLifecycleRevocationAndForeignThread(t *testing.T) {
	env := openTAEnv(t)
	startLive := EscapingLive()
	startCtx := EscapingContextsLive()
	t.Cleanup(func() {
		env.callVoid(t, taClearEscThrowIntASym)
		env.callVoid(t, taClearEscThrowIntBSym)
		env.callVoid(t, taClearEscThrowIntArgSym)
		env.callVoid(t, taClearEscThrowStrSym)
		env.callVoid(t, taClearEscThrowStrConsSym)
		env.callVoid(t, taClearEscThrowValConsSym)
		if got := EscapingLive(); got != startLive {
			t.Errorf("EscapingLive() = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			t.Errorf("EscapingContextsLive() = %d, want %d", got, startCtx)
		}
	})

	var failFlag atomic.Bool
	c, err := LendEscapingThrowingIntFunc(func() (int, error) {
		if failFlag.Load() {
			return 0, errors.New("escaping-boom")
		}
		return 123, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	env.callVoid(t, taInstallEscThrowIntASym, swiftcall.Int(c.Function()), swiftcall.Int(c.Context()))
	env.callVoid(t, taCopyEscThrowIntAToBSym)

	if got := env.callString(t, taCallEscThrowIntASym); got != "ok:123" {
		t.Fatalf("callEscThrowIntA ok = %q", got)
	}
	failFlag.Store(true)
	if got := env.callString(t, taCallEscThrowIntBSym); got != "err:escaping-boom" {
		t.Fatalf("callEscThrowIntB err = %q", got)
	}
	if c.Err() != nil {
		t.Fatalf("normal throw poisoned Escaping.Err: %v", c.Err())
	}

	// Foreign pthread invocation (no ObjC autorelease pool on thread).
	if got := env.callString(t, taCallEscThrowIntAForeignSym); got != "err:escaping-boom" {
		t.Fatalf("foreign thread throw = %q, want err:escaping-boom", got)
	}
	failFlag.Store(false)
	if got := env.callString(t, taCallEscThrowIntAForeignSym); got != "ok:123" {
		t.Fatalf("foreign thread ok = %q, want ok:123", got)
	}

	// Close in Go while Swift still retains A and B -> revoked calls throw ErrRevoked safely.
	revBefore := EscapingRevoked()
	c.Close()
	if c.Destroyed() {
		t.Fatal("context destroyed while Swift still holds A and B")
	}
	gotRev := env.callString(t, taCallEscThrowIntBSym)
	if !strings.Contains(gotRev, "escaping closure revoked") {
		t.Fatalf("revoked escaping throw = %q, want ErrRevoked message", gotRev)
	}
	if !errors.Is(c.Err(), ErrRevoked) {
		t.Fatalf("c.Err() = %v, want ErrRevoked", c.Err())
	}
	if EscapingRevoked() != revBefore+1 {
		t.Fatalf("EscapingRevoked() = %d, want %d", EscapingRevoked(), revBefore+1)
	}

	env.callVoid(t, taClearEscThrowIntASym)
	if c.Destroyed() {
		t.Fatal("context destroyed while Swift still holds B")
	}
	env.callVoid(t, taClearEscThrowIntBSym)
	if !c.Destroyed() {
		t.Fatal("context not destroyed after clearing A and B")
	}

	// Escaping throwing (Int) -> Int, () -> String, (consuming String) -> String, (consuming ResilientVal) -> ResilientVal
	cArg, err := LendEscapingThrowingIntArgFunc(func(x int) (int, error) {
		if x == 0 {
			return 0, errors.New("zero forbidden")
		}
		return x + 100, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	env.callVoid(t, taInstallEscThrowIntArgSym, swiftcall.Int(cArg.Function()), swiftcall.Int(cArg.Context()))
	if got := env.callString(t, taCallEscThrowIntArgSym, swiftcall.Int(5)); got != "ok:105" {
		t.Fatalf("esc throw int arg ok = %q", got)
	}
	if got := env.callString(t, taCallEscThrowIntArgSym, swiftcall.Int(0)); got != "err:zero forbidden" {
		t.Fatalf("esc throw int arg err = %q", got)
	}
	cArg.Close()
	env.callVoid(t, taClearEscThrowIntArgSym)
	if !cArg.Destroyed() {
		t.Fatal("cArg not destroyed")
	}

	cStr, err := LendEscapingThrowingStringFunc(func() (string, error) {
		return "", errors.New("escaping-str-fail")
	})
	if err != nil {
		t.Fatal(err)
	}
	env.callVoid(t, taInstallEscThrowStrSym, swiftcall.Int(cStr.Function()), swiftcall.Int(cStr.Context()))
	if got := env.callString(t, taCallEscThrowStrSym); got != "err:escaping-str-fail" {
		t.Fatalf("esc throw str err = %q", got)
	}
	cStr.Close()
	env.callVoid(t, taClearEscThrowStrSym)

	cStrCons, err := LendEscapingThrowingStringMapFunc(Consume, func(s string) (string, error) {
		return "", errors.New("esc-consume-str:" + s)
	})
	if err != nil {
		t.Fatal(err)
	}
	env.callVoid(t, taInstallEscThrowStrConsSym, swiftcall.Int(cStrCons.Function()), swiftcall.Int(cStrCons.Context()))
	inS, err := swiftstring.FromUTF8("heap-backed-esc-consume-str-arg")
	if err != nil {
		t.Fatal(err)
	}
	if got := env.callString(t, taCallEscThrowStrConsSym, swiftcall.Int(uintptr(inS.CountAndFlags)), swiftcall.Int(inS.Object)); got != "err:esc-consume-str:heap-backed-esc-consume-str-arg" {
		t.Fatalf("esc throw consume str = %q", got)
	}
	cStrCons.Close()
	env.callVoid(t, taClearEscThrowStrConsSym)

	cValCons, err := LendEscapingThrowingValueFunc(env.valType, env.valType, Consume, func(dst, arg unsafe.Pointer) error {
		return errors.New("esc-consume-val:" + env.readVal(t, arg))
	})
	if err != nil {
		t.Fatal(err)
	}
	env.callVoid(t, taInstallEscThrowValConsSym, swiftcall.Int(cValCons.Function()), swiftcall.Int(cValCons.Context()))
	mv, err := swiftruntime.NewManagedValue(env.valType)
	if err != nil {
		t.Fatal(err)
	}
	env.makeVal(t, mv.Pointer(), "heap-backed-esc-val-arg", 88)
	mv.SetInitialized()
	gotVal := env.callString(t, taCallEscThrowValConsSym, swiftcall.Int(uintptr(mv.Pointer())))
	mv.Discard()
	if gotVal != "err:esc-consume-val:heap-backed-esc-val-arg:88" {
		t.Fatalf("esc throw consume val = %q", gotVal)
	}
	cValCons.Close()
	env.callVoid(t, taClearEscThrowValConsSym)
}

func TestEscapingAsyncClosures(t *testing.T) {
	env := openTAEnv(t)
	startLive := EscapingLive()
	startCtx := EscapingContextsLive()
	t.Cleanup(func() {
		env.callVoid(t, taClearEscAsyncIntASym)
		env.callVoid(t, taClearEscAsyncIntBSym)
		env.callVoid(t, taClearEscAsyncThrowIntSym)
		if got := EscapingLive(); got != startLive {
			t.Errorf("EscapingLive() = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			t.Errorf("EscapingContextsLive() = %d, want %d", got, startCtx)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// 1. () async -> Int with real Go suspension (timer/channel).
	cInt, err := LendEscapingAsyncIntFunc(func() int {
		time.Sleep(5 * time.Millisecond)
		return 4242
	})
	if err != nil {
		t.Fatal(err)
	}
	fnInt, err := env.asyncRT.Lookup(taCallAsyncIntTuSym)
	if err != nil {
		t.Fatal(err)
	}
	gotInt, err := env.asyncRT.CallWord(ctx, swiftasync.Plan{
		Symbol: taCallAsyncIntTuSym, Args: 2, Result: swiftasync.ResultWord,
	}, fnInt, 0, cInt.Function(), cInt.Context())
	if err != nil {
		t.Fatalf("callAsyncInt: %v", err)
	}
	if int(int64(gotInt)) != 4242 {
		t.Fatalf("callAsyncInt = %d, want 4242", int(int64(gotInt)))
	}
	cInt.Close()
	if !cInt.Destroyed() {
		t.Fatal("cInt context not destroyed")
	}

	// 2. (Int) async -> Int
	cArg, err := LendEscapingAsyncIntArgFunc(func(x int) int {
		return x*7 + 3
	})
	if err != nil {
		t.Fatal(err)
	}
	fnArg, err := env.asyncRT.Lookup(taCallAsyncIntArgTuSym)
	if err != nil {
		t.Fatal(err)
	}
	gotArg, err := env.asyncRT.CallWord(ctx, swiftasync.Plan{
		Symbol: taCallAsyncIntArgTuSym, Args: 3, Result: swiftasync.ResultWord,
	}, fnArg, 0, 11, cArg.Function(), cArg.Context())
	if err != nil {
		t.Fatalf("callAsyncIntArg: %v", err)
	}
	if int(int64(gotArg)) != 80 {
		t.Fatalf("callAsyncIntArg(11) = %d, want 80", int(int64(gotArg)))
	}
	cArg.Close()

	// 3. () async throws -> Int (success, error, success again -> not poisoned)
	var throwMode atomic.Int32
	cThrow, err := LendEscapingAsyncThrowingIntFunc(func() (int, error) {
		time.Sleep(2 * time.Millisecond)
		if throwMode.Load() == 1 {
			return 0, errors.New("async-go-error")
		}
		return 777, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	fnThrow, err := env.asyncRT.Lookup(taCallAsyncThrowIntTuSym)
	if err != nil {
		t.Fatal(err)
	}
	gotOk, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowIntTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrow, 0, cThrow.Function(), cThrow.Context())
	if err != nil {
		t.Fatalf("callAsyncThrowInt ok: %v", err)
	}
	if gotOk != "ok:777" {
		t.Fatalf("callAsyncThrowInt ok = %q, want ok:777", gotOk)
	}
	throwMode.Store(1)
	gotErr, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowIntTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrow, 0, cThrow.Function(), cThrow.Context())
	if err != nil {
		t.Fatalf("callAsyncThrowInt err: %v", err)
	}
	if gotErr != "err:async-go-error" {
		t.Fatalf("callAsyncThrowInt err = %q, want err:async-go-error", gotErr)
	}
	if cThrow.Err() != nil {
		t.Fatalf("normal async throw poisoned Escaping.Err: %v", cThrow.Err())
	}
	throwMode.Store(0)
	gotOk2, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowIntTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrow, 0, cThrow.Function(), cThrow.Context())
	if err != nil || gotOk2 != "ok:777" {
		t.Fatalf("callAsyncThrowInt after throw = %q, err=%v", gotOk2, err)
	}
	cThrow.Close()

	// 4. (Int) async throws -> Int
	cThrowArg, err := LendEscapingAsyncThrowingIntArgFunc(func(x int) (int, error) {
		if x < 0 {
			return 0, fmt.Errorf("async-neg:%d", x)
		}
		return x * 2, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	fnThrowArg, err := env.asyncRT.Lookup(taCallAsyncThrowIntArgTuSym)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowIntArgTuSym, Args: 3, Result: swiftasync.ResultString,
	}, fnThrowArg, 0, 21, cThrowArg.Function(), cThrowArg.Context()); err != nil || got != "ok:42" {
		t.Fatalf("callAsyncThrowIntArg(21) = %q, err=%v", got, err)
	}
	neg5 := -5
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowIntArgTuSym, Args: 3, Result: swiftasync.ResultString,
	}, fnThrowArg, 0, uintptr(int64(neg5)), cThrowArg.Function(), cThrowArg.Context()); err != nil || got != "err:async-neg:-5" {
		t.Fatalf("callAsyncThrowIntArg(-5) = %q, err=%v", got, err)
	}
	cThrowArg.Close()

	// 5. () async -> String and () async throws -> String
	cStr, err := LendEscapingAsyncStringFunc(func() string {
		return "heap-backed-async-string-from-go"
	})
	if err != nil {
		t.Fatal(err)
	}
	fnStr, err := env.asyncRT.Lookup(taCallAsyncStringTuSym)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncStringTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnStr, 0, cStr.Function(), cStr.Context()); err != nil || got != "heap-backed-async-string-from-go" {
		t.Fatalf("callAsyncString = %q, err=%v", got, err)
	}
	cStr.Close()

	cThrowStr, err := LendEscapingAsyncThrowingStringFunc(func() (string, error) {
		return "", errors.New("async-string-failed")
	})
	if err != nil {
		t.Fatal(err)
	}
	fnThrowStr, err := env.asyncRT.Lookup(taCallAsyncThrowStringTuSym)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowStringTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrowStr, 0, cThrowStr.Function(), cThrowStr.Context()); err != nil || got != "err:async-string-failed" {
		t.Fatalf("callAsyncThrowString = %q, err=%v", got, err)
	}
	cThrowStr.Close()

	// 6. Concurrent non-blocking suspension barrier (16 Swift tasks all await
	//    the same @Sendable closure; none returns until all 16 have entered Go).
	const workers = 16
	var arrived atomic.Int32
	release := make(chan struct{})
	cConc, err := LendEscapingAsyncIntArgFunc(func(i int) int {
		if arrived.Add(1) == workers {
			close(release)
		}
		<-release
		return i + 1
	})
	if err != nil {
		t.Fatal(err)
	}
	fnConc, err := env.asyncRT.Lookup(taCallAsyncConcurrentTuSym)
	if err != nil {
		t.Fatal(err)
	}
	sumWord, err := env.asyncRT.CallWord(ctx, swiftasync.Plan{
		Symbol: taCallAsyncConcurrentTuSym, Args: 3, Result: swiftasync.ResultWord,
	}, fnConc, 0, workers, cConc.Function(), cConc.Context())
	if err != nil {
		t.Fatalf("callAsyncConcurrent: %v", err)
	}
	wantSum := workers * (workers + 1) / 2
	if int(int64(sumWord)) != wantSum {
		t.Fatalf("callAsyncConcurrent(%d) = %d, want %d", workers, int(int64(sumWord)), wantSum)
	}
	cConc.Close()

	// 7. Stored escaping async closure: revocation + context lifetime.
	cStored, err := LendEscapingAsyncIntFunc(func() int { return 55 })
	if err != nil {
		t.Fatal(err)
	}
	env.callVoid(t, taInstallEscAsyncIntASym, swiftcall.Int(cStored.Function()), swiftcall.Int(cStored.Context()))
	env.callVoid(t, taCopyEscAsyncIntAToBSym)

	fnStoredA, err := env.asyncRT.Lookup(taCallEscAsyncIntATuSym)
	if err != nil {
		t.Fatal(err)
	}
	fnStoredB, err := env.asyncRT.Lookup(taCallEscAsyncIntBTuSym)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := env.asyncRT.CallWord(ctx, swiftasync.Plan{
		Symbol: taCallEscAsyncIntATuSym, Result: swiftasync.ResultWord,
	}, fnStoredA, 0); err != nil || int(int64(got)) != 55 {
		t.Fatalf("callEscAsyncIntA = %d, err=%v", int(int64(got)), err)
	}

	revBefore := EscapingRevoked()
	cStored.Close()
	if cStored.Destroyed() {
		t.Fatal("async context destroyed while Swift holds A and B")
	}
	if got, err := env.asyncRT.CallWord(ctx, swiftasync.Plan{
		Symbol: taCallEscAsyncIntBTuSym, Result: swiftasync.ResultWord,
	}, fnStoredB, 0); err != nil || int(int64(got)) != 0 {
		t.Fatalf("revoked callEscAsyncIntB = %d, err=%v, want 0", int(int64(got)), err)
	}
	if !errors.Is(cStored.Err(), ErrRevoked) || EscapingRevoked() != revBefore+1 {
		t.Fatalf("revoked async state: err=%v revoked=%d", cStored.Err(), EscapingRevoked())
	}
	env.callVoid(t, taClearEscAsyncIntASym)
	env.callVoid(t, taClearEscAsyncIntBSym)
	if !cStored.Destroyed() {
		t.Fatal("async context not destroyed after clearing A and B")
	}

	// Stored escaping async throwing closure revocation -> Swift catches ErrRevoked.
	cStoredThrow, err := LendEscapingAsyncThrowingIntFunc(func() (int, error) { return 88, nil })
	if err != nil {
		t.Fatal(err)
	}
	env.callVoid(t, taInstallEscAsyncThrowIntSym, swiftcall.Int(cStoredThrow.Function()), swiftcall.Int(cStoredThrow.Context()))
	fnStoredThrow, err := env.asyncRT.Lookup(taCallEscAsyncThrowIntTuSym)
	if err != nil {
		t.Fatal(err)
	}
	cStoredThrow.Close()
	gotRevThrow, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallEscAsyncThrowIntTuSym, Result: swiftasync.ResultString,
	}, fnStoredThrow, 0)
	if err != nil {
		t.Fatalf("revoked callEscAsyncThrowInt: %v", err)
	}
	if !strings.Contains(gotRevThrow, "escaping closure revoked") {
		t.Fatalf("revoked async throw = %q, want ErrRevoked", gotRevThrow)
	}
	env.callVoid(t, taClearEscAsyncThrowIntSym)
	if !cStoredThrow.Destroyed() {
		t.Fatal("async throwing context not destroyed")
	}

	// 8. Panic containment in async throwing closure (Swift catches panic, task does not hang).
	var panicCount atomic.Int32
	cAsyncPanic, err := LendEscapingAsyncThrowingIntFunc(func() (int, error) {
		panicCount.Add(1)
		panic("async-boom-panic")
	})
	if err != nil {
		t.Fatal(err)
	}
	gotP1, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowIntTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrow, 0, cAsyncPanic.Function(), cAsyncPanic.Context())
	if err != nil || !strings.Contains(gotP1, "async-boom-panic") {
		t.Fatalf("async panic call 1 = %q, err=%v", gotP1, err)
	}
	gotP2, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowIntTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrow, 0, cAsyncPanic.Function(), cAsyncPanic.Context())
	if err != nil || !strings.Contains(gotP2, "async-boom-panic") {
		t.Fatalf("async panic call 2 = %q, err=%v", gotP2, err)
	}
	if panicCount.Load() != 1 {
		t.Fatalf("async panic ran %d times, want 1", panicCount.Load())
	}
	cAsyncPanic.Close()
}

func TestEscapingAsyncBalanceZeroLeak(t *testing.T) {
	env := openTAEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	c, err := LendEscapingAsyncThrowingIntArgFunc(func(i int) (int, error) {
		if i%2 == 0 {
			return i, nil
		}
		return 0, fmt.Errorf("async-balanced-error-%d", i)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	fnLoop, err := env.asyncRT.Lookup(taLoopAsyncThrowIntTuSym)
	if err != nil {
		t.Fatal(err)
	}
	leakSym := env.sym(t, taLoopLeakControlSym)

	fixture.Balance(t, 400,
		func(n int) {
			if _, err := env.asyncRT.CallWord(ctx, swiftasync.Plan{
				Symbol: taLoopAsyncThrowIntTuSym, Args: 3, Result: swiftasync.ResultWord,
			}, fnLoop, 0, uintptr(n), c.Function(), c.Context()); err != nil {
				t.Fatal(err)
			}
		},
		func(n int) {
			if _, err := swiftcall.Invoke(leakSym, 0, 0, []swiftcall.Arg{
				swiftcall.Int(uintptr(n)),
			}); err != nil {
				t.Fatal(err)
			}
		},
	)
}

func TestThrowingAndAsyncEdgeCases(t *testing.T) {
	env := openTAEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Empty and invalid-UTF-8 Go error messages still bridge cleanly to NSError.
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"empty", errors.New(""), "err:"},
		{"invalid_utf8", errors.New("bad\xffutf8"), "err:bad\uFFFDutf8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := LendThrowingIntFunc(func() (int, error) { return 0, tc.err })
			if err != nil {
				t.Fatal(err)
			}
			defer c.Return()
			got := env.callString(t, taCallNoEscapeThrowIntSym, swiftcall.Int(c.Function()), swiftcall.Int(c.Context()))
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}

	// Direct LendEscapingThrowingFrameFunc and LendEscapingAsyncFrameFunc.
	cf, err := LendEscapingThrowingFrameFunc(func(f *Frame) error {
		if int64(f.X[0]) == 0 {
			return errors.New("frame-zero")
		}
		f.X[0] = uintptr(int64(f.X[0]) + 50)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	env.callVoid(t, taInstallEscThrowIntArgSym, swiftcall.Int(cf.Function()), swiftcall.Int(cf.Context()))
	if got := env.callString(t, taCallEscThrowIntArgSym, swiftcall.Int(9)); got != "ok:59" {
		t.Fatalf("throwing frame ok = %q", got)
	}
	if got := env.callString(t, taCallEscThrowIntArgSym, swiftcall.Int(0)); got != "err:frame-zero" {
		t.Fatalf("throwing frame err = %q", got)
	}
	cf.Close()
	env.callVoid(t, taClearEscThrowIntArgSym)

	af, err := LendEscapingAsyncFrameFunc(true, func(f *Frame) error {
		if int64(f.X[0]) < 0 {
			return errors.New("async-frame-neg")
		}
		f.X[0] = uintptr(int64(f.X[0]) * 3)
		return nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer af.Close()
	fnThrowArg, err := env.asyncRT.Lookup(taCallAsyncThrowIntArgTuSym)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowIntArgTuSym, Args: 3, Result: swiftasync.ResultString,
	}, fnThrowArg, 0, 12, af.Function(), af.Context()); err != nil || got != "ok:36" {
		t.Fatalf("async frame ok = %q, err=%v", got, err)
	}
	neg1 := -1
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowIntArgTuSym, Args: 3, Result: swiftasync.ResultString,
	}, fnThrowArg, 0, uintptr(int64(neg1)), af.Function(), af.Context()); err != nil || got != "err:async-frame-neg" {
		t.Fatalf("async frame err = %q, err=%v", got, err)
	}

	// Nil callback / invalid ownership / invalid type validation.
	if _, err := LendThrowingIntFunc(nil); err == nil {
		t.Error("LendThrowingIntFunc(nil) succeeded")
	}
	if _, err := LendThrowingStringMapFunc(Ownership(99), func(s string) (string, error) { return s, nil }); err == nil {
		t.Error("LendThrowingStringMapFunc(invalid) succeeded")
	}
	if _, err := LendThrowingValueFunc(swiftruntime.Type{}, env.valType, Borrow, func(dst, arg unsafe.Pointer) error { return nil }); err == nil {
		t.Error("LendThrowingValueFunc(invalid argType) succeeded")
	}
	if _, err := LendEscapingThrowingFrameFunc(nil); err == nil {
		t.Error("LendEscapingThrowingFrameFunc(nil) succeeded")
	}
	if _, err := LendEscapingAsyncFrameFunc(false, nil, nil); err == nil {
		t.Error("LendEscapingAsyncFrameFunc(nil) succeeded")
	}
	if _, err := LendEscapingAsyncIntFunc(nil); err == nil {
		t.Error("LendEscapingAsyncIntFunc(nil) succeeded")
	}
	if _, err := LendEscapingAsyncVoidFunc(nil); err == nil {
		t.Error("LendEscapingAsyncVoidFunc(nil) succeeded")
	}
	if _, err := LendEscapingAsyncThrowingVoidFunc(nil); err == nil {
		t.Error("LendEscapingAsyncThrowingVoidFunc(nil) succeeded")
	}
}

func TestEscapingAsyncVoidClosures(t *testing.T) {
	env := openTAEnv(t)
	startLive := EscapingLive()
	startCtx := EscapingContextsLive()
	t.Cleanup(func() {
		env.callVoid(t, taClearEscAsyncVoidASym)
		env.callVoid(t, taClearEscAsyncVoidBSym)
		env.callVoid(t, taClearEscAsyncThrowVoidSym)
		if got := EscapingLive(); got != startLive {
			t.Errorf("EscapingLive() = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			t.Errorf("EscapingContextsLive() = %d, want %d", got, startCtx)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// 1. () async -> Void invoked from Swift async function and Swift Task.
	var voidCalls atomic.Int32
	cVoid, err := LendEscapingAsyncVoidFunc(func() {
		time.Sleep(5 * time.Millisecond)
		voidCalls.Add(1)
	})
	if err != nil {
		t.Fatal(err)
	}
	fnVoid, err := env.asyncRT.Lookup(taCallAsyncVoidTuSym)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.asyncRT.CallVoid(ctx, swiftasync.Plan{
		Symbol: taCallAsyncVoidTuSym, Args: 2, Result: swiftasync.ResultVoid,
	}, fnVoid, 0, cVoid.Function(), cVoid.Context()); err != nil {
		t.Fatalf("callAsyncVoid: %v", err)
	}
	if got := env.callString(t, taCallAsyncVoidInTaskSym, swiftcall.Int(cVoid.Function()), swiftcall.Int(cVoid.Context())); got != "ok" {
		t.Fatalf("callAsyncVoidInTask = %q, want ok", got)
	}
	if got := voidCalls.Load(); got != 2 {
		t.Fatalf("voidCalls = %d, want 2", got)
	}

	// MainActor isolation on () async -> Void.
	if err := cVoid.SetMainActorIsolation(); err != nil {
		t.Fatalf("SetMainActorIsolation: %v", err)
	}
	rIso, err := swiftcall.Invoke(env.sym(t, taCallAsyncVoidMainActorIsoSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(cVoid.Function()),
		swiftcall.Int(cVoid.Context()),
	})
	if err != nil {
		t.Fatalf("callAsyncVoidMainActorIsolated: %v", err)
	}
	if (rIso.R1 & 1) == 0 {
		t.Fatal("MainActor-isolated async Void closure did not report MainActor.shared")
	}
	cVoid.Close()
	if !cVoid.Destroyed() {
		t.Fatal("cVoid context not destroyed")
	}

	// 2. Concurrent @Sendable () async -> Void barrier (16 tasks).
	const workers = 16
	var arrived atomic.Int32
	release := make(chan struct{})
	cConc, err := LendEscapingAsyncVoidFunc(func() {
		if arrived.Add(1) == workers {
			close(release)
		}
		<-release
	})
	if err != nil {
		t.Fatal(err)
	}
	fnConc, err := env.asyncRT.Lookup(taCallAsyncVoidConcurrentTuSym)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.asyncRT.CallVoid(ctx, swiftasync.Plan{
		Symbol: taCallAsyncVoidConcurrentTuSym, Args: 3, Result: swiftasync.ResultVoid,
	}, fnConc, 0, workers, cConc.Function(), cConc.Context()); err != nil {
		t.Fatalf("callAsyncVoidConcurrent: %v", err)
	}
	if got := arrived.Load(); got != workers {
		t.Fatalf("arrived = %d, want %d", got, workers)
	}
	cConc.Close()

	// 3. Stored escaping () async -> Void: copy, invoke, revoke, destroy.
	var storedCalls atomic.Int32
	cStored, err := LendEscapingAsyncVoidFunc(func() {
		storedCalls.Add(1)
	})
	if err != nil {
		t.Fatal(err)
	}
	env.callVoid(t, taInstallEscAsyncVoidASym, swiftcall.Int(cStored.Function()), swiftcall.Int(cStored.Context()))
	env.callVoid(t, taCopyEscAsyncVoidAToBSym)
	fnStoredA, err := env.asyncRT.Lookup(taCallEscAsyncVoidATuSym)
	if err != nil {
		t.Fatal(err)
	}
	fnStoredB, err := env.asyncRT.Lookup(taCallEscAsyncVoidBTuSym)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.asyncRT.CallVoid(ctx, swiftasync.Plan{
		Symbol: taCallEscAsyncVoidATuSym, Result: swiftasync.ResultVoid,
	}, fnStoredA, 0); err != nil {
		t.Fatalf("callEscAsyncVoidA: %v", err)
	}
	if got := storedCalls.Load(); got != 1 {
		t.Fatalf("storedCalls = %d, want 1", got)
	}
	revBefore := EscapingRevoked()
	cStored.Close()
	if cStored.Destroyed() {
		t.Fatal("async void context destroyed while Swift holds A and B")
	}
	if err := env.asyncRT.CallVoid(ctx, swiftasync.Plan{
		Symbol: taCallEscAsyncVoidBTuSym, Result: swiftasync.ResultVoid,
	}, fnStoredB, 0); err != nil {
		t.Fatalf("revoked callEscAsyncVoidB: %v", err)
	}
	if got := storedCalls.Load(); got != 1 {
		t.Fatalf("revoked callback ran: storedCalls = %d, want 1", got)
	}
	if !errors.Is(cStored.Err(), ErrRevoked) || EscapingRevoked() != revBefore+1 {
		t.Fatalf("revoked async void state: err=%v revoked=%d", cStored.Err(), EscapingRevoked())
	}
	env.callVoid(t, taClearEscAsyncVoidASym)
	env.callVoid(t, taClearEscAsyncVoidBSym)
	if !cStored.Destroyed() {
		t.Fatal("async void context not destroyed after clearing A and B")
	}

	// 4. Panic containment in () async -> Void.
	var voidPanicCount atomic.Int32
	cVoidPanic, err := LendEscapingAsyncVoidFunc(func() {
		voidPanicCount.Add(1)
		panic("async-void-panic")
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.asyncRT.CallVoid(ctx, swiftasync.Plan{
		Symbol: taCallAsyncVoidTuSym, Args: 2, Result: swiftasync.ResultVoid,
	}, fnVoid, 0, cVoidPanic.Function(), cVoidPanic.Context()); err != nil {
		t.Fatalf("callAsyncVoid panic 1: %v", err)
	}
	if cVoidPanic.Err() == nil || !strings.Contains(cVoidPanic.Err().Error(), "async-void-panic") {
		t.Fatalf("cVoidPanic.Err() = %v, want panic error", cVoidPanic.Err())
	}
	if err := env.asyncRT.CallVoid(ctx, swiftasync.Plan{
		Symbol: taCallAsyncVoidTuSym, Args: 2, Result: swiftasync.ResultVoid,
	}, fnVoid, 0, cVoidPanic.Function(), cVoidPanic.Context()); err != nil {
		t.Fatalf("callAsyncVoid panic 2: %v", err)
	}
	if got := voidPanicCount.Load(); got != 1 {
		t.Fatalf("voidPanicCount = %d, want 1", got)
	}
	cVoidPanic.Close()

	// 5. () async throws -> Void: normal return, throw, Swift Task, and non-poisoning.
	var throwMode atomic.Int32
	cThrow, err := LendEscapingAsyncThrowingVoidFunc(func() error {
		time.Sleep(2 * time.Millisecond)
		if throwMode.Load() == 1 {
			return errors.New("async-void-error")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	fnThrow, err := env.asyncRT.Lookup(taCallAsyncThrowVoidTuSym)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowVoidTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrow, 0, cThrow.Function(), cThrow.Context()); err != nil || got != "ok" {
		t.Fatalf("callAsyncThrowVoid ok = %q, err=%v", got, err)
	}
	if got := env.callString(t, taCallAsyncThrowVoidInTaskSym, swiftcall.Int(cThrow.Function()), swiftcall.Int(cThrow.Context())); got != "ok" {
		t.Fatalf("callAsyncThrowVoidInTask ok = %q, want ok", got)
	}
	throwMode.Store(1)
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowVoidTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrow, 0, cThrow.Function(), cThrow.Context()); err != nil || got != "err:async-void-error" {
		t.Fatalf("callAsyncThrowVoid err = %q, err=%v", got, err)
	}
	if got := env.callString(t, taCallAsyncThrowVoidInTaskSym, swiftcall.Int(cThrow.Function()), swiftcall.Int(cThrow.Context())); got != "err:async-void-error" {
		t.Fatalf("callAsyncThrowVoidInTask err = %q, want err:async-void-error", got)
	}
	if cThrow.Err() != nil {
		t.Fatalf("normal async void throw poisoned Escaping.Err: %v", cThrow.Err())
	}
	throwMode.Store(0)
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowVoidTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrow, 0, cThrow.Function(), cThrow.Context()); err != nil || got != "ok" {
		t.Fatalf("callAsyncThrowVoid after throw = %q, err=%v", got, err)
	}
	cThrow.Close()
	if !cThrow.Destroyed() {
		t.Fatal("cThrow context not destroyed")
	}

	// 6. Stored escaping () async throws -> Void revocation -> Swift catches ErrRevoked.
	cStoredThrow, err := LendEscapingAsyncThrowingVoidFunc(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	env.callVoid(t, taInstallEscAsyncThrowVoidSym, swiftcall.Int(cStoredThrow.Function()), swiftcall.Int(cStoredThrow.Context()))
	fnStoredThrow, err := env.asyncRT.Lookup(taCallEscAsyncThrowVoidTuSym)
	if err != nil {
		t.Fatal(err)
	}
	cStoredThrow.Close()
	gotRevThrow, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallEscAsyncThrowVoidTuSym, Result: swiftasync.ResultString,
	}, fnStoredThrow, 0)
	if err != nil {
		t.Fatalf("revoked callEscAsyncThrowVoid: %v", err)
	}
	if !strings.Contains(gotRevThrow, "escaping closure revoked") {
		t.Fatalf("revoked async throw void = %q, want ErrRevoked", gotRevThrow)
	}
	if !errors.Is(cStoredThrow.Err(), ErrRevoked) {
		t.Fatalf("cStoredThrow.Err() = %v, want ErrRevoked", cStoredThrow.Err())
	}
	env.callVoid(t, taClearEscAsyncThrowVoidSym)
	if !cStoredThrow.Destroyed() {
		t.Fatal("async throwing void context not destroyed")
	}

	// 7. Panic containment in () async throws -> Void.
	var throwPanicCount atomic.Int32
	cThrowPanic, err := LendEscapingAsyncThrowingVoidFunc(func() error {
		throwPanicCount.Add(1)
		panic("async-throw-void-panic")
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowVoidTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrow, 0, cThrowPanic.Function(), cThrowPanic.Context()); err != nil || !strings.Contains(got, "async-throw-void-panic") {
		t.Fatalf("async throw void panic 1 = %q, err=%v", got, err)
	}
	if got, err := env.asyncRT.CallString(ctx, swiftasync.Plan{
		Symbol: taCallAsyncThrowVoidTuSym, Args: 2, Result: swiftasync.ResultString,
	}, fnThrow, 0, cThrowPanic.Function(), cThrowPanic.Context()); err != nil || !strings.Contains(got, "async-throw-void-panic") {
		t.Fatalf("async throw void panic 2 = %q, err=%v", got, err)
	}
	if got := throwPanicCount.Load(); got != 1 {
		t.Fatalf("throwPanicCount = %d, want 1", got)
	}
	cThrowPanic.Close()
}

func TestEscapingAsyncVoidBalanceZeroLeak(t *testing.T) {
	env := openTAEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cVoid, err := LendEscapingAsyncVoidFunc(func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer cVoid.Close()

	var iter atomic.Int64
	cThrow, err := LendEscapingAsyncThrowingVoidFunc(func() error {
		i := iter.Add(1)
		if i%2 == 0 {
			return nil
		}
		return fmt.Errorf("async-void-balanced-error-%d", i)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cThrow.Close()

	fnLoopVoid, err := env.asyncRT.Lookup(taLoopAsyncVoidTuSym)
	if err != nil {
		t.Fatal(err)
	}
	fnLoopThrow, err := env.asyncRT.Lookup(taLoopAsyncThrowVoidTuSym)
	if err != nil {
		t.Fatal(err)
	}
	leakSym := env.sym(t, taLoopLeakControlSym)

	fixture.Balance(t, 400,
		func(n int) {
			if _, err := env.asyncRT.CallWord(ctx, swiftasync.Plan{
				Symbol: taLoopAsyncVoidTuSym, Args: 3, Result: swiftasync.ResultWord,
			}, fnLoopVoid, 0, uintptr(n), cVoid.Function(), cVoid.Context()); err != nil {
				t.Fatal(err)
			}
		},
		func(n int) {
			if _, err := swiftcall.Invoke(leakSym, 0, 0, []swiftcall.Arg{
				swiftcall.Int(uintptr(n)),
			}); err != nil {
				t.Fatal(err)
			}
		},
	)

	fixture.Balance(t, 400,
		func(n int) {
			if _, err := env.asyncRT.CallWord(ctx, swiftasync.Plan{
				Symbol: taLoopAsyncThrowVoidTuSym, Args: 3, Result: swiftasync.ResultWord,
			}, fnLoopThrow, 0, uintptr(n), cThrow.Function(), cThrow.Context()); err != nil {
				t.Fatal(err)
			}
		},
		func(n int) {
			if _, err := swiftcall.Invoke(leakSym, 0, 0, []swiftcall.Arg{
				swiftcall.Int(uintptr(n)),
			}); err != nil {
				t.Fatal(err)
			}
		},
	)
}
