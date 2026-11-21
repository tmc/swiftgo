//go:build darwin && arm64

package swiftasync_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	symStreamResetCounters       = "$s16swiftasyncstream19resetStreamCountersyyF"
	symReadCancelHandlerCount    = "$s16swiftasyncstream22readCancelHandlerCountSiyF"
	symReadStreamRefDeinits      = "$s16swiftasyncstream20readStreamRefDeinitsSiyF"
	symReadStreamErrorDeinits    = "$s16swiftasyncstream22readStreamErrorDeinitsSiyF"
	symReadTypedClassErrDeinits  = "$s16swiftasyncstream26readTypedClassErrorDeinitsSiyF"
	symReadTypedPayloadDeinits   = "$s16swiftasyncstream23readTypedPayloadDeinitsSiyF"
	symReadTypedWorkerDeinits    = "$s16swiftasyncstream22readTypedWorkerDeinitsSiyF"

	symWaitCancelHandlerAFP = "$s16swiftasyncstream28asyncWaitCancellationHandlerSiyYaKFTu"
	symWaitSleepCancelAFP   = "$s16swiftasyncstream20asyncWaitSleepCancelSiyYaKFTu"
	symAsyncCancelRaceAFP   = "$s16swiftasyncstream15asyncCancelRaceyS2iYaFTu"
	symWaitCancelRecordAFP  = "$s16swiftasyncstream21asyncWaitCancelRecordyAA06StreamE0VSiYaKFTu"

	symStreamRecordMeta     = "$s16swiftasyncstream12StreamRecordVMa"
	symStreamRecordScore    = "$s16swiftasyncstream12StreamRecordV5scoreSivg"
	symStreamRecordLabelLen = "$s16swiftasyncstream12StreamRecordV8labelLenSivg"

	symMakeIntAsyncStream     = "$s16swiftasyncstream18makeIntAsyncStreamyScSySiGSiF"
	symMakeIntAsyncStreamIter = "$s16swiftasyncstream22makeIntAsyncStreamIteryScS8IteratorVySi_GSiF"
	symMakeStringAsyncStream  = "$s16swiftasyncstream21makeStringAsyncStreamyScSySSGSiF"

	symThrowingIntSeqMeta      = "$s16swiftasyncstream14ThrowingIntSeqVMa"
	symThrowingIntIterMeta     = "$s16swiftasyncstream14ThrowingIntSeqV13AsyncIteratorVMa"
	symThrowingIntIterNextAFP  = "$s16swiftasyncstream14ThrowingIntSeqV13AsyncIteratorV4nextSiSgyYaKFTu"
	symMakeThrowingIntSeq      = "$s16swiftasyncstream18makeThrowingIntSeqyAA0cdE0VSi_SitF"
	symMakeThrowingIntIter     = "$s16swiftasyncstream19makeThrowingIntIteryAA0cD3SeqV13AsyncIteratorVSi_SitF"
	symThrowingRecordSeqMeta   = "$s16swiftasyncstream17ThrowingRecordSeqVMa"
	symMakeThrowingRecordSeq   = "$s16swiftasyncstream21makeThrowingRecordSeqyAA0cdE0VSi_SitF"

	symMakeIntStreamBridge        = "$s16swiftasyncstream19makeIntStreamBridgeAA0cdE0CyF"
	symIntStreamBridgeYield       = "$s16swiftasyncstream15IntStreamBridgeC5yieldyySiF"
	symIntStreamBridgeFinish      = "$s16swiftasyncstream15IntStreamBridgeC6finishyyF"
	symIntStreamBridgeMakeIter    = "$s16swiftasyncstream15IntStreamBridgeC12makeIteratorScS0F0VySi_GyF"
	symIntStreamBridgeConsumeAFP  = "$s16swiftasyncstream15IntStreamBridgeC10consumeSumSiyYaFTu"

	symMakeStringStreamBridge       = "$s16swiftasyncstream22makeStringStreamBridgeAA0cdE0CyF"
	symStringStreamBridgeYield      = "$s16swiftasyncstream18StringStreamBridgeC5yieldyySSF"
	symStringStreamBridgeFinish     = "$s16swiftasyncstream18StringStreamBridgeC6finishyyF"
	symStringStreamBridgeMakeIter   = "$s16swiftasyncstream18StringStreamBridgeC12makeIteratorScS0F0VySS_GyF"
	symStringStreamBridgeConsumeAFP = "$s16swiftasyncstream18StringStreamBridgeC17consumeTotalBytesSiyYaFTu"

	symClassTypedErrorCode     = "$s16swiftasyncstream15ClassTypedErrorC4codeSivg"
	symResilientTypedErrorMeta = "$s16swiftasyncstream19ResilientTypedErrorOMa"
	symResilientTypedErrorCode = "$s16swiftasyncstream19ResilientTypedErrorO11summaryCodeSivg"
	symAsyncTypedClassAFP      = "$s16swiftasyncstream15asyncTypedClassyS2iYaAA0dC5ErrorCYKFTu"
	symAsyncTypedFrozenAFP     = "$s16swiftasyncstream16asyncTypedFrozenyS2iYaAA0dC5ErrorOYKFTu"
	symAsyncTypedDoubleFrozAFP = "$s16swiftasyncstream22asyncTypedDoubleFrozenyS2dYaAA0eC5ErrorOYKFTu"
	symAsyncTypedResilientAFP  = "$s16swiftasyncstream19asyncTypedResilientyS2iYaAA0dC5ErrorOYKFTu"
	symAsyncTypedIndirBothAFP  = "$s16swiftasyncstream22asyncTypedIndirectBothyAA12StreamRecordVSiYaAA09ResilientC5ErrorOYKFTu"
	symMakeTypedWorker         = "$s16swiftasyncstream15makeTypedWorkeryAA0cD0CSiF"
	symTypedWorkerStepResAFP   = "$s16swiftasyncstream11TypedWorkerC13stepResilientyS2iYaAA0eB5ErrorOYKFTu"
)

var (
	streamFixtureOnce sync.Once
	streamFixtureLib  string
	streamFixtureErr  error
)

func buildStreamFixture(t *testing.T) string {
	t.Helper()
	streamFixtureOnce.Do(func() {
		src := filepath.Join("testdata", "streamingfixture.swift")
		dir, err := fixture.BuildAs("swiftasyncstream", src)
		if err != nil {
			streamFixtureErr = err
			return
		}
		streamFixtureLib = filepath.Join(dir, "libswiftasyncstream.dylib")
	})
	if streamFixtureErr != nil {
		t.Fatalf("build streamingfixture: %v", streamFixtureErr)
	}
	return streamFixtureLib
}

