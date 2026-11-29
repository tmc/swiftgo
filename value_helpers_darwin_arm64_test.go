//go:build darwin && arm64

package swiftgo_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	helperModule = "helpertest"

	symHelperDeinitCount       = "$s10helpertest14getDeinitCountSiyF"
	symBigBoxMeta              = "$s10helpertest6BigBoxVMa"
	symBigBoxInit              = "$s10helpertest6BigBoxV3tagACSi_tcfC"
	symBigBoxInitPositive      = "$s10helpertest6BigBoxV11positiveTagACSgSi_tcfC"
	symBigBoxTag               = "$s10helpertest6BigBoxV3tagSivg"
	symPeekOptionalBigBox      = "$s10helpertest18peekOptionalBigBoxySiAA0dE0VSgF"
	symConsumeOptionalBigBox   = "$s10helpertest21consumeOptionalBigBoxySiAA0dE0VSgnF"
	symSampleEnumMeta          = "$s10helpertest10SampleEnumOMa"
	symSampleEnumCasePayloadWC = "$s10helpertest10SampleEnumO7payloadyACSicACmFWC"
	symSampleEnumCaseEmptyAWC  = "$s10helpertest10SampleEnumO6emptyAyA2CmFWC"
	symSampleEnumCaseEmptyBWC  = "$s10helpertest10SampleEnumO6emptyByA2CmFWC"

	helperSource = `
private var _deinitCount: Int = 0

public func getDeinitCount() -> Int {
	return _deinitCount
}

private final class Token {
	let value: Int
	init(_ value: Int) { self.value = value }
	deinit { _deinitCount += 1 }
}

public struct BigBox {
	private let token: Token
	private let a: Int
	private let b: Int
	private let c: Int
	private let d: Int

	public init(tag: Int) {
		self.token = Token(tag)
		self.a = tag + 1
		self.b = tag + 2
		self.c = tag + 3
		self.d = tag + 4
	}

	public init?(positiveTag: Int) {
		guard positiveTag > 0 else { return nil }
		self.token = Token(positiveTag)
		self.a = positiveTag + 1
		self.b = positiveTag + 2
		self.c = positiveTag + 3
		self.d = positiveTag + 4
	}

	public var tag: Int { token.value }
}

public func peekOptionalBigBox(_ x: BigBox?) -> Int {
	guard let x else { return -1 }
	return x.tag
}

public func consumeOptionalBigBox(_ x: consuming BigBox?) -> Int {
	guard let x else { return -1 }
	return x.tag
}

public enum SampleEnum {
	case emptyA
	case payload(Int)
	case emptyB
}
`
)

var (
	planHelperDeinitCount = swiftcall.Plan{
		Symbol: symHelperDeinitCount,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	planBigBoxInit = swiftcall.Plan{
		Symbol:         symBigBoxInit,
		IndirectResult: true,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
	}
	planBigBoxInitPositive = swiftcall.Plan{
		Symbol:         symBigBoxInitPositive,
		IndirectResult: true,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
	}
	planBigBoxTag = swiftcall.Plan{
		Symbol: symBigBoxTag,
		Self:   swiftcall.SelfPointer,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	planPeekOptionalBigBox = swiftcall.Plan{
		Symbol: symPeekOptionalBigBox,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	planConsumeOptionalBigBox = swiftcall.Plan{
		Symbol: symConsumeOptionalBigBox,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}

	helperBuildOnce sync.Once
	helperLibPath   string
	helperBuildErr  error
)

func buildHelperFixture(t *testing.T) string {
	t.Helper()
	helperBuildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "swiftgo-helpertest-src-")
		if err != nil {
			helperBuildErr = err
			return
		}
		defer os.RemoveAll(dir)
		src := filepath.Join(dir, "helpertest.swift")
		if err := os.WriteFile(src, []byte(helperSource), 0o644); err != nil {
			helperBuildErr = err
			return
		}
		built, err := fixture.BuildAs(helperModule, src)
		if err != nil {
			helperBuildErr = err
			return
		}
		helperLibPath = filepath.Join(built, "lib"+helperModule+".dylib")
	})
	if helperBuildErr != nil {
		fixture.SkipOrFail(t, "build helper fixture: %v", helperBuildErr)
	}
	return helperLibPath
}

