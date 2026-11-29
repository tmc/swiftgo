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
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	facadeModule = "facadetest"

	symGetDeinitCount = "$s10facadetest14getDeinitCountSiyF"
	symGetCallCount   = "$s10facadetest12getCallCountSiyF"
	symAdd            = "$s10facadetest3addyS2i_SitF"
	symChecked        = "$s10facadetest7checkedyS2iKF"
	symBoxInit        = "$s10facadetest3BoxV3tagACSi_tcfC"
	symBoxInitChecked = "$s10facadetest3BoxV10checkedTagACSi_tKcfC"
	symBoxTag         = "$s10facadetest3BoxV3tagSivg"
	symBoxAdd         = "$s10facadetest3BoxV3addyS2iF"
	symBoxMeta        = "$s10facadetest3BoxVMa"
	symCombine        = "$s10facadetest7combineySiAA3BoxV_ADtF"

	facadeSource = `
public enum FacadeError: Error {
	case negative(Int)
}

private var _deinitCount: Int = 0
private var _callCount: Int = 0

public func getDeinitCount() -> Int {
	return _deinitCount
}

public func getCallCount() -> Int {
	return _callCount
}

public func add(_ a: Int, _ b: Int) -> Int {
	_callCount += 1
	return a + b
}

public func checked(_ x: Int) throws -> Int {
	_callCount += 1
	if x < 0 {
		throw FacadeError.negative(x)
	}
	return x * 2
}

private final class Token {
	let value: Int
	init(_ value: Int) {
		self.value = value
	}
	deinit {
		_deinitCount += 1
	}
}

public struct Box {
	private let token: Token

	public init(tag: Int) {
		_callCount += 1
		self.token = Token(tag)
	}

	public init(checkedTag: Int) throws {
		_callCount += 1
		if checkedTag < 0 {
			throw FacadeError.negative(checkedTag)
		}
		self.token = Token(checkedTag)
	}

	public var tag: Int {
		_callCount += 1
		return token.value
	}

	public func add(_ delta: Int) -> Int {
		_callCount += 1
		return token.value + delta
	}
}

public func combine(_ a: Box, _ b: Box) -> Int {
	_callCount += 1
	return a.tag + b.tag
}
`

	twoModule  = "facadetwo"
	symTwo     = "$s9facadetwo5probeSiyF"
	twoSourceA = "public func probe() -> Int { return 111 }\n"
	twoSourceB = "public func probe() -> Int { return 222 }\n"
)

