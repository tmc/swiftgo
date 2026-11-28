//go:build darwin && arm64

package swiftclosure

import (
	"debug/macho"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"
	"weak"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

var (
	evOnce     sync.Once
	evLib      string
	evBuildErr error

	evPressOnce sync.Once
	evPressLib  string
	evPressErr  error
)

func evProbe(t *testing.T) string {
	t.Helper()
	evOnce.Do(func() {
		dir, err := fixture.BuildAs("evprobe", filepath.Join("testdata", "escapingvalue.swift"))
		if err != nil {
			evBuildErr = err
			return
		}
		evLib = filepath.Join(dir, "libevprobe.dylib")
	})
	if evBuildErr != nil {
		fixture.SkipOrFail(t, "escaping value probe unavailable: %v", evBuildErr)
	}
	return evLib
}

func evPressureProbe(t *testing.T) string {
	t.Helper()
	evPressOnce.Do(func() {
		dir, err := fixture.BuildAs("evpressure", filepath.Join("testdata", "escapingvaluepressure.swift"), "-O")
		if err != nil {
			evPressErr = err
			return
		}
		evPressLib = filepath.Join(dir, "libevpressure.dylib")
	})
	if evPressErr != nil {
		fixture.SkipOrFail(t, "escaping value pressure probe unavailable: %v", evPressErr)
	}
	return evPressLib
}

const (
	evGenericBindingInitSym = "$s7evprobe14GenericBindingV3get3setACyxGxyc_yxctcfC"
	evGenericBindingMaSym   = "$s7evprobe14GenericBindingVMa"
	evResilientItemMaSym    = "$s7evprobe13ResilientItemVMa"
	evTrivialPairMaSym      = "$s7evprobe11TrivialPairVMa"

	evMakeItemSym      = "$s7evprobe17makeResilientItemyAA0cD0VSS_SitF"
	evReadItemLabelSym = "$s7evprobe22readResilientItemLabelySSAA0cD0VF"
	evReadItemCountSym = "$s7evprobe22readResilientItemCountySiAA0cD0VF"

	evInstallBindingASym = "$s7evprobe15installBindingAyyAA07GenericC0VySSGF"
	evCopyBindingAToBSym = "$s7evprobe15copyBindingAToByyF"
	evReplaceBindingASym = "$s7evprobe15replaceBindingAyyAA07GenericC0VySSGF"
	evGetBindingASym     = "$s7evprobe11getBindingASSyF"
	evGetBindingBSym     = "$s7evprobe11getBindingBSSyF"
	evSetBindingASym     = "$s7evprobe11setBindingAyySSF"
	evSetBindingBSym     = "$s7evprobe11setBindingByySSF"
	evClearBindingASym   = "$s7evprobe13clearBindingAyyF"
	evClearBindingBSym   = "$s7evprobe13clearBindingByyF"

	evInstallItemGetASym = "$s7evprobe15installItemGetAyyAA09ResilientC0VycF"
	evCopyItemGetAToBSym = "$s7evprobe15copyItemGetAToByyF"
	evCallItemGetASym    = "$s7evprobe12callItemGetAAA09ResilientC0VyF"
	evCallItemGetBSym    = "$s7evprobe12callItemGetBAA09ResilientC0VyF"
	evClearItemGetASym   = "$s7evprobe13clearItemGetAyyF"
	evClearItemGetBSym   = "$s7evprobe13clearItemGetByyF"

	evInstallItemSetSym = "$s7evprobe14installItemSetyyyAA09ResilientC0VcF"
	evCallItemSetSym    = "$s7evprobe11callItemSetyyAA09ResilientC0VF"
	evClearItemSetSym   = "$s7evprobe12clearItemSetyyF"

	evInstallItemConsumeSym = "$s7evprobe18installItemConsumeyyyAA09ResilientC0VncF"
	evCallItemConsumeSym    = "$s7evprobe15callItemConsumeyyAA09ResilientC0VnF"
	evClearItemConsumeSym   = "$s7evprobe16clearItemConsumeyyF"

	evInstallItemMapASym = "$s7evprobe15installItemMapAyyAA09ResilientC0VADcF"
	evCopyItemMapAToBSym = "$s7evprobe15copyItemMapAToByyF"
	evCallItemMapASym    = "$s7evprobe12callItemMapAyAA09ResilientC0VADF"
	evCallItemMapBSym    = "$s7evprobe12callItemMapByAA09ResilientC0VADF"
	evClearItemMapASym   = "$s7evprobe13clearItemMapAyyF"
	evClearItemMapBSym   = "$s7evprobe13clearItemMapByyF"

	evInstallItemConsumeMapSym = "$s7evprobe21installItemConsumeMapyyAA09ResilientC0VADncF"
	evCallItemConsumeMapSym    = "$s7evprobe18callItemConsumeMapyAA09ResilientC0VADnF"
	evClearItemConsumeMapSym   = "$s7evprobe19clearItemConsumeMapyyF"

	evInstallTrivialGetSym = "$s7evprobe17installTrivialGetyyAA0C4PairVycF"
	evCallTrivialGetSym    = "$s7evprobe14callTrivialGetAA0C4PairVyF"
	evClearTrivialGetSym   = "$s7evprobe15clearTrivialGetyyF"
	evReadTrivialPairASym  = "$s7evprobe16readTrivialPairAySiAA0cD0VF"
	evReadTrivialPairBSym  = "$s7evprobe16readTrivialPairBySiAA0cD0VF"

	evInstallStrGetSym        = "$s7evprobe13installStrGetyySSycF"
	evCallStrGetSym           = "$s7evprobe10callStrGetSSyF"
	evClearStrGetSym          = "$s7evprobe11clearStrGetyyF"
	evInstallStrSetSym        = "$s7evprobe13installStrSetyyySScF"
	evCallStrSetSym           = "$s7evprobe10callStrSetyySSF"
	evClearStrSetSym          = "$s7evprobe11clearStrSetyyF"
	evInstallStrConsumeSym    = "$s7evprobe17installStrConsumeyyySSncF"
	evCallStrConsumeSym       = "$s7evprobe14callStrConsumeyySSnF"
	evClearStrConsumeSym      = "$s7evprobe15clearStrConsumeyyF"
	evInstallStrMapSym        = "$s7evprobe13installStrMapyyS2ScF"
	evCallStrMapSym           = "$s7evprobe10callStrMapyS2SF"
	evClearStrMapSym          = "$s7evprobe11clearStrMapyyF"
	evInstallStrConsumeMapSym = "$s7evprobe20installStrConsumeMapyyS2SncF"
	evCallStrConsumeMapSym    = "$s7evprobe17callStrConsumeMapyS2SnF"
	evClearStrConsumeMapSym   = "$s7evprobe18clearStrConsumeMapyyF"

	evInstallFloatMixSym = "$s7evprobe15installFloatMixyyS2d_SitcF"
	evCallFloatMixSym    = "$s7evprobe12callFloatMixyS2d_SitF"
	evClearFloatMixSym   = "$s7evprobe13clearFloatMixyyF"

	evSelfThreadSym           = "$s7evprobe12evSelfThreadSiyF"
	evThreadErrorSym          = "$s7evprobe13evThreadErrorSiyF"
	evForeignGetBindingASym   = "$s7evprobe20evForeignGetBindingASSyF"
	evForeignSetBindingASym   = "$s7evprobe20evForeignSetBindingAyySSF"
	evForeignCallItemMapASym  = "$s7evprobe21evForeignCallItemMapAyAA09ResilientE0VADF"
	evForeignClearBindingASym = "$s7evprobe22evForeignClearBindingAyyF"
	evForeignClearItemMapASym = "$s7evprobe22evForeignClearItemMapAyyF"
)

type evEnv struct {
	rt          *swiftruntime.Runtime
	handle      uintptr
	stringType  swiftruntime.Type
	bindingType swiftruntime.Type
	itemType    swiftruntime.Type
	trivialType swiftruntime.Type
}

func openEVEnv(t *testing.T) *evEnv {
	t.Helper()
	lib := evProbe(t)
	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	if err := rt.Load(lib); err != nil {
		t.Fatal(err)
	}
	strType, err := rt.TypeBySymbol("$sSSN")
	if err != nil {
		t.Fatal(err)
	}
	env := &evEnv{rt: rt, handle: h, stringType: strType}

	r, err := swiftcall.Invoke(env.sym(t, evGenericBindingMaSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(0),
		swiftcall.Int(strType.Pointer()),
	})
	if err != nil {
		t.Fatal(err)
	}
	env.bindingType, err = rt.TypeFromPointer(r.R1)
	if err != nil {
		t.Fatal(err)
	}
	r, err = swiftcall.Invoke(env.sym(t, evResilientItemMaSym), 0, 0, []swiftcall.Arg{swiftcall.Int(0)})
	if err != nil {
		t.Fatal(err)
	}
	env.itemType, err = rt.TypeFromPointer(r.R1)
	if err != nil {
		t.Fatal(err)
	}
	r, err = swiftcall.Invoke(env.sym(t, evTrivialPairMaSym), 0, 0, []swiftcall.Arg{swiftcall.Int(0)})
	if err != nil {
		t.Fatal(err)
	}
	env.trivialType, err = rt.TypeFromPointer(r.R1)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func (e *evEnv) sym(t *testing.T, name string) uintptr {
	t.Helper()
	p, err := dl.Dlsym(e.handle, name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (e *evEnv) callVoid(t *testing.T, sym string, args ...swiftcall.Arg) {
	t.Helper()
	if _, err := swiftcall.Invoke(e.sym(t, sym), 0, 0, args); err != nil {
		t.Fatal(err)
	}
}

func (e *evEnv) installClosure(t *testing.T, sym string, c interface {
	Function() uintptr
	Context() uintptr
}) {
	t.Helper()
	e.callVoid(t, sym, swiftcall.Int(c.Function()), swiftcall.Int(c.Context()))
}

func (e *evEnv) newBinding(t *testing.T, getter, setter *Escaping) *swiftruntime.ManagedValue {
	t.Helper()
	mv, err := swiftruntime.NewManagedValue(e.bindingType)
	if err != nil {
		t.Fatal(err)
	}
	getCtx := getter.RetainContext()
	setCtx := setter.RetainContext()
	if getCtx == 0 || setCtx == 0 {
		mv.Discard()
		t.Fatal("RetainContext returned 0 for live closure")
	}
	if _, err := swiftcall.Invoke(e.sym(t, evGenericBindingInitSym), 0, uintptr(mv.Pointer()), []swiftcall.Arg{
		swiftcall.Int(getter.Function()),
		swiftcall.Int(getCtx),
		swiftcall.Int(setter.Function()),
		swiftcall.Int(setCtx),
		swiftcall.Int(e.stringType.Pointer()),
	}); err != nil {
		mv.Discard()
		t.Fatal(err)
	}
	mv.SetInitialized()
	return mv
}

func (e *evEnv) getString(t *testing.T, sym string) string {
	t.Helper()
	r, err := swiftcall.Invoke(e.sym(t, sym), 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := swiftstring.String{CountAndFlags: uint64(r.R1), Object: r.R2}
	defer func() {
		if err := s.Release(); err != nil {
			t.Fatal(err)
		}
	}()
	got, err := s.GoString()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (e *evEnv) setString(t *testing.T, sym, val string) {
	t.Helper()
	s, err := swiftstring.FromUTF8(val)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Release(); err != nil {
			t.Fatal(err)
		}
	}()
	e.callVoid(t, sym, swiftcall.Int(uintptr(s.CountAndFlags)), swiftcall.Int(s.Object))
}

func (e *evEnv) consumeString(t *testing.T, sym, val string) {
	t.Helper()
	s, err := swiftstring.FromUTF8(val)
	if err != nil {
		t.Fatal(err)
	}
	// Ownership of s transfers to Swift (@owned); do not release here.
	e.callVoid(t, sym, swiftcall.Int(uintptr(s.CountAndFlags)), swiftcall.Int(s.Object))
}

func (e *evEnv) makeItemInto(t *testing.T, dst unsafe.Pointer, label string, count int) error {
	s, err := swiftstring.FromUTF8(label)
	if err != nil {
		return err
	}
	defer s.Release()
	_, err = swiftcall.Invoke(e.sym(t, evMakeItemSym), 0, uintptr(dst), []swiftcall.Arg{
		swiftcall.Int(uintptr(s.CountAndFlags)),
		swiftcall.Int(s.Object),
		swiftcall.Int(uintptr(count)),
	})
	return err
}

func (e *evEnv) newItem(t *testing.T, label string, count int) *swiftruntime.ManagedValue {
	t.Helper()
	mv, err := swiftruntime.NewManagedValue(e.itemType)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.makeItemInto(t, mv.Pointer(), label, count); err != nil {
		mv.Discard()
		t.Fatal(err)
	}
	mv.SetInitialized()
	return mv
}

func (e *evEnv) readItem(t *testing.T, ptr unsafe.Pointer) (string, int) {
	t.Helper()
	rLabel, err := swiftcall.Invoke(e.sym(t, evReadItemLabelSym), 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(ptr))})
	if err != nil {
		t.Fatal(err)
	}
	s := swiftstring.String{CountAndFlags: uint64(rLabel.R1), Object: rLabel.R2}
	label, err := s.GoString()
	if relErr := s.Release(); relErr != nil {
		t.Fatal(relErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	rCount, err := swiftcall.Invoke(e.sym(t, evReadItemCountSym), 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(ptr))})
	if err != nil {
		t.Fatal(err)
	}
	return label, int(rCount.R1)
}

func (e *evEnv) itemFallback(t *testing.T) func(dst unsafe.Pointer) error {
	makeSym := e.sym(t, evMakeItemSym)
	return func(dst unsafe.Pointer) error {
		empty, err := swiftstring.FromUTF8("")
		if err != nil {
			return err
		}
		_, err = swiftcall.Invoke(makeSym, 0, uintptr(dst), []swiftcall.Arg{
			swiftcall.Int(uintptr(empty.CountAndFlags)),
			swiftcall.Int(empty.Object),
			swiftcall.Int(0),
		})
		return err
	}
}

func TestEscapingValueFrameLayout(t *testing.T) {
	var f Frame
	if got := unsafe.Sizeof(f); got != 152 {
		t.Fatalf("sizeof(Frame) = %d, want 152", got)
	}
	if got := unsafe.Offsetof(f.X); got != 0 {
		t.Fatalf("offsetof(Frame.X) = %d, want 0", got)
	}
	if got := unsafe.Offsetof(f.Ret); got != 64 {
		t.Fatalf("offsetof(Frame.Ret) = %d, want 64", got)
	}
	if got := unsafe.Offsetof(f.Ctx); got != 72 {
		t.Fatalf("offsetof(Frame.Ctx) = %d, want 72", got)
	}
	if got := unsafe.Offsetof(f.F); got != 80 {
		t.Fatalf("offsetof(Frame.F) = %d, want 80", got)
	}
	if got := unsafe.Offsetof(f.Err); got != 144 {
		t.Fatalf("offsetof(Frame.Err) = %d, want 144", got)
	}
}

func TestEscapingValueSymbolsAreTheMangledOnes(t *testing.T) {
	lib := evProbe(t)
	out, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		evGenericBindingInitSym, evGenericBindingMaSym, evResilientItemMaSym, evTrivialPairMaSym,
		evInstallBindingASym, evCopyBindingAToBSym, evReplaceBindingASym,
		evGetBindingASym, evGetBindingBSym, evSetBindingASym, evSetBindingBSym,
		evClearBindingASym, evClearBindingBSym,
		evInstallItemGetASym, evInstallItemSetSym, evInstallItemConsumeSym,
		evInstallItemMapASym, evInstallItemConsumeMapSym,
		evInstallTrivialGetSym, evInstallStrGetSym, evInstallStrSetSym,
		evInstallStrConsumeSym, evInstallStrMapSym, evInstallStrConsumeMapSym,
		evInstallFloatMixSym, evForeignGetBindingASym, evForeignSetBindingASym,
		evForeignCallItemMapASym, evForeignClearBindingASym, evForeignClearItemMapASym,
	} {
		if !strings.Contains(string(out), "_"+want) {
			t.Errorf("nm -gU does not report _%s", want)
		}
	}
	image, err := macho.Open(lib)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	libs, err := image.ImportedLibraries()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range libs {
		if strings.Contains(dep, "Foundation") || strings.Contains(dep, "SwiftUI") {
			t.Errorf("evprobe unexpectedly imports %s", dep)
		}
	}
}

func TestEscapingGenericBindingString(t *testing.T) {
	env := openEVEnv(t)
	startLive, startCtx, startDestroyed := EscapingLive(), EscapingContextsLive(), EscapingDestroyed()

	state := "initial"
	getter, err := LendEscapingIndirectStringFunc(func() string { return state })
	if err != nil {
		t.Fatal(err)
	}
	setter, err := LendEscapingIndirectStringArgFunc(Borrow, func(v string) { state = v })
	if err != nil {
		t.Fatal(err)
	}

	b := env.newBinding(t, getter, setter)
	env.callVoid(t, evInstallBindingASym, swiftcall.Int(uintptr(b.Pointer())))
	if err := b.Destroy(); err != nil {
		t.Fatal(err)
	}
	defer env.callVoid(t, evClearBindingASym)

	cases := []string{
		"",
		"short-ascii",
		"héllø世界",
		"nul\x00inside",
		strings.Repeat("heap-backed-binding-🌍-", 32),
	}
	for _, want := range cases {
		env.setString(t, evSetBindingASym, want)
		runtime.GC()
		if state != want {
			t.Fatalf("setter updated Go state to %q, want %q", state, want)
		}
		if got := env.getString(t, evGetBindingASym); got != want {
			t.Fatalf("getter returned %q, want %q", got, want)
		}
	}
	if err := getter.Err(); err != nil {
		t.Fatalf("getter.Err() = %v", err)
	}
	if err := setter.Err(); err != nil {
		t.Fatalf("setter.Err() = %v", err)
	}

	env.callVoid(t, evClearBindingASym)
	getter.Close()
	setter.Close()

	if !getter.Destroyed() || !setter.Destroyed() {
		t.Fatalf("destroyed getter=%v setter=%v, want both true", getter.Destroyed(), setter.Destroyed())
	}
	if got := EscapingLive(); got != startLive {
		t.Fatalf("EscapingLive = %d, want %d", got, startLive)
	}
	if got := EscapingContextsLive(); got != startCtx {
		t.Fatalf("EscapingContextsLive = %d, want %d", got, startCtx)
	}
	if got := EscapingDestroyed() - startDestroyed; got != 2 {
		t.Fatalf("EscapingDestroyed advanced by %d, want 2", got)
	}
}

func TestEscapingValueResultAndArgResilientStruct(t *testing.T) {
	env := openEVEnv(t)
	startLive, startCtx, startDestroyed := EscapingLive(), EscapingContextsLive(), EscapingDestroyed()

	// Validation: non-trivial result type requires an explicit zero initializer.
	if _, err := LendEscapingValueResultFunc(env.itemType, nil, func(unsafe.Pointer) error { return nil }); err == nil {
		t.Fatal("LendEscapingValueResultFunc accepted nil zero for non-trivial ResilientItem")
	}
	if _, err := LendEscapingValueArgFunc(env.itemType, Ownership(99), func(unsafe.Pointer) error { return nil }); err == nil {
		t.Fatal("LendEscapingValueArgFunc accepted invalid ownership")
	}

	// Trivial type with nil zero auto-zeroes the indirect result buffer on revocation.
	triv, err := LendEscapingValueResultFunc(env.trivialType, nil, func(dst unsafe.Pointer) error {
		words := unsafe.Slice((*int64)(dst), 2)
		words[0], words[1] = 17, 29
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	env.installClosure(t, evInstallTrivialGetSym, triv)
	mvTriv, err := swiftruntime.NewManagedValue(env.trivialType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(env.sym(t, evCallTrivialGetSym), 0, uintptr(mvTriv.Pointer()), nil); err != nil {
		mvTriv.Discard()
		t.Fatal(err)
	}
	mvTriv.SetInitialized()
	ra, err := swiftcall.Invoke(env.sym(t, evReadTrivialPairASym), 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(mvTriv.Pointer()))})
	if err != nil {
		t.Fatal(err)
	}
	rb, err := swiftcall.Invoke(env.sym(t, evReadTrivialPairBSym), 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(mvTriv.Pointer()))})
	if err != nil {
		t.Fatal(err)
	}
	if int(ra.R1) != 17 || int(rb.R1) != 29 {
		t.Fatalf("trivial pair = (%d, %d), want (17, 29)", ra.R1, rb.R1)
	}
	_ = mvTriv.Destroy()

	// Revoke trivial getter and verify auto-zero writes (0, 0) instead of garbage.
	triv.Close()
	mvTrivZero, err := swiftruntime.NewManagedValue(env.trivialType)
	if err != nil {
		t.Fatal(err)
	}
	// Pre-poison the buffer so only an explicit zero write produces (0, 0).
	words := unsafe.Slice((*int64)(mvTrivZero.Pointer()), 2)
	words[0], words[1] = 0x5555, 0x6666
	if _, err := swiftcall.Invoke(env.sym(t, evCallTrivialGetSym), 0, uintptr(mvTrivZero.Pointer()), nil); err != nil {
		mvTrivZero.Discard()
		t.Fatal(err)
	}
	mvTrivZero.SetInitialized()
	ra, _ = swiftcall.Invoke(env.sym(t, evReadTrivialPairASym), 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(mvTrivZero.Pointer()))})
	rb, _ = swiftcall.Invoke(env.sym(t, evReadTrivialPairBSym), 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(mvTrivZero.Pointer()))})
	if int(ra.R1) != 0 || int(rb.R1) != 0 {
		t.Fatalf("revoked trivial pair = (%d, %d), want (0, 0)", ra.R1, rb.R1)
	}
	_ = mvTrivZero.Destroy()
	env.callVoid(t, evClearTrivialGetSym)

	// Non-trivial () -> ResilientItem via VWT / constructor into x8.
	longLabel := strings.Repeat("resilient-item-🌟-", 16)
	itemGet, err := LendEscapingValueResultFunc(env.itemType, env.itemFallback(t), func(dst unsafe.Pointer) error {
		return env.makeItemInto(t, dst, longLabel, 42)
	})
	if err != nil {
		t.Fatal(err)
	}
	env.installClosure(t, evInstallItemGetASym, itemGet)
	mvOut, err := swiftruntime.NewManagedValue(env.itemType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(env.sym(t, evCallItemGetASym), 0, uintptr(mvOut.Pointer()), nil); err != nil {
		mvOut.Discard()
		t.Fatal(err)
	}
	mvOut.SetInitialized()
	gotLabel, gotCount := env.readItem(t, mvOut.Pointer())
	if gotLabel != longLabel || gotCount != 42 {
		t.Fatalf("itemGet = (%q, %d), want (%q, 42)", gotLabel, gotCount, longLabel)
	}
	_ = mvOut.Destroy()
	itemGet.Close()
	env.callVoid(t, evClearItemGetASym)

	// Borrowed (ResilientItem) -> Void and Consuming (consuming ResilientItem) -> Void.
	var sawBorrowed, sawConsumed string
	var sawBorrowedCount, sawConsumedCount int
	itemSet, err := LendEscapingValueArgFunc(env.itemType, Borrow, func(arg unsafe.Pointer) error {
		sawBorrowed, sawBorrowedCount = env.readItem(t, arg)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	itemConsume, err := LendEscapingValueArgFunc(env.itemType, Consume, func(arg unsafe.Pointer) error {
		sawConsumed, sawConsumedCount = env.readItem(t, arg)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	env.installClosure(t, evInstallItemSetSym, itemSet)
	env.installClosure(t, evInstallItemConsumeSym, itemConsume)

	inBorrowed := env.newItem(t, "borrowed-"+longLabel, 7)
	env.callVoid(t, evCallItemSetSym, swiftcall.Int(uintptr(inBorrowed.Pointer())))
	// Borrowed input is still owned by Go and must remain readable and destroyable.
	stillLabel, stillCount := env.readItem(t, inBorrowed.Pointer())
	if stillLabel != "borrowed-"+longLabel || stillCount != 7 {
		t.Fatalf("borrowed input corrupted after callback: (%q, %d)", stillLabel, stillCount)
	}
	if err := inBorrowed.Destroy(); err != nil {
		t.Fatal(err)
	}

	inConsumed := env.newItem(t, "consumed-"+longLabel, 9)
	env.callVoid(t, evCallItemConsumeSym, swiftcall.Int(uintptr(inConsumed.Pointer())))
	// Swift consumed inConsumed (@in) and our Consume wrapper destroyed it.
	inConsumed.Discard()

	if sawBorrowed != "borrowed-"+longLabel || sawBorrowedCount != 7 {
		t.Fatalf("itemSet saw (%q, %d)", sawBorrowed, sawBorrowedCount)
	}
	if sawConsumed != "consumed-"+longLabel || sawConsumedCount != 9 {
		t.Fatalf("itemConsume saw (%q, %d)", sawConsumed, sawConsumedCount)
	}

	// Revoked Consume callback must still destroy the incoming @in value without crashing.
	itemConsume.Close()
	inRevoked := env.newItem(t, "revoked-consumed-"+longLabel, 11)
	env.callVoid(t, evCallItemConsumeSym, swiftcall.Int(uintptr(inRevoked.Pointer())))
	inRevoked.Discard()
	if !errors.Is(itemConsume.Err(), ErrRevoked) {
		t.Fatalf("revoked itemConsume.Err() = %v, want ErrRevoked", itemConsume.Err())
	}

	itemSet.Close()
	env.callVoid(t, evClearItemSetSym)
	env.callVoid(t, evClearItemConsumeSym)

	// (ResilientItem) -> ResilientItem under Borrow and Consume.
	itemMap, err := LendEscapingValueFunc(env.itemType, env.itemType, Borrow, env.itemFallback(t), func(dst, arg unsafe.Pointer) error {
		l, c := env.readItem(t, arg)
		return env.makeItemInto(t, dst, "mapped:"+l, c+100)
	})
	if err != nil {
		t.Fatal(err)
	}
	itemConsumeMap, err := LendEscapingValueFunc(env.itemType, env.itemType, Consume, env.itemFallback(t), func(dst, arg unsafe.Pointer) error {
		l, c := env.readItem(t, arg)
		return env.makeItemInto(t, dst, "cmap:"+l, c*2)
	})
	if err != nil {
		t.Fatal(err)
	}
	env.installClosure(t, evInstallItemMapASym, itemMap)
	env.installClosure(t, evInstallItemConsumeMapSym, itemConsumeMap)

	srcB := env.newItem(t, longLabel, 5)
	dstB, err := swiftruntime.NewManagedValue(env.itemType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(env.sym(t, evCallItemMapASym), 0, uintptr(dstB.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(srcB.Pointer()))}); err != nil {
		t.Fatal(err)
	}
	dstB.SetInitialized()
	if l, c := env.readItem(t, dstB.Pointer()); l != "mapped:"+longLabel || c != 105 {
		t.Fatalf("itemMap = (%q, %d), want (%q, 105)", l, c, "mapped:"+longLabel)
	}
	_ = dstB.Destroy()
	_ = srcB.Destroy()

	srcC := env.newItem(t, longLabel, 6)
	dstC, err := swiftruntime.NewManagedValue(env.itemType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(env.sym(t, evCallItemConsumeMapSym), 0, uintptr(dstC.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(srcC.Pointer()))}); err != nil {
		t.Fatal(err)
	}
	srcC.Discard()
	dstC.SetInitialized()
	if l, c := env.readItem(t, dstC.Pointer()); l != "cmap:"+longLabel || c != 12 {
		t.Fatalf("itemConsumeMap = (%q, %d), want (%q, 12)", l, c, "cmap:"+longLabel)
	}
	_ = dstC.Destroy()

	itemMap.Close()
	itemConsumeMap.Close()
	env.callVoid(t, evClearItemMapASym)
	env.callVoid(t, evClearItemConsumeMapSym)

	if got := EscapingLive(); got != startLive {
		t.Fatalf("EscapingLive = %d, want %d", got, startLive)
	}
	if got := EscapingContextsLive(); got != startCtx {
		t.Fatalf("EscapingContextsLive = %d, want %d", got, startCtx)
	}
	if got := EscapingDestroyed() - startDestroyed; got != 6 {
		t.Fatalf("EscapingDestroyed advanced by %d, want 6", got)
	}
}

func TestEscapingDirectStringShapesAndOwnership(t *testing.T) {
	env := openEVEnv(t)
	startLive, startCtx, startDestroyed := EscapingLive(), EscapingContextsLive(), EscapingDestroyed()

	heapStr := strings.Repeat("direct-string-🚀-", 24)
	get, err := LendEscapingStringFunc(func() string { return heapStr })
	if err != nil {
		t.Fatal(err)
	}
	var gotBorrow, gotConsume string
	setBorrow, err := LendEscapingStringArgFunc(func(s string) { gotBorrow = s })
	if err != nil {
		t.Fatal(err)
	}
	setConsume, err := LendEscapingStringArgFuncWithOwnership(Consume, func(s string) { gotConsume = s })
	if err != nil {
		t.Fatal(err)
	}
	mapBorrow, err := LendEscapingStringMapFunc(Borrow, func(s string) string { return "b:" + s })
	if err != nil {
		t.Fatal(err)
	}
	mapConsume, err := LendEscapingStringMapFunc(Consume, func(s string) string { return "c:" + s })
	if err != nil {
		t.Fatal(err)
	}

	env.installClosure(t, evInstallStrGetSym, get)
	env.installClosure(t, evInstallStrSetSym, setBorrow)
	env.installClosure(t, evInstallStrConsumeSym, setConsume)
	env.installClosure(t, evInstallStrMapSym, mapBorrow)
	env.installClosure(t, evInstallStrConsumeMapSym, mapConsume)

	if got := env.getString(t, evCallStrGetSym); got != heapStr {
		t.Fatalf("callStrGet = %q, want %q", got, heapStr)
	}
	env.setString(t, evCallStrSetSym, heapStr)
	if gotBorrow != heapStr {
		t.Fatalf("callStrSet saw %q, want %q", gotBorrow, heapStr)
	}
	env.consumeString(t, evCallStrConsumeSym, heapStr)
	if gotConsume != heapStr {
		t.Fatalf("callStrConsume saw %q, want %q", gotConsume, heapStr)
	}

	// Borrowed (String) -> String
	inB, err := swiftstring.FromUTF8(heapStr)
	if err != nil {
		t.Fatal(err)
	}
	rB, err := swiftcall.Invoke(env.sym(t, evCallStrMapSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(inB.CountAndFlags)), swiftcall.Int(inB.Object),
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = inB.Release()
	outB := swiftstring.String{CountAndFlags: uint64(rB.R1), Object: rB.R2}
	sB, err := outB.GoString()
	_ = outB.Release()
	if err != nil || sB != "b:"+heapStr {
		t.Fatalf("callStrMap = %q (err=%v), want %q", sB, err, "b:"+heapStr)
	}

	// Consuming (consuming String) -> String
	inC, err := swiftstring.FromUTF8(heapStr)
	if err != nil {
		t.Fatal(err)
	}
	rC, err := swiftcall.Invoke(env.sym(t, evCallStrConsumeMapSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(inC.CountAndFlags)), swiftcall.Int(inC.Object),
	})
	if err != nil {
		t.Fatal(err)
	}
	// inC was consumed by Swift/closure.
	outC := swiftstring.String{CountAndFlags: uint64(rC.R1), Object: rC.R2}
	sC, err := outC.GoString()
	_ = outC.Release()
	if err != nil || sC != "c:"+heapStr {
		t.Fatalf("callStrConsumeMap = %q (err=%v), want %q", sC, err, "c:"+heapStr)
	}

	// Revoke consuming map and confirm revoked call returns empty String and consumes arg cleanly.
	mapConsume.Close()
	inRev, err := swiftstring.FromUTF8(heapStr)
	if err != nil {
		t.Fatal(err)
	}
	rRev, err := swiftcall.Invoke(env.sym(t, evCallStrConsumeMapSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(inRev.CountAndFlags)), swiftcall.Int(inRev.Object),
	})
	if err != nil {
		t.Fatal(err)
	}
	outRev := swiftstring.String{CountAndFlags: uint64(rRev.R1), Object: rRev.R2}
	sRev, err := outRev.GoString()
	_ = outRev.Release()
	if err != nil || sRev != "" {
		t.Fatalf("revoked callStrConsumeMap = %q (err=%v), want empty", sRev, err)
	}
	if !errors.Is(mapConsume.Err(), ErrRevoked) {
		t.Fatalf("mapConsume.Err() = %v, want ErrRevoked", mapConsume.Err())
	}

	get.Close()
	setBorrow.Close()
	setConsume.Close()
	mapBorrow.Close()
	env.callVoid(t, evClearStrGetSym)
	env.callVoid(t, evClearStrSetSym)
	env.callVoid(t, evClearStrConsumeSym)
	env.callVoid(t, evClearStrMapSym)
	env.callVoid(t, evClearStrConsumeMapSym)

	if got := EscapingLive(); got != startLive {
		t.Fatalf("EscapingLive = %d, want %d", got, startLive)
	}
	if got := EscapingContextsLive(); got != startCtx {
		t.Fatalf("EscapingContextsLive = %d, want %d", got, startCtx)
	}
	if got := EscapingDestroyed() - startDestroyed; got != 5 {
		t.Fatalf("EscapingDestroyed advanced by %d, want 5", got)
	}
}

func TestEscapingFrameFloatAndInt(t *testing.T) {
	env := openEVEnv(t)
	startCtx := EscapingContextsLive()

	c, err := LendEscapingFrameFunc(func(f *Frame) error {
		x := math.Float64frombits(f.F[0])
		n := int(f.X[0])
		f.F[0] = math.Float64bits(x*float64(n) + 0.5)
		return nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	env.installClosure(t, evInstallFloatMixSym, c)

	r, err := swiftcall.Invoke(env.sym(t, evCallFloatMixSym), 0, 0, []swiftcall.Arg{
		swiftcall.Float(math.Float64bits(3.25)),
		swiftcall.Int(4),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := math.Float64frombits(uint64(r.F[0][0])); got != 13.5 {
		t.Fatalf("callFloatMix(3.25, 4) = %v, want 13.5", got)
	}

	c.Close()
	r, err = swiftcall.Invoke(env.sym(t, evCallFloatMixSym), 0, 0, []swiftcall.Arg{
		swiftcall.Float(math.Float64bits(3.25)),
		swiftcall.Int(4),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := math.Float64frombits(uint64(r.F[0][0])); got != 0 {
		t.Fatalf("revoked callFloatMix = %v, want 0", got)
	}
	if !errors.Is(c.Err(), ErrRevoked) {
		t.Fatalf("c.Err() = %v, want ErrRevoked", c.Err())
	}
	env.callVoid(t, evClearFloatMixSym)
	if !c.Destroyed() || EscapingContextsLive() != startCtx {
		t.Fatalf("float frame context did not retire cleanly: destroyed=%v live=%d want=%d", c.Destroyed(), EscapingContextsLive(), startCtx)
	}
}

func TestEscapingValueForeignThreadAndDestroy(t *testing.T) {
	env := openEVEnv(t)
	startLive, startCtx, startDestroyed := EscapingLive(), EscapingContextsLive(), EscapingDestroyed()

	selfThread := func() int {
		r, err := swiftcall.Invoke(env.sym(t, evSelfThreadSym), 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return int(r.R1)
	}
	checkThreadErr := func() {
		t.Helper()
		r, err := swiftcall.Invoke(env.sym(t, evThreadErrorSym), 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.R1 != 0 {
			t.Fatalf("pthread error = %d", r.R1)
		}
	}

	home := selfThread()
	var getThread, setThread, mapThread atomic.Int64
	var stateMu sync.Mutex
	state := "from-home"

	getter, err := LendEscapingIndirectStringFunc(func() string {
		getThread.Store(int64(selfThread()))
		stateMu.Lock()
		defer stateMu.Unlock()
		return state
	})
	if err != nil {
		t.Fatal(err)
	}
	setter, err := LendEscapingIndirectStringArgFunc(Borrow, func(v string) {
		setThread.Store(int64(selfThread()))
		stateMu.Lock()
		state = v
		stateMu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}

	b := env.newBinding(t, getter, setter)
	env.callVoid(t, evInstallBindingASym, swiftcall.Int(uintptr(b.Pointer())))
	_ = b.Destroy()

	payload := strings.Repeat("foreign-thread-string-🌐-", 16)
	env.setString(t, evForeignSetBindingASym, payload)
	checkThreadErr()
	got := env.getString(t, evForeignGetBindingASym)
	checkThreadErr()
	if got != payload {
		t.Fatalf("foreign binding round-trip = %q, want %q", got, payload)
	}
	if setThread.Load() == 0 || setThread.Load() == int64(home) {
		t.Fatalf("setter thread = %#x, home = %#x: did not run on foreign pthread", setThread.Load(), home)
	}
	if getThread.Load() == 0 || getThread.Load() == int64(home) {
		t.Fatalf("getter thread = %#x, home = %#x: did not run on foreign pthread", getThread.Load(), home)
	}

	// Revoke on home thread, invoke on foreign thread, then destroy on foreign thread.
	getter.Close()
	setter.Close()
	if getter.Destroyed() || setter.Destroyed() {
		t.Fatal("Close destroyed contexts still owned by foreign bindingA")
	}
	if gotRev := env.getString(t, evForeignGetBindingASym); gotRev != "" {
		t.Fatalf("revoked foreign getter = %q, want empty", gotRev)
	}
	checkThreadErr()
	if !errors.Is(getter.Err(), ErrRevoked) {
		t.Fatalf("getter.Err() = %v, want ErrRevoked", getter.Err())
	}
	env.callVoid(t, evForeignClearBindingASym)
	checkThreadErr()
	if !getter.Destroyed() || !setter.Destroyed() {
		t.Fatalf("foreign clear did not destroy contexts: getter=%v setter=%v", getter.Destroyed(), setter.Destroyed())
	}

	// Also verify (ResilientItem) -> ResilientItem on foreign pthread + foreign destroy.
	itemMap, err := LendEscapingValueFunc(env.itemType, env.itemType, Borrow, env.itemFallback(t), func(dst, arg unsafe.Pointer) error {
		mapThread.Store(int64(selfThread()))
		l, c := env.readItem(t, arg)
		return env.makeItemInto(t, dst, "fg:"+l, c+1)
	})
	if err != nil {
		t.Fatal(err)
	}
	env.installClosure(t, evInstallItemMapASym, itemMap)

	in := env.newItem(t, payload, 19)
	out, err := swiftruntime.NewManagedValue(env.itemType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(env.sym(t, evForeignCallItemMapASym), 0, uintptr(out.Pointer()), []swiftcall.Arg{
		swiftcall.Int(uintptr(in.Pointer())),
	}); err != nil {
		t.Fatal(err)
	}
	out.SetInitialized()
	checkThreadErr()
	if l, c := env.readItem(t, out.Pointer()); l != "fg:"+payload || c != 20 {
		t.Fatalf("foreign itemMap = (%q, %d), want (%q, 20)", l, c, "fg:"+payload)
	}
	if mapThread.Load() == 0 || mapThread.Load() == int64(home) {
		t.Fatalf("itemMap thread = %#x, home = %#x", mapThread.Load(), home)
	}
	_ = out.Destroy()
	_ = in.Destroy()

	itemMap.Close()
	env.callVoid(t, evForeignClearItemMapASym)
	checkThreadErr()
	if !itemMap.Destroyed() {
		t.Fatal("foreign clear did not destroy itemMap context")
	}

	if EscapingLive() != startLive || EscapingContextsLive() != startCtx || EscapingDestroyed()-startDestroyed != 3 {
		t.Fatalf("final counts live=%d/%d ctx=%d/%d destroyed=%d/3",
			EscapingLive(), startLive, EscapingContextsLive(), startCtx, EscapingDestroyed()-startDestroyed)
	}
}

func TestEscapingValuePanicIsContained(t *testing.T) {
	if os.Getenv("SWIFTCLOSURE_EV_PANIC") == "1" {
		containEscapingValuePanics(t)
		return
	}
	if evProbe(t) == "" {
		t.Skip("evprobe unavailable")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestEscapingValuePanicIsContained$", "-test.v")
	cmd.Env = append(os.Environ(), "SWIFTCLOSURE_EV_PANIC=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("panicking escaping value closure was not contained: %v\n%s", err, out)
	}
}

func containEscapingValuePanics(t *testing.T) {
	env := openEVEnv(t)
	sentinel := errors.New("boom-sentinel")

	// 1. Panic inside indirect String getter (() -> @out String): returns empty, wraps error, stays failed.
	var runs int
	getter, err := LendEscapingIndirectStringFunc(func() string {
		runs++
		panic(sentinel)
	})
	if err != nil {
		t.Fatal(err)
	}
	setter, err := LendEscapingIndirectStringArgFunc(Borrow, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	b := env.newBinding(t, getter, setter)
	env.callVoid(t, evInstallBindingASym, swiftcall.Int(uintptr(b.Pointer())))
	_ = b.Destroy()

	if got := env.getString(t, evGetBindingASym); got != "" {
		t.Fatalf("panicking indirect getter = %q, want empty", got)
	}
	if !errors.Is(getter.Err(), sentinel) {
		t.Fatalf("getter.Err() = %v, want wrapped %v", getter.Err(), sentinel)
	}
	// Second invocation must stay failed without re-running fn.
	if got := env.getString(t, evGetBindingASym); got != "" {
		t.Fatalf("second call after panic = %q, want empty", got)
	}
	if runs != 1 {
		t.Fatalf("panicked getter ran %d times, want 1", runs)
	}
	getter.Close()
	setter.Close()
	env.callVoid(t, evClearBindingASym)

	// 2. Panic inside consuming (ResilientItem) -> ResilientItem: destroys consumed arg & writes valid fallback.
	itemCM, err := LendEscapingValueFunc(env.itemType, env.itemType, Consume, env.itemFallback(t), func(dst, arg unsafe.Pointer) error {
		panic("item-consume-panic")
	})
	if err != nil {
		t.Fatal(err)
	}
	env.installClosure(t, evInstallItemConsumeMapSym, itemCM)
	in := env.newItem(t, strings.Repeat("panic-arg-", 16), 5)
	out, err := swiftruntime.NewManagedValue(env.itemType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(env.sym(t, evCallItemConsumeMapSym), 0, uintptr(out.Pointer()), []swiftcall.Arg{
		swiftcall.Int(uintptr(in.Pointer())),
	}); err != nil {
		t.Fatal(err)
	}
	in.Discard()
	out.SetInitialized()
	if l, c := env.readItem(t, out.Pointer()); l != "" || c != 0 {
		t.Fatalf("panicking itemConsumeMap = (%q, %d), want (\"\", 0)", l, c)
	}
	_ = out.Destroy()
	if itemCM.Err() == nil || !strings.Contains(itemCM.Err().Error(), "item-consume-panic") {
		t.Fatalf("itemCM.Err() = %v, want item-consume-panic", itemCM.Err())
	}
	itemCM.Close()
	env.callVoid(t, evClearItemConsumeMapSym)

	// 3. Panic inside consuming direct (String) -> String.
	strCM, err := LendEscapingStringMapFunc(Consume, func(string) string {
		panic("str-consume-panic")
	})
	if err != nil {
		t.Fatal(err)
	}
	env.installClosure(t, evInstallStrConsumeMapSym, strCM)
	inS, err := swiftstring.FromUTF8(strings.Repeat("panic-str-", 16))
	if err != nil {
		t.Fatal(err)
	}
	rS, err := swiftcall.Invoke(env.sym(t, evCallStrConsumeMapSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(inS.CountAndFlags)), swiftcall.Int(inS.Object),
	})
	if err != nil {
		t.Fatal(err)
	}
	outS := swiftstring.String{CountAndFlags: uint64(rS.R1), Object: rS.R2}
	sVal, err := outS.GoString()
	_ = outS.Release()
	if err != nil || sVal != "" {
		t.Fatalf("panicking strConsumeMap = %q (err=%v), want empty", sVal, err)
	}
	if strCM.Err() == nil || !strings.Contains(strCM.Err().Error(), "str-consume-panic") {
		t.Fatalf("strCM.Err() = %v, want str-consume-panic", strCM.Err())
	}
	strCM.Close()
	env.callVoid(t, evClearStrConsumeMapSym)

	// 4. Returned Go error from LendEscapingValueResultFunc writes fallback into x8.
	wantErr := errors.New("builder-failed")
	errGet, err := LendEscapingValueResultFunc(env.itemType, env.itemFallback(t), func(dst unsafe.Pointer) error {
		return wantErr
	})
	if err != nil {
		t.Fatal(err)
	}
	env.installClosure(t, evInstallItemGetASym, errGet)
	outErr, err := swiftruntime.NewManagedValue(env.itemType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(env.sym(t, evCallItemGetASym), 0, uintptr(outErr.Pointer()), nil); err != nil {
		t.Fatal(err)
	}
	outErr.SetInitialized()
	if l, c := env.readItem(t, outErr.Pointer()); l != "" || c != 0 {
		t.Fatalf("erroring itemGet = (%q, %d), want (\"\", 0)", l, c)
	}
	_ = outErr.Destroy()
	if !errors.Is(errGet.Err(), wantErr) {
		t.Fatalf("errGet.Err() = %v, want %v", errGet.Err(), wantErr)
	}
	errGet.Close()
	env.callVoid(t, evClearItemGetASym)
}

func TestEscapingValueTrampolineKeepsCalleeSavedRegisters(t *testing.T) {
	lib := evPressureProbe(t)
	const (
		pressureSym = "$s10evpressure10evPressureySiSS_SSS7itF"
		installSym  = "$s10evpressure20evInstallPressureGetyyAA0D4ItemVycF"
		clearSym    = "$s10evpressure18evClearPressureGetyyF"
		makeSym     = "$s10evpressure16makePressureItemyAA0cD0VSS_SitF"
		itemMaSym   = "$s10evpressure12PressureItemVMa"
	)

	dis, err := exec.Command("objdump", "-d", "--disassemble-symbols=_"+pressureSym, lib).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dis), "mov\tx27,") {
		t.Skipf("this build of evPressure keeps nothing in x27 across the callback:\n%s", dis)
	}

	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if err := rt.Load(lib); err != nil {
		t.Fatal(err)
	}
	sym := func(name string) uintptr {
		p, err := dl.Dlsym(h, name)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	rMa, err := swiftcall.Invoke(sym(itemMaSym), 0, 0, []swiftcall.Arg{swiftcall.Int(0)})
	if err != nil {
		t.Fatal(err)
	}
	itemType, err := rt.TypeFromPointer(rMa.R1)
	if err != nil {
		t.Fatal(err)
	}
	makeFn := sym(makeSym)
	buildItem := func(dst unsafe.Pointer, label string, count int) error {
		s, err := swiftstring.FromUTF8(label)
		if err != nil {
			return err
		}
		defer s.Release()
		_, err = swiftcall.Invoke(makeFn, 0, uintptr(dst), []swiftcall.Arg{
			swiftcall.Int(uintptr(s.CountAndFlags)),
			swiftcall.Int(s.Object),
			swiftcall.Int(uintptr(count)),
		})
		return err
	}

	const answer = 100
	e, err := LendEscapingValueResultFunc(
		itemType,
		func(dst unsafe.Pointer) error { return buildItem(dst, "", 0) },
		func(dst unsafe.Pointer) error { return buildItem(dst, "pressure-heap-item-string", answer) },
	)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if _, err := swiftcall.Invoke(sym(installSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(e.Function()), swiftcall.Int(e.Context()),
	}); err != nil {
		t.Fatal(err)
	}
	defer swiftcall.Invoke(sym(clearSym), 0, 0, nil)

	const inV = "a string well past the fifteen byte inline limit"
	const inW = "and a second one, also heap backed, to raise the pressure"
	argV, err := swiftstring.FromUTF8(inV)
	if err != nil {
		t.Fatal(err)
	}
	defer argV.Release()
	argW, err := swiftstring.FromUTF8(inW)
	if err != nil {
		t.Fatal(err)
	}
	defer argW.Release()

	a, b, c, d, ee, g, hh := 2, 4, 6, 8, 10, 12, 14
	before := EscapingRevoked()
	r, err := swiftcall.Invoke(sym(pressureSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(argV.CountAndFlags)), swiftcall.Int(argV.Object),
		swiftcall.Int(uintptr(argW.CountAndFlags)), swiftcall.Int(argW.Object),
		swiftcall.Int(uintptr(a)), swiftcall.Int(uintptr(b)), swiftcall.Int(uintptr(c)),
		swiftcall.Int(uintptr(d)), swiftcall.Int(uintptr(ee)), swiftcall.Int(uintptr(g)),
		swiftcall.Int(uintptr(hh)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Err(); err != nil {
		t.Fatalf("pressure closure failed: %v", err)
	}
	if n := EscapingRevoked() - before; n != 0 {
		t.Fatalf("%d invocations found no closure", n)
	}
	bytes := 0
	for _, u := range []byte(inV + inW) {
		bytes += int(u)
	}
	want := 2*answer + 2*bytes + a*2 + b*3 + c*5 + d*7 + ee*11 + g*13 + hh*17
	if got := int(r.R1); got != want {
		t.Fatalf("evPressure = %d, want %d (callee-saved register clobbered across escapingValueTrampoline)", got, want)
	}
}

// TestEscapingValueStatefulLifecycleAndBalance exercises the complete bounded
// lifecycle:
//
//	create -> install -> invoke -> copy foreign owner -> replace ->
//	close Go owner -> GC (captured Go state collected) ->
//	invoke retained revoked (even across slot reuse) ->
//	drop foreign owner -> GC -> exact context retirement
//
// and gates heap/ARC/context balance with internal/fixture.Balance.
func TestEscapingValueStatefulLifecycleAndBalance(t *testing.T) {
	env := openEVEnv(t)

	t.Run("GenericBindingLifecycle", func(t *testing.T) {
		startLive := EscapingLive()
		startCtx := EscapingContextsLive()
		startDestroyed := EscapingDestroyed()
		startRevoked := EscapingRevoked()

		type capture struct {
			val string
			pad [4096]byte
		}

		// 1. Create (construct inside a helper so only the lent closures retain cap1)
		makeGen1 := func() (*Escaping, *Escaping, weak.Pointer[capture]) {
			c := &capture{val: strings.Repeat("gen1-binding-value-", 4)}
			g, err := LendEscapingIndirectStringFunc(func() string { return c.val })
			if err != nil {
				t.Fatal(err)
			}
			s, err := LendEscapingIndirectStringArgFunc(Borrow, func(v string) { c.val = v })
			if err != nil {
				t.Fatal(err)
			}
			return g, s, weak.Make(c)
		}
		get1, set1, weakCap1 := makeGen1()

		if EscapingLive()-startLive != 2 || EscapingContextsLive()-startCtx != 2 {
			t.Fatalf("after create: live=%d ctx=%d, want +2/+2", EscapingLive()-startLive, EscapingContextsLive()-startCtx)
		}

		// 2. Install into foreign owner slot A
		b1 := env.newBinding(t, get1, set1)
		env.callVoid(t, evInstallBindingASym, swiftcall.Int(uintptr(b1.Pointer())))
		if err := b1.Destroy(); err != nil {
			t.Fatal(err)
		}

		// 3. Invoke via slot A
		updated1 := strings.Repeat("gen1-updated-✨-", 8)
		env.setString(t, evSetBindingASym, updated1)
		if got := env.getString(t, evGetBindingASym); got != updated1 {
			t.Fatalf("invoke A = %q, want %q", got, updated1)
		}

		// 4. Copy foreign owner (slot B retains the same getter+setter contexts)
		env.callVoid(t, evCopyBindingAToBSym)
		if got := env.getString(t, evGetBindingBSym); got != updated1 {
			t.Fatalf("invoke copied B = %q, want %q", got, updated1)
		}

		// 5. Close Go owner of gen1 -> drops lent funcs immediately while slot B still holds contexts.
		get1.Close()
		set1.Close()
		if EscapingLive() != startLive {
			t.Fatalf("after close Go owner: EscapingLive = %d, want %d", EscapingLive(), startLive)
		}
		if get1.Destroyed() || set1.Destroyed() {
			t.Fatal("Close destroyed contexts while foreign slots A and B still hold them")
		}
		if EscapingContextsLive()-startCtx != 2 {
			t.Fatalf("after close Go owner: EscapingContextsLive delta = %d, want 2", EscapingContextsLive()-startCtx)
		}

		// 6. Replace slot A with gen2 (which reuses gen1's freed registry slots!)
		state2 := strings.Repeat("gen2-replacement-🔥-", 8)
		get2, err := LendEscapingIndirectStringFunc(func() string { return state2 })
		if err != nil {
			t.Fatal(err)
		}
		set2, err := LendEscapingIndirectStringArgFunc(Borrow, func(v string) { state2 = v })
		if err != nil {
			t.Fatal(err)
		}
		b2 := env.newBinding(t, get2, set2)
		env.callVoid(t, evReplaceBindingASym, swiftcall.Int(uintptr(b2.Pointer())))
		if err := b2.Destroy(); err != nil {
			t.Fatal(err)
		}
		// Prove slot reuse occurred (gen1 slots were popped LIFO by gen2).
		s1a, s1b := get1.token>>32, set1.token>>32
		s2a, s2b := get2.token>>32, set2.token>>32
		if s2a != s1b && s2a != s1a && s2b != s1b && s2b != s1a {
			t.Fatalf("gen2 slots (%d,%d) did not reuse gen1 slots (%d,%d)", s2a, s2b, s1a, s1b)
		}

		// GC must be able to collect cap1 now even though Swift slot B still retains gen1's contexts.
		for i := 0; i < 6 && weakCap1.Value() != nil; i++ {
			runtime.GC()
		}
		if weakCap1.Value() != nil {
			t.Fatal("Go state captured by closed closure was not collected while foreign owner retained context")
		}

		// 7. Invoke retained revoked foreign copy (slot B) -> must NOT reach gen2, must return empty & ErrRevoked!
		if got := env.getString(t, evGetBindingBSym); got != "" {
			t.Fatalf("retained revoked B getter = %q, want empty", got)
		}
		env.setString(t, evSetBindingBSym, "must-not-reach-gen2")
		if got := env.getString(t, evGetBindingASym); got != state2 {
			t.Fatalf("live replacement A corrupted to %q, want %q", got, state2)
		}
		if !errors.Is(get1.Err(), ErrRevoked) || !errors.Is(set1.Err(), ErrRevoked) {
			t.Fatalf("revoked errors get1=%v set1=%v, want ErrRevoked for both", get1.Err(), set1.Err())
		}
		if got := EscapingRevoked() - startRevoked; got != 2 {
			t.Fatalf("EscapingRevoked delta = %d, want 2", got)
		}

		// 8. Drop retained foreign owner B -> gen1 contexts must retire immediately.
		env.callVoid(t, evClearBindingBSym)
		if !get1.Destroyed() || !set1.Destroyed() {
			t.Fatalf("after dropping foreign B: destroyed get1=%v set1=%v, want both true", get1.Destroyed(), set1.Destroyed())
		}
		if get1.Context() != 0 || set1.Context() != 0 || get1.RetainContext() != 0 {
			t.Fatal("destroyed closure still handed out non-zero context")
		}
		if EscapingContextsLive()-startCtx != 2 {
			t.Fatalf("with only gen2 live: EscapingContextsLive delta = %d, want 2", EscapingContextsLive()-startCtx)
		}

		// 9. Close gen2 and drop slot A -> GC -> exact zero residual.
		get2.Close()
		set2.Close()
		env.callVoid(t, evClearBindingASym)
		runtime.GC()

		if !get2.Destroyed() || !set2.Destroyed() {
			t.Fatalf("after dropping foreign A: destroyed get2=%v set2=%v, want both true", get2.Destroyed(), set2.Destroyed())
		}
		if EscapingLive() != startLive {
			t.Fatalf("final EscapingLive = %d, want %d", EscapingLive(), startLive)
		}
		if EscapingContextsLive() != startCtx {
			t.Fatalf("final EscapingContextsLive = %d, want %d", EscapingContextsLive(), startCtx)
		}
		if EscapingDestroyed()-startDestroyed != 4 {
			t.Fatalf("final EscapingDestroyed delta = %d, want 4", EscapingDestroyed()-startDestroyed)
		}
	})

	t.Run("BalanceGenericBindingAndConsume", func(t *testing.T) {
		startLive := EscapingLive()
		startCtx := EscapingContextsLive()
		startDestroyed := EscapingDestroyed()

		longText := strings.Repeat("balance-heap-string-🚀-", 12)
		const cycles = 320

		// Balanced loop runs the full lifecycle (create -> install -> invoke ->
		// copy -> replace -> close -> invoke revoked -> drop) plus a consuming
		// ResilientItem map call, leaving zero contexts and zero heap strings behind.
		balanced := func(n int) {
			for i := 0; i < n; i++ {
				state := longText
				g1, err := LendEscapingIndirectStringFunc(func() string { return state })
				if err != nil {
					t.Fatal(err)
				}
				s1, err := LendEscapingIndirectStringArgFunc(Borrow, func(v string) { state = v })
				if err != nil {
					t.Fatal(err)
				}
				b1 := env.newBinding(t, g1, s1)
				env.callVoid(t, evInstallBindingASym, swiftcall.Int(uintptr(b1.Pointer())))
				_ = b1.Destroy()
				env.setString(t, evSetBindingASym, longText)
				if got := env.getString(t, evGetBindingASym); got != longText {
					t.Fatalf("balanced get = %q", got)
				}
				env.callVoid(t, evCopyBindingAToBSym)
				g1.Close()
				s1.Close()

				// Invoke retained revoked copy B.
				_ = env.getString(t, evGetBindingBSym)
				env.setString(t, evSetBindingBSym, longText)
				env.callVoid(t, evClearBindingASym)
				env.callVoid(t, evClearBindingBSym)

				// Also exercise consuming (ResilientItem) -> ResilientItem end-to-end.
				cm, err := LendEscapingValueFunc(env.itemType, env.itemType, Consume, env.itemFallback(t), func(dst, arg unsafe.Pointer) error {
					l, c := env.readItem(t, arg)
					return env.makeItemInto(t, dst, l, c+1)
				})
				if err != nil {
					t.Fatal(err)
				}
				env.installClosure(t, evInstallItemConsumeMapSym, cm)
				in := env.newItem(t, longText, i)
				out, err := swiftruntime.NewManagedValue(env.itemType)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := swiftcall.Invoke(env.sym(t, evCallItemConsumeMapSym), 0, uintptr(out.Pointer()), []swiftcall.Arg{
					swiftcall.Int(uintptr(in.Pointer())),
				}); err != nil {
					t.Fatal(err)
				}
				in.Discard()
				out.SetInitialized()
				_ = out.Destroy()
				cm.Close()
				env.callVoid(t, evClearItemConsumeMapSym)
			}
		}

		// Deliberately leaking control: allocates an unclosed heap-backed String
		// per cycle so fixture.Balance proves its malloc-block observer is sensitive.
		var leaked []swiftstring.String
		leaking := func(n int) {
			for i := 0; i < n; i++ {
				s, err := swiftstring.FromUTF8(longText)
				if err != nil {
					t.Fatal(err)
				}
				leaked = append(leaked, s)
			}
		}
		defer func() {
			for _, s := range leaked {
				_ = s.Release()
			}
		}()

		fixture.Balance(t, cycles, balanced, leaking)

		if got := EscapingLive(); got != startLive {
			t.Fatalf("after Balance: EscapingLive = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			t.Fatalf("after Balance: EscapingContextsLive = %d, want %d", got, startCtx)
		}
		// 1 warmup window + 8 measured windows = 9 windows * (cycles/8) * 3 contexts per cycle.
		wantDestroyed := uint64(9 * (cycles / 8) * 3)
		if got := EscapingDestroyed() - startDestroyed; got != wantDestroyed {
			t.Fatalf("after Balance: EscapingDestroyed delta = %d, want %d", got, wantDestroyed)
		}
	})
}
