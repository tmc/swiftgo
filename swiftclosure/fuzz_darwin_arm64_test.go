//go:build darwin && arm64

package swiftclosure

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const taCallAsyncThrowIntSyncSym = "$s7taprobe21callAsyncThrowIntSyncySSSiyYaYbKcF"

func taProbeTB(tb testing.TB) string {
	tb.Helper()
	taOnce.Do(func() {
		dir, err := fixture.BuildAs("taprobe", filepath.Join("testdata", "throwing_async.swift"))
		if err != nil {
			taBuildErr = err
			return
		}
		taLib = filepath.Join(dir, "libtaprobe.dylib")
	})
	if taBuildErr != nil {
		fixture.SkipOrFail(tb, "throwing/async probe unavailable: %v", taBuildErr)
	}
	return taLib
}

type fuzzTAEnv struct {
	rt     *swiftruntime.Runtime
	handle uintptr
	core   uintptr

	swiftErrorRelease uintptr
	swiftRetain       uintptr
	swiftRelease      uintptr
	swiftRetainCount  uintptr

	callNoEscapeThrowInt       uintptr
	callNoEscapeThrowNSErr     uintptr
	callNoEscapeThrowStrCons   uintptr
	loopNoEscapeThrowNoDesc    uintptr
	loopLeakControl            uintptr
	installEscThrowIntA        uintptr
	clearEscThrowIntA          uintptr
	callEscThrowIntA           uintptr
	callEscThrowIntAForeign    uintptr
	callAsyncThrowIntSync      uintptr
	callNoEscapeThrowIntArgSym uintptr
}

func openFuzzTAEnv(tb testing.TB) *fuzzTAEnv {
	tb.Helper()
	lib := taProbeTB(tb)
	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		tb.Fatal(err)
	}
	core, err := dl.Dlopen(corePath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		tb.Fatal(err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		tb.Fatal(err)
	}
	if err := rt.Load(lib); err != nil {
		rt.Close()
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		rt.Close()
	})

	mustSym := func(handle uintptr, name string) uintptr {
		p, err := dl.Dlsym(handle, name)
		if err != nil {
			tb.Fatalf("dlsym %s: %v", name, err)
		}
		return p
	}

	return &fuzzTAEnv{
		rt:                         rt,
		handle:                     h,
		core:                       core,
		swiftErrorRelease:          mustSym(core, "swift_errorRelease"),
		swiftRetain:                mustSym(core, "swift_retain"),
		swiftRelease:               mustSym(core, "swift_release"),
		swiftRetainCount:           mustSym(core, "swift_retainCount"),
		callNoEscapeThrowInt:       mustSym(h, taCallNoEscapeThrowIntSym),
		callNoEscapeThrowNSErr:     mustSym(h, taCallNoEscapeThrowNSErrorSym),
		callNoEscapeThrowStrCons:   mustSym(h, taCallNoEscapeThrowStrConsumeSym),
		loopNoEscapeThrowNoDesc:    mustSym(h, taLoopNoEscapeThrowIntNoDescSym),
		loopLeakControl:            mustSym(h, taLoopLeakControlSym),
		installEscThrowIntA:        mustSym(h, taInstallEscThrowIntASym),
		clearEscThrowIntA:          mustSym(h, taClearEscThrowIntASym),
		callEscThrowIntA:           mustSym(h, taCallEscThrowIntASym),
		callEscThrowIntAForeign:    mustSym(h, taCallEscThrowIntAForeignSym),
		callAsyncThrowIntSync:      mustSym(h, taCallAsyncThrowIntSyncSym),
		callNoEscapeThrowIntArgSym: mustSym(h, taCallNoEscapeThrowIntArgSym),
	}
}

func (e *fuzzTAEnv) callString(tb testing.TB, sym uintptr, args ...swiftcall.Arg) string {
	tb.Helper()
	var got string
	err := swiftruntime.WithAutoreleasePool(func() error {
		r, err := swiftcall.Invoke(sym, 0, 0, args)
		if err != nil {
			return err
		}
		out := swiftstring.String{CountAndFlags: uint64(r.R1), Object: r.R2}
		defer out.Release()
		got, err = out.GoString()
		return err
	})
	if err != nil {
		tb.Fatalf("callString(%#x): %v", sym, err)
	}
	return got
}

func (e *fuzzTAEnv) callVoid(tb testing.TB, sym uintptr, args ...swiftcall.Arg) {
	tb.Helper()
	if _, err := swiftcall.Invoke(sym, 0, 0, args); err != nil {
		tb.Fatalf("callVoid(%#x): %v", sym, err)
	}
}

