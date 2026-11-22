//go:build darwin && arm64

package swiftgo_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	stringerModule = "stringertest"

	symSmallDescMeta   = "$s12stringertest9SmallDescVMa"
	symSmallDescInit   = "$s12stringertest9SmallDescVyACSicfC"
	symLargeDescMeta   = "$s12stringertest9LargeDescVMa"
	symLargeDescInit   = "$s12stringertest9LargeDescVyACSicfC"
	symDebugOnlyMeta   = "$s12stringertest9DebugOnlyVMa"
	symDebugOnlyInit   = "$s12stringertest9DebugOnlyVyACSicfC"
	symEmptyDescMeta   = "$s12stringertest9EmptyDescVMa"
	symEmptyDescInit   = "$s12stringertest9EmptyDescVyACSicfC"
	symPlainStructMeta = "$s12stringertest11PlainStructVMa"
	symPlainStructInit = "$s12stringertest11PlainStructVyACSicfC"
	symDescClassMeta   = "$s12stringertest9DescClassCMa"
	symDescClassInit   = "$s12stringertest9DescClassCyACSicfC"

	symThrowStructErr = "$s12stringertest14throwStructErryS2iKF"
	symThrowEnumErr   = "$s12stringertest12throwEnumErryS2iKF"
	symThrowNSErr     = "$s12stringertest10throwNSErryS2iKF"

	stringerSource = `
import Foundation

public struct SmallDesc: CustomStringConvertible {
    public let id: Int
    public init(_ id: Int) { self.id = id }
    public var description: String { "small:\(id)" }
}

public struct LargeDesc: CustomStringConvertible, CustomDebugStringConvertible {
    public let id: Int
    public init(_ id: Int) { self.id = id }
    public var description: String {
        "large-description-payload-exceeding-fifteen-bytes-\(id)-日本語"
    }
    public var debugDescription: String {
        "LargeDesc(debug-payload-exceeding-fifteen-bytes:\(id))"
    }
}

public struct DebugOnly: CustomDebugStringConvertible {
    public let id: Int
    public init(_ id: Int) { self.id = id }
    public var debugDescription: String {
        "DebugOnly(id=\(id), extra-bytes-for-heap-storage)"
    }
}

public struct EmptyDesc: CustomStringConvertible {
    public let id: Int
    public init(_ id: Int) { self.id = id }
    public var description: String { "" }
}

public struct PlainStruct {
    public let id: Int
    public init(_ id: Int) { self.id = id }
}

public final class DescClass: CustomStringConvertible {
    public let id: Int
    public init(_ id: Int) { self.id = id }
    public var description: String {
        "DescClass-instance-description-number-\(id)"
    }
}

public struct StructErr: Error, LocalizedError {
    public let code: Int
    public init(_ code: Int) { self.code = code }
    public var errorDescription: String? {
        "struct error payload \(code) with extra length"
    }
}

public enum EnumErr: Error {
    case badInput(Int)
    case overflow
}

public func throwStructErr(_ code: Int) throws -> Int {
    throw StructErr(code)
}

public func throwEnumErr(_ code: Int) throws -> Int {
    if code < 0 {
        throw EnumErr.badInput(code)
    }
    throw EnumErr.overflow
}

public func throwNSErr(_ code: Int) throws -> Int {
    let inner = NSError(
        domain: "com.swiftgo.test.inner",
        code: -42,
        userInfo: [NSLocalizedDescriptionKey: "inner root cause failure"]
    )
    throw NSError(
        domain: "com.swiftgo.test.outer",
        code: code,
        userInfo: [
            NSLocalizedDescriptionKey: "outer failure with code \(code)",
            NSUnderlyingErrorKey: inner,
        ]
    )
}
`
)

var (
	stringerFixtureOnce sync.Once
	stringerFixturePath string
	stringerFixtureErr  error
)

func buildStringerFixture(t *testing.T) string {
	t.Helper()
	stringerFixtureOnce.Do(func() {
		dir, err := os.MkdirTemp("", "swiftgo-stringer-src-")
		if err != nil {
			stringerFixtureErr = err
			return
		}
		defer os.RemoveAll(dir)
		src := filepath.Join(dir, stringerModule+".swift")
		if err := os.WriteFile(src, []byte(stringerSource), 0o600); err != nil {
			stringerFixtureErr = err
			return
		}
		outDir, err := fixture.BuildAs(stringerModule, src)
		if err != nil {
			stringerFixtureErr = err
			return
		}
		stringerFixturePath = filepath.Join(outDir, "lib"+stringerModule+".dylib")
	})
	if stringerFixtureErr != nil {
		fixture.SkipOrFail(t, "build stringer fixture: %v", stringerFixtureErr)
	}
	return stringerFixturePath
}

