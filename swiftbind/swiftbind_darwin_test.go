//go:build darwin && arm64

package swiftbind_test

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftbind"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	bindFixtureModule = "bindfixture"
	bindFixtureSource = `
public enum BindError: Error {
	case divideByZero
	case badID(Int)
	case cancelled
}

public protocol Drawable {
	func area() -> Int
}

public struct Point: Drawable {
	public var x: Int
	public var y: Int
	public init(x: Int, y: Int) {
		self.x = x
		self.y = y
	}
	public func area() -> Int {
		return x * y
	}
}

public struct NonDrawable {
	public var value: Int
}

public func noop() {}
public func answer() -> Int { return 42 }
public func answer64() -> Int64 { return 64 }
public func negate(_ x: Int) -> Int { return -x }
public func negate64(_ x: Int64) -> Int64 { return -x }

// Overloaded functions disambiguated by Go func type.
public func add(_ a: Int, _ b: Int) -> Int { return a + b }
public func add(_ a: Double, _ b: Double) -> Double { return a + b }
public func add64(_ a: Int64, _ b: Int64) -> Int64 { return a + b }
public func square(_ x: Double) -> Double { return x * x }

// All integer widths, Bool, Float, Double, and raw pointers.
public func echoInt8(_ v: Int8) -> Int8 { return v }
public func echoInt16(_ v: Int16) -> Int16 { return v }
public func echoInt32(_ v: Int32) -> Int32 { return v }
public func echoInt64(_ v: Int64) -> Int64 { return v }
public func echoUInt(_ v: UInt) -> UInt { return v }
public func echoUInt8(_ v: UInt8) -> UInt8 { return v }
public func echoUInt16(_ v: UInt16) -> UInt16 { return v }
public func echoUInt32(_ v: UInt32) -> UInt32 { return v }
public func echoUInt64(_ v: UInt64) -> UInt64 { return v }
public func invertBool(_ v: Bool) -> Bool { return !v }
public func addFloat(_ a: Float, _ b: Float) -> Float { return a + b }
public func readInt64Ptr(_ p: UnsafeRawPointer) -> Int64 {
	return p.load(as: Int64.self)
}
public func echoOptPtr(_ p: UnsafeRawPointer?) -> UnsafeRawPointer? {
	return p
}

// Stack-spilled arguments (>8 GP and >8 FP registers).
public func sum10Int(
	_ a0: Int, _ a1: Int, _ a2: Int, _ a3: Int, _ a4: Int,
	_ a5: Int, _ a6: Int, _ a7: Int, _ a8: Int, _ a9: Int
) -> Int {
	return a0 + a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8 + a9
}

public func sum10Double(
	_ a0: Double, _ a1: Double, _ a2: Double, _ a3: Double, _ a4: Double,
	_ a5: Double, _ a6: Double, _ a7: Double, _ a8: Double, _ a9: Double
) -> Double {
	return a0 + a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8 + a9
}

// Throwing functions.
public func divide(_ a: Int, by b: Int) throws -> Int {
	if b == 0 {
		throw BindError.divideByZero
	}
	return a / b
}

public func checkPositive(_ x: Int64) throws -> Int64 {
	if x < 0 {
		throw BindError.badID(Int(x))
	}
	return x * 2
}

public func failVoid(_ fail: Bool) throws {
	if fail {
		throw BindError.divideByZero
	}
}

// Async & async throws functions.
public func fetch(id: Int) async -> Int {
	await Task.yield()
	return id * 10 + 1
}

public func fetchFloat(_ a: Float, _ b: Float) async -> Float {
	await Task.yield()
	return a + b
}

public func fetchChecked(id: Int) async throws -> Int {
	await Task.yield()
	if Task.isCancelled {
		throw BindError.cancelled
	}
	if id < 0 {
		throw BindError.badID(id)
	}
	return id * 100
}

public func waitForCancel() async throws -> Int {
	for _ in 0..<200 {
		if Task.isCancelled {
			throw BindError.cancelled
		}
		try await Task.sleep(nanoseconds: 5_000_000)
	}
	return 1
}

public func pingAsync(_ x: Int) async {
	_ = x
	await Task.yield()
}

// Functions intentionally outside swiftbind's sound subset.
public func sumPoint(_ p: Point) -> Int { return p.x + p.y }
public func greet(_ s: String) -> Int { return s.count }
public func bump(_ x: inout Int) { x += 1 }
public func identity<T>(_ x: T) -> T { return x }
`
)