func makeBigBox(t *testing.T, lib *swiftgo.Library, bpInit *swiftgo.BoundPlan, typ swiftruntime.Type, tag int) *swiftgo.Value {
	t.Helper()
	v, err := lib.NewValue(typ, func(dst unsafe.Pointer) error {
		_, err := bpInit.Execute(0, uintptr(dst), []swiftcall.Arg{swiftcall.Int(uintptr(tag))})
		return err
	})
	if err != nil {
		t.Fatalf("makeBigBox(%d): %v", tag, err)
	}
	return v
}

func readBigBoxTag(t *testing.T, bpTag *swiftgo.BoundPlan, v *swiftgo.Value) int {
	t.Helper()
	got, err := v.As(func(ptr unsafe.Pointer) (int, error) {
		res, err := bpTag.Execute(uintptr(ptr), 0, nil)
		if err != nil {
			return 0, err
		}
		return int(res.R1), nil
	})
	if err != nil {
		t.Fatalf("BigBox.tag: %v", err)
	}
	return got
}

func TestErrInitFailed(t *testing.T) {
	if swiftgo.ErrInitFailed == nil {
		t.Fatal("ErrInitFailed is nil")
	}
	if got, want := swiftgo.ErrInitFailed.Error(), "swiftgo: initializer returned nil"; got != want {
		t.Fatalf("ErrInitFailed.Error() = %q, want %q", got, want)
	}
	wrapped := errors.Join(swiftgo.ErrInitFailed)
	if !errors.Is(wrapped, swiftgo.ErrInitFailed) {
		t.Fatal("errors.Is failed on wrapped ErrInitFailed")
	}
}