func makeIndirectIntStruct(t *testing.T, lib *swiftgo.Library, metaSym, initSym string, id int64) *swiftgo.Value {
	t.Helper()
	typ, err := lib.TypeByAccessor(metaSym)
	if err != nil {
		t.Fatalf("TypeByAccessor(%s): %v", metaSym, err)
	}
	bp, err := lib.Bind(swiftcall.Plan{
		Symbol:         initSym,
		IndirectResult: true,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
	})
	if err != nil {
		t.Fatalf("Bind(%s): %v", initSym, err)
	}
	v, err := lib.NewValue(typ, func(dst unsafe.Pointer) error {
		_, err := bp.Execute(0, uintptr(dst), []swiftcall.Arg{swiftcall.Int(uintptr(id))})
		return err
	})
	if err != nil {
		t.Fatalf("NewValue(%s): %v", metaSym, err)
	}
	return v
}

func makeDescClass(t *testing.T, lib *swiftgo.Library, id int64) *swiftgo.Value {
	t.Helper()
	typ, err := lib.TypeByAccessor(symDescClassMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor(DescClass): %v", err)
	}
	bp, err := lib.Bind(swiftcall.Plan{
		Symbol: symDescClassInit,
		Self:   swiftcall.SelfMetatype,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	})
	if err != nil {
		t.Fatalf("Bind(DescClass.init): %v", err)
	}
	v, err := lib.NewValue(typ, func(dst unsafe.Pointer) error {
		res, err := bp.Execute(typ.Pointer(), 0, []swiftcall.Arg{swiftcall.Int(uintptr(id))})
		if err != nil {
			return err
		}
		*(*uintptr)(dst) = res.R1
		return nil
	})
	if err != nil {
		t.Fatalf("NewValue(DescClass): %v", err)
	}
	return v
}

