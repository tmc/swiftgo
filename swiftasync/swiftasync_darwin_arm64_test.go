//go:build darwin && arm64

package swiftasync_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftmainloop"
	"github.com/tmc/swiftgo/swiftruntime"
)

func init() { runtime.LockOSThread() }

var (
	fixtureLib string
	mainLoop   *swiftmainloop.Loop
)

func TestMain(m *testing.M) {
	runtime.LockOSThread()
	src := filepath.Join("testdata", "asyncfixture.swift")
	dir, err := fixture.BuildAs("swiftasyncfixture", src)
	if err != nil {
		fmt.Fprintf(os.Stderr, "swiftasync fixture: %v\n", err)
		os.Exit(1)
	}
	fixtureLib = filepath.Join(dir, "libswiftasyncfixture.dylib")

	mainLoop, err = swiftmainloop.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "swiftmainloop: %v\n", err)
		os.Exit(1)
	}

	code := make(chan int, 1)
	go func() {
		c := m.Run()
		mainLoop.Stop()
		code <- c
	}()

	if err := mainLoop.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "swiftmainloop.Run: %v\n", err)
		os.Exit(1)
	}
	os.Exit(<-code)
}

const (
	symResetCounters         = "$s17swiftasyncfixture13resetCountersyyF"
	symReadVoidCount         = "$s17swiftasyncfixture13readVoidCountSiyF"
	symReadErrorDeinits      = "$s17swiftasyncfixture16readErrorDeinitsSiyF"
	symReadWorkerDeinits     = "$s17swiftasyncfixture17readWorkerDeinitsSiyF"
	symReadLastBodyThread    = "$s17swiftasyncfixture18readLastBodyThreadSiyF"
	symBodyRanOnThisThread   = "$s17swiftasyncfixture19bodyRanOnThisThreadSbyF"
	symReadActorCompleted    = "$s17swiftasyncfixture18readActorCompletedSiyF"
	symReadActorOverlaps     = "$s17swiftasyncfixture17readActorOverlapsSiyF"
	symReadActorReenters     = "$s17swiftasyncfixture17readActorReentersSiyF"
	symReadMainRuns          = "$s17swiftasyncfixture12readMainRunsSiyF"
	symReadOffMainRuns       = "$s17swiftasyncfixture15readOffMainRunsSiyF"
	symReadMainResumedOnMain = "$s17swiftasyncfixture017readMainResumedOnC0SiyF"
	symReadMainResumedOff    = "$s17swiftasyncfixture018readMainResumedOffC0SiyF"

	symAsyncWrapAFP       = "$s17swiftasyncfixture9asyncWrapyS2iYaFTu"
	symAsyncYieldAFP      = "$s17swiftasyncfixture10asyncYieldyS2iYaFTu"
	symAsyncVoidAFP       = "$s17swiftasyncfixture9asyncVoidyySiYaFTu"
	symAsyncThrowsAFP     = "$s17swiftasyncfixture11asyncThrowsyS2iYaKFTu"
	symAsyncCancelPollAFP = "$s17swiftasyncfixture15asyncCancelPollyS2iYaFTu"

	symAsyncPairMeta          = "$s17swiftasyncfixture9AsyncPairVMa"
	symAsyncPairCode          = "$s17swiftasyncfixture9AsyncPairV4codeSivg"
	symAsyncMakePairAFP       = "$s17swiftasyncfixture13asyncMakePairyAA05AsyncD0VSi_SitYaFTu"
	symAsyncMakePairThrowsAFP = "$s17swiftasyncfixture19asyncMakePairThrowsyAA05AsyncD0VSi_SitYaKFTu"
	symAsyncPairSpecializeAFP = "$s17swiftasyncfixture9AsyncPairV10specializeyACSi_SitYaKFZTu"

	symMakeWorker    = "$s17swiftasyncfixture10makeWorkeryAA05AsyncC0CSiF"
	symWorkerStepAFP = "$s17swiftasyncfixture11AsyncWorkerC4stepyS2iYaKFTu"

	symMakeCounter       = "$s17swiftasyncfixture11makeCounterAA05AsyncC0CyF"
	symCounterStepAFP    = "$s17swiftasyncfixture12AsyncCounterC4stepyS2iYaFTjTu"
	symCounterYieldAFP   = "$s17swiftasyncfixture12AsyncCounterC9stepYieldyS2iYaFTjTu"
	symCounterCancelAFP  = "$s17swiftasyncfixture12AsyncCounterC14stepCancelPollyS2iYaFTjTu"
	symMainStepAFP       = "$s17swiftasyncfixture8mainStepyS2iYaFTu"
	symMainYieldAFP      = "$s17swiftasyncfixture9mainYieldyS2iYaFTu"
	symMainCancelPollAFP = "$s17swiftasyncfixture14mainCancelPollyS2iYaFTu"
)