func TestNewOptionalValue(t *testing.T) {
	libPath := buildHelperFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	bigBoxType, err := lib.TypeByAccessor(symBigBoxMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor: %v", err)
	}
	bpFailable, err := lib.Bind(planBigBoxInitPositive)
	if err != nil {
		t.Fatalf("Bind(init?): %v", err)
	}
	bpTag, err := lib.Bind(planBigBoxTag)
	if err != nil {
		t.Fatalf("Bind(tag): %v", err)
	}
	bpDeinit, err := lib.Bind(planHelperDeinitCount)
	if err != nil {
		t.Fatalf("Bind(deinit): %v", err)
	}

	t.Run("some", func(t *testing.T) {
		before := readCounter(t, bpDeinit)
		v, ok, err := lib.NewOptionalValue(bigBoxType, func(dst unsafe.Pointer) error {
			_, err := bpFailable.Execute(0, uintptr(dst), []swiftcall.Arg{swiftcall.Int(77)})
			return err
		})
		if err != nil || !ok || v == nil {
			t.Fatalf("NewOptionalValue(77) = (%v, %v, %v), want (non-nil, true, nil)", v, ok, err)
		}
		if got := readBigBoxTag(t, bpTag, v); got != 77 {
			t.Fatalf("BigBox.tag = %d, want 77", got)
		}
		if got := readCounter(t, bpDeinit); got != before {
			t.Fatalf("deinit count before Close = %d, want %d", got, before)
		}
		if err := v.Close(); err != nil {
			t.Fatalf("v.Close: %v", err)
		}
		if got := readCounter(t, bpDeinit); got != before+1 {
			t.Fatalf("deinit count after Close = %d, want %d", got, before+1)
		}
	})

	t.Run("none", func(t *testing.T) {
		before := readCounter(t, bpDeinit)
		neg := int64(-3)
		v, ok, err := lib.NewOptionalValue(bigBoxType, func(dst unsafe.Pointer) error {
			_, err := bpFailable.Execute(0, uintptr(dst), []swiftcall.Arg{swiftcall.Int(uintptr(neg))})
			return err
		})
		if err != nil || ok || v != nil {
			t.Fatalf("NewOptionalValue(-3) = (%v, %v, %v), want (nil, false, nil)", v, ok, err)
		}
		if got := readCounter(t, bpDeinit); got != before {
			t.Fatalf("deinit count after .none = %d, want %d", got, before)
		}
	})

	t.Run("initFn-error", func(t *testing.T) {
		wantErr := errors.New("boom")
		v, ok, err := lib.NewOptionalValue(bigBoxType, func(dst unsafe.Pointer) error {
			return wantErr
		})
		if !errors.Is(err, wantErr) || ok || v != nil {
			t.Fatalf("NewOptionalValue(err) = (%v, %v, %v), want (nil, false, %v)", v, ok, err, wantErr)
		}
		runtime.GC() // Must not panic on leaked Pinner.
	})

	t.Run("initFn-panic", func(t *testing.T) {
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			_, _, _ = lib.NewOptionalValue(bigBoxType, func(dst unsafe.Pointer) error {
				panic("initFn panicked")
			})
		}()
		if recovered != "initFn panicked" {
			t.Fatalf("recovered = %v, want %q", recovered, "initFn panicked")
		}
		runtime.GC() // Must not panic on leaked Pinner.
	})

	t.Run("validation-and-closed", func(t *testing.T) {
		if _, _, err := lib.NewOptionalValue(bigBoxType, nil); err == nil {
			t.Fatal("NewOptionalValue(nil initFn) = nil error, want error")
		}
		if _, _, err := lib.NewOptionalValue(swiftruntime.Type{}, func(unsafe.Pointer) error { return nil }); err == nil {
			t.Fatal("NewOptionalValue(invalid type) = nil error, want error")
		}
		var nilLib *swiftgo.Library
		if _, _, err := nilLib.NewOptionalValue(bigBoxType, func(unsafe.Pointer) error { return nil }); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("nil Library.NewOptionalValue err = %v, want ErrClosed", err)
		}
		closedLib, err := swiftgo.Open(libPath)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		_ = closedLib.Close()
		if _, _, err := closedLib.NewOptionalValue(bigBoxType, func(unsafe.Pointer) error { return nil }); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("closed Library.NewOptionalValue err = %v, want ErrClosed", err)
		}
	})

	t.Run("with-auto-close", func(t *testing.T) {
		autoLib, err := swiftgo.Open(libPath, swiftgo.WithAutoClose())
		if err != nil {
			t.Fatalf("Open(WithAutoClose): %v", err)
		}
		defer autoLib.Close()

		autoType, err := autoLib.TypeByAccessor(symBigBoxMeta)
		if err != nil {
			t.Fatalf("TypeByAccessor: %v", err)
		}
		autoFailable, err := autoLib.Bind(planBigBoxInitPositive)
		if err != nil {
			t.Fatalf("Bind: %v", err)
		}
		autoTag, err := autoLib.Bind(planBigBoxTag)
		if err != nil {
			t.Fatalf("Bind(tag): %v", err)
		}

		before := readCounter(t, bpDeinit)
		createAndDropOptionalBigBox(t, autoLib, autoFailable, autoTag, autoType, 88)
		waitForDeinit(t, bpDeinit, before+1)
	})
}

//go:noinline
func createAndDropOptionalBigBox(t *testing.T, lib *swiftgo.Library, bpFailable, bpTag *swiftgo.BoundPlan, typ swiftruntime.Type, tag int) {
	v, ok, err := lib.NewOptionalValue(typ, func(dst unsafe.Pointer) error {
		_, err := bpFailable.Execute(0, uintptr(dst), []swiftcall.Arg{swiftcall.Int(uintptr(tag))})
		return err
	})
	if err != nil || !ok || v == nil {
		t.Errorf("NewOptionalValue(%d) = (%v, %v, %v)", tag, v, ok, err)
		return
	}
	if got := readBigBoxTag(t, bpTag, v); got != tag {
		t.Errorf("tag = %d, want %d", got, tag)
	}
	// Intentionally omit v.Close() to exercise WithAutoClose().
}