var (
	planGetDeinitCount = swiftcall.Plan{
		Symbol: symGetDeinitCount,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	planGetCallCount = swiftcall.Plan{
		Symbol: symGetCallCount,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	planAdd = swiftcall.Plan{
		Symbol: symAdd,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	planChecked = swiftcall.Plan{
		Symbol: symChecked,
		Throws: true,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	planBoxInit = swiftcall.Plan{
		Symbol:         symBoxInit,
		IndirectResult: true,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
	}
	planBoxInitChecked = swiftcall.Plan{
		Symbol:         symBoxInitChecked,
		IndirectResult: true,
		Throws:         true,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
	}
	planBoxTag = swiftcall.Plan{
		Symbol: symBoxTag,
		Self:   swiftcall.SelfPointer,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	planBoxAdd = swiftcall.Plan{
		Symbol: symBoxAdd,
		Self:   swiftcall.SelfPointer,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	planCombine = swiftcall.Plan{
		Symbol: symCombine,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	planTwoProbe = swiftcall.Plan{
		Symbol: symTwo,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
)

var (
	facadeBuildOnce sync.Once
	facadeLibPath   string
	facadeBuildErr  error
)

func buildFacadeFixture(t *testing.T) string {
	t.Helper()
	facadeBuildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "swiftgo-facadetest-src-")
		if err != nil {
			facadeBuildErr = err
			return
		}
		defer os.RemoveAll(dir)
		src := filepath.Join(dir, "facadetest.swift")
		if err := os.WriteFile(src, []byte(facadeSource), 0o644); err != nil {
			facadeBuildErr = err
			return
		}
		built, err := fixture.BuildAs(facadeModule, src)
		if err != nil {
			facadeBuildErr = err
			return
		}
		facadeLibPath = filepath.Join(built, "lib"+facadeModule+".dylib")
	})
	if facadeBuildErr != nil {
		fixture.SkipOrFail(t, "build facade fixture: %v", facadeBuildErr)
	}
	return facadeLibPath
}

func buildTwoFixtures(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	compile := func(name, body string) string {
		src := filepath.Join(dir, name)
		if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		built, err := fixture.BuildAs(twoModule, src)
		if err != nil {
			fixture.SkipOrFail(t, "build %s: %v", name, err)
		}
		return filepath.Join(built, "lib"+twoModule+".dylib")
	}
	return compile("a.swift", twoSourceA), compile("b.swift", twoSourceB)
}

func makeBox(t *testing.T, lib *swiftgo.Library, bpInit *swiftgo.BoundPlan, boxType swiftruntime.Type, tag int) *swiftgo.Value {
	t.Helper()
	v, err := lib.NewValue(boxType, func(dst unsafe.Pointer) error {
		_, err := bpInit.Execute(0, uintptr(dst), []swiftcall.Arg{swiftcall.Int(uintptr(tag))})
		return err
	})
	if err != nil {
		t.Fatalf("makeBox(%d): %v", tag, err)
	}
	return v
}

func readCounter(t *testing.T, bp *swiftgo.BoundPlan) int {
	t.Helper()
	res, err := bp.Execute(0, 0, nil)
	if err != nil {
		t.Fatalf("counter %s: %v", bp.Symbol(), err)
	}
	return int(res.R1)
}

// TestImportOpensNothing must remain first in the file so it observes the
// fresh process before any test or example calls Open.
func TestImportOpensNothing(t *testing.T) {
	if got := swiftcall.OpenCount(); got != 0 {
		t.Fatalf("importing swiftgo opened %d images, want 0", got)
	}
	if got := swiftruntime.OpenCount(); got != 0 {
		t.Fatalf("importing swiftgo opened %d runtimes, want 0", got)
	}

	// Failed Open attempts must not open the image or shared runtime either.
	if _, err := swiftgo.Open(""); err == nil {
		t.Fatal("Open(\"\") succeeded, want error")
	}
	if _, err := swiftgo.Open("/nonexistent/swiftgo-missing.dylib", swiftgo.WithMinimumMacOS("999.0")); err == nil {
		t.Fatal("Open with future macOS version succeeded, want error")
	}
	if _, err := swiftgo.Open("/nonexistent/swiftgo-missing.dylib"); err == nil {
		t.Fatal("Open nonexistent image succeeded, want error")
	}
	if got := swiftcall.OpenCount(); got != 0 {
		t.Fatalf("failed Opens opened %d images, want 0", got)
	}
	if got := swiftruntime.OpenCount(); got != 0 {
		t.Fatalf("failed Opens opened %d runtimes, want 0", got)
	}
}

func TestOpenMinimumMacOS(t *testing.T) {
	libPath := buildFacadeFixture(t)
	host, err := swiftcall.HostMacOS()
	if err != nil {
		t.Fatalf("HostMacOS: %v", err)
	}

	cases := []struct {
		name    string
		version string
		wantErr bool
	}{
		{name: "older", version: "10.0", wantErr: false},
		{name: "exact", version: host, wantErr: false},
		{name: "future", version: "999.0", wantErr: true},
		{name: "empty", version: "", wantErr: true},
		{name: "malformed", version: "not-a-version", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			beforeOpens := swiftcall.OpenCount()
			lib, err := swiftgo.Open(libPath, swiftgo.WithMinimumMacOS(tc.version))
			if tc.wantErr {
				if err == nil {
					_ = lib.Close()
					t.Fatalf("Open(WithMinimumMacOS(%q)) succeeded, want error", tc.version)
				}
				if got := swiftcall.OpenCount(); got != beforeOpens {
					t.Fatalf("OpenCount changed from %d to %d on failed minimum macOS check", beforeOpens, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Open(WithMinimumMacOS(%q)): %v", tc.version, err)
			}
			defer lib.Close()
			if lib.Path() != libPath {
				t.Errorf("Path() = %q, want %q", lib.Path(), libPath)
			}
		})
	}
}

func TestOpenMissingImageAndSymbol(t *testing.T) {
	if _, err := swiftgo.Open("/nonexistent/libswiftgo_missing_image.dylib"); err == nil {
		t.Fatal("Open missing image succeeded, want error")
	}

	libPath := buildFacadeFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	if _, err := lib.Resolve(""); err == nil {
		t.Fatal("Resolve(\"\") succeeded, want error")
	}
	if _, err := lib.Resolve("$s10facadetest14doesNotExist00SiyF"); err == nil {
		t.Fatal("Resolve missing symbol succeeded, want error")
	}
	if _, err := lib.Bind(swiftcall.Plan{}); err == nil {
		t.Fatal("Bind empty plan succeeded, want error")
	}
	if _, err := lib.Bind(swiftcall.Plan{Symbol: "$s10facadetest14doesNotExist00SiyF"}); err == nil {
		t.Fatal("Bind missing symbol succeeded, want error")
	}
	if _, err := lib.TypeByMangledName("10facadetest12NoSuchType00V"); !errors.Is(err, swiftruntime.ErrNotFound) {
		t.Fatalf("TypeByMangledName missing type = %v, want ErrNotFound", err)
	}
	if _, err := lib.TypeByAccessor(""); err == nil {
		t.Fatal("TypeByAccessor(\"\") succeeded, want error")
	}
	if _, err := lib.TypeByAccessor("$s10facadetest12NoSuchType00VMa"); err == nil {
		t.Fatal("TypeByAccessor missing symbol succeeded, want error")
	}
}

func TestIndependentHandles(t *testing.T) {
	pathA, pathB := buildTwoFixtures(t)

	libA, err := swiftgo.Open(pathA)
	if err != nil {
		t.Fatalf("Open A: %v", err)
	}
	libB, err := swiftgo.Open(pathB)
	if err != nil {
		_ = libA.Close()
		t.Fatalf("Open B: %v", err)
	}
	defer libB.Close()

	// Both handles share the single process-wide swiftruntime.Runtime.
	rtA, err := libA.Runtime()
	if err != nil {
		t.Fatalf("libA.Runtime: %v", err)
	}
	rtB, err := libB.Runtime()
	if err != nil {
		t.Fatalf("libB.Runtime: %v", err)
	}
	if rtA != rtB {
		t.Fatal("independent libraries opened separate shared runtimes")
	}
	if got := swiftruntime.OpenCount(); got != 1 {
		t.Errorf("swiftruntime.OpenCount() = %d, want 1 shared runtime", got)
	}

	addrA, err := libA.Resolve(symTwo)
	if err != nil {
		t.Fatalf("libA.Resolve: %v", err)
	}
	addrB, err := libB.Resolve(symTwo)
	if err != nil {
		t.Fatalf("libB.Resolve: %v", err)
	}
	if addrA == addrB {
		t.Fatalf("libA and libB resolved %s to the same address %#x", symTwo, addrA)
	}

	bpA, err := libA.Bind(planTwoProbe)
	if err != nil {
		t.Fatalf("libA.Bind: %v", err)
	}
	bpB, err := libB.Bind(planTwoProbe)
	if err != nil {
		t.Fatalf("libB.Bind: %v", err)
	}

	resA, err := bpA.Execute(0, 0, nil)
	if err != nil {
		t.Fatalf("bpA.Execute: %v", err)
	}
	resB, err := bpB.Execute(0, 0, nil)
	if err != nil {
		t.Fatalf("bpB.Execute: %v", err)
	}
	if int(resA.R1) != 111 || int(resB.R1) != 222 {
		t.Fatalf("probes returned (%d, %d), want (111, 222)", int(resA.R1), int(resB.R1))
	}

	// Closing libA must invalidate libA and bpA without affecting libB or bpB.
	if err := libA.Close(); err != nil {
		t.Fatalf("libA.Close: %v", err)
	}
	if _, err := bpA.Execute(0, 0, nil); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("bpA.Execute after libA.Close = %v, want ErrClosed", err)
	}
	resB2, err := bpB.Execute(0, 0, nil)
	if err != nil || int(resB2.R1) != 222 {
		t.Fatalf("bpB.Execute after libA.Close = (%d, %v), want (222, nil)", int(resB2.R1), err)
	}

	// WithRuntime uses the caller-provided runtime and does not close it.
	customRT, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	defer customRT.Close()

	libCustom, err := swiftgo.Open(pathA, swiftgo.WithRuntime(customRT))
	if err != nil {
		t.Fatalf("Open WithRuntime: %v", err)
	}
	gotRT, err := libCustom.Runtime()
	if err != nil || gotRT != customRT {
		t.Fatalf("libCustom.Runtime() = (%v, %v), want custom runtime", gotRT, err)
	}
	if err := libCustom.Close(); err != nil {
		t.Fatalf("libCustom.Close: %v", err)
	}
	if _, err := customRT.TypeByMangledName("Si"); err != nil {
		t.Fatalf("customRT closed by Library.Close: %v", err)
	}
}

func TestDoubleCloseAndZeroValueSafety(t *testing.T) {
	libPath := buildFacadeFixture(t)

	// Nil and zero-value Library, BoundPlan, and Value must fail cleanly.
	var (
		zeroLib swiftgo.Library
		nilLib  *swiftgo.Library
		zeroBP  swiftgo.BoundPlan
		nilBP   *swiftgo.BoundPlan
		zeroVal swiftgo.Value
		nilVal  *swiftgo.Value
	)
	for _, l := range []*swiftgo.Library{&zeroLib, nilLib} {
		if !l.Closed() {
			t.Fatal("zero/nil Library reported Closed()=false")
		}
		if err := l.Close(); err != nil {
			t.Fatalf("zero/nil Library.Close: %v", err)
		}
		if _, err := l.Resolve(symAdd); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil Resolve = %v, want ErrClosed", err)
		}
		if _, err := l.Bind(planAdd); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil Bind = %v, want ErrClosed", err)
		}
		if _, err := l.Runtime(); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil Runtime = %v, want ErrClosed", err)
		}
		if _, err := l.TypeByMangledName("Si"); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil TypeByMangledName = %v, want ErrClosed", err)
		}
		if _, err := l.TypeByAccessor(symBoxMeta); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil TypeByAccessor = %v, want ErrClosed", err)
		}
		called := false
		if _, err := l.NewValue(swiftruntime.Type{}, func(unsafe.Pointer) error { called = true; return nil }); !errors.Is(err, swiftgo.ErrClosed) || called {
			t.Fatalf("zero/nil NewValue = (%v, called=%v), want (ErrClosed, false)", err, called)
		}
		if _, err := l.Adopt(nil); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil Adopt = %v, want ErrClosed", err)
		}
	}
	for _, bp := range []*swiftgo.BoundPlan{&zeroBP, nilBP} {
		if _, err := bp.Addr(); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil BoundPlan.Addr = %v, want ErrClosed", err)
		}
		if _, err := bp.Execute(0, 0, nil); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil BoundPlan.Execute = %v, want ErrClosed", err)
		}
		if _, err := bp.ExecuteOn(&zeroVal, 0, nil); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil BoundPlan.ExecuteOn = %v, want ErrClosed", err)
		}
	}
	for _, v := range []*swiftgo.Value{&zeroVal, nilVal} {
		if !v.Closed() {
			t.Fatal("zero/nil Value reported Closed()=false")
		}
		if err := v.Close(); err != nil {
			t.Fatalf("zero/nil Value.Close: %v", err)
		}
		v.Discard()
		if _, err := v.Pointer(); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil Value.Pointer = %v, want ErrClosed", err)
		}
		called := false
		if err := v.Borrow(func(unsafe.Pointer) error { called = true; return nil }); !errors.Is(err, swiftgo.ErrClosed) || called {
			t.Fatalf("zero/nil Value.Borrow = (%v, called=%v), want (ErrClosed, false)", err, called)
		}
		if _, err := v.Clone(); !errors.Is(err, swiftgo.ErrClosed) {
			t.Fatalf("zero/nil Value.Clone = %v, want ErrClosed", err)
		}
	}

	// Open a live handle, verify double-close is idempotent and runs deinit once.
	probeLib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open probe: %v", err)
	}
	defer probeLib.Close()
	bpDeinit, err := probeLib.Bind(planGetDeinitCount)
	if err != nil {
		t.Fatalf("Bind deinitCount: %v", err)
	}

	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	boxType, err := lib.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor: %v", err)
	}
	bpInit, err := lib.Bind(planBoxInit)
	if err != nil {
		t.Fatalf("Bind Box.init: %v", err)
	}

	v1 := makeBox(t, lib, bpInit, boxType, 10)
	v2 := makeBox(t, lib, bpInit, boxType, 20)

	before := readCounter(t, bpDeinit)
	if err := v1.Close(); err != nil {
		t.Fatalf("v1.Close: %v", err)
	}
	if err := v1.Close(); err != nil {
		t.Fatalf("second v1.Close: %v", err)
	}
	if got := readCounter(t, bpDeinit); got != before+1 {
		t.Fatalf("deinitCount after double v1.Close = %d, want %d", got, before+1)
	}

	// Close the owning library BEFORE closing v2: v2 must immediately report
	// Closed/ErrClosed, yet v2.Close() must still destroy and unpin safely.
	if err := lib.Close(); err != nil {
		t.Fatalf("lib.Close: %v", err)
	}
	if err := lib.Close(); err != nil {
		t.Fatalf("second lib.Close: %v", err)
	}
	if !v2.Closed() {
		t.Fatal("v2.Closed() = false after owning library closed")
	}
	if _, err := v2.Pointer(); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("v2.Pointer() after lib.Close = %v, want ErrClosed", err)
	}
	if err := v2.Close(); err != nil {
		t.Fatalf("v2.Close after lib.Close: %v", err)
	}
	if got := readCounter(t, bpDeinit); got != before+2 {
		t.Fatalf("deinitCount after v2.Close = %d, want %d", got, before+2)
	}
	// Trigger GC to verify runtime.Pinner has no leaked pin.
	runtime.GC()
}

