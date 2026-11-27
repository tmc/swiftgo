//go:build darwin && arm64

package swiftbind_test

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftbind"
)

const nominalFixtureSource = `
public class DynCounter {
	public var value: Int
	public init(value: Int) { self.value = value }
	public func add(_ delta: Int) -> Int {
		value += delta
		return value
	}
}

public struct BigRecord {
	public var a: Int
	public var b: Int
	public var c: Int
	public var d: Int
	public var e: Int
	public init(a: Int, b: Int, c: Int, d: Int, e: Int) {
		self.a = a; self.b = b; self.c = c; self.d = d; self.e = e
	}
}

public struct SmallPoint {
	public var x: Int
	public var y: Int
	public init(x: Int, y: Int) { self.x = x; self.y = y }
}

public func makeCounter(_ initial: Int) -> DynCounter {
	return DynCounter(value: initial)
}

public func readCounter(_ c: DynCounter) -> Int {
	return c.value
}

public func makeBigRecord(_ base: Int) -> BigRecord {
	return BigRecord(a: base, b: base + 1, c: base + 2, d: base + 3, e: base + 4)
}

public func sumBigRecord(_ r: BigRecord) -> Int {
	return r.a + r.b + r.c + r.d + r.e
}

public func makeSmallPoint(_ x: Int, _ y: Int) -> SmallPoint {
	return SmallPoint(x: x, y: y)
}
`

var (
	nomFixOnce sync.Once
	nomFixLib  string
	nomFixErr  error
)

func openNominalBinder(t *testing.T) (*swiftgo.Library, *swiftbind.Binder) {
	t.Helper()
	nomFixOnce.Do(func() {
		srcDir, err := os.MkdirTemp("", "swiftbind-nominal-src-*")
		if err != nil {
			nomFixErr = err
			return
		}
		defer os.RemoveAll(srcDir)
		srcPath := filepath.Join(srcDir, "dynnom.swift")
		if err := os.WriteFile(srcPath, []byte(nominalFixtureSource), 0o600); err != nil {
			nomFixErr = err
			return
		}
		dir, err := fixture.BuildAs("dynnom", srcPath, "-enable-library-evolution")
		if err != nil {
			nomFixErr = err
			return
		}
		nomFixLib = filepath.Join(dir, "libdynnom.dylib")
	})
	if nomFixErr != nil {
		fixture.SkipOrFail(t, "nominal fixture unavailable: %v", nomFixErr)
	}
	lib, err := swiftgo.Open(nomFixLib)
	if err != nil {
		t.Fatalf("swiftgo.Open: %v", err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	b, err := swiftbind.New(lib)
	if err != nil {
		t.Fatalf("swiftbind.New: %v", err)
	}
	return lib, b
}

func TestDynamicClassAndLargeIndirectNominals(t *testing.T) {
	_, b := openNominalBinder(t)

	// 1. Swift class: free constructor/reader + Method (Tj dispatch thunk) + Get.
	makeCounter, err := swiftbind.Func[func(int) *swiftgo.Value](b, "dynnom.makeCounter(_:)")
	if err != nil {
		t.Fatalf("Func makeCounter: %v", err)
	}
	readCounter, err := swiftbind.Func[func(*swiftgo.Value) int](b, "dynnom.readCounter(_:)")
	if err != nil {
		t.Fatalf("Func readCounter: %v", err)
	}
	addMethod, err := swiftbind.Method[func(*swiftgo.Value, int) int](b, "dynnom.DynCounter", "add(_:)")
	if err != nil {
		t.Fatalf("Method DynCounter.add: %v", err)
	}

	c := makeCounter(10)
	defer c.Close()

	if got := readCounter(c); got != 10 {
		t.Fatalf("readCounter(c) = %d, want 10", got)
	}
	if got := addMethod(c, 32); got != 42 {
		t.Fatalf("c.add(32) = %d, want 42", got)
	}
	gotProp, err := swiftbind.Get[int](b, c, "value")
	if err != nil {
		t.Fatalf("Get(c, value): %v", err)
	}
	if gotProp != 42 {
		t.Fatalf("Get(c, value) = %d, want 42", gotProp)
	}

	// 2. Large (>32-byte) struct: provably indirect (x8 return, pointer arg).
	makeBig, err := swiftbind.Func[func(int) *swiftgo.Value](b, "dynnom.makeBigRecord(_:)")
	if err != nil {
		t.Fatalf("Func makeBigRecord: %v", err)
	}
	sumBig, err := swiftbind.Func[func(*swiftgo.Value) int](b, "dynnom.sumBigRecord(_:)")
	if err != nil {
		t.Fatalf("Func sumBigRecord: %v", err)
	}
	rec := makeBig(10)
	defer rec.Close()
	if got := sumBig(rec); got != 60 {
		t.Fatalf("sumBigRecord(10..14) = %d, want 60", got)
	}

	// 3. Small (<=32-byte) struct MUST fail closed with ErrUnsupportedSignature.
	if _, err := swiftbind.Func[func(int, int) *swiftgo.Value](b, "dynnom.makeSmallPoint(_:_:)"); !errors.Is(err, swiftbind.ErrUnsupportedSignature) {
		t.Fatalf("makeSmallPoint err = %v, want ErrUnsupportedSignature", err)
	}

	// 4. Runtime type checks reject wrong-typed *swiftgo.Value arguments and receivers.
	assertPanicsError := func(t *testing.T, label string, fn func()) {
		t.Helper()
		defer func() {
			r := recover()
			if r == nil {
				t.Fatalf("%s: expected panic on type mismatch, got none", label)
			}
			if _, ok := r.(error); !ok {
				t.Fatalf("%s: panic = %v (%T), want error", label, r, r)
			}
		}()
		fn()
	}
	t.Run("wrong_class_arg", func(t *testing.T) {
		assertPanicsError(t, "readCounter(BigRecord)", func() { _ = readCounter(rec) })
	})
	t.Run("wrong_indirect_arg", func(t *testing.T) {
		assertPanicsError(t, "sumBigRecord(DynCounter)", func() { _ = sumBig(c) })
	})
	t.Run("wrong_class_receiver", func(t *testing.T) {
		assertPanicsError(t, "DynCounter.add(BigRecord)", func() { _ = addMethod(rec, 1) })
	})
}