func TestWrapOptionalValue(t *testing.T) {
	libPath := buildHelperFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	otherLib, err := swiftgo.Open(libPath, swiftgo.WithIsolatedDomain())
	if err != nil {
		t.Fatalf("Open(other): %v", err)
	}
	defer otherLib.Close()

	bigBoxType, err := lib.TypeByAccessor(symBigBoxMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor: %v", err)
	}
	otherBigBoxType, err := otherLib.TypeByAccessor(symBigBoxMeta)
	if err != nil {
		t.Fatalf("other TypeByAccessor: %v", err)
	}
	bpInit, err := lib.Bind(planBigBoxInit)
	if err != nil {
		t.Fatalf("Bind(init): %v", err)
	}
	bpOtherInit, err := otherLib.Bind(planBigBoxInit)
	if err != nil {
		t.Fatalf("other Bind(init): %v", err)
	}
	bpPeek, err := lib.Bind(planPeekOptionalBigBox)
	if err != nil {
		t.Fatalf("Bind(peek): %v", err)
	}
	bpConsume, err := lib.Bind(planConsumeOptionalBigBox)
	if err != nil {
		t.Fatalf("Bind(consume): %v", err)
	}
	bpDeinit, err := lib.Bind(planHelperDeinitCount)
	if err != nil {
		t.Fatalf("Bind(deinit): %v", err)
	}

	t.Run("nil-value-borrowed-and-consumed", func(t *testing.T) {
		before := readCounter(t, bpDeinit)

		mvBorrow, err := lib.WrapOptionalValue(bigBoxType, nil)
		if err != nil {
			t.Fatalf("WrapOptionalValue(nil): %v", err)
		}
		res, err := bpPeek.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(mvBorrow.Pointer()))})
		runtime.KeepAlive(mvBorrow)
		if err != nil {
			t.Fatalf("peek(nil): %v", err)
		}
		if got := int64(res.R1); got != -1 {
			t.Fatalf("peek(nil) = %d, want -1", got)
		}
		if err := mvBorrow.Destroy(); err != nil {
			t.Fatalf("mvBorrow.Destroy: %v", err)
		}

		mvConsume, err := lib.WrapOptionalValue(bigBoxType, nil)
		if err != nil {
			t.Fatalf("WrapOptionalValue(nil): %v", err)
		}
		res, err = bpConsume.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(mvConsume.Pointer()))})
		mvConsume.Discard()
		if err != nil {
			t.Fatalf("consume(nil): %v", err)
		}
		if got := int64(res.R1); got != -1 {
			t.Fatalf("consume(nil) = %d, want -1", got)
		}
		if got := readCounter(t, bpDeinit); got != before {
			t.Fatalf("deinit count = %d, want %d", got, before)
		}
	})

	t.Run("non-nil-borrowed-destroy", func(t *testing.T) {
		before := readCounter(t, bpDeinit)
		v := makeBigBox(t, lib, bpInit, bigBoxType, 123)

		mv, err := lib.WrapOptionalValue(bigBoxType, v)
		if err != nil {
			t.Fatalf("WrapOptionalValue(v): %v", err)
		}
		res, err := bpPeek.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(mv.Pointer()))})
		runtime.KeepAlive(mv)
		if err != nil {
			t.Fatalf("peek(some): %v", err)
		}
		if got := int(res.R1); got != 123 {
			t.Fatalf("peek(some) = %d, want 123", got)
		}
		// Closing v leaves mv's copied Token alive until mv.Destroy runs.
		if err := v.Close(); err != nil {
			t.Fatalf("v.Close: %v", err)
		}
		if got := readCounter(t, bpDeinit); got != before {
			t.Fatalf("deinit count before mv.Destroy = %d, want %d", got, before)
		}
		if err := mv.Destroy(); err != nil {
			t.Fatalf("mv.Destroy: %v", err)
		}
		if got := readCounter(t, bpDeinit); got != before+1 {
			t.Fatalf("deinit count after mv.Destroy = %d, want %d", got, before+1)
		}
	})

	t.Run("non-nil-consuming-disown", func(t *testing.T) {
		before := readCounter(t, bpDeinit)
		v := makeBigBox(t, lib, bpInit, bigBoxType, 456)

		mv, err := lib.WrapOptionalValue(bigBoxType, v)
		if err != nil {
			t.Fatalf("WrapOptionalValue(v): %v", err)
		}
		// Release Go's original handle first so mv holds the sole remaining ref.
		if err := v.Close(); err != nil {
			t.Fatalf("v.Close: %v", err)
		}
		if got := readCounter(t, bpDeinit); got != before {
			t.Fatalf("deinit count before consume = %d, want %d", got, before)
		}

		// Swift consumes the @in Optional<BigBox> parameter and runs Token.deinit.
		res, err := bpConsume.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(mv.Pointer()))})
		mv.Discard()
		if err != nil {
			t.Fatalf("consume(some): %v", err)
		}
		if got := int(res.R1); got != 456 {
			t.Fatalf("consume(some) = %d, want 456", got)
		}
		if got := readCounter(t, bpDeinit); got != before+1 {
			t.Fatalf("deinit count after consume+Disown = %d, want %d", got, before+1)
		}
		// Follow-up Destroy must be a no-op (zero double-destroy).
		if err := mv.Destroy(); err != nil {
			t.Fatalf("mv.Destroy after Disown: %v", err)
		}
		if got := readCounter(t, bpDeinit); got != before+1 {
			t.Fatalf("deinit count after post-Disown Destroy = %d, want %d", got, before+1)
		}
	})

	t.Run("consuming-disown-balance", func(t *testing.T) {
		before := readCounter(t, bpDeinit)
		balancedCycles := 0
		leakingCycles := 0

		balanced := func(n int) {
			for i := range n {
				v := makeBigBox(t, lib, bpInit, bigBoxType, i+1)
				mv, err := lib.WrapOptionalValue(bigBoxType, v)
				if err != nil {
					t.Fatalf("WrapOptionalValue: %v", err)
				}
				if err := v.Close(); err != nil {
					t.Fatalf("v.Close: %v", err)
				}
				res, err := bpConsume.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(mv.Pointer()))})
				mv.Discard()
				if err != nil {
					t.Fatalf("consume: %v", err)
				}
				if int(res.R1) != i+1 {
					t.Fatalf("consume = %d, want %d", res.R1, i+1)
				}
				balancedCycles++
			}
		}
		leaking := func(n int) {
			for i := range n {
				v := makeBigBox(t, lib, bpInit, bigBoxType, i+1)
				mv, err := lib.WrapOptionalValue(bigBoxType, v)
				if err != nil {
					t.Fatalf("WrapOptionalValue: %v", err)
				}
				if err := v.Close(); err != nil {
					t.Fatalf("v.Close: %v", err)
				}
				// Deliberately skip consumeOptionalBigBox and disown so Token leaks.
				mv.Discard()
				leakingCycles++
			}
		}

		fixture.Balance(t, 400, balanced, leaking)

		// Every balanced cycle must have run Token.deinit exactly once, and
		// none of the deliberately leaked cycles may have run it.
		if got := readCounter(t, bpDeinit); got != before+balancedCycles {
			t.Fatalf("deinit count = %d, want %d (balanced=%d, leaked=%d)",
				got, before+balancedCycles, balancedCycles, leakingCycles)
		}
	})

	t.Run("foreign-and-closed-errors", func(t *testing.T) {
		foreign := makeBigBox(t, otherLib, bpOtherInit, otherBigBoxType, 9)
		defer foreign.Close()
		if _, err := lib.WrapOptionalValue(bigBoxType, foreign); !errors.Is(err, swiftgo.ErrForeignLibrary) {
			t.Fatalf("WrapOptionalValue(foreign) err = %v, want ErrForeignLibrary", err)
		}

		closedVal := makeBigBox(t, lib, bpInit, bigBoxType, 10)
		if err := closedVal.Close(); err != nil {
			t.Fatalf("closedVal.Close: %v", err)
		}
		if _, err := lib.WrapOptionalValue(bigBoxType, closedVal); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("WrapOptionalValue(closed) err = %v, want ErrClosed", err)
		}

		var nilLib *swiftgo.Library
		if _, err := nilLib.WrapOptionalValue(bigBoxType, nil); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("nil Library.WrapOptionalValue err = %v, want ErrClosed", err)
		}

		closedLib, err := swiftgo.Open(libPath)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		_ = closedLib.Close()
		if _, err := closedLib.WrapOptionalValue(bigBoxType, nil); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("closed Library.WrapOptionalValue err = %v, want ErrClosed", err)
		}
	})
}