// FuzzThrowingErrorBridge fuzzes Go->Swift throwing error bridging across
// direct newSwiftError, nonescaping throwing closures, escaping throwing
// closures (main and foreign pthread), and escaping async throwing closures.
func FuzzThrowingErrorBridge(f *testing.F) {
	env := openFuzzTAEnv(f)
	if err := initErrorBridge(); err != nil {
		f.Fatal(err)
	}

	seeds := []struct {
		raw  []byte
		mode uint8
	}{
		{[]byte(""), 0},
		{[]byte(""), 1},
		{[]byte(""), 2},
		{[]byte(""), 3},
		{[]byte("plain ascii error"), 0},
		{[]byte("embedded\x00nul\x00bytes"), 0},
		{[]byte("embedded\x00nul\x00bytes"), 1},
		{[]byte("embedded\x00nul\x00bytes"), 2},
		{[]byte("embedded\x00nul\x00bytes"), 3},
		{[]byte{0xff, 0xfe, 0x80, 0xc0, 0xaf}, 0},
		{[]byte{0xed, 0xa0, 0x80, 'a', 0xed, 0xbf, 0xbf}, 0}, // UTF-8 surrogate bytes
		{[]byte("bad\xffmiddle\x00\x01\x02\x1f\x7f\r\n\t"), 1},
		{[]byte("emoji 🚀 café 日本語 \uFFFD"), 2},
		{[]byte("\x00"), 0},
		{[]byte("\x00\x00\x00"), 3},
		{[]byte(strings.Repeat("A", 32*1024)), 0},
		{[]byte(strings.Repeat("x\x00\xff", 4096)), 1},
		{[]byte("consume-throw\x00\xff"), 4},
	}
	for _, s := range seeds {
		f.Add(s.raw, s.mode)
	}

	f.Fuzz(func(t *testing.T, raw []byte, mode uint8) {
		// Cap input size so fuzz iterations remain bounded while still exercising
		// large heap-backed NSStrings (>64KB).
		if len(raw) > 128*1024 {
			raw = raw[:128*1024]
		}
		msg := string(raw)
		wantDesc := msg
		if !utf8.ValidString(msg) {
			wantDesc = strings.ToValidUTF8(msg, "\uFFFD")
		}
		goErr := errors.New(msg)

		// 1. Direct newSwiftError + swift_errorRelease without autorelease pool.
		ptr := newSwiftError(goErr)
		if ptr == 0 {
			t.Fatalf("newSwiftError(%q) returned 0", msg)
		}
		if _, err := swiftcall.Invoke(env.swiftErrorRelease, 0, 0, []swiftcall.Arg{swiftcall.Int(ptr)}); err != nil {
			t.Fatalf("swift_errorRelease: %v", err)
		}

		switch mode % 5 {
		case 0:
			// Nonescaping throwing closure + NSError domain/code/description check.
			startLoans := Loans()
			c, err := LendThrowingIntFunc(func() (int, error) {
				return 0, goErr
			})
			if err != nil {
				t.Fatal(err)
			}
			got := env.callString(t, env.callNoEscapeThrowInt, swiftcall.Int(c.Function()), swiftcall.Int(c.Context()))
			want := "err:" + wantDesc
			if got != want {
				c.Return()
				t.Fatalf("LendThrowingIntFunc(%x): got %q, want %q", raw, got, want)
			}
			gotNS := env.callString(t, env.callNoEscapeThrowNSErr, swiftcall.Int(c.Function()), swiftcall.Int(c.Context()))
			wantNS := "nserr:swiftgo:1:" + wantDesc
			if gotNS != wantNS {
				c.Return()
				t.Fatalf("NSError info(%x): got %q, want %q", raw, gotNS, wantNS)
			}
			if c.Err() != nil {
				c.Return()
				t.Fatalf("normal throw poisoned Loan.Err: %v", c.Err())
			}
			c.Return()
			if Loans() != startLoans {
				t.Fatalf("Loans() = %d, want %d", Loans(), startLoans)
			}

		case 1:
			// Escaping throwing closure on main thread.
			startLive, startCtx := EscapingLive(), EscapingContextsLive()
			c, err := LendEscapingThrowingIntFunc(func() (int, error) {
				return 0, goErr
			})
			if err != nil {
				t.Fatal(err)
			}
			env.callVoid(t, env.installEscThrowIntA, swiftcall.Int(c.Function()), swiftcall.Int(c.Context()))
			got := env.callString(t, env.callEscThrowIntA)
			c.Close()
			env.callVoid(t, env.clearEscThrowIntA)
			want := "err:" + wantDesc
			if got != want {
				t.Fatalf("LendEscapingThrowingIntFunc(%x): got %q, want %q", raw, got, want)
			}
			if c.Err() != nil {
				t.Fatalf("normal escaping throw poisoned Escaping.Err: %v", c.Err())
			}
			if !c.Destroyed() {
				t.Fatal("escaping context not destroyed after Close+clear")
			}
			if EscapingLive() != startLive || EscapingContextsLive() != startCtx {
				t.Fatalf("live=%d/%d ctx=%d/%d", EscapingLive(), startLive, EscapingContextsLive(), startCtx)
			}

		case 2:
			// Escaping throwing closure on a foreign pthread (no autorelease pool).
			startLive, startCtx := EscapingLive(), EscapingContextsLive()
			c, err := LendEscapingThrowingIntFunc(func() (int, error) {
				return 0, goErr
			})
			if err != nil {
				t.Fatal(err)
			}
			env.callVoid(t, env.installEscThrowIntA, swiftcall.Int(c.Function()), swiftcall.Int(c.Context()))
			got := env.callString(t, env.callEscThrowIntAForeign)
			c.Close()
			env.callVoid(t, env.clearEscThrowIntA)
			want := "err:" + wantDesc
			if got != want {
				t.Fatalf("foreign-thread LendEscapingThrowingIntFunc(%x): got %q, want %q", raw, got, want)
			}
			if !c.Destroyed() {
				t.Fatal("foreign-thread escaping context not destroyed")
			}
			if EscapingLive() != startLive || EscapingContextsLive() != startCtx {
				t.Fatalf("live=%d/%d ctx=%d/%d", EscapingLive(), startLive, EscapingContextsLive(), startCtx)
			}

		case 3:
			// Escaping async throwing closure.
			startLive, startCtx := EscapingLive(), EscapingContextsLive()
			c, err := LendEscapingAsyncThrowingIntFunc(func() (int, error) {
				return 0, goErr
			})
			if err != nil {
				t.Fatal(err)
			}
			got := env.callString(t, env.callAsyncThrowIntSync, swiftcall.Int(c.Function()), swiftcall.Int(c.Context()))
			c.Close()
			want := "err:" + wantDesc
			if got != want {
				t.Fatalf("LendEscapingAsyncThrowingIntFunc(%x): got %q, want %q", raw, got, want)
			}
			if c.Err() != nil {
				t.Fatalf("normal async throw poisoned Escaping.Err: %v", c.Err())
			}
			if !c.Destroyed() {
				t.Fatal("async context not destroyed after Close")
			}
			if EscapingLive() != startLive || EscapingContextsLive() != startCtx {
				t.Fatalf("live=%d/%d ctx=%d/%d", EscapingLive(), startLive, EscapingContextsLive(), startCtx)
			}

		case 4:
			// Consuming String throwing closure: verifies both error bridge and
			// consumed heap-backed String argument release on throw.
			startLoans := Loans()
			c, err := LendThrowingStringMapFunc(Consume, func(string) (string, error) {
				return "", goErr
			})
			if err != nil {
				t.Fatal(err)
			}
			inS, err := swiftstring.FromUTF8("heap-backed-fuzz-consumed-input-string")
			if err != nil {
				c.Return()
				t.Fatal(err)
			}
			got := env.callString(t, env.callNoEscapeThrowStrCons,
				swiftcall.Int(uintptr(inS.CountAndFlags)), swiftcall.Int(inS.Object),
				swiftcall.Int(c.Function()), swiftcall.Int(c.Context()),
			)
			c.Return()
			want := "err:" + wantDesc
			if got != want {
				t.Fatalf("LendThrowingStringMapFunc(Consume, %x): got %q, want %q", raw, got, want)
			}
			if Loans() != startLoans {
				t.Fatalf("Loans() = %d, want %d", Loans(), startLoans)
			}
		}
	})
}

