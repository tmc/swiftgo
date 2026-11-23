//go:build darwin && arm64

package swiftclosure

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
)

const (
	isoTrackedActorMetaSym       = "$s11isolatedany12TrackedActorCN"
	isoTrackedActorConformance   = "$s11isolatedany12TrackedActorCScAAAMc"
	isoMakeTrackedActorSym       = "$s11isolatedany16makeTrackedActoryAA0cD0CSiF"
	isoTrackedActorLiveCountSym  = "$s11isolatedany21trackedActorLiveCountSiyF"
	isoIsNonisolatedSym          = "$s11isolatedany13isNonisolatedySbSiyYAXEF"
	isoIsMainActorIsolatedSym    = "$s11isolatedany19isMainActorIsolatedySbSiyYAXEF"
	isoIsTrackedActorIsolatedSym = "$s11isolatedany22isTrackedActorIsolatedySbSiyYAXE_AA0cD0CtF"
	isoIsStringMainActorSym      = "$s11isolatedany31isStringGetterMainActorIsolatedySbSSyYAXEF"
	isoCallIsolatedAsyncTuSym    = "$s11isolatedany17callIsolatedAsyncyS2iyYbYAXEYaFTu"
	isoCallOnExpectedActorTuSym  = "$s11isolatedany27callIsolatedOnExpectedActoryS2iyYbYAXE_AA07TrackedF0CtYaFTu"
	isoInstallIsolatedSym        = "$s11isolatedany15installIsolatedyySiyYAcF"
	isoStoredIsMainActorSym      = "$s11isolatedany25storedIsMainActorIsolatedSbyF"
	isoStoredIsTrackedActorSym   = "$s11isolatedany28storedIsTrackedActorIsolatedySbAA0dE0CF"
	isoClearStoredIsolatedSym    = "$s11isolatedany19clearStoredIsolatedyyF"
)

var (
	isoOnce     sync.Once
	isoHandle   uintptr
	isoBuildErr error
)

type isoEnv struct {
	handle    uintptr
	actorPWT  uintptr
	asyncRT   *swiftasync.Runtime
	swiftRel  uintptr
	swiftRet  uintptr
	getWTAddr uintptr
}

func openISOEnv(t *testing.T) *isoEnv {
	t.Helper()
	isoOnce.Do(func() {
		dir, err := fixture.BuildAs("isolatedany", filepath.Join("testdata", "isolatedany.swift"))
		if err != nil {
			isoBuildErr = err
			return
		}
		h, err := dl.Dlopen(filepath.Join(dir, "libisolatedany.dylib"), dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			isoBuildErr = err
			return
		}
		isoHandle = h
	})
	if isoBuildErr != nil {
		fixture.SkipOrFail(t, "isolatedany fixture unavailable: %v", isoBuildErr)
	}
	coreH, err := dl.Dlopen(corePath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen libswiftCore: %v", err)
	}
	getWT, err := dl.Dlsym(coreH, "swift_getWitnessTable")
	if err != nil {
		t.Fatalf("dlsym swift_getWitnessTable: %v", err)
	}
	rel, err := dl.Dlsym(coreH, "swift_release")
	if err != nil {
		t.Fatalf("dlsym swift_release: %v", err)
	}
	ret, err := dl.Dlsym(coreH, "swift_retain")
	if err != nil {
		t.Fatalf("dlsym swift_retain: %v", err)
	}

	env := &isoEnv{
		handle:    isoHandle,
		swiftRel:  rel,
		swiftRet:  ret,
		getWTAddr: getWT,
	}
	meta := env.sym(t, isoTrackedActorMetaSym)
	conf := env.sym(t, isoTrackedActorConformance)
	r, err := swiftcall.Invoke(getWT, 0, 0, []swiftcall.Arg{
		swiftcall.Int(conf),
		swiftcall.Int(meta),
		swiftcall.Int(0),
	})
	if err != nil || r.R1 == 0 {
		t.Fatalf("swift_getWitnessTable(TrackedActor: Actor) = (%#x, %v)", r.R1, err)
	}
	env.actorPWT = r.R1

	art, err := swiftasync.Open()
	if err != nil {
		t.Fatalf("swiftasync.Open: %v", err)
	}
	t.Cleanup(func() { _ = art.Close() })
	env.asyncRT = art
	return env
}