var (
	bindFixtureOnce sync.Once
	bindFixturePath string
	bindFixtureErr  error
)

func buildBindFixture(t *testing.T) string {
	t.Helper()
	bindFixtureOnce.Do(func() {
		dir, err := os.MkdirTemp("", "swiftgo-bindfixture-src-")
		if err != nil {
			bindFixtureErr = err
			return
		}
		defer os.RemoveAll(dir)
		src := filepath.Join(dir, bindFixtureModule+".swift")
		if err := os.WriteFile(src, []byte(bindFixtureSource), 0o644); err != nil {
			bindFixtureErr = err
			return
		}
		built, err := fixture.BuildAs(bindFixtureModule, src)
		if err != nil {
			bindFixtureErr = err
			return
		}
		bindFixturePath = filepath.Join(built, "lib"+bindFixtureModule+".dylib")
	})
	if bindFixtureErr != nil {
		fixture.SkipOrFail(t, "build bind fixture: %v", bindFixtureErr)
	}
	return bindFixturePath
}

func openFixtureBinder(t *testing.T) (*swiftgo.Library, *swiftbind.Binder) {
	t.Helper()
	lib, err := swiftgo.Open(buildBindFixture(t))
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

func TestSymbolsAndLookup(t *testing.T) {
	_, b := openFixtureBinder(t)

	all, err := b.Symbols("")
	if err != nil {
		t.Fatalf("Symbols(\"\"): %v", err)
	}
	if len(all) == 0 {
		t.Fatal("Symbols(\"\") returned empty slice")
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].Mangled > all[i].Mangled {
			t.Fatalf("Symbols not sorted by Mangled at %d: %q > %q", i, all[i-1].Mangled, all[i].Mangled)
		}
	}

	// Mutating returned slice must not affect Binder cache.
	firstMangled := all[0].Mangled
	all[0].Mangled = "mutated"
	all2, err := b.Symbols("")
	if err != nil {
		t.Fatalf("second Symbols: %v", err)
	}
	if all2[0].Mangled != firstMangled {
		t.Fatalf("Symbols cache mutated: got %q, want %q", all2[0].Mangled, firstMangled)
	}

	// Prefix filtering.
	prefixed, err := b.Symbols(bindFixtureModule + ".add(")
	if err != nil {
		t.Fatalf("Symbols(prefix): %v", err)
	}
	if len(prefixed) < 2 {
		t.Fatalf("Symbols(prefix) returned %d symbols, want >= 2", len(prefixed))
	}

	// Qualified and unqualified Lookup.
	qual, err := b.Lookup(bindFixtureModule + ".add(_:_:)")
	if err != nil {
		t.Fatalf("Lookup qualified: %v", err)
	}
	unqual, err := b.Lookup("add(_:_:)")
	if err != nil {
		t.Fatalf("Lookup unqualified: %v", err)
	}
	if len(qual) != 2 || len(unqual) != 2 {
		t.Fatalf("Lookup add(_:_:) lens = (%d, %d), want (2, 2)", len(qual), len(unqual))
	}
	for _, s := range qual {
		if s.Kind != swiftbind.SymbolFunc {
			t.Errorf("symbol %q kind = %s, want func", s.Mangled, s.Kind)
		}
		if s.Address == 0 {
			t.Errorf("symbol %q has zero address", s.Mangled)
		}
	}

	// Missing symbol fails with ErrNotFound.
	if _, err := b.Lookup("doesNotExist()"); !errors.Is(err, swiftbind.ErrNotFound) {
		t.Fatalf("Lookup missing err = %v, want ErrNotFound", err)
	}
	if _, err := b.Lookup(""); !errors.Is(err, swiftbind.ErrNotFound) {
		t.Fatalf("Lookup empty err = %v, want ErrNotFound", err)
	}
}