func openStreamTestRuntime(t *testing.T) (*swiftasync.Runtime, *swiftruntime.Runtime, string) {
	t.Helper()
	lib := buildStreamFixture(t)
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	if err := rt.Load(lib); err != nil {
		rt.Close()
		t.Fatalf("rt.Load(%s): %v", lib, err)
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
	return art, rt, lib
}

var streamSymCache struct {
	mu      sync.Mutex
	handles map[string]uintptr
	syms    map[string]uintptr
}

func cachedDlsym(t *testing.T, lib, name string) uintptr {
	t.Helper()
	streamSymCache.mu.Lock()
	defer streamSymCache.mu.Unlock()
	if streamSymCache.handles == nil {
		streamSymCache.handles = make(map[string]uintptr)
		streamSymCache.syms = make(map[string]uintptr)
	}
	key := lib + "\x00" + name
	if p, ok := streamSymCache.syms[key]; ok {
		return p
	}
	h, ok := streamSymCache.handles[lib]
	if !ok {
		var err error
		h, err = dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			t.Fatalf("dlopen(%s): %v", lib, err)
		}
		streamSymCache.handles[lib] = h
	}
	p, err := dl.Dlsym(h, name)
	if err != nil {
		t.Fatalf("dlsym(%s): %v", name, err)
	}
	streamSymCache.syms[key] = p
	return p
}

func streamSym(t *testing.T, lib, name string) uintptr {
	t.Helper()
	return cachedDlsym(t, lib, name)
}

func concSym(t *testing.T, name string) uintptr {
	t.Helper()
	return cachedDlsym(t, "/usr/lib/swift/libswift_Concurrency.dylib", name)
}

func streamCallInt(t *testing.T, lib, sym string, args ...uintptr) int {
	t.Helper()
	var block [7]uintptr
	copy(block[:], args)
	r1, _, _, _, err := swiftcall.Call(streamSym(t, lib, sym), 0, &block, len(args))
	if err != nil {
		t.Fatalf("streamCallInt(%s): %v", sym, err)
	}
	return int(r1)
}

func streamCallVoid(t *testing.T, lib, sym string, self uintptr, args ...uintptr) {
	t.Helper()
	var block [7]uintptr
	copy(block[:], args)
	if _, _, _, _, err := swiftcall.Call(streamSym(t, lib, sym), self, &block, len(args)); err != nil {
		t.Fatalf("streamCallVoid(%s): %v", sym, err)
	}
}

func streamTypeFromAccessor(t *testing.T, rt *swiftruntime.Runtime, accessor uintptr, args ...uintptr) swiftruntime.Type {
	t.Helper()
	typ, err := rt.InstantiateGeneric(accessor, args...)
	if err != nil {
		t.Fatalf("InstantiateGeneric(%#x): %v", accessor, err)
	}
	return typ
}

func callSret(t *testing.T, fn uintptr, self uintptr, typ swiftruntime.Type, args ...swiftcall.Arg) *swiftruntime.ManagedValue {
	t.Helper()
	mv, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		t.Fatalf("NewManagedValue(%s): %v", typ.Name(), err)
	}
	if _, err := swiftcall.Invoke(fn, self, uintptr(mv.Pointer()), args); err != nil {
		mv.Discard()
		t.Fatalf("swiftcall.Invoke(%#x): %v", fn, err)
	}
	mv.SetInitialized()
	return mv
}

func readStreamRecord(t *testing.T, lib string, mv *swiftruntime.ManagedValue) (score, labelLen int) {
	t.Helper()
	var args [7]uintptr
	s, _, _, _, err := swiftcall.Call(streamSym(t, lib, symStreamRecordScore), uintptr(mv.Pointer()), &args, 0)
	if err != nil {
		t.Fatalf("StreamRecord.score: %v", err)
	}
	ll, _, _, _, err := swiftcall.Call(streamSym(t, lib, symStreamRecordLabelLen), uintptr(mv.Pointer()), &args, 0)
	if err != nil {
		t.Fatalf("StreamRecord.labelLen: %v", err)
	}
	runtime.KeepAlive(mv)
	return int(s), int(ll)
}

func readSwiftStringFromMV(mv *swiftruntime.ManagedValue) (string, error) {
	words := (*[2]uintptr)(mv.Pointer())
	s := swiftstring.String{
		CountAndFlags: uint64(words[0]),
		Object:        words[1],
	}
	text, err := s.GoString()
	runtime.KeepAlive(mv)
	return text, err
}

func readIntFromMV(mv *swiftruntime.ManagedValue) int {
	v := int(*(*int64)(mv.Pointer()))
	runtime.KeepAlive(mv)
	return v
}

// MARK: - 1. Mid-flight cooperative cancellation tests

func TestAsyncInFlightCancellation(t *testing.T) {
	art, rt, lib := openStreamTestRuntime(t)
	streamCallVoid(t, lib, symStreamResetCounters, 0)

	// Case 1: withTaskCancellationHandler suspended on CheckedContinuation.
	handlerFn, err := art.Lookup(symWaitCancelHandlerAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncWaitCancellationHandler): %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err = art.CallWord(ctx, swiftasync.Plan{
		Symbol: "asyncWaitCancellationHandler", Result: swiftasync.ResultWord, Throws: true,
	}, handlerFn, 0)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("asyncWaitCancellationHandler succeeded, want CancellationError")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("mid-flight cancellation took %v, want prompt wake-up", elapsed)
	}
	var asyncErr *swiftasync.Error
	if !errors.As(err, &asyncErr) || !strings.Contains(asyncErr.Error(), "CancellationError") {
		t.Fatalf("error = %v, want CancellationError", err)
	}
	if got := streamCallInt(t, lib, symReadCancelHandlerCount); got != 1 {
		t.Fatalf("cancelHandlerCount = %d, want 1", got)
	}

	// Case 2: Task.sleep(10s) woken promptly by ctx cancel mid-flight.
	sleepFn, err := art.Lookup(symWaitSleepCancelAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncWaitSleepCancel): %v", err)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel2()

	start = time.Now()
	_, err = art.CallWord(ctx2, swiftasync.Plan{
		Symbol: "asyncWaitSleepCancel", Result: swiftasync.ResultWord, Throws: true,
	}, sleepFn, 0)
	elapsed = time.Since(start)
	if err == nil {
		t.Fatal("asyncWaitSleepCancel succeeded, want CancellationError")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("Task.sleep mid-flight cancel took %v (did not wake promptly)", elapsed)
	}
	asyncErr = nil
	if !errors.As(err, &asyncErr) || !strings.Contains(asyncErr.Error(), "CancellationError") {
		t.Fatalf("sleep cancel error = %v, want CancellationError", err)
	}

	// Case 3: Indirect non-trivial struct result cancelled mid-flight; transient
	// StreamRef must deinit cleanly and uninitialized result buffer must be discarded.
	recType := streamTypeFromAccessor(t, rt, streamSym(t, lib, symStreamRecordMeta))
	recFn, err := art.Lookup(symWaitCancelRecordAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncWaitCancelRecord): %v", err)
	}
	beforeRefs := streamCallInt(t, lib, symReadStreamRefDeinits)
	ctx3, cancel3 := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel3()
	mv, err := art.CallIndirect(ctx3, swiftasync.Plan{
		Symbol: "asyncWaitCancelRecord", Args: 1, Result: swiftasync.ResultIndirect, Throws: true,
	}, recFn, 0, recType, 42)
	if err == nil || mv != nil {
		t.Fatalf("asyncWaitCancelRecord = (%v, %v), want (nil, CancellationError)", mv, err)
	}
	if delta := streamCallInt(t, lib, symReadStreamRefDeinits) - beforeRefs; delta != 1 {
		t.Fatalf("transient StreamRef deinit delta = %d, want 1", delta)
	}

	stats := swiftasync.RuntimeStats()
	if stats.Live != 0 || stats.DoubleCompletions != 0 || stats.OrphanCompletions != 0 {
		t.Fatalf("RuntimeStats = %+v, want all zero", stats)
	}
}