func (e *isoEnv) sym(t *testing.T, name string) uintptr {
	t.Helper()
	p, err := dl.Dlsym(e.handle, name)
	if err != nil {
		t.Fatalf("dlsym(%s): %v", name, err)
	}
	return p
}

func (e *isoEnv) makeActor(t *testing.T, tag int) uintptr {
	t.Helper()
	r, err := swiftcall.Invoke(e.sym(t, isoMakeTrackedActorSym), 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(tag))})
	if err != nil || r.R1 == 0 {
		t.Fatalf("makeTrackedActor(%d) = (%#x, %v)", tag, r.R1, err)
	}
	return r.R1
}

func (e *isoEnv) release(obj uintptr) {
	swiftcall.Invoke(e.swiftRel, 0, 0, []swiftcall.Arg{swiftcall.Int(obj)})
}

func (e *isoEnv) liveActors(t *testing.T) int {
	t.Helper()
	r, err := swiftcall.Invoke(e.sym(t, isoTrackedActorLiveCountSym), 0, 0, nil)
	if err != nil {
		t.Fatalf("trackedActorLiveCount: %v", err)
	}
	return int(r.R1)
}

func (e *isoEnv) callBool(t *testing.T, sym string, args ...swiftcall.Arg) bool {
	t.Helper()
	r, err := swiftcall.Invoke(e.sym(t, sym), 0, 0, args)
	if err != nil {
		t.Fatalf("%s: %v", sym, err)
	}
	return (r.R1 & 1) != 0
}

func TestIsolatedAnyDefaultNonisolated(t *testing.T) {
	env := openISOEnv(t)

	esc, err := LendEscapingIntFunc(func() int { return 4242 })
	if err != nil {
		t.Fatalf("LendEscapingIntFunc: %v", err)
	}
	defer esc.Close()

	if actor, wt := esc.Isolation(); actor != 0 || wt != 0 {
		t.Fatalf("default Isolation() = (%#x, %#x), want (0, 0)", actor, wt)
	}
	if !env.callBool(t, isoIsNonisolatedSym, swiftcall.Int(esc.Function()), swiftcall.Int(esc.Context())) {
		t.Fatal("default escaping closure reported non-nil f.isolation")
	}
	if env.callBool(t, isoIsMainActorIsolatedSym, swiftcall.Int(esc.Function()), swiftcall.Int(esc.Context())) {
		t.Fatal("default escaping closure reported MainActor isolation")
	}

	fn, err := swiftasync.ReadFunction(env.sym(t, isoCallIsolatedAsyncTuSym))
	if err != nil {
		t.Fatalf("ReadFunction(callIsolatedAsync): %v", err)
	}
	plan := swiftasync.Plan{Symbol: "callIsolatedAsync", Args: 2, Result: swiftasync.ResultWord}
	got, err := env.asyncRT.CallWord(context.Background(), plan, fn, 0, esc.Function(), esc.Context())
	if err != nil {
		t.Fatalf("callIsolatedAsync(nonisolated): %v", err)
	}
	if got != 4242 {
		t.Fatalf("callIsolatedAsync(nonisolated) = %d, want 4242", got)
	}
}