func TestValueStringerAndDescriptions(t *testing.T) {
	lib, err := swiftgo.Open(buildStringerFixture(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	t.Run("SmallCustomStringConvertible", func(t *testing.T) {
		v := makeIndirectIntStruct(t, lib, symSmallDescMeta, symSmallDescInit, 7)
		defer v.Close()

		got, err := v.Description()
		if err != nil || got != "small:7" {
			t.Fatalf("Description() = (%q, %v), want (%q, nil)", got, err, "small:7")
		}
		if _, err := v.DebugDescription(); !errors.Is(err, swiftgo.ErrNotStringConvertible) {
			t.Fatalf("DebugDescription() err = %v, want ErrNotStringConvertible", err)
		}
		if got := fmt.Sprint(v); got != "small:7" {
			t.Fatalf("fmt.Sprint(v) = %q, want %q", got, "small:7")
		}
	})

	t.Run("LargeAndBothProtocols", func(t *testing.T) {
		v := makeIndirectIntStruct(t, lib, symLargeDescMeta, symLargeDescInit, 42)
		defer v.Close()

		wantDesc := "large-description-payload-exceeding-fifteen-bytes-42-日本語"
		wantDebug := "LargeDesc(debug-payload-exceeding-fifteen-bytes:42)"

		got, err := v.Description()
		if err != nil || got != wantDesc {
			t.Fatalf("Description() = (%q, %v), want (%q, nil)", got, err, wantDesc)
		}
		gotDebug, err := v.DebugDescription()
		if err != nil || gotDebug != wantDebug {
			t.Fatalf("DebugDescription() = (%q, %v), want (%q, nil)", gotDebug, err, wantDebug)
		}
		if got := fmt.Sprint(v); got != wantDesc {
			t.Fatalf("fmt.Sprint(v) = %q, want %q", got, wantDesc)
		}
	})

	t.Run("DebugOnlyFallback", func(t *testing.T) {
		v := makeIndirectIntStruct(t, lib, symDebugOnlyMeta, symDebugOnlyInit, 99)
		defer v.Close()

		if _, err := v.Description(); !errors.Is(err, swiftgo.ErrNotStringConvertible) {
			t.Fatalf("Description() err = %v, want ErrNotStringConvertible", err)
		}
		wantDebug := "DebugOnly(id=99, extra-bytes-for-heap-storage)"
		gotDebug, err := v.DebugDescription()
		if err != nil || gotDebug != wantDebug {
			t.Fatalf("DebugDescription() = (%q, %v), want (%q, nil)", gotDebug, err, wantDebug)
		}
		if got := fmt.Sprint(v); got != wantDebug {
			t.Fatalf("fmt.Sprint(v) = %q, want %q", got, wantDebug)
		}
	})

	t.Run("EmptyDescriptionIsNotFallback", func(t *testing.T) {
		v := makeIndirectIntStruct(t, lib, symEmptyDescMeta, symEmptyDescInit, 1)
		defer v.Close()

		got, err := v.Description()
		if err != nil || got != "" {
			t.Fatalf("Description() = (%q, %v), want (\"\", nil)", got, err)
		}
		if got := fmt.Sprint(v); got != "" {
			t.Fatalf("fmt.Sprint(v) = %q, want \"\"", got)
		}
	})

	t.Run("NonConformingStruct", func(t *testing.T) {
		v := makeIndirectIntStruct(t, lib, symPlainStructMeta, symPlainStructInit, 13)
		defer v.Close()

		if _, err := v.Description(); !errors.Is(err, swiftgo.ErrNotStringConvertible) {
			t.Fatalf("Description() err = %v, want ErrNotStringConvertible", err)
		}
		if _, err := v.DebugDescription(); !errors.Is(err, swiftgo.ErrNotStringConvertible) {
			t.Fatalf("DebugDescription() err = %v, want ErrNotStringConvertible", err)
		}
		want := "<swiftgo.Value: stringertest.PlainStruct>"
		if got := fmt.Sprint(v); got != want {
			t.Fatalf("fmt.Sprint(v) = %q, want %q", got, want)
		}
	})

	t.Run("ClassConformer", func(t *testing.T) {
		v := makeDescClass(t, lib, 55)
		defer v.Close()

		want := "DescClass-instance-description-number-55"
		got, err := v.Description()
		if err != nil || got != want {
			t.Fatalf("Description() = (%q, %v), want (%q, nil)", got, err, want)
		}
		if got := fmt.Sprint(v); got != want {
			t.Fatalf("fmt.Sprint(v) = %q, want %q", got, want)
		}
	})

	t.Run("NilZeroAndClosedValues", func(t *testing.T) {
		var nilVal *swiftgo.Value
		if _, err := nilVal.Description(); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("nil.Description() err = %v, want ErrClosed", err)
		}
		if _, err := nilVal.DebugDescription(); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("nil.DebugDescription() err = %v, want ErrClosed", err)
		}
		if got := nilVal.String(); got != "<swiftgo.Value: nil>" {
			t.Errorf("nil.String() = %q, want %q", got, "<swiftgo.Value: nil>")
		}

		var zeroVal swiftgo.Value
		if _, err := zeroVal.Description(); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("zero.Description() err = %v, want ErrClosed", err)
		}
		if got := (&zeroVal).String(); got != "<swiftgo.Value: closed>" {
			t.Errorf("zero.String() = %q, want %q", got, "<swiftgo.Value: closed>")
		}

		v := makeIndirectIntStruct(t, lib, symSmallDescMeta, symSmallDescInit, 3)
		if err := v.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if _, err := v.Description(); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("closed.Description() err = %v, want ErrClosed", err)
		}
		if _, err := v.DebugDescription(); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("closed.DebugDescription() err = %v, want ErrClosed", err)
		}
		if got := fmt.Sprint(v); got != "<swiftgo.Value: closed>" {
			t.Errorf("closed fmt.Sprint(v) = %q, want %q", got, "<swiftgo.Value: closed>")
		}
	})

	t.Run("ClosedLibrary", func(t *testing.T) {
		lib2, err := swiftgo.Open(buildStringerFixture(t))
		if err != nil {
			t.Fatalf("Open lib2: %v", err)
		}
		v := makeIndirectIntStruct(t, lib2, symSmallDescMeta, symSmallDescInit, 8)
		defer v.Close()
		if err := lib2.Close(); err != nil {
			t.Fatalf("lib2.Close: %v", err)
		}
		if _, err := v.Description(); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("Description after lib.Close err = %v, want ErrClosed", err)
		}
		if got := fmt.Sprint(v); got != "<swiftgo.Value: closed>" {
			t.Errorf("String after lib.Close = %q, want %q", got, "<swiftgo.Value: closed>")
		}
	})

	t.Run("ConcurrentStringAndDescription", func(t *testing.T) {
		v := makeIndirectIntStruct(t, lib, symLargeDescMeta, symLargeDescInit, 123)
		defer v.Close()

		wantDesc := "large-description-payload-exceeding-fifteen-bytes-123-日本語"
		wantDebug := "LargeDesc(debug-payload-exceeding-fifteen-bytes:123)"
		var wg sync.WaitGroup
		for g := 0; g < 8; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 20; i++ {
					if got := v.String(); got != wantDesc {
						t.Errorf("String() = %q, want %q", got, wantDesc)
					}
					if got, err := v.DebugDescription(); err != nil || got != wantDebug {
						t.Errorf("DebugDescription() = (%q, %v), want (%q, nil)", got, err, wantDebug)
					}
				}
			}()
		}
		wg.Wait()
	})
}