func TestSharedRuntimeDomain(t *testing.T) {
	path := buildFacadeFixture(t)
	open := func(opts ...swiftgo.Option) *swiftgo.Library {
		t.Helper()
		lib, err := swiftgo.Open(path, opts...)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { lib.Close() })
		return lib
	}
	producer := open()
	consumer := open()
	isolated := open(swiftgo.WithIsolatedDomain())
	custom, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer custom.Close()
	other := open(swiftgo.WithRuntime(custom))

	typ, err := producer.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatal(err)
	}
	init, err := producer.Bind(planBoxInit)
	if err != nil {
		t.Fatal(err)
	}
	value := makeBox(t, producer, init, typ, 42)
	defer value.Close()

	bindTag := func(lib *swiftgo.Library) *swiftgo.BoundPlan {
		t.Helper()
		bp, err := lib.Bind(planBoxTag)
		if err != nil {
			t.Fatal(err)
		}
		return bp
	}
	consumerTag := bindTag(consumer)
	if res, err := consumerTag.ExecuteOn(value, 0, nil); res.R1 != 42 || err != nil {
		t.Fatalf("consumer ExecuteOn = (%d, %v), want (42, nil)", res.R1, err)
	}
	for _, lib := range []*swiftgo.Library{isolated, other} {
		if _, err := bindTag(lib).ExecuteOn(value, 0, nil); !errors.Is(err, swiftgo.ErrForeignLibrary) {
			t.Fatalf("outside domain ExecuteOn error = %v, want ErrForeignLibrary", err)
		}
	}

	// Closing the custom runtime makes its values impossible to clone.
	// An out-of-domain call must reject the receiver before that copy.
	intType, err := other.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := other.NewValue(intType, func(p unsafe.Pointer) error {
		*(*int64)(p) = 9
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer foreign.Discard()
	if err := custom.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.CallIndirectSelf(planBoxTag, foreign, typ, nil); !errors.Is(err, swiftgo.ErrForeignLibrary) {
		t.Fatalf("foreign CallIndirectSelf error = %v, want ErrForeignLibrary", err)
	}

	consumer.Close()
	if _, err := consumerTag.ExecuteOn(value, 0, nil); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("closed consumer ExecuteOn error = %v, want ErrClosed", err)
	}
	consumerTag = bindTag(open())
	producer.Close()
	if _, err := consumerTag.ExecuteOn(value, 0, nil); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("closed producer ExecuteOn error = %v, want ErrClosed", err)
	}
}