func TestTypeAndProtocolResolution(t *testing.T) {
	_, b := openFixtureBinder(t)

	// Builtin standard library types.
	builtins := []string{
		"Swift.Int", "Swift.UInt",
		"Swift.Int8", "Swift.UInt8",
		"Swift.Int16", "Swift.UInt16",
		"Swift.Int32", "Swift.UInt32",
		"Swift.Int64", "Swift.UInt64",
		"Swift.Bool", "Swift.Float", "Swift.Double",
		"Swift.String", "Swift.Void", "()",
		"Swift.UnsafeRawPointer", "Swift.UnsafeMutableRawPointer", "Swift.OpaquePointer",
	}
	for _, name := range builtins {
		typ, err := b.Type(name)
		if err != nil {
			t.Errorf("Type(%q) failed: %v", name, err)
			continue
		}
		if !typ.Valid() {
			t.Errorf("Type(%q) returned invalid Type", name)
		}
	}

	// Exported nominal types (qualified and unqualified).
	pointType, err := b.Type(bindFixtureModule + ".Point")
	if err != nil {
		t.Fatalf("Type(Point): %v", err)
	}
	pointUnqual, err := b.Type("Point")
	if err != nil {
		t.Fatalf("Type(unqualified Point): %v", err)
	}
	if pointType.Pointer() != pointUnqual.Pointer() {
		t.Fatalf("qualified/unqualified Point pointers differ: %#x vs %#x", pointType.Pointer(), pointUnqual.Pointer())
	}

	nonDrawableType, err := b.Type("NonDrawable")
	if err != nil {
		t.Fatalf("Type(NonDrawable): %v", err)
	}

	// Exported protocol descriptor + WitnessTable conformance check.
	drawableProto, err := b.Protocol(bindFixtureModule + ".Drawable")
	if err != nil {
		t.Fatalf("Protocol(Drawable): %v", err)
	}
	drawableUnqual, err := b.Protocol("Drawable")
	if err != nil {
		t.Fatalf("Protocol(unqualified Drawable): %v", err)
	}
	if drawableProto.Pointer() == 0 || drawableProto.Pointer() != drawableUnqual.Pointer() {
		t.Fatalf("Protocol(Drawable) pointers = (%#x, %#x)", drawableProto.Pointer(), drawableUnqual.Pointer())
	}

	wt, err := pointType.WitnessTable(drawableProto)
	if err != nil || wt == 0 {
		t.Fatalf("Point.WitnessTable(Drawable) = (%#x, %v), want non-zero", wt, err)
	}
	if _, err := nonDrawableType.WitnessTable(drawableProto); !errors.Is(err, swiftruntime.ErrNoConformance) {
		t.Fatalf("NonDrawable.WitnessTable(Drawable) = %v, want ErrNoConformance", err)
	}

	// Missing type & protocol fail closed.
	if _, err := b.Type("NoSuchType"); !errors.Is(err, swiftbind.ErrNotFound) {
		t.Fatalf("Type(missing) = %v, want ErrNotFound", err)
	}
	if _, err := b.Protocol("NoSuchProto"); !errors.Is(err, swiftbind.ErrNotFound) {
		t.Fatalf("Protocol(missing) = %v, want ErrNotFound", err)
	}
}