// TestThrowingErrorBridgeBalance proves zero malloc leaks and zero autorelease
// pool dependency across empty, invalid UTF-8, embedded NUL, control-char, and
// huge error messages.
func TestThrowingErrorBridgeBalance(t *testing.T) {
	env := openFuzzTAEnv(t)

	cases := []struct {
		name string
		err  error
	}{
		{"empty", errors.New("")},
		{"embedded_nul", errors.New("prefix\x00middle\x00suffix")},
		{"invalid_utf8", errors.New("bad\xff\xfe\x80\xed\xa0\x80tail")},
		{"control_chars", errors.New("\x01\x02\x07\x08\x1b\x7f\r\n\t")},
		{"huge_32k", errors.New(strings.Repeat("0123456789abcdef", 2048))},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := LendThrowingIntArgFunc(func(i int) (int, error) {
				return 0, tc.err
			})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Return()

			// Run without any autorelease pool to prove newSwiftError +
			// swift_errorRelease leak zero blocks and need no autorelease pool.
			fixture.Balance(t, 800,
				func(n int) {
					if _, err := swiftcall.Invoke(env.loopNoEscapeThrowNoDesc, 0, 0, []swiftcall.Arg{
						swiftcall.Int(uintptr(n)),
						swiftcall.Int(c.Function()),
						swiftcall.Int(c.Context()),
					}); err != nil {
						t.Fatal(err)
					}
				},
				func(n int) {
					if _, err := swiftcall.Invoke(env.loopLeakControl, 0, 0, []swiftcall.Arg{
						swiftcall.Int(uintptr(n)),
					}); err != nil {
						t.Fatal(err)
					}
				},
			)
		})
	}
}