func TestAsyncInFlightCancelRaceStressAndBalance(t *testing.T) {
	art, _, _ := openStreamTestRuntime(t)
	raceFn, err := art.Lookup(symAsyncCancelRaceAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncCancelRace): %v", err)
	}
	plan := swiftasync.Plan{Symbol: "asyncCancelRace", Args: 1, Result: swiftasync.ResultWord}

	// Stress test racing ctx cancel against normal completion across many
	// concurrent goroutines under -race.
	const workers = 16
	const itersPerWorker = 32
	var cancelledCount, completedCount atomic.Int64
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := range itersPerWorker {
				ctx, cancel := context.WithCancel(context.Background())
				// Fire cancel concurrently from another goroutine at varying
				// tiny delays to hammer the cancel-vs-asyncDeliver window.
				go func(step int) {
					if step%3 == 0 {
						runtime.Gosched()
					} else if step%3 == 1 {
						time.Sleep(time.Duration(step%50) * time.Microsecond)
					}
					cancel()
				}(w*itersPerWorker + i)

				yields := uintptr(i % 5)
				got, err := art.CallWord(ctx, plan, raceFn, 0, yields)
				cancel()
				if err != nil {
					t.Errorf("asyncCancelRace(%d): %v", yields, err)
					return
				}
				switch int(got) {
				case -1:
					cancelledCount.Add(1)
				case 100 + int(yields):
					completedCount.Add(1)
				default:
					t.Errorf("asyncCancelRace(%d) = %d, want -1 or %d", yields, int(got), 100+int(yields))
					return
				}
			}
		}(w)
	}
	wg.Wait()
	t.Logf("cancel race stress: cancelled=%d completed=%d total=%d",
		cancelledCount.Load(), completedCount.Load(), cancelledCount.Load()+completedCount.Load())

	stats := swiftasync.RuntimeStats()
	if stats.Live != 0 || stats.DoubleCompletions != 0 || stats.OrphanCompletions != 0 {
		t.Fatalf("RuntimeStats after stress = %+v, want all zero", stats)
	}

	// Ownership balance under mid-flight cancellation races.
	leakControl := func(n int) {
		for i := range n {
			if _, err := swiftstring.FromUTF8(fmt.Sprintf("cancel-race-leak-control-%d-0123456789", i)); err != nil {
				t.Fatalf("FromUTF8: %v", err)
			}
		}
	}
	assertAsyncBalance(t, 320, func(n int) {
		var cwg sync.WaitGroup
		for i := range n {
			ctx, cancel := context.WithCancel(context.Background())
			if i%2 == 0 {
				cwg.Add(1)
				go func() {
					defer cwg.Done()
					cancel()
				}()
			}
			_, err := art.CallWord(ctx, plan, raceFn, 0, uintptr(i%3))
			cancel()
			if err != nil {
				cwg.Wait()
				t.Fatalf("balanced asyncCancelRace(%d): %v", i, err)
			}
		}
		cwg.Wait()
	}, leakControl)
}

// MARK: - 2. AsyncStream / AsyncSequence iteration helper tests

func TestAsyncStreamIntAndString(t *testing.T) {
	art, rt, lib := openStreamTestRuntime(t)
	ctx := context.Background()

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatalf("Int type: %v", err)
	}
	strType, err := rt.TypeByMangledName("SS")
	if err != nil {
		t.Fatalf("String type: %v", err)
	}
	asyncStreamMa := concSym(t, "$sScSMa")
	asyncStreamIterMa := concSym(t, "$sScS8IteratorVMa")
	intStreamType := streamTypeFromAccessor(t, rt, asyncStreamMa, intType.Pointer())
	intIterType := streamTypeFromAccessor(t, rt, asyncStreamIterMa, intType.Pointer())
	strStreamType := streamTypeFromAccessor(t, rt, asyncStreamMa, strType.Pointer())

	// 1. OpenAsyncSequence on AsyncStream<Int> + All(iter.Seq2).
	seqMV := callSret(t, streamSym(t, lib, symMakeIntAsyncStream), 0, intStreamType, swiftcall.Int(5))
	raw, elemType, err := art.OpenAsyncSequence(seqMV)
	if err != nil {
		seqMV.Destroy()
		t.Fatalf("OpenAsyncSequence(AsyncStream<Int>): %v", err)
	}
	if err := seqMV.Destroy(); err != nil {
		raw.Close()
		t.Fatalf("seqMV.Destroy: %v", err)
	}
	if elemType.Pointer() != intType.Pointer() {
		raw.Close()
		t.Fatalf("elemType = %s, want Int", elemType.Name())
	}
	ints := swiftasync.MapStream(raw, func(mv *swiftruntime.ManagedValue) (int, error) {
		return readIntFromMV(mv), nil
	}, nil)
	var gotInts []int
	for v, err := range ints.All(ctx) {
		if err != nil {
			ints.Close()
			t.Fatalf("All(AsyncStream<Int>): %v", err)
		}
		gotInts = append(gotInts, v)
	}
	if err := ints.Close(); err != nil {
		t.Fatalf("ints.Close: %v", err)
	}
	wantInts := []int{1, 11, 21, 31, 41}
	if len(gotInts) != len(wantInts) {
		t.Fatalf("AsyncStream<Int> = %v, want %v", gotInts, wantInts)
	}
	for i := range wantInts {
		if gotInts[i] != wantInts[i] {
			t.Fatalf("AsyncStream<Int>[%d] = %d, want %d", i, gotInts[i], wantInts[i])
		}
	}

	// 2. OpenAsyncIterator on AsyncStream<Int>.Iterator + early break in All + Chan.
	iterMV := callSret(t, streamSym(t, lib, symMakeIntAsyncStreamIter), 0, intIterType, swiftcall.Int(6))
	rawIter, _, err := art.OpenAsyncIterator(iterMV)
	if err != nil {
		iterMV.Destroy()
		t.Fatalf("OpenAsyncIterator: %v", err)
	}
	var prefix []int
	for mv, err := range rawIter.All(ctx) {
		if err != nil {
			rawIter.Close()
			t.Fatalf("All(iter): %v", err)
		}
		prefix = append(prefix, readIntFromMV(mv))
		_ = mv.Destroy()
		if len(prefix) == 2 {
			break
		}
	}
	if len(prefix) != 2 || prefix[0] != 1 || prefix[1] != 11 {
		rawIter.Close()
		t.Fatalf("early break prefix = %v, want [1 11]", prefix)
	}
	// Drain remaining via Chan.
	ch, errCh := rawIter.Chan(ctx)
	var rest []int
	for mv := range ch {
		rest = append(rest, readIntFromMV(mv))
		_ = mv.Destroy()
	}
	if err := <-errCh; err != nil {
		rawIter.Close()
		t.Fatalf("Chan error: %v", err)
	}
	if err := rawIter.Close(); err != nil {
		t.Fatalf("rawIter.Close: %v", err)
	}
	if len(rest) != 4 || rest[0] != 21 || rest[3] != 51 {
		t.Fatalf("rest = %v, want [21 31 41 51]", rest)
	}

	// 3. AsyncStream<String> (heap Strings) via OpenAsyncSequence + MapStream + fixture.Balance.
	strSeqMV := callSret(t, streamSym(t, lib, symMakeStringAsyncStream), 0, strStreamType, swiftcall.Int(4))
	rawStr, _, err := art.OpenAsyncSequence(strSeqMV)
	if err != nil {
		strSeqMV.Destroy()
		t.Fatalf("OpenAsyncSequence(AsyncStream<String>): %v", err)
	}
	_ = strSeqMV.Destroy()
	strs := swiftasync.MapStream(rawStr, readSwiftStringFromMV, nil)
	var gotStrs []string
	for s, err := range strs.All(ctx) {
		if err != nil {
			strs.Close()
			t.Fatalf("All(AsyncStream<String>): %v", err)
		}
		gotStrs = append(gotStrs, s)
	}
	if err := strs.Close(); err != nil {
		t.Fatalf("strs.Close: %v", err)
	}
	if len(gotStrs) != 4 || gotStrs[0] != "swift-async-stream-heap-string-0-0123456789abcdef" || gotStrs[3] != "swift-async-stream-heap-string-3-0123456789abcdef" {
		t.Fatalf("AsyncStream<String> = %v", gotStrs)
	}

	// Balance test on heap-String AsyncStream iteration vs deliberately leaking raw elements.
	assertAsyncBalance(t, 240,
		func(n int) {
			for range n {
				seq := callSret(t, streamSym(t, lib, symMakeStringAsyncStream), 0, strStreamType, swiftcall.Int(2))
				st, _, err := art.OpenAsyncSequence(seq)
				if err != nil {
					seq.Destroy()
					t.Fatalf("OpenAsyncSequence: %v", err)
				}
				_ = seq.Destroy()
				ms := swiftasync.MapStream(st, readSwiftStringFromMV, nil)
				for _, err := range ms.All(ctx) {
					if err != nil {
						ms.Close()
						t.Fatalf("All: %v", err)
					}
				}
				if err := ms.Close(); err != nil {
					t.Fatalf("Close: %v", err)
				}
			}
		},
		func(n int) {
			for range n {
				seq := callSret(t, streamSym(t, lib, symMakeStringAsyncStream), 0, strStreamType, swiftcall.Int(2))
				st, _, err := art.OpenAsyncSequence(seq)
				if err != nil {
					seq.Destroy()
					t.Fatalf("OpenAsyncSequence: %v", err)
				}
				_ = seq.Destroy()
				for mv, err := range st.All(ctx) {
					if err != nil {
						st.Close()
						t.Fatalf("All: %v", err)
					}
					// Deliberately Discard instead of Destroy to leak Swift String storage.
					mv.Discard()
				}
				_ = st.Close()
			}
		},
	)
}