func TestArrayBuilderCacheAndClosed(t *testing.T) {
	libPath := buildHelperFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	b1, err := lib.ArrayBuilder("Si")
	if err != nil {
		t.Fatalf("ArrayBuilder(Si): %v", err)
	}
	b2, err := lib.ArrayBuilder("Si")
	if err != nil {
		t.Fatalf("second ArrayBuilder(Si): %v", err)
	}
	if b1 != b2 {
		t.Fatalf("ArrayBuilder(Si) returned distinct pointers %p vs %p; want cached builder", b1, b2)
	}

	arr, err := b1.Build(3, func(elems unsafe.Pointer) {
		s := unsafe.Slice((*int64)(elems), 3)
		s[0], s[1], s[2] = 10, 20, 30
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := arr.Len(); got != 3 {
		t.Fatalf("arr.Len() = %d, want 3", got)
	}
	if err := arr.Close(); err != nil {
		t.Fatalf("arr.Close: %v", err)
	}

	// Concurrent lookups must return the exact same cached *swiftarray.Builder.
	const workers = 8
	gotBuilders := make([]*swiftarray.Builder, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			b, err := lib.ArrayBuilder("Sd")
			if err != nil {
				t.Errorf("concurrent ArrayBuilder(Sd): %v", err)
				return
			}
			gotBuilders[idx] = b
		}(i)
	}
	wg.Wait()
	for i := 1; i < workers; i++ {
		if gotBuilders[i] == nil || gotBuilders[i] != gotBuilders[0] {
			t.Fatalf("concurrent ArrayBuilder(Sd)[%d] = %p, want %p", i, gotBuilders[i], gotBuilders[0])
		}
	}

	if _, err := lib.ArrayBuilder(""); err == nil {
		t.Fatal("ArrayBuilder(\"\") = nil error, want error")
	}

	if err := lib.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := lib.ArrayBuilder("Si"); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("closed Library.ArrayBuilder err = %v, want ErrClosed", err)
	}
	var nilLib *swiftgo.Library
	if _, err := nilLib.ArrayBuilder("Si"); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("nil Library.ArrayBuilder err = %v, want ErrClosed", err)
	}
}