func TestBindOverloadsAndFastPaths(t *testing.T) {
	lib, b := openFixtureBinder(t)

	// Disambiguate add(_:_:) by Go type.
	var addInt func(int, int) int
	if err := b.Bind("add(_:_:)", &addInt); err != nil {
		t.Fatalf("Bind add(Int, Int): %v", err)
	}
	if got := addInt(20, 22); got != 42 {
		t.Fatalf("addInt(20, 22) = %d, want 42", got)
	}

	var addDouble func(float64, float64) float64
	if err := b.Bind(bindFixtureModule+".add(_:_:)", &addDouble); err != nil {
		t.Fatalf("Bind add(Double, Double): %v", err)
	}
	if got := addDouble(1.5, 2.25); got != 3.75 {
		t.Fatalf("addDouble(1.5, 2.25) = %v, want 3.75", got)
	}

	// Package-level shorthand Bind.
	var add64 func(int64, int64) int64
	if err := swiftbind.Bind(lib, "add64(_:_:)", &add64); err != nil {
		t.Fatalf("swiftbind.Bind(add64): %v", err)
	}
	if got := add64(-100, 42); got != -58 {
		t.Fatalf("add64(-100, 42) = %d, want -58", got)
	}

	// Remaining fast paths.
	var (
		noop     func()
		answer   func() int
		answer64 func() int64
		neg      func(int) int
		neg64    func(int64) int64
		square   func(float64) float64
	)
	for name, ptr := range map[string]any{
		"noop()":      &noop,
		"answer()":    &answer,
		"answer64()":  &answer64,
		"negate(_:)":  &neg,
		"negate64(_:)": &neg64,
		"square(_:)":  &square,
	} {
		if err := b.Bind(name, ptr); err != nil {
			t.Fatalf("Bind(%q): %v", name, err)
		}
	}
	noop()
	if got := answer(); got != 42 {
		t.Fatalf("answer() = %d, want 42", got)
	}
	if got := answer64(); got != 64 {
		t.Fatalf("answer64() = %d, want 64", got)
	}
	if got := neg(17); got != -17 {
		t.Fatalf("neg(17) = %d, want -17", got)
	}
	if got := neg64(-99); got != 99 {
		t.Fatalf("neg64(-99) = %d, want 99", got)
	}
	if got := square(3.5); got != 12.25 {
		t.Fatalf("square(3.5) = %v, want 12.25", got)
	}
}

func TestBindAllScalarWidthsPointersAndStackSpill(t *testing.T) {
	_, b := openFixtureBinder(t)

	var (
		eI8   func(int8) int8
		eI16  func(int16) int16
		eI32  func(int32) int32
		eI64  func(int64) int64
		eU    func(uint) uint
		eUPtr func(uintptr) uintptr
		eU8   func(uint8) uint8
		eU16  func(uint16) uint16
		eU32  func(uint32) uint32
		eU64  func(uint64) uint64
		invB  func(bool) bool
		addF  func(float32, float32) float32
		readP func(unsafe.Pointer) int64
		optP  func(unsafe.Pointer) unsafe.Pointer
		sum10 func(int, int, int, int, int, int, int, int, int, int) int
		sumD  func(float64, float64, float64, float64, float64, float64, float64, float64, float64, float64) float64
	)

	bindings := []struct {
		name string
		ptr  any
	}{
		{"echoInt8(_:)", &eI8},
		{"echoInt16(_:)", &eI16},
		{"echoInt32(_:)", &eI32},
		{"echoInt64(_:)", &eI64},
		{"echoUInt(_:)", &eU},
		{"echoUInt(_:)", &eUPtr},
		{"echoUInt8(_:)", &eU8},
		{"echoUInt16(_:)", &eU16},
		{"echoUInt32(_:)", &eU32},
		{"echoUInt64(_:)", &eU64},
		{"invertBool(_:)", &invB},
		{"addFloat(_:_:)", &addF},
		{"readInt64Ptr(_:)", &readP},
		{"echoOptPtr(_:)", &optP},
		{"sum10Int(_:_:_:_:_:_:_:_:_:_:)", &sum10},
		{"sum10Double(_:_:_:_:_:_:_:_:_:_:)", &sumD},
	}
	for _, tc := range bindings {
		if err := b.Bind(tc.name, tc.ptr); err != nil {
			t.Fatalf("Bind(%q): %v", tc.name, err)
		}
	}

	if got := eI8(-123); got != -123 {
		t.Errorf("echoInt8 = %d, want -123", got)
	}
	if got := eI16(-32000); got != -32000 {
		t.Errorf("echoInt16 = %d, want -32000", got)
	}
	if got := eI32(-1_000_000_000); got != -1_000_000_000 {
		t.Errorf("echoInt32 = %d, want -1000000000", got)
	}
	if got := eI64(math.MinInt64 + 7); got != math.MinInt64+7 {
		t.Errorf("echoInt64 = %d, want %d", got, math.MinInt64+7)
	}
	if got := eU(123456789); got != 123456789 {
		t.Errorf("echoUInt = %d, want 123456789", got)
	}
	if got := eUPtr(0xdeadbeef); got != 0xdeadbeef {
		t.Errorf("echoUInt(uintptr) = %#x, want 0xdeadbeef", got)
	}
	if got := eU8(250); got != 250 {
		t.Errorf("echoUInt8 = %d, want 250", got)
	}
	if got := eU16(65000); got != 65000 {
		t.Errorf("echoUInt16 = %d, want 65000", got)
	}
	if got := eU32(4_000_000_000); got != 4_000_000_000 {
		t.Errorf("echoUInt32 = %d, want 4000000000", got)
	}
	if got := eU64(math.MaxUint64 - 5); got != math.MaxUint64-5 {
		t.Errorf("echoUInt64 = %d, want %d", got, uint64(math.MaxUint64-5))
	}
	if !invB(false) || invB(true) {
		t.Error("invertBool failed")
	}
	if got := addF(1.25, 2.5); got != 3.75 {
		t.Errorf("addFloat = %v, want 3.75", got)
	}

	val := new(int64)
	*val = 0x1122334455667788
	var pinner runtime.Pinner
	pinner.Pin(val)
	defer pinner.Unpin()
	ptr := unsafe.Pointer(val)
	if got := readP(ptr); got != *val {
		t.Errorf("readInt64Ptr = %#x, want %#x", got, *val)
	}
	if got := optP(ptr); got != ptr {
		t.Errorf("echoOptPtr(non-nil) = %p, want %p", got, ptr)
	}
	if got := optP(nil); got != nil {
		t.Errorf("echoOptPtr(nil) = %p, want nil", got)
	}

	if got := sum10(1, 2, 3, 4, 5, 6, 7, 8, 9, 10); got != 55 {
		t.Errorf("sum10Int = %d, want 55", got)
	}
	if got := sumD(1, 2, 3, 4, 5, 6, 7, 8, 9, 10); got != 55 {
		t.Errorf("sum10Double = %v, want 55", got)
	}
}