func openTestRuntime(t *testing.T) (*swiftasync.Runtime, *swiftruntime.Runtime) {
	t.Helper()
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	if err := rt.Load(fixtureLib); err != nil {
		rt.Close()
		t.Fatalf("rt.Load(%s): %v", fixtureLib, err)
	}
	conc, err := swiftruntime.OpenConcurrency()
	if err != nil {
		rt.Close()
		t.Fatalf("swiftruntime.OpenConcurrency: %v", err)
	}
	art, err := swiftasync.New(rt, conc)
	if err != nil {
		rt.Close()
		t.Fatalf("swiftasync.New: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := art.Shutdown(ctx); err != nil {
			t.Errorf("swiftasync.Shutdown: %v", err)
		}
		rt.Close()
	})
	return art, rt
}

var fixtureSymCache struct {
	mu     sync.Mutex
	handle uintptr
	syms   map[string]uintptr
}

func fixtureSym(t *testing.T, name string) uintptr {
	t.Helper()
	fixtureSymCache.mu.Lock()
	defer fixtureSymCache.mu.Unlock()
	if fixtureSymCache.handle == 0 {
		h, err := dl.Dlopen(fixtureLib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			t.Fatalf("dlopen: %v", err)
		}
		fixtureSymCache.handle = h
		fixtureSymCache.syms = make(map[string]uintptr)
	}
	if p, ok := fixtureSymCache.syms[name]; ok {
		return p
	}
	p, err := dl.Dlsym(fixtureSymCache.handle, name)
	if err != nil {
		t.Fatalf("dlsym(%s): %v", name, err)
	}
	fixtureSymCache.syms[name] = p
	return p
}

func syncCallInt(t *testing.T, sym string, args ...uintptr) int {
	t.Helper()
	var block [7]uintptr
	copy(block[:], args)
	r1, _, _, _, err := swiftcall.Call(fixtureSym(t, sym), 0, &block, len(args))
	if err != nil {
		t.Fatalf("syncCall(%s): %v", sym, err)
	}
	return int(r1)
}

func syncCallVoid(t *testing.T, sym string) {
	t.Helper()
	var block [7]uintptr
	if _, _, _, _, err := swiftcall.Call(fixtureSym(t, sym), 0, &block, 0); err != nil {
		t.Fatalf("syncCall(%s): %v", sym, err)
	}
}

type balanceCapture struct {
	t       *testing.T
	fatals  []string
	errors  []string
	skipped []string
}

func (b *balanceCapture) Helper()                         { b.t.Helper() }
func (b *balanceCapture) Errorf(format string, a ...any)  { b.errors = append(b.errors, fmt.Sprintf(format, a...)) }
func (b *balanceCapture) Fatalf(format string, a ...any)  { b.fatals = append(b.fatals, fmt.Sprintf(format, a...)) }
func (b *balanceCapture) Skipf(format string, a ...any)   { b.skipped = append(b.skipped, fmt.Sprintf(format, a...)) }

// assertAsyncBalance runs fixture.Balance and retries only when an ambient
// negative malloc delta (such as libdispatch retiring an idle Swift concurrency
// worker thread) pulls a single leaking-control window below fixture.Balance's
// min-window threshold. Any balanced-loop leak fails immediately without retry.
func assertAsyncBalance(t *testing.T, n int, balanced, leaking func(n int)) {
	t.Helper()
	const maxAttempts = 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		var cap balanceCapture
		cap.t = t
		fixture.Balance(&cap, n, balanced, leaking)
		if len(cap.skipped) > 0 {
			t.Skip(cap.skipped[0])
			return
		}
		if len(cap.errors) > 0 {
			t.Fatal(cap.errors[0])
			return
		}
		if len(cap.fatals) == 0 {
			return
		}
		msg := cap.fatals[0]
		if attempt < maxAttempts && strings.Contains(msg, "the measurement cannot see a leak it was handed") {
			t.Logf("assertAsyncBalance attempt %d/%d: leaking control obscured by ambient malloc reclamation; retrying: %s", attempt, maxAttempts, msg)
			runtime.GC()
			continue
		}
		t.Fatal(msg)
		return
	}
}