func TestIsolatedAnyMainActorAndDetach(t *testing.T) {
	env := openISOEnv(t)
	liveBefore := EscapingContextsLive()

	esc, err := LendEscapingIntFunc(func() int { return 77 })
	if err != nil {
		t.Fatalf("LendEscapingIntFunc: %v", err)
	}
	if err := esc.SetMainActorIsolation(); err != nil {
		esc.Close()
		t.Fatalf("SetMainActorIsolation: %v", err)
	}
	actor, wt := esc.Isolation()
	if actor == 0 || wt == 0 {
		esc.Close()
		t.Fatalf("Isolation() after SetMainActorIsolation = (%#x, %#x), want non-zero", actor, wt)
	}

	if env.callBool(t, isoIsNonisolatedSym, swiftcall.Int(esc.Function()), swiftcall.Int(esc.Context())) {
		esc.Close()
		t.Fatal("MainActor closure reported f.isolation == nil")
	}
	if !env.callBool(t, isoIsMainActorIsolatedSym, swiftcall.Int(esc.Function()), swiftcall.Int(esc.Context())) {
		esc.Close()
		t.Fatal("MainActor closure did not match MainActor.shared")
	}

	// Verify EscapingString wrapper also supports SetMainActorIsolation.
	es, err := LendEscapingStringFunc(func() string { return "hi" })
	if err != nil {
		esc.Close()
		t.Fatalf("LendEscapingStringFunc: %v", err)
	}
	if err := es.SetMainActorIsolation(); err != nil {
		es.Close()
		esc.Close()
		t.Fatalf("EscapingString.SetMainActorIsolation: %v", err)
	}
	if !env.callBool(t, isoIsStringMainActorSym, swiftcall.Int(es.Function()), swiftcall.Int(es.Context())) {
		es.Close()
		esc.Close()
		t.Fatal("EscapingString MainActor closure did not match MainActor.shared")
	}
	es.Close()

	// Transfer to Swift via installIsolated + Detach and confirm Swift ARC
	// destroys the context cleanly when cleared.
	if _, err := swiftcall.Invoke(env.sym(t, isoInstallIsolatedSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(esc.Function()),
		swiftcall.Int(esc.Context()),
	}); err != nil {
		esc.Close()
		t.Fatalf("installIsolated: %v", err)
	}
	esc.Detach()
	if a, w := esc.Isolation(); a != 0 || w != 0 {
		t.Fatalf("Isolation() after Detach = (%#x, %#x), want (0, 0)", a, w)
	}
	if !env.callBool(t, isoStoredIsMainActorSym) {
		t.Fatal("stored detached closure lost MainActor isolation")
	}
	if esc.Destroyed() {
		t.Fatal("detached closure destroyed while still stored in Swift")
	}

	if _, err := swiftcall.Invoke(env.sym(t, isoClearStoredIsolatedSym), 0, 0, nil); err != nil {
		t.Fatalf("clearStoredIsolated: %v", err)
	}
	if !esc.Destroyed() {
		t.Fatal("detached closure was not destroyed after clearStoredIsolated")
	}
	if got := EscapingContextsLive(); got != liveBefore {
		t.Fatalf("EscapingContextsLive = %d, want %d", got, liveBefore)
	}
}