func TestUseAfterCloseAndForeignLibraryNeverEnterSwift(t *testing.T) {
	libPath := buildFacadeFixture(t)

	probeLib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open probe: %v", err)
	}
	defer probeLib.Close()
	bpCallCount, err := probeLib.Bind(planGetCallCount)
	if err != nil {
		t.Fatalf("Bind callCount: %v", err)
	}

	lib1, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open lib1: %v", err)
	}
	lib2, err := swiftgo.Open(libPath, swiftgo.WithIsolatedDomain())
	if err != nil {
		_ = lib1.Close()
		t.Fatalf("Open lib2: %v", err)
	}
	defer lib2.Close()

	boxType1, err := lib1.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatalf("lib1.TypeByAccessor: %v", err)
	}
	boxType2, err := lib2.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatalf("lib2.TypeByAccessor: %v", err)
	}

	bp1Add, err := lib1.Bind(planAdd)
	if err != nil {
		t.Fatalf("lib1.Bind(add): %v", err)
	}
	bp1Init, err := lib1.Bind(planBoxInit)
	if err != nil {
		t.Fatalf("lib1.Bind(init): %v", err)
	}
	bp1Tag, err := lib1.Bind(planBoxTag)
	if err != nil {
		t.Fatalf("lib1.Bind(tag): %v", err)
	}
	bp1BoxAdd, err := lib1.Bind(planBoxAdd)
	if err != nil {
		t.Fatalf("lib1.Bind(box.add): %v", err)
	}
	bp1Combine, err := lib1.Bind(planCombine)
	if err != nil {
		t.Fatalf("lib1.Bind(combine): %v", err)
	}
	bp2Init, err := lib2.Bind(planBoxInit)
	if err != nil {
		t.Fatalf("lib2.Bind(init): %v", err)
	}
	bp2Tag, err := lib2.Bind(planBoxTag)
	if err != nil {
		t.Fatalf("lib2.Bind(tag): %v", err)
	}

	// Sanity-check live calls first.
	box1a := makeBox(t, lib1, bp1Init, boxType1, 30)
	defer box1a.Close()
	box1b := makeBox(t, lib1, bp1Init, boxType1, 12)
	defer box1b.Close()
	box2 := makeBox(t, lib2, bp2Init, boxType2, 99)
	defer box2.Close()

	if res, err := bp1Tag.ExecuteOn(box1a, 0, nil); err != nil || int(res.R1) != 30 {
		t.Fatalf("box1a.tag = (%d, %v), want (30, nil)", int(res.R1), err)
	}
	if res, err := bp1BoxAdd.ExecuteOn(box1a, 0, []swiftcall.Arg{swiftcall.Int(7)}); err != nil || int(res.R1) != 37 {
		t.Fatalf("box1a.add(7) = (%d, %v), want (37, nil)", int(res.R1), err)
	}
	var combined int
	if err := box1a.BorrowFor(lib1, func(pa unsafe.Pointer) error {
		return box1b.BorrowFor(lib1, func(pb unsafe.Pointer) error {
			res, err := bp1Combine.Execute(0, 0, []swiftcall.Arg{
				swiftcall.Int(uintptr(pa)),
				swiftcall.Int(uintptr(pb)),
			})
			if err != nil {
				return err
			}
			combined = int(res.R1)
			return nil
		})
	}); err != nil || combined != 42 {
		t.Fatalf("combine(box1a, box1b) = (%d, %v), want (42, nil)", combined, err)
	}

	// Snapshot Swift's call counter; none of the invalid operations below may
	// enter Swift.
	callsBefore := readCounter(t, bpCallCount)

	// 1. Cross-library handle use must fail with ErrForeignLibrary.
	if _, err := box1a.PointerFor(lib2); !errors.Is(err, swiftgo.ErrForeignLibrary) {
		t.Fatalf("box1a.PointerFor(lib2) = %v, want ErrForeignLibrary", err)
	}
	borrowRan := false
	if err := box1a.BorrowFor(lib2, func(unsafe.Pointer) error { borrowRan = true; return nil }); !errors.Is(err, swiftgo.ErrForeignLibrary) || borrowRan {
		t.Fatalf("box1a.BorrowFor(lib2) = (%v, ran=%v), want (ErrForeignLibrary, false)", err, borrowRan)
	}
	if _, err := bp2Tag.ExecuteOn(box1a, 0, nil); !errors.Is(err, swiftgo.ErrForeignLibrary) {
		t.Fatalf("bp2Tag.ExecuteOn(box1a) = %v, want ErrForeignLibrary", err)
	}
	if _, err := bp1Tag.ExecuteOn(box2, 0, nil); !errors.Is(err, swiftgo.ErrForeignLibrary) {
		t.Fatalf("bp1Tag.ExecuteOn(box2) = %v, want ErrForeignLibrary", err)
	}

	// 2. Use-after-close on Value must fail with ErrClosed.
	if err := box1a.Close(); err != nil {
		t.Fatalf("box1a.Close: %v", err)
	}
	if _, err := box1a.Pointer(); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("box1a.Pointer after Close = %v, want ErrClosed", err)
	}
	if _, err := box1a.PointerFor(lib1); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("box1a.PointerFor after Close = %v, want ErrClosed", err)
	}
	if err := box1a.Borrow(func(unsafe.Pointer) error { borrowRan = true; return nil }); !errors.Is(err, swiftgo.ErrClosed) || borrowRan {
		t.Fatalf("box1a.Borrow after Close = (%v, ran=%v), want (ErrClosed, false)", err, borrowRan)
	}
	if _, err := bp1Tag.ExecuteOn(box1a, 0, nil); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("bp1Tag.ExecuteOn(closed box1a) = %v, want ErrClosed", err)
	}

	// 3. Use-after-close on Library must invalidate BoundPlans and live Values.
	if err := lib1.Close(); err != nil {
		t.Fatalf("lib1.Close: %v", err)
	}
	if _, err := bp1Add.Addr(); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("bp1Add.Addr after lib1.Close = %v, want ErrClosed", err)
	}
	if _, err := bp1Add.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(1), swiftcall.Int(2)}); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("bp1Add.Execute after lib1.Close = %v, want ErrClosed", err)
	}
	if _, err := bp1Tag.ExecuteOn(box1b, 0, nil); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("bp1Tag.ExecuteOn after lib1.Close = %v, want ErrClosed", err)
	}
	if err := box1b.Borrow(func(unsafe.Pointer) error { borrowRan = true; return nil }); !errors.Is(err, swiftgo.ErrClosed) || borrowRan {
		t.Fatalf("box1b.Borrow after lib1.Close = (%v, ran=%v), want (ErrClosed, false)", err, borrowRan)
	}
	if _, err := box1b.PointerFor(lib2); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("closed-library box1b.PointerFor(lib2) = %v, want ErrClosed", err)
	}
	if _, err := box2.PointerFor(lib1); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("box2.PointerFor(closed lib1) = %v, want ErrClosed", err)
	}
	if _, err := lib1.Resolve(symAdd); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("lib1.Resolve after Close = %v, want ErrClosed", err)
	}
	if _, err := lib1.Bind(planAdd); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("lib1.Bind after Close = %v, want ErrClosed", err)
	}
	if _, err := lib1.TypeByMangledName("Si"); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("lib1.TypeByMangledName after Close = %v, want ErrClosed", err)
	}
	if _, err := lib1.TypeByAccessor(symBoxMeta); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("lib1.TypeByAccessor after Close = %v, want ErrClosed", err)
	}
	if _, err := lib1.NewValue(boxType1, func(unsafe.Pointer) error { borrowRan = true; return nil }); !errors.Is(err, swiftgo.ErrClosed) || borrowRan {
		t.Fatalf("lib1.NewValue after Close = (%v, ran=%v), want (ErrClosed, false)", err, borrowRan)
	}

	callsAfter := readCounter(t, bpCallCount)
	if callsAfter != callsBefore {
		t.Fatalf("Swift callCount advanced from %d to %d during rejected closed/foreign operations", callsBefore, callsAfter)
	}

	// lib2 and box2 remain fully operational.
	if res, err := bp2Tag.ExecuteOn(box2, 0, nil); err != nil || int(res.R1) != 99 {
		t.Fatalf("box2.tag after lib1.Close = (%d, %v), want (99, nil)", int(res.R1), err)
	}
}