func TestAsyncWrapAndYield(t *testing.T) {
	art, _ := openTestRuntime(t)
	ctx := context.Background()

	wrapFn, err := art.Lookup(symAsyncWrapAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncWrap): %v", err)
	}
	got, err := art.CallWord(ctx, swiftasync.Plan{Symbol: "asyncWrap", Args: 1, Result: swiftasync.ResultWord}, wrapFn, 0, 41)
	if err != nil {
		t.Fatalf("CallWord(asyncWrap): %v", err)
	}
	if int(got) != 42 {
		t.Fatalf("asyncWrap(41) = %d, want 42", int(got))
	}

	// Pin this goroutine to verify Swift resumes on a thread Go did not create.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	yieldFn, err := art.Lookup(symAsyncYieldAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncYield): %v", err)
	}
	got, err = art.CallWord(ctx, swiftasync.Plan{Symbol: "asyncYield", Args: 1, Result: swiftasync.ResultWord}, yieldFn, 0, 7)
	if err != nil {
		t.Fatalf("CallWord(asyncYield): %v", err)
	}
	if int(got) != 22 {
		t.Fatalf("asyncYield(7) = %d, want 22", int(got))
	}
	if syncCallInt(t, symReadLastBodyThread) == 0 {
		t.Fatal("lastBodyThread was not recorded")
	}
	if syncCallInt(t, symBodyRanOnThisThread)&1 != 0 {
		t.Fatal("asyncYield resumed on the caller's pinned thread instead of a Swift executor thread")
	}
}

func TestAsyncVoid(t *testing.T) {
	art, _ := openTestRuntime(t)
	syncCallVoid(t, symResetCounters)

	fn, err := art.Lookup(symAsyncVoidAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncVoid): %v", err)
	}
	if err := art.CallVoid(context.Background(), swiftasync.Plan{Symbol: "asyncVoid", Args: 1, Result: swiftasync.ResultVoid}, fn, 0, 9); err != nil {
		t.Fatalf("CallVoid: %v", err)
	}
	if got := syncCallInt(t, symReadVoidCount); got != 9 {
		t.Fatalf("voidCount = %d, want 9", got)
	}
}

func TestAsyncThrowsAndErrorRelease(t *testing.T) {
	art, _ := openTestRuntime(t)
	fn, err := art.Lookup(symAsyncThrowsAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncThrows): %v", err)
	}
	plan := swiftasync.Plan{Symbol: "asyncThrows", Args: 1, Result: swiftasync.ResultWord, Throws: true}

	got, err := art.CallWord(context.Background(), plan, fn, 0, 8)
	if err != nil {
		t.Fatalf("asyncThrows(8) unexpected error: %v", err)
	}
	if int(got) != 41 {
		t.Fatalf("asyncThrows(8) = %d, want 41", int(got))
	}

	before := syncCallInt(t, symReadErrorDeinits)
	_, err = art.CallWord(context.Background(), plan, fn, 0, ^uintptr(0))
	if err == nil {
		t.Fatal("asyncThrows(-1) succeeded, want error")
	}
	var swiftErr *swiftruntime.SwiftError
	if !errors.As(err, &swiftErr) || swiftErr.Ptr == 0 {
		t.Fatalf("error = %v, want wrapped *swiftruntime.SwiftError", err)
	}
	after := syncCallInt(t, symReadErrorDeinits)
	if after-before != 1 {
		t.Fatalf("BoxedError deinit delta = %d, want 1 (error box not released)", after-before)
	}
}