type escKind uint8

const (
	escKindInt escKind = iota
	escKindIntArg
	escKindThrowingInt
	escKindAsyncThrowingInt
)

type escHandleState struct {
	e        *Escaping
	kind     escKind
	id       int
	closed   bool
	panicked bool
	calls    *atomic.Int64
	mode     *atomic.Int32 // 0=ok, 1=throw, 2=panic
	extRefs  int
}

type escRefState struct {
	owner *escHandleState
	fn    uintptr
	ctx   uintptr
	kind  escKind
}

func runEscapingLifecycleOps(tb testing.TB, env *fuzzTAEnv, ops []byte) {
	tb.Helper()

	startLive := EscapingLive()
	startCtx := EscapingContextsLive()

	const maxSlots = 4
	const maxRefs = 6
	var handles [maxSlots]*escHandleState
	var refs [maxRefs]*escRefState
	nextID := 1
	foreignUsed := 0
	asyncUsed := 0

	releaseRef := func(r *escRefState) {
		if _, err := swiftcall.Invoke(env.swiftRelease, 0, 0, []swiftcall.Arg{swiftcall.Int(r.ctx)}); err != nil {
			tb.Fatalf("swift_release(%#x): %v", r.ctx, err)
		}
		r.owner.extRefs--
	}

	cleanup := func() {
		env.callVoid(tb, env.clearEscThrowIntA)
		for i := range refs {
			if refs[i] != nil {
				releaseRef(refs[i])
				refs[i] = nil
			}
		}
		for i := range handles {
			if handles[i] != nil {
				h := handles[i]
				h.e.Close()
				h.closed = true
				if !h.e.Destroyed() {
					tb.Fatalf("handle %d not destroyed after all refs released", h.id)
				}
				if h.e.Context() != 0 {
					tb.Fatalf("handle %d Context() = %#x after destroy, want 0", h.id, h.e.Context())
				}
				if h.e.RetainContext() != 0 {
					tb.Fatalf("handle %d RetainContext() != 0 after destroy", h.id)
				}
				handles[i] = nil
			}
		}
	}
	defer func() {
		cleanup()
		if got := EscapingLive(); got != startLive {
			tb.Fatalf("EscapingLive() = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			tb.Fatalf("EscapingContextsLive() = %d, want %d", got, startCtx)
		}
	}()

	invokeRef := func(r *escRefState, arg int, useForeign bool) {
		h := r.owner
		callsBefore := h.calls.Load()
		revBefore := EscapingRevoked()
		mode := h.mode.Load()

		switch r.kind {
		case escKindInt:
			res, err := swiftcall.Invoke(r.fn, r.ctx, 0, nil)
			if err != nil {
				tb.Fatalf("invoke escKindInt: %v", err)
			}
			got := int(int64(res.R1))
			if h.closed {
				if got != 0 {
					tb.Fatalf("revoked escKindInt returned %d, want 0", got)
				}
				if h.calls.Load() != callsBefore {
					tb.Fatalf("revoked escKindInt ran func! calls %d -> %d", callsBefore, h.calls.Load())
				}
				if EscapingRevoked() != revBefore+1 {
					tb.Fatalf("EscapingRevoked() did not increment on revoked escKindInt")
				}
				if !h.panicked && !errors.Is(h.e.Err(), ErrRevoked) {
					tb.Fatalf("revoked escKindInt Err() = %v, want ErrRevoked", h.e.Err())
				}
			} else if h.panicked {
				if got != 0 || h.calls.Load() != callsBefore {
					tb.Fatalf("poisoned escKindInt returned %d (calls %d -> %d)", got, callsBefore, h.calls.Load())
				}
			} else if mode == 2 {
				h.panicked = true
				if got != 0 || h.e.Err() == nil {
					tb.Fatalf("panicking escKindInt: got=%d err=%v", got, h.e.Err())
				}
			} else {
				want := h.id * 100
				if got != want {
					tb.Fatalf("live escKindInt(id=%d) = %d, want %d", h.id, got, want)
				}
			}

		case escKindIntArg:
			res, err := swiftcall.Invoke(r.fn, r.ctx, 0, []swiftcall.Arg{swiftcall.Int(uintptr(int64(arg)))})
			if err != nil {
				tb.Fatalf("invoke escKindIntArg: %v", err)
			}
			got := int(int64(res.R1))
			if h.closed {
				if got != 0 || h.calls.Load() != callsBefore {
					tb.Fatalf("revoked escKindIntArg returned %d (calls %d -> %d)", got, callsBefore, h.calls.Load())
				}
				if EscapingRevoked() != revBefore+1 {
					tb.Fatalf("EscapingRevoked() did not increment on revoked escKindIntArg")
				}
				if !h.panicked && !errors.Is(h.e.Err(), ErrRevoked) {
					tb.Fatalf("revoked escKindIntArg Err() = %v, want ErrRevoked", h.e.Err())
				}
			} else if h.panicked {
				if got != 0 || h.calls.Load() != callsBefore {
					tb.Fatalf("poisoned escKindIntArg returned %d", got)
				}
			} else if mode == 2 {
				h.panicked = true
				if got != 0 || h.e.Err() == nil {
					tb.Fatalf("panicking escKindIntArg: got=%d err=%v", got, h.e.Err())
				}
			} else {
				want := h.id*100 + arg
				if got != want {
					tb.Fatalf("live escKindIntArg(id=%d, arg=%d) = %d, want %d", h.id, arg, got, want)
				}
			}

		case escKindThrowingInt:
			var got string
			if useForeign && foreignUsed < 2 {
				foreignUsed++
				env.callVoid(tb, env.installEscThrowIntA, swiftcall.Int(r.fn), swiftcall.Int(r.ctx))
				got = env.callString(tb, env.callEscThrowIntAForeign)
				env.callVoid(tb, env.clearEscThrowIntA)
			} else {
				got = env.callString(tb, env.callNoEscapeThrowInt, swiftcall.Int(r.fn), swiftcall.Int(r.ctx))
			}
			if h.closed {
				if !strings.Contains(got, "escaping closure revoked") {
					tb.Fatalf("revoked throwing got %q, want ErrRevoked", got)
				}
				if h.calls.Load() != callsBefore {
					tb.Fatalf("revoked throwing ran func!")
				}
				if EscapingRevoked() != revBefore+1 {
					tb.Fatalf("EscapingRevoked did not increment on revoked throwing")
				}
			} else if h.panicked {
				if !strings.Contains(got, "panic in an escaping closure") {
					tb.Fatalf("poisoned throwing got %q, want panic err", got)
				}
				if h.calls.Load() != callsBefore {
					tb.Fatalf("poisoned throwing ran func again!")
				}
			} else if mode == 2 {
				h.panicked = true
				if !strings.Contains(got, "panic in an escaping closure") || h.e.Err() == nil {
					tb.Fatalf("panicking throwing got=%q err=%v", got, h.e.Err())
				}
			} else if mode == 1 {
				want := fmt.Sprintf("err:throw-%d", h.id)
				if got != want {
					tb.Fatalf("throwing got %q, want %q", got, want)
				}
				if h.e.Err() != nil {
					tb.Fatalf("normal throw poisoned Escaping.Err: %v", h.e.Err())
				}
			} else {
				want := fmt.Sprintf("ok:%d", h.id*100)
				if got != want {
					tb.Fatalf("live throwing got %q, want %q", got, want)
				}
			}

		case escKindAsyncThrowingInt:
			if asyncUsed >= 2 {
				return
			}
			asyncUsed++
			got := env.callString(tb, env.callAsyncThrowIntSync, swiftcall.Int(r.fn), swiftcall.Int(r.ctx))
			if h.closed {
				if !strings.Contains(got, "escaping closure revoked") {
					tb.Fatalf("revoked async got %q, want ErrRevoked", got)
				}
				if h.calls.Load() != callsBefore {
					tb.Fatalf("revoked async ran func!")
				}
			} else if h.panicked {
				if !strings.Contains(got, "panic in an escaping closure") {
					tb.Fatalf("poisoned async got %q, want panic err", got)
				}
				if h.calls.Load() != callsBefore {
					tb.Fatalf("poisoned async ran func again!")
				}
			} else if mode == 2 {
				h.panicked = true
				if !strings.Contains(got, "panic in an escaping closure") || h.e.Err() == nil {
					tb.Fatalf("panicking async got=%q err=%v", got, h.e.Err())
				}
			} else if mode == 1 {
				want := fmt.Sprintf("err:throw-%d", h.id)
				if got != want {
					tb.Fatalf("async throw got %q, want %q", got, want)
				}
			} else {
				want := fmt.Sprintf("ok:%d", h.id*100)
				if got != want {
					tb.Fatalf("async ok got %q, want %q", got, want)
				}
			}
		}
	}

	// Cap operation count per sequence so fuzzing explores diverse short/medium
	// state machines quickly.
	limit := len(ops)
	if limit > 64 {
		limit = 64
	}
	for step := 0; step+1 < limit; step += 2 {
		op := ops[step] % 9
		argByte := ops[step+1]
		slotIdx := int(argByte) % maxSlots
		refIdx := int(argByte>>2) % maxRefs

		switch op {
		case 0: // Create/replace closure in slotIdx (drives slot reuse across generations!)
			if handles[slotIdx] != nil {
				handles[slotIdx].e.Close()
				handles[slotIdx].closed = true
				handles[slotIdx] = nil
			}
			kind := escKind(argByte>>4) % 4
			id := nextID
			nextID++
			calls := &atomic.Int64{}
			mode := &atomic.Int32{}
			var e *Escaping
			var err error
			switch kind {
			case escKindInt:
				e, err = LendEscapingIntFunc(func() int {
					calls.Add(1)
					if mode.Load() == 2 {
						panic(fmt.Sprintf("panic-%d", id))
					}
					return id * 100
				})
			case escKindIntArg:
				e, err = LendEscapingIntArgFunc(func(x int) int {
					calls.Add(1)
					if mode.Load() == 2 {
						panic(fmt.Sprintf("panic-%d", id))
					}
					return id*100 + x
				})
			case escKindThrowingInt:
				e, err = LendEscapingThrowingIntFunc(func() (int, error) {
					calls.Add(1)
					switch mode.Load() {
					case 1:
						return 0, fmt.Errorf("throw-%d", id)
					case 2:
						panic(fmt.Sprintf("panic-%d", id))
					default:
						return id * 100, nil
					}
				})
			case escKindAsyncThrowingInt:
				e, err = LendEscapingAsyncThrowingIntFunc(func() (int, error) {
					calls.Add(1)
					switch mode.Load() {
					case 1:
						return 0, fmt.Errorf("throw-%d", id)
					case 2:
						panic(fmt.Sprintf("panic-%d", id))
					default:
						return id * 100, nil
					}
				})
			}
			if err != nil {
				tb.Fatalf("create escaping kind=%d: %v", kind, err)
			}
			handles[slotIdx] = &escHandleState{
				e:     e,
				kind:  kind,
				id:    id,
				calls: calls,
				mode:  mode,
			}

		case 1: // RetainContext into refIdx
			h := handles[slotIdx]
			if h == nil {
				continue
			}
			if refs[refIdx] != nil {
				releaseRef(refs[refIdx])
				refs[refIdx] = nil
			}
			ctx := h.e.RetainContext()
			if h.closed || h.e.Destroyed() {
				if ctx != 0 {
					tb.Fatalf("RetainContext on closed/destroyed handle %d returned %#x", h.id, ctx)
				}
				continue
			}
			if ctx == 0 {
				tb.Fatalf("RetainContext on live handle %d returned 0", h.id)
			}
			h.extRefs++
			refs[refIdx] = &escRefState{
				owner: h,
				fn:    h.e.Function(),
				ctx:   ctx,
				kind:  h.kind,
			}

		case 2: // Change closure behavior mode (ok / throw / panic)
			if h := handles[slotIdx]; h != nil {
				h.mode.Store(int32(argByte>>4) % 3)
			}

		case 3: // Invoke via retained ref (may be live, panicked, or revoked across generations!)
			if r := refs[refIdx]; r != nil {
				invokeRef(r, int(int8(argByte)), false)
			}

		case 4: // Invoke via retained ref on foreign thread (when throwing)
			if r := refs[refIdx]; r != nil {
				invokeRef(r, int(int8(argByte)), true)
			}

		case 5: // Invoke live handle directly (without extra ref)
			if h := handles[slotIdx]; h != nil && !h.closed {
				tmp := &escRefState{owner: h, fn: h.e.Function(), ctx: h.e.Context(), kind: h.kind}
				invokeRef(tmp, int(int8(argByte)), false)
			}

		case 6: // Close handle (including idempotent double-Close)
			if h := handles[slotIdx]; h != nil {
				h.e.Close()
				h.closed = true
				if argByte&1 != 0 {
					h.e.Close() // idempotent check
				}
				if h.extRefs > 0 {
					if h.e.Destroyed() {
						tb.Fatalf("handle %d destroyed while %d external refs remain", h.id, h.extRefs)
					}
					if h.e.Context() == 0 {
						tb.Fatalf("handle %d Context() == 0 while %d external refs remain", h.id, h.extRefs)
					}
				} else {
					if !h.e.Destroyed() {
						tb.Fatalf("handle %d not destroyed when last ref dropped on Close", h.id)
					}
					if h.e.Context() != 0 {
						tb.Fatalf("handle %d Context() != 0 after destroy", h.id)
					}
				}
			}

		case 7: // Release retained ref
			if r := refs[refIdx]; r != nil {
				owner := r.owner
				releaseRef(r)
				refs[refIdx] = nil
				if owner.closed && owner.extRefs == 0 {
					if !owner.e.Destroyed() {
						tb.Fatalf("owner %d not destroyed after final external ref release", owner.id)
					}
					if owner.e.Context() != 0 {
						tb.Fatalf("owner %d Context() != 0 after destroy", owner.id)
					}
				}
			}

		case 8: // Verify live counters match model exactly
			wantLive := 0
			seenCtx := make(map[*escHandleState]bool)
			for _, h := range handles {
				if h != nil && !h.closed {
					wantLive++
					seenCtx[h] = true
				} else if h != nil && h.extRefs > 0 {
					seenCtx[h] = true
				}
			}
			for _, r := range refs {
				if r != nil {
					seenCtx[r.owner] = true
				}
			}
			if got := EscapingLive() - startLive; got != wantLive {
				tb.Fatalf("EscapingLive delta = %d, want %d", got, wantLive)
			}
			if got := EscapingContextsLive() - startCtx; got != len(seenCtx) {
				tb.Fatalf("EscapingContextsLive delta = %d, want %d", got, len(seenCtx))
			}
		}
	}
}

// FuzzEscapingLifecycle fuzzes bounded stateful escaping-closure lifecycle
// sequences covering create, retain, invoke (main/foreign/async), throw, panic,
// Close, invoke-after-close, slot reuse across generations, and release/destroy.
func FuzzEscapingLifecycle(f *testing.F) {
	env := openFuzzTAEnv(f)

	// Compact regression seeds exercising slot reuse, panic, throw, foreign, async.
	f.Add([]byte{
		0, 0x00, // create int in slot 0
		1, 0x00, // retain into ref 0
		6, 0x00, // close slot 0 (ref 0 keeps context alive)
		0, 0x00, // create new int in slot 0 (reuses registry slot!)
		3, 0x00, // invoke stale ref 0 -> revoked, must not hit new gen
		5, 0x00, // invoke live slot 0 -> succeeds
		7, 0x00, // release stale ref 0 -> destroyed
		8, 0x00, // check counts
	})
	f.Add([]byte{
		0, 0x20, // create throwing int in slot 0
		1, 0x00, // retain into ref 0
		2, 0x10, // mode=throw
		4, 0x00, // invoke on foreign thread -> throws
		2, 0x20, // mode=panic
		3, 0x00, // invoke -> panics, contained
		3, 0x00, // invoke again -> poisoned
		6, 0x01, // double close
		3, 0x00, // invoke after close
		7, 0x00, // release
		8, 0x00,
	})
	f.Add([]byte{
		0, 0x30, // create async throwing int in slot 0
		1, 0x00, // retain into ref 0
		2, 0x10, // mode=throw
		3, 0x00, // async invoke -> throws
		6, 0x00, // close
		3, 0x00, // async invoke after close -> revoked
		7, 0x00, // release
		8, 0x00,
	})
	f.Add([]byte{
		0, 0x10, // create int arg in slot 0
		1, 0x00, // retain ref 0
		6, 0x00, // close gen 1
		0, 0x10, // gen 2 in slot 0
		1, 0x04, // retain ref 1
		6, 0x00, // close gen 2
		0, 0x10, // gen 3 in slot 0
		3, 0x00, // invoke gen 1 (2 generations stale!)
		3, 0x04, // invoke gen 2 (1 generation stale!)
		5, 0x00, // invoke gen 3 (live!)
		8, 0x00,
	})

	f.Fuzz(func(t *testing.T, ops []byte) {
		runEscapingLifecycleOps(t, env, ops)
	})
}

// TestEscapingLifecycleRaceAndBalance verifies -race cleanliness under
// concurrent retain/invoke/close/destroy across reused slots and checks
// nil-callback validation.
func TestEscapingLifecycleRaceAndBalance(t *testing.T) {
	env := openFuzzTAEnv(t)

	// Nil callbacks on scalar escaping constructors must return clean errors,
	// not register a broken slot or panic when invoked.
	if _, err := LendEscapingIntFunc(nil); err == nil {
		t.Error("LendEscapingIntFunc(nil) succeeded, want error")
	}
	if _, err := LendEscapingIntArgFunc(nil); err == nil {
		t.Error("LendEscapingIntArgFunc(nil) succeeded, want error")
	}

	startLive, startCtx := EscapingLive(), EscapingContextsLive()
	t.Cleanup(func() {
		if got := EscapingLive(); got != startLive {
			t.Errorf("EscapingLive() = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			t.Errorf("EscapingContextsLive() = %d, want %d", got, startCtx)
		}
	})

	// Concurrent invoke + RetainContext + Close + release across multiple rounds.
	for round := range 24 {
		var calls atomic.Int64
		e, err := LendEscapingThrowingIntFunc(func() (int, error) {
			n := calls.Add(1)
			if n%3 == 0 {
				return 0, fmt.Errorf("err-%d-%d", round, n)
			}
			return round, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		// Pre-retain a ref for each worker so the context outlives Close safely
		// while workers race invoke vs Close.
		const workers = 4
		ctxs := make([]uintptr, workers)
		for i := range workers {
			ctxs[i] = e.RetainContext()
			if ctxs[i] == 0 {
				t.Fatal("RetainContext returned 0 on live handle")
			}
		}
		fn := e.Function()

		var wg sync.WaitGroup
		wg.Add(workers + 2)
		for i := range workers {
			ctxPtr := ctxs[i]
			go func() {
				defer wg.Done()
				defer swiftcall.Invoke(env.swiftRelease, 0, 0, []swiftcall.Arg{swiftcall.Int(ctxPtr)})
				for range 8 {
					_ = env.callString(t, env.callNoEscapeThrowInt, swiftcall.Int(fn), swiftcall.Int(ctxPtr))
				}
			}()
		}
		go func() {
			defer wg.Done()
			if r := e.RetainContext(); r != 0 {
				_, _ = swiftcall.Invoke(env.swiftRelease, 0, 0, []swiftcall.Arg{swiftcall.Int(r)})
			}
		}()
		go func() {
			defer wg.Done()
			e.Close()
			e.Close()
		}()
		wg.Wait()

		if !e.Destroyed() {
			t.Fatalf("round %d: context not destroyed after all workers released", round)
		}
		if e.Context() != 0 {
			t.Fatalf("round %d: Context() != 0 after destroy", round)
		}
	}

	// Concurrent Loan.Return() vs invoke (tests valueLoans race cleanliness).
	for range 16 {
		l, err := LendThrowingIntFunc(func() (int, error) { return 7, nil })
		if err != nil {
			t.Fatal(err)
		}
		fn, ctx := l.Function(), l.Context()
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 8 {
				_ = env.callString(t, env.callNoEscapeThrowInt, swiftcall.Int(fn), swiftcall.Int(ctx))
			}
		}()
		go func() {
			defer wg.Done()
			l.Return()
			l.Return()
		}()
		wg.Wait()
	}
}