func TestBindThrowsAndLeakBalance(t *testing.T) {
	lib, b := openFixtureBinder(t)

	var divide func(int, int) (int, error)
	if err := b.Bind("divide(_:by:)", &divide); err != nil {
		t.Fatalf("Bind divide: %v", err)
	}
	got, err := divide(84, 2)
	if err != nil || got != 42 {
		t.Fatalf("divide(84, 2) = (%d, %v), want (42, nil)", got, err)
	}
	_, err = divide(10, 0)
	var swiftErr *swiftruntime.SwiftError
	if !errors.As(err, &swiftErr) || swiftErr.Ptr == 0 {
		t.Fatalf("divide(10, 0) err = %v, want *swiftruntime.SwiftError", err)
	}

	var checkPos func(int64) (int64, error)
	if err := b.Bind("checkPositive(_:)", &checkPos); err != nil {
		t.Fatalf("Bind checkPositive: %v", err)
	}
	if v, err := checkPos(21); err != nil || v != 42 {
		t.Fatalf("checkPositive(21) = (%d, %v), want (42, nil)", v, err)
	}
	if _, err := checkPos(-7); !errors.As(err, &swiftErr) {
		t.Fatalf("checkPositive(-7) err = %v, want *swiftruntime.SwiftError", err)
	}

	var failVoid func(bool) error
	if err := b.Bind("failVoid(_:)", &failVoid); err != nil {
		t.Fatalf("Bind failVoid: %v", err)
	}
	if err := failVoid(false); err != nil {
		t.Fatalf("failVoid(false) = %v, want nil", err)
	}
	if err := failVoid(true); !errors.As(err, &swiftErr) {
		t.Fatalf("failVoid(true) = %v, want *swiftruntime.SwiftError", err)
	}

	// Verify repeated throwing calls do not leak Swift error boxes by
	// comparing swiftbind's bound throwing wrapper against raw Plan.Execute
	// without releasing res.Err.
	rawPlan, err := b.Plan("checkPositive(_:)", reflect.TypeFor[func(int64) (int64, error)]())
	if err != nil {
		t.Fatalf("Plan(checkPositive): %v", err)
	}
	rawFn, err := lib.Resolve(rawPlan.Symbol)
	if err != nil {
		t.Fatalf("Resolve(checkPositive): %v", err)
	}
	neg := int64(-7)
	rawArgs := []swiftcall.Arg{swiftcall.Int(uintptr(neg))}
	fixture.Balance(t, 400, func(n int) {
		for range n {
			if _, err := checkPos(-7); err == nil {
				t.Fatal("expected error from checkPos(-7)")
			}
		}
	}, func(n int) {
		for range n {
			res, err := rawPlan.Execute(rawFn, 0, 0, rawArgs)
			if err != nil || res.Err == 0 {
				t.Fatalf("raw checkPositive(-7) = (%#x, %v), want non-zero Err", res.Err, err)
			}
		}
	})
}