func TestEnumCaseTagCacheAndClosed(t *testing.T) {
	libPath := buildHelperFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	cases := []struct {
		name string
		sym  string
		want uint32
	}{
		// Swift numbers payload cases before payload-less cases.
		{name: "payload", sym: symSampleEnumCasePayloadWC, want: 0},
		{name: "emptyA", sym: symSampleEnumCaseEmptyAWC, want: 1},
		{name: "emptyB", sym: symSampleEnumCaseEmptyBWC, want: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tag1, err := lib.EnumCaseTag(tc.sym)
			if err != nil {
				t.Fatalf("EnumCaseTag(%s): %v", tc.sym, err)
			}
			tag2, err := lib.EnumCaseTag(tc.sym)
			if err != nil {
				t.Fatalf("cached EnumCaseTag(%s): %v", tc.sym, err)
			}
			if tag1 != tc.want || tag2 != tc.want {
				t.Fatalf("EnumCaseTag(%s) = (%d, %d), want %d", tc.sym, tag1, tag2, tc.want)
			}
		})
	}

	// Verify round-trip with the enum's VWT witnesses.
	enumType, err := lib.TypeByAccessor(symSampleEnumMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor(SampleEnum): %v", err)
	}
	emptyBTag, err := lib.EnumCaseTag(symSampleEnumCaseEmptyBWC)
	if err != nil {
		t.Fatalf("EnumCaseTag(emptyB): %v", err)
	}
	mv, err := swiftruntime.NewEnumEmpty(enumType, emptyBTag)
	if err != nil {
		t.Fatalf("NewEnumEmpty: %v", err)
	}
	defer mv.Destroy()
	gotTag, err := mv.EnumTag()
	if err != nil || gotTag != emptyBTag {
		t.Fatalf("EnumTag() = (%d, %v), want (%d, nil)", gotTag, err, emptyBTag)
	}

	// Concurrent cached lookups must be race-free.
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tag, err := lib.EnumCaseTag(symSampleEnumCaseEmptyAWC)
			if err != nil || tag != 1 {
				t.Errorf("concurrent EnumCaseTag(emptyA) = (%d, %v), want (1, nil)", tag, err)
			}
		}()
	}
	wg.Wait()

	if _, err := lib.EnumCaseTag(""); err == nil {
		t.Fatal("EnumCaseTag(\"\") = nil error, want error")
	}
	if _, err := lib.EnumCaseTag("$s10helpertest10SampleEnumO7missingWC"); err == nil {
		t.Fatal("EnumCaseTag(missing) = nil error, want error")
	}

	if err := lib.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := lib.EnumCaseTag(symSampleEnumCaseEmptyAWC); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("closed Library.EnumCaseTag err = %v, want ErrClosed", err)
	}
	var nilLib *swiftgo.Library
	if _, err := nilLib.EnumCaseTag(symSampleEnumCaseEmptyAWC); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("nil Library.EnumCaseTag err = %v, want ErrClosed", err)
	}
}