func TestAsyncCustomThrowingSequencesAndBalance(t *testing.T) {
	art, rt, lib := openStreamTestRuntime(t)
	ctx := context.Background()

	intSeqType := streamTypeFromAccessor(t, rt, streamSym(t, lib, symThrowingIntSeqMeta))
	intIterType := streamTypeFromAccessor(t, rt, streamSym(t, lib, symThrowingIntIterMeta))
	recSeqType := streamTypeFromAccessor(t, rt, streamSym(t, lib, symThrowingRecordSeqMeta))

	// 1. Custom throwing AsyncSequence<Int> via OpenAsyncSequence: throw mid-stream.
	beforeErrs := streamCallInt(t, lib, symReadStreamErrorDeinits)
	seqMV := callSret(t, streamSym(t, lib, symMakeThrowingIntSeq), 0, intSeqType, swiftcall.Int(5), swiftcall.Int(2))
	st, _, err := art.OpenAsyncSequence(seqMV)
	if err != nil {
		seqMV.Destroy()
		t.Fatalf("OpenAsyncSequence(ThrowingIntSeq): %v", err)
	}
	_ = seqMV.Destroy()
	var vals []int
	var gotErr error
	for mv, err := range st.All(ctx) {
		if err != nil {
			gotErr = err
			break
		}
		vals = append(vals, readIntFromMV(mv))
		_ = mv.Destroy()
	}
	_ = st.Close()
	if len(vals) != 2 || vals[0] != 7 || vals[1] != 10 {
		t.Fatalf("ThrowingIntSeq values before error = %v, want [7 10]", vals)
	}
	var asyncErr *swiftasync.Error
	if !errors.As(gotErr, &asyncErr) || asyncErr.TypeName != "swiftasyncstream.StreamFailure" || asyncErr.Description != "stream failed at 2" {
		t.Fatalf("ThrowingIntSeq error = %v, want StreamFailure(2)", gotErr)
	}
	if delta := streamCallInt(t, lib, symReadStreamErrorDeinits) - beforeErrs; delta != 1 {
		t.Fatalf("StreamFailure deinit delta = %d, want 1", delta)
	}

	// 2. Direct concrete mutating next() using Plan{ValueSelf: true, Result: ResultDirect, ResultWords: 2, Throws: true}.
	directNextFn, err := art.Lookup(symThrowingIntIterNextAFP)
	if err != nil {
		t.Fatalf("Lookup(ThrowingIntSeq.AsyncIterator.next): %v", err)
	}
	directPlan := swiftasync.Plan{
		Symbol: "ThrowingIntSeq.AsyncIterator.next", Result: swiftasync.ResultDirect, ResultWords: 2, Throws: true, ValueSelf: true,
	}
	directIterMV := callSret(t, streamSym(t, lib, symMakeThrowingIntIter), 0, intIterType, swiftcall.Int(4), swiftcall.Int(^uintptr(0)))
	directStream := swiftasync.NewStream(
		func(ctx context.Context) (int, bool, error) {
			res, err := art.CallDirect(ctx, directPlan, directNextFn, uintptr(directIterMV.Pointer()), nil, nil)
			runtime.KeepAlive(directIterMV)
			if err != nil {
				return 0, false, err
			}
			// Swift Optional<Int> direct return: x0 = payload, x1&1 = isNil (1 for .none, 0 for .some).
			if res.Words[1]&1 != 0 {
				return 0, false, nil
			}
			return int(res.Words[0]), true, nil
		},
		directIterMV.Destroy,
		nil,
	)
	var directVals []int
	for v, err := range directStream.All(ctx) {
		if err != nil {
			directStream.Close()
			t.Fatalf("directStream.All: %v", err)
		}
		directVals = append(directVals, v)
	}
	if err := directStream.Close(); err != nil {
		t.Fatalf("directStream.Close: %v", err)
	}
	if len(directVals) != 4 || directVals[0] != 7 || directVals[3] != 16 {
		t.Fatalf("directStream vals = %v, want [7 10 13 16]", directVals)
	}

	// 3. Custom throwing AsyncSequence of non-trivial resilient StreamRecord (String + StreamRef).
	beforeRefs := streamCallInt(t, lib, symReadStreamRefDeinits)
	beforeErrs = streamCallInt(t, lib, symReadStreamErrorDeinits)
	recSeqMV := callSret(t, streamSym(t, lib, symMakeThrowingRecordSeq), 0, recSeqType, swiftcall.Int(5), swiftcall.Int(3))
	recSt, _, err := art.OpenAsyncSequence(recSeqMV)
	if err != nil {
		recSeqMV.Destroy()
		t.Fatalf("OpenAsyncSequence(ThrowingRecordSeq): %v", err)
	}
	_ = recSeqMV.Destroy()
	var scores []int
	gotErr = nil
	for mv, err := range recSt.All(ctx) {
		if err != nil {
			gotErr = err
			break
		}
		sc, ll := readStreamRecord(t, lib, mv)
		if ll == 0 {
			mv.Destroy()
			recSt.Close()
			t.Fatal("empty StreamRecord label")
		}
		scores = append(scores, sc)
		if err := mv.Destroy(); err != nil {
			recSt.Close()
			t.Fatalf("StreamRecord.Destroy: %v", err)
		}
	}
	if err := recSt.Close(); err != nil {
		t.Fatalf("recSt.Close: %v", err)
	}
	if len(scores) != 3 || scores[0] != 5 || scores[1] != 106 || scores[2] != 207 {
		t.Fatalf("ThrowingRecordSeq scores = %v, want [5 106 207]", scores)
	}
	if gotErr == nil {
		t.Fatal("ThrowingRecordSeq did not throw at index 3")
	}
	if delta := streamCallInt(t, lib, symReadStreamRefDeinits) - beforeRefs; delta != 3 {
		t.Fatalf("StreamRef deinit delta = %d, want 3", delta)
	}
	if delta := streamCallInt(t, lib, symReadStreamErrorDeinits) - beforeErrs; delta != 1 {
		t.Fatalf("StreamFailure deinit delta = %d, want 1", delta)
	}

	// 4. Chan mid-flight abort on non-trivial StreamRecord: undelivered owned
	// ManagedValue must be destroyed automatically so StreamRef deinit count is exact!
	beforeRefs = streamCallInt(t, lib, symReadStreamRefDeinits)
	recSeq2 := callSret(t, streamSym(t, lib, symMakeThrowingRecordSeq), 0, recSeqType, swiftcall.Int(10), swiftcall.Int(^uintptr(0)))
	recSt2, _, err := art.OpenAsyncSequence(recSeq2)
	if err != nil {
		recSeq2.Destroy()
		t.Fatalf("OpenAsyncSequence(recSeq2): %v", err)
	}
	_ = recSeq2.Destroy()
	chanCtx, chanCancel := context.WithCancel(context.Background())
	ch, errCh := recSt2.Chan(chanCtx)
	// Receive 1 element, destroy it, then cancel without reading the next element
	// that the pump pulls.
	firstMV, ok := <-ch
	if !ok {
		chanCancel()
		recSt2.Close()
		t.Fatalf("Chan closed before first element (err=%v)", <-errCh)
	}
	_ = firstMV.Destroy()
	// Give pump a brief moment to pull element #2 and block on ch <- v.
	time.Sleep(5 * time.Millisecond)
	chanCancel()
	chanErr := <-errCh
	if chanErr == nil {
		recSt2.Close()
		t.Fatal("Chan cancel returned nil error, want context.Canceled or CancellationError")
	}
	if err := recSt2.Close(); err != nil {
		t.Fatalf("recSt2.Close: %v", err)
	}
	// Every StreamRef created by Swift (either delivered & destroyed by us, or
	// pulled & destroyed by Chan on abort) must have deinited — verify via Balance!
	assertAsyncBalance(t, 240,
		func(n int) {
			for range n {
				seq := callSret(t, streamSym(t, lib, symMakeThrowingRecordSeq), 0, recSeqType, swiftcall.Int(2), swiftcall.Int(^uintptr(0)))
				st, _, err := art.OpenAsyncSequence(seq)
				if err != nil {
					seq.Destroy()
					t.Fatalf("OpenAsyncSequence: %v", err)
				}
				_ = seq.Destroy()
				cctx, ccancel := context.WithCancel(context.Background())
				c, ec := st.Chan(cctx)
				mv, ok := <-c
				if !ok {
					ccancel()
					st.Close()
					t.Fatalf("balanced Chan failed: %v", <-ec)
				}
				_ = mv.Destroy()
				ccancel()
				<-ec
				_ = st.Close()
			}
		},
		func(n int) {
			for range n {
				seq := callSret(t, streamSym(t, lib, symMakeThrowingRecordSeq), 0, recSeqType, swiftcall.Int(2), swiftcall.Int(^uintptr(0)))
				st, _, err := art.OpenAsyncSequence(seq)
				if err != nil {
					seq.Destroy()
					t.Fatalf("OpenAsyncSequence: %v", err)
				}
				_ = seq.Destroy()
				mv, ok, err := st.Next(ctx)
				if err != nil || !ok {
					st.Close()
					t.Fatalf("leaking Next: ok=%v err=%v", ok, err)
				}
				// Deliberately Discard instead of Destroy to leak StreamRecord's String + StreamRef.
				mv.Discard()
				_ = st.Close()
			}
		},
	)
}