func TestAsyncPreEnqueueCancel(t *testing.T) {
	art, _ := openTestRuntime(t)
	fn, err := art.Lookup(symAsyncCancelPollAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncCancelPoll): %v", err)
	}
	plan := swiftasync.Plan{Symbol: "asyncCancelPoll", Args: 1, Result: swiftasync.ResultWord}

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	gotCancelled, err := art.CallWord(cancelledCtx, plan, fn, 0, 40)
	if err != nil {
		t.Fatalf("cancelled CallWord: %v", err)
	}
	if int(gotCancelled) != -1 {
		t.Fatalf("cancelled asyncCancelPoll(40) = %d, want -1", int(gotCancelled))
	}

	gotNormal, err := art.CallWord(context.Background(), plan, fn, 0, 40)
	if err != nil {
		t.Fatalf("uncancelled CallWord: %v", err)
	}
	if int(gotNormal) != 42 {
		t.Fatalf("uncancelled asyncCancelPoll(40) = %d, want 42", int(gotNormal))
	}
}

func TestAsyncIndirectResultAndThrows(t *testing.T) {
	art, rt := openTestRuntime(t)

	var a [7]uintptr
	metaPtr, _, _, _, err := swiftcall.Call(fixtureSym(t, symAsyncPairMeta), 0, &a, 1)
	if err != nil || metaPtr == 0 {
		t.Fatalf("AsyncPair metadata accessor: ptr=%#x err=%v", metaPtr, err)
	}
	pairType, err := rt.TypeFromPointer(metaPtr)
	if err != nil {
		t.Fatalf("TypeFromPointer: %v", err)
	}
	readCode := func(mv *swiftruntime.ManagedValue) int {
		t.Helper()
		var args [7]uintptr
		code, _, _, _, err := swiftcall.Call(fixtureSym(t, symAsyncPairCode), uintptr(mv.Pointer()), &args, 0)
		if err != nil {
			t.Fatalf("AsyncPair.code: %v", err)
		}
		return int(code)
	}

	// Non-throwing indirect result.
	makeFn, err := art.Lookup(symAsyncMakePairAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncMakePair): %v", err)
	}
	mv, err := art.CallIndirect(context.Background(), swiftasync.Plan{
		Symbol: "asyncMakePair", Args: 2, Result: swiftasync.ResultIndirect,
	}, makeFn, 0, pairType, 7, 11)
	if err != nil {
		t.Fatalf("CallIndirect(asyncMakePair): %v", err)
	}
	if got := readCode(mv); got != 8*1000+12 {
		t.Fatalf("asyncMakePair(7, 11).code = %d, want %d", got, 8*1000+12)
	}
	if err := mv.Destroy(); err != nil {
		t.Fatalf("mv.Destroy: %v", err)
	}

	// Throwing indirect result + static struct async throws: test both success and throw.
	for _, tc := range []struct {
		name string
		afp  string
	}{
		{"topLevelThrows", symAsyncMakePairThrowsAFP},
		{"staticStructThrows", symAsyncPairSpecializeAFP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn, err := art.Lookup(tc.afp)
			if err != nil {
				t.Fatalf("Lookup(%s): %v", tc.name, err)
			}
			plan := swiftasync.Plan{Symbol: tc.name, Args: 2, Result: swiftasync.ResultIndirect, Throws: true}

			okMV, err := art.CallIndirect(context.Background(), plan, fn, 0, pairType, 6, 8)
			if err != nil {
				t.Fatalf("success path error: %v", err)
			}
			if got := readCode(okMV); got != 12*1000+16 {
				t.Fatalf("success code = %d, want %d", got, 12*1000+16)
			}
			if err := okMV.Destroy(); err != nil {
				t.Fatalf("okMV.Destroy: %v", err)
			}

			before := syncCallInt(t, symReadErrorDeinits)
			badMV, err := art.CallIndirect(context.Background(), plan, fn, 0, pairType, ^uintptr(0), 8)
			if err == nil {
				t.Fatalf("thrown path succeeded with %v, want error", badMV)
			}
			if badMV != nil {
				t.Fatalf("thrown path returned non-nil ManagedValue")
			}
			if after := syncCallInt(t, symReadErrorDeinits); after-before != 1 {
				t.Fatalf("thrown indirect error deinit delta = %d, want 1", after-before)
			}
		})
	}
}