func TestThrowingPlanReleasesErrorAndUnwindsNewValue(t *testing.T) {
	libPath := buildFacadeFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	bpChecked, err := lib.Bind(planChecked)
	if err != nil {
		t.Fatalf("Bind checked: %v", err)
	}
	bpInitChecked, err := lib.Bind(planBoxInitChecked)
	if err != nil {
		t.Fatalf("Bind Box.init(checkedTag:): %v", err)
	}
	bpTag, err := lib.Bind(planBoxTag)
	if err != nil {
		t.Fatalf("Bind Box.tag: %v", err)
	}
	bpDeinit, err := lib.Bind(planGetDeinitCount)
	if err != nil {
		t.Fatalf("Bind deinitCount: %v", err)
	}
	boxType, err := lib.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor: %v", err)
	}

	res, err := bpChecked.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(21)})
	if err != nil || int(res.R1) != 42 {
		t.Fatalf("checked(21) = (%d, %v), want (42, nil)", int(res.R1), err)
	}

	neg := int64(-5)
	_, err = bpChecked.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(neg))})
	var swiftErr *swiftruntime.SwiftError
	if !errors.As(err, &swiftErr) || swiftErr.Ptr == 0 {
		t.Fatalf("checked(-5) err = %v, want *swiftruntime.SwiftError", err)
	}

	// Throwing indirect constructor via NewValue must unwind without running
	// the destroy witness over uninitialized storage or leaking its pin.
	deinitBefore := readCounter(t, bpDeinit)
	negTag := int64(-3)
	v, err := lib.NewValue(boxType, func(dst unsafe.Pointer) error {
		_, err := bpInitChecked.Execute(0, uintptr(dst), []swiftcall.Arg{swiftcall.Int(uintptr(negTag))})
		return err
	})
	if v != nil || !errors.As(err, &swiftErr) {
		t.Fatalf("NewValue(checkedTag: -3) = (%v, %v), want (nil, *SwiftError)", v, err)
	}
	if got := readCounter(t, bpDeinit); got != deinitBefore {
		t.Fatalf("deinitCount moved from %d to %d on failed constructor", deinitBefore, got)
	}

	// Successful throwing constructor initializes and destroys cleanly.
	okBox, err := lib.NewValue(boxType, func(dst unsafe.Pointer) error {
		_, err := bpInitChecked.Execute(0, uintptr(dst), []swiftcall.Arg{swiftcall.Int(7)})
		return err
	})
	if err != nil {
		t.Fatalf("NewValue(checkedTag: 7): %v", err)
	}
	if res, err := bpTag.ExecuteOn(okBox, 0, nil); err != nil || int(res.R1) != 7 {
		t.Fatalf("okBox.tag = (%d, %v), want (7, nil)", int(res.R1), err)
	}
	if err := okBox.Close(); err != nil {
		t.Fatalf("okBox.Close: %v", err)
	}
	if got := readCounter(t, bpDeinit); got != deinitBefore+1 {
		t.Fatalf("deinitCount after okBox.Close = %d, want %d", got, deinitBefore+1)
	}

	// Panic inside NewValue's init callback must unpin before propagating.
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected panic from NewValue initializer")
			}
		}()
		_, _ = lib.NewValue(boxType, func(unsafe.Pointer) error {
			panic("boom")
		})
	}()
	runtime.GC()
}