func TestBoundPlanStructuredSwiftErrors(t *testing.T) {
	lib, err := swiftgo.Open(buildStringerFixture(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	bindThrow := func(sym string) *swiftgo.BoundPlan {
		t.Helper()
		bp, err := lib.Bind(swiftcall.Plan{
			Symbol: sym,
			Throws: true,
			Args: []swiftcall.ArgSpec{
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			},
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		})
		if err != nil {
			t.Fatalf("Bind(%s): %v", sym, err)
		}
		return bp
	}

	t.Run("StructLocalizedError", func(t *testing.T) {
		bp := bindThrow(symThrowStructErr)
		_, err := bp.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(17)})
		var se *swiftruntime.SwiftError
		if !errors.As(err, &se) {
			t.Fatalf("Execute err = %v, want *swiftruntime.SwiftError", err)
		}
		if se.TypeName != "stringertest.StructErr" {
			t.Errorf("TypeName = %q, want %q", se.TypeName, "stringertest.StructErr")
		}
		if !strings.Contains(se.Domain, "StructErr") {
			t.Errorf("Domain = %q, want it to contain StructErr", se.Domain)
		}
		if se.Description != "struct error payload 17 with extra length" {
			t.Errorf("Description = %q, want %q", se.Description, "struct error payload 17 with extra length")
		}
		if se.Unwrap() != nil {
			t.Errorf("Unwrap() = %v, want nil", se.Unwrap())
		}
	})

	t.Run("EnumError", func(t *testing.T) {
		bp := bindThrow(symThrowEnumErr)
		neg := int64(-9)
		_, err := bp.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(neg))})
		var se *swiftruntime.SwiftError
		if !errors.As(err, &se) {
			t.Fatalf("Execute err = %v, want *swiftruntime.SwiftError", err)
		}
		if se.TypeName != "stringertest.EnumErr" {
			t.Errorf("TypeName = %q, want %q", se.TypeName, "stringertest.EnumErr")
		}
		if !strings.Contains(se.Domain, "EnumErr") {
			t.Errorf("Domain = %q, want it to contain EnumErr", se.Domain)
		}
		if se.Description == "" {
			t.Error("Description is empty")
		}
	})

	t.Run("NSErrorWithUnderlyingChain", func(t *testing.T) {
		bp := bindThrow(symThrowNSErr)
		code := int64(-1009)
		_, err := bp.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(code))})
		var se *swiftruntime.SwiftError
		if !errors.As(err, &se) {
			t.Fatalf("Execute err = %v, want *swiftruntime.SwiftError", err)
		}
		if !strings.Contains(se.TypeName, "NSError") {
			t.Errorf("TypeName = %q, want it to mention NSError", se.TypeName)
		}
		if se.Domain != "com.swiftgo.test.outer" {
			t.Errorf("Domain = %q, want %q", se.Domain, "com.swiftgo.test.outer")
		}
		if se.Code != -1009 {
			t.Errorf("Code = %d, want -1009", se.Code)
		}
		if se.Description != "outer failure with code -1009" {
			t.Errorf("Description = %q, want %q", se.Description, "outer failure with code -1009")
		}

		underlying := errors.Unwrap(se)
		if underlying == nil {
			t.Fatal("errors.Unwrap(se) = nil, want underlying *swiftruntime.SwiftError")
		}
		var inner *swiftruntime.SwiftError
		if !errors.As(underlying, &inner) {
			t.Fatalf("underlying err = %T, want *swiftruntime.SwiftError", underlying)
		}
		if inner.Domain != "com.swiftgo.test.inner" {
			t.Errorf("inner.Domain = %q, want %q", inner.Domain, "com.swiftgo.test.inner")
		}
		if inner.Code != -42 {
			t.Errorf("inner.Code = %d, want -42", inner.Code)
		}
		if inner.Description != "inner root cause failure" {
			t.Errorf("inner.Description = %q, want %q", inner.Description, "inner root cause failure")
		}
		if inner.Unwrap() != nil {
			t.Errorf("inner.Unwrap() = %v, want nil", inner.Unwrap())
		}
	})
}