func TestAsyncFinalClassSelfRetained(t *testing.T) {
	art, rt := openTestRuntime(t)
	fn, err := art.Lookup(symWorkerStepAFP)
	if err != nil {
		t.Fatalf("Lookup(AsyncWorker.step): %v", err)
	}
	plan := swiftasync.Plan{Symbol: "AsyncWorker.step", Args: 1, Result: swiftasync.ResultWord, Throws: true, Self: true}

	beforeWorkerDeinits := syncCallInt(t, symReadWorkerDeinits)
	worker := uintptr(syncCallInt(t, symMakeWorker, 5))
	if worker == 0 {
		t.Fatal("makeWorker returned nil")
	}

	got, err := art.CallWord(context.Background(), plan, fn, worker, 3)
	if err != nil {
		rt.Release(worker)
		t.Fatalf("AsyncWorker.step(3): %v", err)
	}
	if int(got) != 53 {
		rt.Release(worker)
		t.Fatalf("AsyncWorker.step(3) = %d, want 53", int(got))
	}

	// Thrown path with self still releases both error box and retained self.
	beforeErrDeinits := syncCallInt(t, symReadErrorDeinits)
	if _, err := art.CallWord(context.Background(), plan, fn, worker, ^uintptr(0)); err == nil {
		rt.Release(worker)
		t.Fatal("AsyncWorker.step(-1) succeeded, want error")
	}
	if delta := syncCallInt(t, symReadErrorDeinits) - beforeErrDeinits; delta != 1 {
		rt.Release(worker)
		t.Fatalf("AsyncWorker.step(-1) error deinit delta = %d, want 1", delta)
	}

	// Releasing caller's +1 must deinit worker, proving CallWord balanced its own retain/release.
	rt.Release(worker)
	if delta := syncCallInt(t, symReadWorkerDeinits) - beforeWorkerDeinits; delta != 1 {
		t.Fatalf("AsyncWorker deinit delta = %d, want 1", delta)
	}
}

func TestAsyncActorMutualExclusionReentryAndCancel(t *testing.T) {
	art, rt := openTestRuntime(t)
	counter := uintptr(syncCallInt(t, symMakeCounter))
	if counter == 0 {
		t.Fatal("makeCounter returned nil")
	}
	defer rt.Release(counter)

	stepFn, err := art.Lookup(symCounterStepAFP)
	if err != nil {
		t.Fatalf("Lookup(AsyncCounter.step TjTu): %v", err)
	}
	yieldFn, err := art.Lookup(symCounterYieldAFP)
	if err != nil {
		t.Fatalf("Lookup(AsyncCounter.stepYield TjTu): %v", err)
	}
	cancelFn, err := art.Lookup(symCounterCancelAFP)
	if err != nil {
		t.Fatalf("Lookup(AsyncCounter.stepCancelPoll TjTu): %v", err)
	}

	// Concurrent mutual exclusion.
	syncCallVoid(t, symResetCounters)
	const n = 32
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got, err := art.CallWord(context.Background(), swiftasync.Plan{
				Symbol: "AsyncCounter.step", Args: 1, Result: swiftasync.ResultWord, Self: true,
			}, stepFn, counter, uintptr(i))
			if err != nil {
				t.Errorf("step(%d): %v", i, err)
				return
			}
			if int(got) != i+1 {
				t.Errorf("step(%d) = %d, want %d", i, int(got), i+1)
			}
		}(i)
	}
	wg.Wait()
	if got := syncCallInt(t, symReadActorCompleted); got != n {
		t.Fatalf("actorCompleted = %d, want %d", got, n)
	}
	if got := syncCallInt(t, symReadActorOverlaps); got != 0 {
		t.Fatalf("actorOverlaps = %d, want 0", got)
	}

	// Actor reentrancy across Task.yield. Use a start barrier so all workers
	// contend on the actor simultaneously even under heavy -race load, with
	// bounded waves if host scheduling happens to serialize a single wave.
	var reenters int
	for wave := 0; wave < 5 && reenters == 0; wave++ {
		syncCallVoid(t, symResetCounters)
		var readyWg sync.WaitGroup
		start := make(chan struct{})
		for i := range n {
			readyWg.Add(1)
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				readyWg.Done()
				<-start
				got, err := art.CallWord(context.Background(), swiftasync.Plan{
					Symbol: "AsyncCounter.stepYield", Args: 1, Result: swiftasync.ResultWord, Self: true,
				}, yieldFn, counter, uintptr(i))
				if err != nil {
					t.Errorf("stepYield(%d): %v", i, err)
					return
				}
				if int(got) != i+1 {
					t.Errorf("stepYield(%d) = %d, want %d", i, int(got), i+1)
				}
			}(i)
		}
		readyWg.Wait()
		close(start)
		wg.Wait()
		if got := syncCallInt(t, symReadActorCompleted); got != n {
			t.Fatalf("wave %d: actorCompleted = %d, want %d", wave, got, n)
		}
		if got := syncCallInt(t, symReadActorOverlaps); got != 0 {
			t.Fatalf("wave %d: actorOverlaps = %d, want 0", wave, got)
		}
		reenters = syncCallInt(t, symReadActorReenters)
	}
	if reenters == 0 {
		t.Fatal("actorReenters = 0 across 5 waves, want > 0 across Task.yield")
	}

	// Pre-enqueue cancellation across actor hop.
	cancelPlan := swiftasync.Plan{Symbol: "AsyncCounter.stepCancelPoll", Args: 1, Result: swiftasync.ResultWord, Self: true}
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := art.CallWord(cancelledCtx, cancelPlan, cancelFn, counter, 5); err != nil || int(got) != -1 {
		t.Fatalf("cancelled actor stepCancelPoll(5) = %d, err=%v; want -1, nil", int(got), err)
	}
	if got, err := art.CallWord(context.Background(), cancelPlan, cancelFn, counter, 5); err != nil || int(got) != 7 {
		t.Fatalf("uncancelled actor stepCancelPoll(5) = %d, err=%v; want 7, nil", int(got), err)
	}
}