func TestTypesAdoptAndClone(t *testing.T) {
	libPath := buildFacadeFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	byName, err := lib.TypeByMangledName("10facadetest3BoxV")
	if err != nil {
		t.Fatalf("TypeByMangledName: %v", err)
	}
	byAcc, err := lib.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor: %v", err)
	}
	if byName.Pointer() != byAcc.Pointer() {
		t.Fatalf("TypeByMangledName (%#x) != TypeByAccessor (%#x)", byName.Pointer(), byAcc.Pointer())
	}
	if got := byAcc.Name(); got != "facadetest.Box" {
		t.Fatalf("Box type name = %q, want %q", got, "facadetest.Box")
	}

	// Cached second lookups agree.
	byName2, err := lib.TypeByMangledName("10facadetest3BoxV")
	if err != nil || byName2.Pointer() != byName.Pointer() {
		t.Fatalf("cached TypeByMangledName = (%#x, %v), want %#x", byName2.Pointer(), err, byName.Pointer())
	}
	byAcc2, err := lib.TypeByAccessor(symBoxMeta)
	if err != nil || byAcc2.Pointer() != byAcc.Pointer() {
		t.Fatalf("cached TypeByAccessor = (%#x, %v), want %#x", byAcc2.Pointer(), err, byAcc.Pointer())
	}

	// Adopt rejects nil and uninitialized ManagedValues.
	if _, err := lib.Adopt(nil); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("Adopt(nil) = %v, want ErrClosed", err)
	}
	intType, err := lib.TypeByMangledName("Si")
	if err != nil {
		t.Fatalf("TypeByMangledName(Si): %v", err)
	}
	rawMV, err := swiftruntime.NewManagedValue(intType)
	if err != nil {
		t.Fatalf("NewManagedValue: %v", err)
	}
	if _, err := lib.Adopt(rawMV); !errors.Is(err, swiftgo.ErrNotInitialized) {
		_ = rawMV.Destroy()
		t.Fatalf("Adopt(uninitialized) = %v, want ErrNotInitialized", err)
	}
	*(*int64)(rawMV.Pointer()) = 1234
	rawMV.SetInitialized()
	adopted, err := lib.Adopt(rawMV)
	if err != nil {
		_ = rawMV.Destroy()
		t.Fatalf("Adopt(initialized): %v", err)
	}
	if adopted.Library() != lib || adopted.Type().Pointer() != intType.Pointer() {
		_ = adopted.Close()
		t.Fatal("adopted value has wrong Library or Type")
	}
	var gotInt int64
	if err := adopted.Borrow(func(ptr unsafe.Pointer) error {
		gotInt = *(*int64)(ptr)
		return nil
	}); err != nil || gotInt != 1234 {
		_ = adopted.Close()
		t.Fatalf("adopted.Borrow = (%d, %v), want (1234, nil)", gotInt, err)
	}
	if err := adopted.Close(); err != nil {
		t.Fatalf("adopted.Close: %v", err)
	}

	// Clone retains the underlying Token so deinit runs only when both close.
	bpInit, err := lib.Bind(planBoxInit)
	if err != nil {
		t.Fatalf("Bind init: %v", err)
	}
	bpTag, err := lib.Bind(planBoxTag)
	if err != nil {
		t.Fatalf("Bind tag: %v", err)
	}
	bpDeinit, err := lib.Bind(planGetDeinitCount)
	if err != nil {
		t.Fatalf("Bind deinitCount: %v", err)
	}

	orig := makeBox(t, lib, bpInit, byAcc, 55)
	cloned, err := orig.Clone()
	if err != nil {
		_ = orig.Close()
		t.Fatalf("orig.Clone: %v", err)
	}
	before := readCounter(t, bpDeinit)
	if err := orig.Close(); err != nil {
		_ = cloned.Close()
		t.Fatalf("orig.Close: %v", err)
	}
	if got := readCounter(t, bpDeinit); got != before {
		_ = cloned.Close()
		t.Fatalf("deinitCount moved to %d after closing orig while clone still alive", got)
	}
	if res, err := bpTag.ExecuteOn(cloned, 0, nil); err != nil || int(res.R1) != 55 {
		_ = cloned.Close()
		t.Fatalf("cloned.tag = (%d, %v), want (55, nil)", int(res.R1), err)
	}
	if err := cloned.Close(); err != nil {
		t.Fatalf("cloned.Close: %v", err)
	}
	if got := readCounter(t, bpDeinit); got != before+1 {
		t.Fatalf("deinitCount after closing clone = %d, want %d", got, before+1)
	}
}