func TestIsolatedAnyCustomActorLifecycleAndExecution(t *testing.T) {
	env := openISOEnv(t)
	baseActors := env.liveActors(t)
	baseContexts := EscapingContextsLive()

	actorA := env.makeActor(t, 1)
	actorB := env.makeActor(t, 2)
	if got := env.liveActors(t) - baseActors; got != 2 {
		env.release(actorA)
		env.release(actorB)
		t.Fatalf("liveActors delta after creating 2 actors = %d, want 2", got)
	}

	esc, err := LendEscapingIntFunc(func() int { return 9001 })
	if err != nil {
		env.release(actorA)
		env.release(actorB)
		t.Fatalf("LendEscapingIntFunc: %v", err)
	}

	// Retain actorA inside the closure context, then drop Go's direct ref.
	if err := esc.SetIsolation(actorA, env.actorPWT); err != nil {
		esc.Close()
		env.release(actorA)
		env.release(actorB)
		t.Fatalf("SetIsolation(actorA): %v", err)
	}
	if a, w := esc.Isolation(); a != actorA || w != env.actorPWT {
		esc.Close()
		env.release(actorA)
		env.release(actorB)
		t.Fatalf("Isolation() = (%#x, %#x), want (%#x, %#x)", a, w, actorA, env.actorPWT)
	}

	// Verify Swift observes actorA === f.isolation and NOT actorB.
	if !env.callBool(t, isoIsTrackedActorIsolatedSym,
		swiftcall.Int(esc.Function()), swiftcall.Int(esc.Context()), swiftcall.Int(actorA)) {
		esc.Close()
		env.release(actorA)
		env.release(actorB)
		t.Fatal("isTrackedActorIsolated(esc, actorA) = false, want true")
	}
	if env.callBool(t, isoIsTrackedActorIsolatedSym,
		swiftcall.Int(esc.Function()), swiftcall.Int(esc.Context()), swiftcall.Int(actorB)) {
		esc.Close()
		env.release(actorA)
		env.release(actorB)
		t.Fatal("isTrackedActorIsolated(esc, actorB) = true, want false")
	}

	// Execute the closure via Swift's async executor switch onto actorA!
	fn, err := swiftasync.ReadFunction(env.sym(t, isoCallOnExpectedActorTuSym))
	if err != nil {
		esc.Close()
		env.release(actorA)
		env.release(actorB)
		t.Fatalf("ReadFunction(callIsolatedOnExpectedActor): %v", err)
	}
	plan := swiftasync.Plan{Symbol: "callIsolatedOnExpectedActor", Args: 3, Result: swiftasync.ResultWord}
	got, err := env.asyncRT.CallWord(context.Background(), plan, fn, 0, esc.Function(), esc.Context(), actorA)
	if err != nil {
		esc.Close()
		env.release(actorA)
		env.release(actorB)
		t.Fatalf("callIsolatedOnExpectedActor(actorA): %v", err)
	}
	if got != 9001 {
		esc.Close()
		env.release(actorA)
		env.release(actorB)
		t.Fatalf("callIsolatedOnExpectedActor = %d, want 9001", got)
	}

	// Drop Go's direct ref to actorA: context box must keep actorA alive.
	env.release(actorA)
	if got := env.liveActors(t) - baseActors; got != 2 {
		esc.Close()
		env.release(actorB)
		t.Fatalf("liveActors delta after dropping Go ref to actorA = %d, want 2 (context must retain actorA)", got)
	}

	// Replace isolation with actorB: actorA must be released and deinit immediately.
	if err := esc.SetIsolation(actorB, env.actorPWT); err != nil {
		esc.Close()
		env.release(actorB)
		t.Fatalf("SetIsolation(actorB): %v", err)
	}
	if got := env.liveActors(t) - baseActors; got != 1 {
		esc.Close()
		env.release(actorB)
		t.Fatalf("liveActors delta after replacing actorA with actorB = %d, want 1", got)
	}

	// Re-setting the same actorB must stay balanced (retain new before releasing old).
	if err := esc.SetIsolation(actorB, env.actorPWT); err != nil {
		esc.Close()
		env.release(actorB)
		t.Fatalf("re-SetIsolation(actorB): %v", err)
	}
	// Install in Swift, check stored isolation while actorB is held by Swift,
	// then drop Go's ref to actorB and Detach esc.
	if _, err := swiftcall.Invoke(env.sym(t, isoInstallIsolatedSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(esc.Function()),
		swiftcall.Int(esc.Context()),
	}); err != nil {
		esc.Close()
		env.release(actorB)
		t.Fatalf("installIsolated: %v", err)
	}
	if !env.callBool(t, isoStoredIsTrackedActorSym, swiftcall.Int(actorB)) {
		swiftcall.Invoke(env.sym(t, isoClearStoredIsolatedSym), 0, 0, nil)
		esc.Close()
		env.release(actorB)
		t.Fatal("storedIsTrackedActorIsolated(actorB) = false, want true")
	}
	env.release(actorB)
	esc.Detach()
	if got := env.liveActors(t) - baseActors; got != 1 {
		swiftcall.Invoke(env.sym(t, isoClearStoredIsolatedSym), 0, 0, nil)
		t.Fatalf("liveActors delta while detached closure stored in Swift = %d, want 1", got)
	}

	// Clearing Swift's stored closure triggers destroyContext, which releases actorB.
	if _, err := swiftcall.Invoke(env.sym(t, isoClearStoredIsolatedSym), 0, 0, nil); err != nil {
		t.Fatalf("clearStoredIsolated: %v", err)
	}
	if !esc.Destroyed() {
		t.Fatal("esc not destroyed after clearStoredIsolated")
	}
	if got := env.liveActors(t) - baseActors; got != 0 {
		t.Fatalf("liveActors delta after destroyContext = %d, want 0 (leaked actor)", got)
	}
	if got := EscapingContextsLive(); got != baseContexts {
		t.Fatalf("EscapingContextsLive = %d, want %d", got, baseContexts)
	}

	// Clearing isolation explicitly via SetIsolation(0, 0) also releases the actor.
	actorC := env.makeActor(t, 3)
	esc2, err := LendEscapingIntFunc(func() int { return 5 })
	if err != nil {
		env.release(actorC)
		t.Fatalf("LendEscapingIntFunc: %v", err)
	}
	defer esc2.Close()
	if err := esc2.SetIsolation(actorC, env.actorPWT); err != nil {
		env.release(actorC)
		t.Fatalf("SetIsolation(actorC): %v", err)
	}
	env.release(actorC)
	if got := env.liveActors(t) - baseActors; got != 1 {
		t.Fatalf("liveActors delta with actorC held by esc2 = %d, want 1", got)
	}
	if err := esc2.SetIsolation(0, 0); err != nil {
		t.Fatalf("SetIsolation(0, 0): %v", err)
	}
	if got := env.liveActors(t) - baseActors; got != 0 {
		t.Fatalf("liveActors delta after SetIsolation(0, 0) = %d, want 0", got)
	}
	if !env.callBool(t, isoIsNonisolatedSym, swiftcall.Int(esc2.Function()), swiftcall.Int(esc2.Context())) {
		t.Fatal("closure not nonisolated after SetIsolation(0, 0)")
	}
}