func TestAsyncMainActorPairedWithMainLoop(t *testing.T) {
	art, _ := openTestRuntime(t)
	syncCallVoid(t, symResetCounters)

	stepFn, err := art.Lookup(symMainStepAFP)
	if err != nil {
		t.Fatalf("Lookup(mainStep): %v", err)
	}
	yieldFn, err := art.Lookup(symMainYieldAFP)
	if err != nil {
		t.Fatalf("Lookup(mainYield): %v", err)
	}
	cancelFn, err := art.Lookup(symMainCancelPollAFP)
	if err != nil {
		t.Fatalf("Lookup(mainCancelPoll): %v", err)
	}

	// Call from a worker goroutine pinned off the main thread.
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if swiftmainloop.OnMainThread() {
			done <- errors.New("worker goroutine is unexpectedly on main thread")
			return
		}
		got, err := art.CallWord(context.Background(), swiftasync.Plan{
			Symbol: "mainStep", Args: 1, Result: swiftasync.ResultWord,
		}, stepFn, 0, 41)
		if err != nil {
			done <- err
			return
		}
		if int(got) != 42 {
			done <- fmt.Errorf("mainStep(41) = %d, want 42", int(got))
			return
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("mainStep did not complete within 10s")
	}
	if got := syncCallInt(t, symReadMainRuns); got != 1 {
		t.Fatalf("mainRuns = %d, want 1", got)
	}
	if got := syncCallInt(t, symReadOffMainRuns); got != 0 {
		t.Fatalf("offMainRuns = %d, want 0", got)
	}

	// Across suspension on @MainActor.
	syncCallVoid(t, symResetCounters)
	const n = 16
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			got, err := art.CallWord(context.Background(), swiftasync.Plan{
				Symbol: "mainYield", Args: 1, Result: swiftasync.ResultWord,
			}, yieldFn, 0, uintptr(i))
			if err != nil {
				t.Errorf("mainYield(%d): %v", i, err)
				return
			}
			if int(got) != i+1 {
				t.Errorf("mainYield(%d) = %d, want %d", i, int(got), i+1)
			}
		}(i)
	}
	wg.Wait()
	if got := syncCallInt(t, symReadMainRuns); got != n {
		t.Fatalf("mainRuns = %d, want %d", got, n)
	}
	if got := syncCallInt(t, symReadMainResumedOnMain); got != n {
		t.Fatalf("mainResumedOnMain = %d, want %d", got, n)
	}
	if got := syncCallInt(t, symReadMainResumedOff); got != 0 {
		t.Fatalf("mainResumedOffMain = %d, want 0", got)
	}

	// Pre-enqueue cancellation across @MainActor hop.
	cancelPlan := swiftasync.Plan{Symbol: "mainCancelPoll", Args: 1, Result: swiftasync.ResultWord}
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := art.CallWord(cancelledCtx, cancelPlan, cancelFn, 0, 5); err != nil || int(got) != -1 {
		t.Fatalf("cancelled mainCancelPoll(5) = %d, err=%v; want -1, nil", int(got), err)
	}
	if got, err := art.CallWord(context.Background(), cancelPlan, cancelFn, 0, 5); err != nil || int(got) != 7 {
		t.Fatalf("uncancelled mainCancelPoll(5) = %d, err=%v; want 7, nil", int(got), err)
	}
}