func TestConcurrentAccessAndClose(t *testing.T) {
	libPath := buildFacadeFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	boxType, err := lib.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor: %v", err)
	}
	bpAdd, err := lib.Bind(planAdd)
	if err != nil {
		t.Fatalf("Bind add: %v", err)
	}
	bpInit, err := lib.Bind(planBoxInit)
	if err != nil {
		t.Fatalf("Bind init: %v", err)
	}
	bpTag, err := lib.Bind(planBoxTag)
	if err != nil {
		t.Fatalf("Bind tag: %v", err)
	}

	box := makeBox(t, lib, bpInit, boxType, 77)
	defer box.Close()

	const workers = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 40; j++ {
				if _, err := lib.Resolve(symAdd); err != nil && !errors.Is(err, swiftgo.ErrClosed) {
					errCh <- err
					return
				}
				if _, err := lib.TypeByMangledName("Si"); err != nil && !errors.Is(err, swiftgo.ErrClosed) {
					errCh <- err
					return
				}
				if res, err := bpAdd.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(id)), swiftcall.Int(uintptr(j))}); err != nil {
					if !errors.Is(err, swiftgo.ErrClosed) {
						errCh <- err
						return
					}
				} else if int(res.R1) != id+j {
					errCh <- errors.New("unexpected add result")
					return
				}
				if res, err := bpTag.ExecuteOn(box, 0, nil); err != nil {
					if !errors.Is(err, swiftgo.ErrClosed) {
						errCh <- err
						return
					}
				} else if int(res.R1) != 77 {
					errCh <- errors.New("unexpected box.tag result")
					return
				}
				if j == 20 && id == 0 {
					_ = lib.Close()
				}
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent worker error: %v", err)
	}
	if !lib.Closed() {
		t.Fatal("lib should be closed after concurrent close")
	}
}