func TestBindAsyncAndCancellation(t *testing.T) {
	_, b := openFixtureBinder(t)

	var fetch func(context.Context, int) (int, error)
	if err := b.Bind("fetch(id:)", &fetch); err != nil {
		t.Fatalf("Bind fetch(id:): %v", err)
	}
	got, err := fetch(context.Background(), 4)
	if err != nil || got != 41 {
		t.Fatalf("fetch(4) = (%d, %v), want (41, nil)", got, err)
	}

	var fetchFloat func(context.Context, float32, float32) (float32, error)
	if err := b.Bind("fetchFloat(_:_:)", &fetchFloat); err != nil {
		t.Fatalf("Bind fetchFloat: %v", err)
	}
	fgot, err := fetchFloat(context.Background(), 1.5, 2.25)
	if err != nil || fgot != 3.75 {
		t.Fatalf("fetchFloat(1.5, 2.25) = (%v, %v), want (3.75, nil)", fgot, err)
	}

	var ping func(context.Context, int) error
	if err := b.Bind("pingAsync(_:)", &ping); err != nil {
		t.Fatalf("Bind pingAsync: %v", err)
	}
	if err := ping(context.Background(), 7); err != nil {
		t.Fatalf("pingAsync(7) = %v, want nil", err)
	}

	var fetchChecked func(context.Context, int) (int, error)
	if err := b.Bind("fetchChecked(id:)", &fetchChecked); err != nil {
		t.Fatalf("Bind fetchChecked: %v", err)
	}
	if v, err := fetchChecked(context.Background(), 5); err != nil || v != 500 {
		t.Fatalf("fetchChecked(5) = (%d, %v), want (500, nil)", v, err)
	}
	var swiftErr *swiftruntime.SwiftError
	if _, err := fetchChecked(context.Background(), -1); !errors.As(err, &swiftErr) {
		t.Fatalf("fetchChecked(-1) err = %v, want *swiftruntime.SwiftError", err)
	}

	// Pre-cancelled context delivers cooperative cancellation.
	preCtx, preCancel := context.WithCancel(context.Background())
	preCancel()
	if _, err := fetchChecked(preCtx, 5); !errors.As(err, &swiftErr) {
		t.Fatalf("fetchChecked(pre-cancelled) err = %v, want *swiftruntime.SwiftError", err)
	}

	// Mid-flight cancellation.
	var waitCancel func(context.Context) (int, error)
	if err := b.Bind("waitForCancel()", &waitCancel); err != nil {
		t.Fatalf("Bind waitForCancel: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	if _, err := waitCancel(ctx); err == nil {
		t.Fatal("waitForCancel(timeout ctx) succeeded, want cancellation error")
	}
}

func TestFailClosedUnsupportedAndInvalidTargets(t *testing.T) {
	_, b := openFixtureBinder(t)

	// Invalid fnPtr targets.
	var notAFunc int
	var nilFuncPtr *func()
	for _, bad := range []any{nil, 42, &notAFunc, nilFuncPtr, func() {}} {
		if err := b.Bind("noop()", bad); !errors.Is(err, swiftbind.ErrInvalidTarget) {
			t.Errorf("Bind(%T) = %v, want ErrInvalidTarget", bad, err)
		}
	}

	// Nominal struct param, String param, inout param, generic function.
	var (
		pFn  func(unsafe.Pointer) int
		sFn  func(string) int
		iFn  func(int)
		idFn func(int) int
	)
	if err := b.Bind("sumPoint(_:)", &pFn); !errors.Is(err, swiftbind.ErrUnsupportedSignature) {
		t.Fatalf("Bind(sumPoint) = %v, want ErrUnsupportedSignature", err)
	}
	if err := b.Bind("greet(_:)", &sFn); !errors.Is(err, swiftbind.ErrUnsupportedSignature) {
		t.Fatalf("Bind(greet with string) = %v, want ErrUnsupportedSignature", err)
	}
	if err := b.Bind("greet(_:)", &pFn); !errors.Is(err, swiftbind.ErrUnsupportedSignature) {
		t.Fatalf("Bind(greet with unsafe.Pointer) = %v, want ErrUnsupportedSignature", err)
	}
	if err := b.Bind("bump(_:)", &iFn); !errors.Is(err, swiftbind.ErrUnsupportedSignature) {
		t.Fatalf("Bind(bump inout) = %v, want ErrUnsupportedSignature", err)
	}
	if err := b.Bind("identity(_:)", &idFn); !errors.Is(err, swiftbind.ErrUnsupportedSignature) {
		t.Fatalf("Bind(identity generic) = %v, want ErrUnsupportedSignature", err)
	}

	// Wrong Go type on existing overloaded symbol returns ErrNotFound listing overloads.
	var wrongAdd func(int32, int32) int32
	if err := b.Bind("add(_:_:)", &wrongAdd); !errors.Is(err, swiftbind.ErrNotFound) {
		t.Fatalf("Bind(add with int32) = %v, want ErrNotFound", err)
	}

	// Sync Plan on async function and AsyncPlan on sync function refuse with ErrUnsupportedSignature.
	if _, err := b.Plan("fetch(id:)", reflect.TypeFor[func(int) int]()); !errors.Is(err, swiftbind.ErrUnsupportedSignature) {
		t.Fatalf("Plan(async fetch) = %v, want ErrUnsupportedSignature", err)
	}
	if _, err := b.AsyncPlan("add(_:_:)", reflect.TypeFor[func(context.Context, int, int) (int, error)]()); !errors.Is(err, swiftbind.ErrUnsupportedSignature) {
		t.Fatalf("AsyncPlan(sync add) = %v, want ErrUnsupportedSignature", err)
	}
}

func TestClosedLibraryAndZeroBinder(t *testing.T) {
	// Nil and zero Binder / nil Library fail closed with swiftgo.ErrClosed.
	if _, err := swiftbind.New(nil); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("New(nil) = %v, want ErrClosed", err)
	}
	var zeroBinder swiftbind.Binder
	var nilBinder *swiftbind.Binder
	for _, b := range []*swiftbind.Binder{&zeroBinder, nilBinder} {
		if _, err := b.Symbols(""); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("zero/nil Symbols = %v, want ErrClosed", err)
		}
		if _, err := b.Lookup("noop()"); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("zero/nil Lookup = %v, want ErrClosed", err)
		}
		if _, err := b.Type("Swift.Int"); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("zero/nil Type = %v, want ErrClosed", err)
		}
		if _, err := b.Protocol("Drawable"); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("zero/nil Protocol = %v, want ErrClosed", err)
		}
		var fn func()
		if err := b.Bind("noop()", &fn); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("zero/nil Bind = %v, want ErrClosed", err)
		}
	}

	lib, err := swiftgo.Open(buildBindFixture(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	b, err := swiftbind.New(lib)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	var (
		addFast  func(int, int) int
		addSlow  func(int8) int8
		divErr   func(int, int) (int, error)
		fetchCtx func(context.Context, int) (int, error)
	)
	if err := b.Bind("add(_:_:)", &addFast); err != nil {
		t.Fatalf("Bind add: %v", err)
	}
	if err := b.Bind("echoInt8(_:)", &addSlow); err != nil {
		t.Fatalf("Bind echoInt8: %v", err)
	}
	if err := b.Bind("divide(_:by:)", &divErr); err != nil {
		t.Fatalf("Bind divide: %v", err)
	}
	if err := b.Bind("fetch(id:)", &fetchCtx); err != nil {
		t.Fatalf("Bind fetch: %v", err)
	}

	if err := lib.Close(); err != nil {
		t.Fatalf("lib.Close: %v", err)
	}

	// Binder methods fail with ErrClosed.
	if _, err := b.Symbols(""); !errors.Is(err, swiftgo.ErrClosed) {
		t.Errorf("Symbols after Close = %v, want ErrClosed", err)
	}
	if _, err := b.Lookup("add(_:_:)"); !errors.Is(err, swiftgo.ErrClosed) {
		t.Errorf("Lookup after Close = %v, want ErrClosed", err)
	}
	if _, err := b.Type("Point"); !errors.Is(err, swiftgo.ErrClosed) {
		t.Errorf("Type after Close = %v, want ErrClosed", err)
	}
	if _, err := b.Protocol("Drawable"); !errors.Is(err, swiftgo.ErrClosed) {
		t.Errorf("Protocol after Close = %v, want ErrClosed", err)
	}
	var noop func()
	if err := b.Bind("noop()", &noop); !errors.Is(err, swiftgo.ErrClosed) {
		t.Errorf("Bind after Close = %v, want ErrClosed", err)
	}

	// Error-returning bound functions return ErrClosed.
	if _, err := divErr(10, 2); !errors.Is(err, swiftgo.ErrClosed) {
		t.Errorf("divErr after Close = %v, want ErrClosed", err)
	}
	if _, err := fetchCtx(context.Background(), 1); !errors.Is(err, swiftgo.ErrClosed) {
		t.Errorf("fetchCtx after Close = %v, want ErrClosed", err)
	}

	// Non-error bound functions (both fast-path and reflect fallback) panic with ErrClosed.
	for name, call := range map[string]func(){
		"fast-path":        func() { _ = addFast(1, 2) },
		"reflect-fallback": func() { _ = addSlow(1) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				r := recover()
				rerr, ok := r.(error)
				if !ok || !errors.Is(rerr, swiftgo.ErrClosed) {
					t.Fatalf("panic = %v (%T), want swiftgo.ErrClosed", r, r)
				}
			}()
			call()
		})
	}
}