func TestWrapOptionalValueRejectsTypeMismatch(t *testing.T) {
	lib, err := swiftgo.Open(buildHelperFixture(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	rt, err := lib.Runtime()
	if err != nil {
		t.Fatal(err)
	}
	intT, err := lib.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	strT, err := lib.TypeByMangledName("SS")
	if err != nil {
		t.Fatal(err)
	}
	tup2T, err := rt.TupleType(intT, intT)
	if err != nil {
		t.Fatal(err)
	}

	// Tuple(Int, Int) wrapped as Optional<String> must return a type-mismatch
	// error rather than running String's copy witness over non-String bytes.
	vTup, err := lib.NewValue(tup2T, func(dst unsafe.Pointer) error {
		w := (*[2]uintptr)(dst)
		w[0] = 0x20
		w[1] = 0x40
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer vTup.Close()

	if optMV, err := lib.WrapOptionalValue(strT, vTup); err == nil {
		_ = optMV.Destroy()
		t.Fatal("WrapOptionalValue(String, Tuple(Int,Int)) succeeded, want type mismatch error")
	}

	// Int wrapped as Optional<Tuple(Int, Int)> must also be rejected.
	vInt, err := lib.NewValue(intT, func(dst unsafe.Pointer) error {
		*(*int64)(dst) = 7
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer vInt.Close()

	if optMV, err := lib.WrapOptionalValue(tup2T, vInt); err == nil {
		_ = optMV.Destroy()
		t.Fatal("WrapOptionalValue(Tuple(Int,Int), Int) succeeded, want type mismatch error")
	}

	// Symbol-form element names must work consistently with TypeByMangledName.
	ab, err := lib.ArrayBuilder("$sSiN")
	if err != nil {
		t.Fatalf("Library.ArrayBuilder(\"$sSiN\"): %v", err)
	}
	if ab.Stride() != 8 {
		t.Fatalf("ArrayBuilder(\"$sSiN\").Stride() = %d, want 8", ab.Stride())
	}
}