func TestStringerAndErrorBalance(t *testing.T) {
	lib, err := swiftgo.Open(buildStringerFixture(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	t.Run("DescriptionLargeStringBalance", func(t *testing.T) {
		v := makeIndirectIntStruct(t, lib, symLargeDescMeta, symLargeDescInit, 7)
		defer v.Close()

		// Deliberately leaking control allocates heap-backed Swift Strings via
		// swift_allocObject-backed LargeDesc instances that are discarded.
		typ, err := lib.TypeByAccessor(symDescClassMeta)
		if err != nil {
			t.Fatalf("TypeByAccessor: %v", err)
		}
		bpClass, err := lib.Bind(swiftcall.Plan{
			Symbol: symDescClassInit,
			Self:   swiftcall.SelfMetatype,
			Args: []swiftcall.ArgSpec{
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			},
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		})
		if err != nil {
			t.Fatalf("Bind: %v", err)
		}

		fixture.Balance(t, 400,
			func(n int) {
				for i := 0; i < n; i++ {
					s, err := v.Description()
					if err != nil || s == "" {
						t.Fatalf("Description: (%q, %v)", s, err)
					}
					d, err := v.DebugDescription()
					if err != nil || d == "" {
						t.Fatalf("DebugDescription: (%q, %v)", d, err)
					}
				}
			},
			func(n int) {
				for i := 0; i < n; i++ {
					if _, err := bpClass.Execute(typ.Pointer(), 0, []swiftcall.Arg{swiftcall.Int(uintptr(i))}); err != nil {
						t.Fatalf("leak control: %v", err)
					}
				}
			},
		)
	})

	t.Run("ThrowingBoundPlanNSErrorBalance", func(t *testing.T) {
		bp := func() *swiftgo.BoundPlan {
			bp, err := lib.Bind(swiftcall.Plan{
				Symbol: symThrowNSErr,
				Throws: true,
				Args: []swiftcall.ArgSpec{
					{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
				},
				Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
			})
			if err != nil {
				t.Fatalf("Bind: %v", err)
			}
			return bp
		}()

		rawSym, err := lib.Resolve(symThrowNSErr)
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}

		fixture.Balance(t, 400,
			func(n int) {
				for i := 0; i < n; i++ {
					_, err := bp.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(i))})
					var se *swiftruntime.SwiftError
					if !errors.As(err, &se) || se.Domain != "com.swiftgo.test.outer" {
						t.Fatalf("Execute: %v", err)
					}
				}
			},
			func(n int) {
				for i := 0; i < n; i++ {
					args := [7]uintptr{uintptr(i)}
					_, _, _, errBox, err := swiftcall.Call(rawSym, 0, &args, 1)
					if err != nil || errBox == 0 {
						t.Fatalf("leak control: err=%v errBox=%#x", err, errBox)
					}
					// Deliberately do not release errBox.
				}
			},
		)
	})
}

func TestValueDescriptionClosedCustomRuntime(t *testing.T) {
	customRT, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	lib, err := swiftgo.Open(buildStringerFixture(t), swiftgo.WithRuntime(customRT))
	if err != nil {
		customRT.Close()
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	intT, err := customRT.TypeByMangledName("Si")
	if err != nil {
		customRT.Close()
		t.Fatal(err)
	}
	v, err := lib.NewValue(intT, func(dst unsafe.Pointer) error {
		*(*int64)(dst) = 42
		return nil
	})
	if err != nil {
		customRT.Close()
		t.Fatal(err)
	}
	defer v.Close()

	if got, err := v.Description(); err != nil || got != "42" {
		customRT.Close()
		t.Fatalf("open Description = (%q, %v), want (\"42\", nil)", got, err)
	}

	customRT.Close()

	if _, err := v.Description(); err == nil || errors.Is(err, swiftgo.ErrNotStringConvertible) || !errors.Is(err, swiftgo.ErrClosed) || !errors.Is(err, swiftruntime.ErrClosed) {
		t.Fatalf("Description after customRT.Close err = %v, want ErrClosed + swiftruntime.ErrClosed (not ErrNotStringConvertible)", err)
	}
	if _, err := v.DebugDescription(); err == nil || errors.Is(err, swiftgo.ErrNotStringConvertible) || !errors.Is(err, swiftgo.ErrClosed) || !errors.Is(err, swiftruntime.ErrClosed) {
		t.Fatalf("DebugDescription after customRT.Close err = %v, want ErrClosed + swiftruntime.ErrClosed (not ErrNotStringConvertible)", err)
	}
	if got := v.String(); got != "<swiftgo.Value: closed>" {
		t.Fatalf("String after customRT.Close = %q, want %q", got, "<swiftgo.Value: closed>")
	}
}