func TestAsyncRuntimeShutdownAndRefusals(t *testing.T) {
	art, err := swiftasync.Open()
	if err != nil {
		t.Fatalf("swiftasync.Open: %v", err)
	}
	fn, err := swiftasync.ReadFunction(fixtureSym(t, symAsyncWrapAFP))
	if err != nil {
		t.Fatalf("ReadFunction: %v", err)
	}
	wordPlan := swiftasync.Plan{Symbol: "asyncWrap", Args: 1, Result: swiftasync.ResultWord}

	// Nil context is refused.
	//nolint:staticcheck // intentionally testing nil context refusal
	if _, err := art.CallWord(nil, wordPlan, fn, 0, 1); !errors.Is(err, swiftasync.ErrNilContext) {
		t.Fatalf("nil context error = %v, want ErrNilContext", err)
	}
	// Mismatched ResultKind is refused.
	if err := art.CallVoid(context.Background(), wordPlan, fn, 0, 1); err == nil {
		t.Fatal("CallVoid accepted ResultWord plan")
	}
	// Speculative self is refused.
	if _, err := art.CallWord(context.Background(), wordPlan, fn, 0x1234, 1); err == nil {
		t.Fatal("CallWord accepted non-zero self for Self=false plan")
	}
	// Missing self is refused.
	selfPlan := swiftasync.Plan{Symbol: "selfFn", Args: 1, Result: swiftasync.ResultWord, Self: true}
	if _, err := art.CallWord(context.Background(), selfPlan, fn, 0, 1); err == nil {
		t.Fatal("CallWord accepted zero self for Self=true plan")
	}

	// Clean call + clean shutdown draining concurrent in-flight calls.
	if err := art.Shutdown(nil); !errors.Is(err, swiftasync.ErrNilContext) {
		t.Fatalf("Shutdown(nil) = %v, want ErrNilContext", err)
	}
	yieldFn, err := swiftasync.ReadFunction(fixtureSym(t, symAsyncYieldAFP))
	if err != nil {
		t.Fatalf("ReadFunction(asyncYield): %v", err)
	}
	yieldPlan := swiftasync.Plan{Symbol: "asyncYield", Args: 1, Result: swiftasync.ResultWord}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got, err := art.CallWord(context.Background(), yieldPlan, yieldFn, 0, uintptr(i))
			if err != nil && !errors.Is(err, swiftasync.ErrClosed) {
				t.Errorf("asyncYield(%d): %v", i, err)
				return
			}
			if err == nil && int(got) != i*3+1 {
				t.Errorf("asyncYield(%d) = %d, want %d", i, int(got), i*3+1)
			}
		}(i)
	}
	if err := art.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	wg.Wait()
	if _, err := art.CallWord(context.Background(), wordPlan, fn, 0, 10); !errors.Is(err, swiftasync.ErrClosed) {
		t.Fatalf("post-Close call error = %v, want ErrClosed", err)
	}
	if art.Active() != 0 {
		t.Fatalf("Active() = %d after Close, want 0", art.Active())
	}
	stats := swiftasync.RuntimeStats()
	if stats.Live != 0 || stats.DoubleCompletions != 0 || stats.OrphanCompletions != 0 {
		t.Fatalf("RuntimeStats = %+v, want all zero", stats)
	}
}