func TestIsolatedAnyGuardsAndConcurrency(t *testing.T) {
	var (
		nilEsc    *Escaping
		nilStr    *EscapingString
		nilStrArg *EscapingStringArg
		zeroStr   EscapingString
		zeroArg   EscapingStringArg
	)
	if err := nilEsc.SetIsolation(0, 0); err == nil {
		t.Fatal("nil *Escaping.SetIsolation succeeded, want error")
	}
	if err := nilEsc.SetMainActorIsolation(); err == nil {
		t.Fatal("nil *Escaping.SetMainActorIsolation succeeded, want error")
	}
	if a, w := nilEsc.Isolation(); a != 0 || w != 0 {
		t.Fatalf("nil *Escaping.Isolation = (%#x, %#x), want (0, 0)", a, w)
	}
	if err := nilStr.SetMainActorIsolation(); err == nil {
		t.Fatal("nil *EscapingString.SetMainActorIsolation succeeded, want error")
	}
	if err := zeroStr.SetIsolation(0, 0); err == nil {
		t.Fatal("zero EscapingString.SetIsolation succeeded, want error")
	}
	if a, w := nilStr.Isolation(); a != 0 || w != 0 {
		t.Fatalf("nil *EscapingString.Isolation = (%#x, %#x), want (0, 0)", a, w)
	}
	if err := nilStrArg.SetMainActorIsolation(); err == nil {
		t.Fatal("nil *EscapingStringArg.SetMainActorIsolation succeeded, want error")
	}
	if err := zeroArg.SetIsolation(0, 0); err == nil {
		t.Fatal("zero EscapingStringArg.SetIsolation succeeded, want error")
	}
	if a, w := nilStrArg.Isolation(); a != 0 || w != 0 {
		t.Fatalf("nil *EscapingStringArg.Isolation = (%#x, %#x), want (0, 0)", a, w)
	}

	esc, err := LendEscapingIntFunc(func() int { return 1 })
	if err != nil {
		t.Fatalf("LendEscapingIntFunc: %v", err)
	}
	if err := esc.SetIsolation(0x1234, 0); err == nil {
		esc.Close()
		t.Fatal("SetIsolation(non-zero, 0) succeeded, want error")
	}
	if err := esc.SetIsolation(0, 0x5678); err == nil {
		esc.Close()
		t.Fatal("SetIsolation(0, non-zero) succeeded, want error")
	}
	esc.Close()
	if err := esc.SetMainActorIsolation(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("SetMainActorIsolation after Close = %v, want ErrClosed", err)
	}
	if err := esc.SetIsolation(0, 0); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("SetIsolation after Close = %v, want ErrClosed", err)
	}
	if a, w := esc.Isolation(); a != 0 || w != 0 {
		t.Fatalf("Isolation after Close = (%#x, %#x), want (0, 0)", a, w)
	}

	// Concurrent SetMainActorIsolation / SetIsolation(0, 0) / Isolation / Close under -race.
	escRace, err := LendEscapingIntFunc(func() int { return 2 })
	if err != nil {
		t.Fatalf("LendEscapingIntFunc: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				if (id+j)%2 == 0 {
					_ = escRace.SetMainActorIsolation()
				} else {
					_ = escRace.SetIsolation(0, 0)
				}
				_, _ = escRace.Isolation()
			}
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		escRace.Close()
	}()
	wg.Wait()
}