func TestAsyncGoChanSwiftAsyncStreamRoundTrip(t *testing.T) {
	art, rt, lib := openStreamTestRuntime(t)

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatalf("Int type: %v", err)
	}
	strType, err := rt.TypeByMangledName("SS")
	if err != nil {
		t.Fatalf("String type: %v", err)
	}
	asyncStreamIterMa := concSym(t, "$sScS8IteratorVMa")
	intIterType := streamTypeFromAccessor(t, rt, asyncStreamIterMa, intType.Pointer())
	strIterType := streamTypeFromAccessor(t, rt, asyncStreamIterMa, strType.Pointer())

	// Part A: Go chan int -> Swift AsyncStream<Int> -> Swift `for await` consumer!
	consumeIntFn, err := art.Lookup(symIntStreamBridgeConsumeAFP)
	if err != nil {
		t.Fatalf("Lookup(IntStreamBridge.consumeSum): %v", err)
	}
	consumeIntPlan := swiftasync.Plan{
		Symbol: "IntStreamBridge.consumeSum", Result: swiftasync.ResultWord, Self: true,
	}

	bridge := uintptr(streamCallInt(t, lib, symMakeIntStreamBridge))
	if bridge == 0 {
		t.Fatal("makeIntStreamBridge returned nil")
	}
	goCh := make(chan int, 4)
	var producerWG sync.WaitGroup
	producerWG.Add(1)
	go func() {
		defer producerWG.Done()
		for v := range goCh {
			streamCallVoid(t, lib, symIntStreamBridgeYield, bridge, uintptr(v))
		}
		streamCallVoid(t, lib, symIntStreamBridgeFinish, bridge)
	}()

	go func() {
		for i := 1; i <= 10; i++ {
			goCh <- i * 5
		}
		close(goCh)
	}()

	sum, err := art.CallWord(context.Background(), consumeIntPlan, consumeIntFn, bridge)
	producerWG.Wait()
	rt.Release(bridge)
	if err != nil {
		t.Fatalf("IntStreamBridge.consumeSum: %v", err)
	}
	if int(sum) != 275 {
		t.Fatalf("Go chan -> Swift AsyncStream sum = %d, want 275", int(sum))
	}

	// Part B: Go chan int -> Swift AsyncStream<Int> -> Swift `for await` cancelled mid-flight!
	bridgeCancel := uintptr(streamCallInt(t, lib, symMakeIntStreamBridge))
	streamCallVoid(t, lib, symIntStreamBridgeYield, bridgeCancel, 10)
	streamCallVoid(t, lib, symIntStreamBridgeYield, bridgeCancel, 20)
	// Intentionally do NOT call finish(); cancel ctx mid-flight so Swift's
	// `for await` wakes promptly on swift_task_cancel and returns partial sum 30!
	cancelCtx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	start := time.Now()
	partialSum, err := art.CallWord(cancelCtx, consumeIntPlan, consumeIntFn, bridgeCancel)
	elapsed := time.Since(start)
	streamCallVoid(t, lib, symIntStreamBridgeFinish, bridgeCancel)
	rt.Release(bridgeCancel)
	if err != nil {
		t.Fatalf("cancelled consumeSum error: %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("cancelled consumeSum took %v, want prompt wake-up", elapsed)
	}
	if int(partialSum) != 30 {
		t.Fatalf("cancelled consumeSum = %d, want 30", int(partialSum))
	}

	// Part C: Full round-trip Go chan string -> Swift AsyncStream<String> -> Go iter.Seq2 & <-chan!
	roundTripStrings := func(useChan bool, cancelAfter int) ([]string, error) {
		sb := uintptr(streamCallInt(t, lib, symMakeStringStreamBridge))
		defer rt.Release(sb)

		iterMV := callSret(t, streamSym(t, lib, symStringStreamBridgeMakeIter), sb, strIterType)
		raw, _, err := art.OpenAsyncIterator(iterMV)
		if err != nil {
			iterMV.Destroy()
			return nil, err
		}
		strs := swiftasync.MapStream(raw, readSwiftStringFromMV, nil)
		defer strs.Close()

		inCh := make(chan string, 4)
		stopProd := make(chan struct{})
		var pwg sync.WaitGroup
		pwg.Add(1)
		go func() {
			defer pwg.Done()
			defer streamCallVoid(t, lib, symStringStreamBridgeFinish, sb)
			for {
				select {
				case s, ok := <-inCh:
					if !ok {
						return
					}
					ss, err := swiftstring.FromUTF8(s)
					if err != nil {
						return
					}
					streamCallVoid(t, lib, symStringStreamBridgeYield, sb, uintptr(ss.CountAndFlags), ss.Object)
					_ = ss.Release()
				case <-stopProd:
					return
				}
			}
		}()

		go func() {
			for i := range 6 {
				select {
				case inCh <- fmt.Sprintf("go-chan-roundtrip-heap-string-%d-0123456789abcdef", i):
				case <-stopProd:
					return
				}
			}
			close(inCh)
		}()

		var out []string
		var retErr error
		rctx, rcancel := context.WithCancel(context.Background())
		defer rcancel()

		if !useChan {
			for s, err := range strs.All(rctx) {
				if err != nil {
					retErr = err
					break
				}
				out = append(out, s)
				if cancelAfter > 0 && len(out) >= cancelAfter {
					rcancel()
					break
				}
			}
		} else {
			ch, errCh := strs.Chan(rctx)
			for s := range ch {
				out = append(out, s)
				if cancelAfter > 0 && len(out) >= cancelAfter {
					rcancel()
					break
				}
			}
			retErr = <-errCh
		}
		close(stopProd)
		pwg.Wait()
		return out, retErr
	}

	gotAll, err := roundTripStrings(false, 0)
	if err != nil {
		t.Fatalf("roundTripStrings(All): %v", err)
	}
	if len(gotAll) != 6 || gotAll[0] != "go-chan-roundtrip-heap-string-0-0123456789abcdef" || gotAll[5] != "go-chan-roundtrip-heap-string-5-0123456789abcdef" {
		t.Fatalf("roundTripStrings(All) = %v", gotAll)
	}

	gotChan, err := roundTripStrings(true, 0)
	if err != nil {
		t.Fatalf("roundTripStrings(Chan): %v", err)
	}
	if len(gotChan) != 6 || gotChan[5] != gotAll[5] {
		t.Fatalf("roundTripStrings(Chan) = %v", gotChan)
	}

	gotAbort, err := roundTripStrings(true, 2)
	if len(gotAbort) != 2 {
		t.Fatalf("roundTripStrings(Chan abort) len = %d, want 2 (err=%v)", len(gotAbort), err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("roundTripStrings(Chan abort) err = %v, want context.Canceled", err)
	}

	// Part D: Early Stream.Close() cancels an in-flight Swift AsyncStream.next()
	// and waits for completion before destroying the iterator.
	closeBridge := uintptr(streamCallInt(t, lib, symMakeIntStreamBridge))
	closeIterMV := callSret(t, streamSym(t, lib, symIntStreamBridgeMakeIter), closeBridge, intIterType)
	closeStream, _, err := art.OpenAsyncIterator(closeIterMV)
	if err != nil {
		closeIterMV.Destroy()
		rt.Release(closeBridge)
		t.Fatalf("OpenAsyncIterator(closeBridge): %v", err)
	}
	nextDone := make(chan error, 1)
	go func() {
		mv, ok, err := closeStream.Next(context.Background())
		if mv != nil {
			_ = mv.Destroy()
		}
		if err != nil {
			nextDone <- err
			return
		}
		if ok {
			nextDone <- errors.New("unexpected element from empty bridge")
			return
		}
		nextDone <- nil
	}()
	time.Sleep(15 * time.Millisecond)
	closeStart := time.Now()
	if err := closeStream.Close(); err != nil {
		t.Fatalf("closeStream.Close: %v", err)
	}
	if time.Since(closeStart) > 2*time.Second {
		t.Fatalf("closeStream.Close took %v, want prompt cancel", time.Since(closeStart))
	}
	if err := <-nextDone; err != nil && !errors.Is(err, swiftasync.ErrStreamClosed) {
		t.Fatalf("in-flight Next after Close: %v", err)
	}
	streamCallVoid(t, lib, symIntStreamBridgeFinish, closeBridge)
	rt.Release(closeBridge)

	// Ownership balance on Go chan -> Swift AsyncStream<Int> -> Go iter.Seq2 round-trip.
	assertAsyncBalance(t, 160,
		func(n int) {
			for range n {
				b := uintptr(streamCallInt(t, lib, symMakeIntStreamBridge))
				iterMV := callSret(t, streamSym(t, lib, symIntStreamBridgeMakeIter), b, intIterType)
				raw, _, err := art.OpenAsyncIterator(iterMV)
				if err != nil {
					iterMV.Destroy()
					rt.Release(b)
					t.Fatalf("OpenAsyncIterator: %v", err)
				}
				streamCallVoid(t, lib, symIntStreamBridgeYield, b, 42)
				streamCallVoid(t, lib, symIntStreamBridgeFinish, b)
				for mv, err := range raw.All(context.Background()) {
					if err != nil {
						raw.Close()
						rt.Release(b)
						t.Fatalf("All: %v", err)
					}
					_ = mv.Destroy()
				}
				_ = raw.Close()
				rt.Release(b)
			}
		},
		func(n int) {
			for i := range n {
				if _, err := swiftstring.FromUTF8(fmt.Sprintf("roundtrip-leak-control-%d-0123456789", i)); err != nil {
					t.Fatalf("FromUTF8: %v", err)
				}
			}
		},
	)
}

// MARK: - 3. Swift 6 Typed Throws tests

func TestAsyncSwift6TypedThrows(t *testing.T) {
	art, rt, lib := openStreamTestRuntime(t)
	ctx := context.Background()

	// 1. Direct class typed error: asyncTypedClass(_ x: Int) async throws(ClassTypedError) -> Int
	classFn, err := art.Lookup(symAsyncTypedClassAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncTypedClass): %v", err)
	}
	classPlan := swiftasync.Plan{
		Symbol: "asyncTypedClass", Args: 1, Result: swiftasync.ResultWord, TypedError: swiftasync.TypedErrorDirect,
	}
	got, err := art.CallWord(ctx, classPlan, classFn, 0, 10)
	if err != nil || int(got) != 41 {
		t.Fatalf("asyncTypedClass(10) = (%d, %v), want (41, nil)", int(got), err)
	}

	beforeClassDeinits := streamCallInt(t, lib, symReadTypedClassErrDeinits)
	_, err = art.CallWord(ctx, classPlan, classFn, 0, ^uintptr(6) /* -7 */)
	var te *swiftasync.TypedError
	if !errors.As(err, &te) || te.Indirect {
		t.Fatalf("asyncTypedClass(-7) err = %v, want direct *TypedError", err)
	}
	errObj := te.Direct.Words[0]
	if errObj == 0 {
		t.Fatal("ClassTypedError object pointer in x0 is 0")
	}
	var noArgs [7]uintptr
	code, _, _, _, callErr := swiftcall.Call(streamSym(t, lib, symClassTypedErrorCode), errObj, &noArgs, 0)
	rt.Release(errObj)
	if callErr != nil || int(code) != -7 {
		t.Fatalf("ClassTypedError.code = (%d, %v), want (-7, nil)", int(code), callErr)
	}
	if delta := streamCallInt(t, lib, symReadTypedClassErrDeinits) - beforeClassDeinits; delta != 1 {
		t.Fatalf("ClassTypedError deinit delta = %d, want 1", delta)
	}

	// 2. Direct @frozen enum typed error (Int return and Double return).
	frozenFn, err := art.Lookup(symAsyncTypedFrozenAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncTypedFrozen): %v", err)
	}
	frozenPlan := swiftasync.Plan{
		Symbol: "asyncTypedFrozen", Args: 1, Result: swiftasync.ResultWord, TypedError: swiftasync.TypedErrorDirect,
	}
	got, err = art.CallWord(ctx, frozenPlan, frozenFn, 0, 5)
	if err != nil || int(got) != 15 {
		t.Fatalf("asyncTypedFrozen(5) = (%d, %v), want (15, nil)", int(got), err)
	}
	// .limitExceeded(-9): payload = -9 in x0, tag = 0 in x1 (payload case).
	_, err = art.CallWord(ctx, frozenPlan, frozenFn, 0, ^uintptr(8) /* -9 */)
	te = nil
	if !errors.As(err, &te) || te.Indirect {
		t.Fatalf("asyncTypedFrozen(-9) err = %v, want direct *TypedError", err)
	}
	if int(te.Direct.Words[0]) != -9 || te.Direct.Words[1]&0xff != 0 {
		t.Fatalf("FrozenTypedError.limitExceeded(-9) = (%d, tag=%d), want (-9, 0)", int(te.Direct.Words[0]), te.Direct.Words[1]&0xff)
	}
	// .badInput: empty case tag = 1 in x1.
	_, err = art.CallWord(ctx, frozenPlan, frozenFn, 0, 0)
	te = nil
	if !errors.As(err, &te) || te.Indirect || te.Direct.Words[1]&0xff != 1 {
		t.Fatalf("FrozenTypedError.badInput = (%+v, err=%v), want tag 1", te, err)
	}

	// Double return with direct @frozen enum typed error: Double in d0 on success,
	// FrozenTypedError in x0..x1 on throw.
	dblFrozenFn, err := art.Lookup(symAsyncTypedDoubleFrozAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncTypedDoubleFrozen): %v", err)
	}
	dblFrozenPlan := swiftasync.Plan{
		Symbol: "asyncTypedDoubleFrozen", FloatArgs: 1, Result: swiftasync.ResultDirect, ResultFloats: 1, TypedError: swiftasync.TypedErrorDirect,
	}
	res, err := art.CallDirect(ctx, dblFrozenPlan, dblFrozenFn, 0, nil, []float64{4.25})
	if err != nil || math.Abs(res.Floats[0]-10.0) > 1e-12 {
		t.Fatalf("asyncTypedDoubleFrozen(4.25) = (%v, %v), want (10.0, nil)", res.Floats[0], err)
	}
	_, err = art.CallDirect(ctx, dblFrozenPlan, dblFrozenFn, 0, nil, []float64{-6.0})
	te = nil
	if !errors.As(err, &te) || te.Indirect || int(te.Direct.Words[0]) != -6 || te.Direct.Words[1]&0xff != 0 {
		t.Fatalf("asyncTypedDoubleFrozen(-6.0) = (%+v, err=%v), want (-6, tag=0)", te, err)
	}

	// 3. Indirect resilient enum typed error via CallTypedError + VWT destroy balance.
	resErrType := streamTypeFromAccessor(t, rt, streamSym(t, lib, symResilientTypedErrorMeta))
	resFn, err := art.Lookup(symAsyncTypedResilientAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncTypedResilient): %v", err)
	}
	resPlan := swiftasync.Plan{
		Symbol: "asyncTypedResilient", Args: 1, Result: swiftasync.ResultWord, TypedError: swiftasync.TypedErrorIndirect,
	}
	// Verify CallWord refuses TypedErrorIndirect cleanly.
	if _, err := art.CallWord(ctx, resPlan, resFn, 0, 5); err == nil {
		t.Fatal("CallWord accepted TypedErrorIndirect, want refusal")
	}

	res, err = art.CallTypedError(ctx, resPlan, resFn, 0, resErrType, []uintptr{6}, nil)
	if err != nil || int(res.Words[0]) != 20 {
		t.Fatalf("asyncTypedResilient(6) = (%d, %v), want (20, nil)", int(res.Words[0]), err)
	}

	readSummaryCode := func(mv *swiftruntime.ManagedValue) int {
		t.Helper()
		var a [7]uintptr
		v, _, _, _, err := swiftcall.Call(streamSym(t, lib, symResilientTypedErrorCode), uintptr(mv.Pointer()), &a, 0)
		if err != nil {
			t.Fatalf("ResilientTypedError.summaryCode: %v", err)
		}
		runtime.KeepAlive(mv)
		return int(v)
	}

	beforePayload := streamCallInt(t, lib, symReadTypedPayloadDeinits)
	_, err = art.CallTypedError(ctx, resPlan, resFn, 0, resErrType, []uintptr{^uintptr(3) /* -4 */}, nil)
	te = nil
	if !errors.As(err, &te) || !te.Indirect || te.ManagedValue() == nil {
		t.Fatalf("asyncTypedResilient(-4) = %v, want indirect *TypedError with ManagedValue", err)
	}
	if !strings.Contains(te.TypeName, "ResilientTypedError") {
		te.Destroy()
		t.Fatalf("TypedError.TypeName = %q, want ResilientTypedError", te.TypeName)
	}
	if sc := readSummaryCode(te.ManagedValue()); sc != -4*100+4 {
		te.Destroy()
		t.Fatalf("ResilientTypedError.summaryCode = %d, want %d", sc, -4*100+4)
	}
	if delta := streamCallInt(t, lib, symReadTypedPayloadDeinits) - beforePayload; delta != 0 {
		te.Destroy()
		t.Fatalf("TypedErrorPayload deinited before Destroy (delta=%d)", delta)
	}
	if err := te.Destroy(); err != nil {
		t.Fatalf("te.Destroy: %v", err)
	}
	if delta := streamCallInt(t, lib, symReadTypedPayloadDeinits) - beforePayload; delta != 1 {
		t.Fatalf("TypedErrorPayload deinit delta after Destroy = %d, want 1", delta)
	}

	// 4. Both ResultIndirect AND TypedErrorIndirect via CallIndirectTypedError.
	recType := streamTypeFromAccessor(t, rt, streamSym(t, lib, symStreamRecordMeta))
	bothFn, err := art.Lookup(symAsyncTypedIndirBothAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncTypedIndirectBoth): %v", err)
	}
	bothPlan := swiftasync.Plan{
		Symbol: "asyncTypedIndirectBoth", Args: 1, Result: swiftasync.ResultIndirect, TypedError: swiftasync.TypedErrorIndirect,
	}

	beforeRefs := streamCallInt(t, lib, symReadStreamRefDeinits)
	okMV, err := art.CallIndirectTypedError(ctx, bothPlan, bothFn, 0, recType, resErrType, 9)
	if err != nil {
		t.Fatalf("asyncTypedIndirectBoth(9): %v", err)
	}
	sc, ll := readStreamRecord(t, lib, okMV)
	if sc != 9*100+9 || ll == 0 {
		okMV.Destroy()
		t.Fatalf("asyncTypedIndirectBoth(9) = (score=%d, labelLen=%d)", sc, ll)
	}
	if err := okMV.Destroy(); err != nil {
		t.Fatalf("okMV.Destroy: %v", err)
	}
	if delta := streamCallInt(t, lib, symReadStreamRefDeinits) - beforeRefs; delta != 1 {
		t.Fatalf("success StreamRef deinit delta = %d, want 1", delta)
	}

	beforeRefs = streamCallInt(t, lib, symReadStreamRefDeinits)
	beforePayload = streamCallInt(t, lib, symReadTypedPayloadDeinits)
	badMV, err := art.CallIndirectTypedError(ctx, bothPlan, bothFn, 0, recType, resErrType, ^uintptr(4) /* -5 */)
	te = nil
	if badMV != nil || !errors.As(err, &te) || !te.Indirect || te.ManagedValue() == nil {
		t.Fatalf("asyncTypedIndirectBoth(-5) = (%v, %v), want (nil, indirect *TypedError)", badMV, err)
	}
	if gotCode := readSummaryCode(te.ManagedValue()); gotCode != -5*100+6 {
		te.Destroy()
		t.Fatalf("asyncTypedIndirectBoth(-5) summaryCode = %d, want %d", gotCode, -5*100+6)
	}
	if err := te.Destroy(); err != nil {
		t.Fatalf("te.Destroy: %v", err)
	}
	if delta := streamCallInt(t, lib, symReadStreamRefDeinits) - beforeRefs; delta != 1 {
		t.Fatalf("throw transient StreamRef deinit delta = %d, want 1", delta)
	}
	if delta := streamCallInt(t, lib, symReadTypedPayloadDeinits) - beforePayload; delta != 1 {
		t.Fatalf("throw TypedErrorPayload deinit delta = %d, want 1", delta)
	}

	// 5. Self: true receiver + TypedErrorIndirect (x20 self + trailing x1 error buffer).
	workerFn, err := art.Lookup(symTypedWorkerStepResAFP)
	if err != nil {
		t.Fatalf("Lookup(TypedWorker.stepResilient): %v", err)
	}
	workerPlan := swiftasync.Plan{
		Symbol: "TypedWorker.stepResilient", Args: 1, Result: swiftasync.ResultWord, Self: true, TypedError: swiftasync.TypedErrorIndirect,
	}
	beforeWorkers := streamCallInt(t, lib, symReadTypedWorkerDeinits)
	beforePayload = streamCallInt(t, lib, symReadTypedPayloadDeinits)
	worker := uintptr(streamCallInt(t, lib, symMakeTypedWorker, 7))
	res, err = art.CallTypedError(ctx, workerPlan, workerFn, worker, resErrType, []uintptr{3}, nil)
	if err != nil || int(res.Words[0]) != 73 {
		rt.Release(worker)
		t.Fatalf("TypedWorker(7).stepResilient(3) = (%d, %v), want (73, nil)", int(res.Words[0]), err)
	}
	_, err = art.CallTypedError(ctx, workerPlan, workerFn, worker, resErrType, []uintptr{^uintptr(1) /* -2 */}, nil)
	te = nil
	if !errors.As(err, &te) || !te.Indirect {
		rt.Release(worker)
		t.Fatalf("TypedWorker(7).stepResilient(-2) = %v, want indirect *TypedError", err)
	}
	if gotCode := readSummaryCode(te.ManagedValue()); gotCode != -2*100+7 {
		te.Destroy()
		rt.Release(worker)
		t.Fatalf("TypedWorker summaryCode = %d, want %d", gotCode, -2*100+7)
	}
	_ = te.Destroy()
	rt.Release(worker)
	if delta := streamCallInt(t, lib, symReadTypedPayloadDeinits) - beforePayload; delta != 1 {
		t.Fatalf("worker TypedErrorPayload deinit delta = %d, want 1", delta)
	}
	if delta := streamCallInt(t, lib, symReadTypedWorkerDeinits) - beforeWorkers; delta != 1 {
		t.Fatalf("TypedWorker deinit delta = %d, want 1", delta)
	}

	// 6. Ownership balance on indirect typed throws (throw path vs leaking Discard).
	assertAsyncBalance(t, 320,
		func(n int) {
			for i := range n {
				_, err := art.CallTypedError(ctx, resPlan, resFn, 0, resErrType, []uintptr{^uintptr(i)}, nil)
				var te *swiftasync.TypedError
				if !errors.As(err, &te) {
					t.Fatalf("balanced CallTypedError(%d): %v", i, err)
				}
				if err := te.Destroy(); err != nil {
					t.Fatalf("te.Destroy(%d): %v", i, err)
				}
			}
		},
		func(n int) {
			for i := range n {
				_, err := art.CallTypedError(ctx, resPlan, resFn, 0, resErrType, []uintptr{^uintptr(i)}, nil)
				var te *swiftasync.TypedError
				if !errors.As(err, &te) {
					t.Fatalf("leaking CallTypedError(%d): %v", i, err)
				}
				// Deliberately Discard instead of Destroy to leak TypedErrorPayload.
				te.ManagedValue().Discard()
			}
		},
	)
}