func TestBalance(t *testing.T) {
	libPath := buildFacadeFixture(t)
	lib, err := swiftgo.Open(libPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	boxType, err := lib.TypeByAccessor(symBoxMeta)
	if err != nil {
		t.Fatalf("TypeByAccessor: %v", err)
	}
	bpInit, err := lib.Bind(planBoxInit)
	if err != nil {
		t.Fatalf("Bind init: %v", err)
	}
	bpTag, err := lib.Bind(planBoxTag)
	if err != nil {
		t.Fatalf("Bind tag: %v", err)
	}
	bpChecked, err := lib.Bind(planChecked)
	if err != nil {
		t.Fatalf("Bind checked: %v", err)
	}
	bpDeinit, err := lib.Bind(planGetDeinitCount)
	if err != nil {
		t.Fatalf("Bind deinitCount: %v", err)
	}

	neg := int64(-1)
	balanced := func(n int) {
		before := readCounter(t, bpDeinit)
		for i := 0; i < n; i++ {
			v := makeBox(t, lib, bpInit, boxType, i)
			res, err := bpTag.ExecuteOn(v, 0, nil)
			if err != nil || int(res.R1) != i {
				_ = v.Close()
				t.Fatalf("tag(%d) = (%d, %v)", i, int(res.R1), err)
			}
			if err := v.Close(); err != nil {
				t.Fatalf("v.Close: %v", err)
			}
			if _, err := bpChecked.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(neg))}); err == nil {
				t.Fatal("checked(-1) unexpectedly succeeded")
			}
		}
		if got := readCounter(t, bpDeinit); got != before+n {
			t.Fatalf("balanced loop destroyed %d values, want %d", got-before, n)
		}
	}

	leaking := func(n int) {
		for i := 0; i < n; i++ {
			v := makeBox(t, lib, bpInit, boxType, i)
			// Discard unpins Go's Pinner without running Swift's destroy witness,
			// deliberately leaking the Swift Token heap allocation as Balance's
			// positive leak control.
			v.Discard()
		}
	}

	fixture.Balance(t, 400, balanced, leaking)
}

func TestBoundPlanCopiesErrorSlot(t *testing.T) {
	lib, err := swiftgo.Open(buildFacadeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	slot := swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1}
	bound, err := lib.Bind(swiftcall.Plan{Symbol: symChecked, ThrowKind: swiftcall.ThrowTypedIndirect, ErrorSlot: &slot})
	if err != nil {
		t.Fatal(err)
	}
	// No call is made. The fixture supplies a symbol for testing plan ownership.
	slot.Reg = 2
	if got := bound.Plan().ErrorSlot.Reg; got != 1 {
		t.Errorf("incoming slot mutation changed bound register to %d, want 1", got)
	}
	bound.Plan().ErrorSlot.Reg = 3
	if got := bound.Plan().ErrorSlot.Reg; got != 1 {
		t.Errorf("snapshot slot mutation changed bound register to %d, want 1", got)
	}
}

func TestValueMutate(t *testing.T) {
	lib, err := swiftgo.Open(buildFacadeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	typ, err := lib.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	newValue := func() *swiftgo.Value {
		t.Helper()
		v, err := lib.NewValue(typ, func(p unsafe.Pointer) error {
			*(*int64)(p) = 0
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { v.Close() })
		return v
	}
	v := newValue()
	if err := v.Mutate(nil); err == nil {
		t.Fatal("Mutate accepted a nil callback")
	}
	sentinel := errors.New("callback error")
	if err := v.Mutate(func(p unsafe.Pointer) error {
		*(*int64)(p) = 42
		return sentinel
	}); err != sentinel {
		t.Fatalf("Mutate error = %v, want %v", err, sentinel)
	}

	const workers, writes = 8, 100
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range writes {
				if err := v.Mutate(func(p unsafe.Pointer) error {
					*(*int64)(p)++
					return nil
				}); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	got, err := v.As(func(p unsafe.Pointer) (int64, error) { return *(*int64)(p), nil })
	if err != nil || got != 42+workers*writes {
		t.Fatalf("value = (%d, %v), want %d", got, err, 42+workers*writes)
	}

	closedOwner := newValue()
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
	for _, value := range []*swiftgo.Value{nil, {}, v, closedOwner} {
		if err := value.Mutate(func(unsafe.Pointer) error {
			t.Error("closed value callback ran")
			return nil
		}); !errors.Is(err, swiftgo.ErrClosed) {
			t.Errorf("Mutate error = %v, want ErrClosed", err)
		}
	}
}