func TestConcurrentBinderAndBoundCalls(t *testing.T) {
	_, b := openFixtureBinder(t)

	var add func(int, int) int
	if err := b.Bind("add(_:_:)", &add); err != nil {
		t.Fatalf("Bind add: %v", err)
	}
	var fetch func(context.Context, int) (int, error)
	if err := b.Bind("fetch(id:)", &fetch); err != nil {
		t.Fatalf("Bind fetch: %v", err)
	}

	const workers = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers*4)

	for i := range workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			if syms, err := b.Symbols(bindFixtureModule + "."); err != nil || len(syms) == 0 {
				errCh <- errors.New("concurrent Symbols failed")
				return
			}
			if _, err := b.Lookup("add(_:_:)"); err != nil {
				errCh <- err
				return
			}
			if _, err := b.Type("Point"); err != nil {
				errCh <- err
				return
			}
			var localAdd func(int, int) int
			if err := b.Bind("add(_:_:)", &localAdd); err != nil {
				errCh <- err
				return
			}
			for j := range 20 {
				if got := add(id, j); got != id+j {
					errCh <- errors.New("add mismatch")
					return
				}
				if got := localAdd(id, j); got != id+j {
					errCh <- errors.New("localAdd mismatch")
					return
				}
			}
			if got, err := fetch(context.Background(), id); err != nil || got != id*10+1 {
				errCh <- errors.New("concurrent fetch mismatch")
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent error: %v", err)
	}
}
