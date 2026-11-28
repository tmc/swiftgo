//go:build darwin && arm64

package swiftasync_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftmainloop"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	symReadDetailedErrorDeinits = "$s17swiftasyncfixture24readDetailedErrorDeinitsSiyF"
	symReadPayloadRefDeinits    = "$s17swiftasyncfixture21readPayloadRefDeinitsSiyF"
	symReadCounterDeinits       = "$s17swiftasyncfixture18readCounterDeinitsSiyF"

	symAsyncThrowsDetailedAFP   = "$s17swiftasyncfixture19asyncThrowsDetailedyS2iYaKFTu"
	symAsyncStringAFP           = "$s17swiftasyncfixture11asyncStringySSSi_SbtYaFTu"
	symAsyncStringThrowsAFP     = "$s17swiftasyncfixture17asyncStringThrowsySSSi_SbtYaKFTu"
	symAsyncStringLenAFP        = "$s17swiftasyncfixture14asyncStringLenySiSSYaFTu"
	symAsyncPairIntsAFP         = "$s17swiftasyncfixture13asyncPairIntsySi_SitSiYaFTu"
	symAsyncQuadIntsAFP         = "$s17swiftasyncfixture13asyncQuadIntsySi_S3itSiYaFTu"
	symAsyncQuadIntsThrowsAFP   = "$s17swiftasyncfixture19asyncQuadIntsThrowsySi_S3itSiYaKFTu"
	symAsyncDoubleAFP           = "$s17swiftasyncfixture11asyncDoubleyS2dYaFTu"
	symAsyncDoublePairAFP       = "$s17swiftasyncfixture15asyncDoublePairySd_SdtSd_SdtYaFTu"
	symAsyncMixedAFP            = "$s17swiftasyncfixture10asyncMixedySi_SdtSi_SdtYaFTu"
	symAsyncMixedThrowsAFP      = "$s17swiftasyncfixture16asyncMixedThrowsySi_SdtSi_SdtYaKFTu"
	symAsyncVoidFloatAFP        = "$s17swiftasyncfixture14asyncVoidFloatyySdYaFTu"
	symAsyncRecordMeta          = "$s17swiftasyncfixture11AsyncRecordVMa"
	symAsyncRecordTagValue      = "$s17swiftasyncfixture11AsyncRecordV8tagValueSivg"
	symAsyncRecordLabelLen      = "$s17swiftasyncfixture11AsyncRecordV8labelLenSivg"
	symAsyncMakeRecordAFP       = "$s17swiftasyncfixture15asyncMakeRecordyAA05AsyncD0VSiYaFTu"
	symAsyncMakeRecordFloatAFP  = "$s17swiftasyncfixture20asyncMakeRecordFloatyAA05AsyncD0VSi_SdtYaFTu"
	symAsyncMakeRecordThrowsAFP = "$s17swiftasyncfixture21asyncMakeRecordThrowsyAA05AsyncD0VSiYaKFTu"

	symCounterStepThrowsAFP = "$s17swiftasyncfixture12AsyncCounterC10stepThrowsyS2iYaKFTjTu"
	symCounterGreetAFP      = "$s17swiftasyncfixture12AsyncCounterC5greetySSSi_SbtYaFTjTu"
	symCounterMakeRecordAFP = "$s17swiftasyncfixture12AsyncCounterC10makeRecordyAA0bE0VSiYaKFTjTu"

	symMainStringAFP = "$s17swiftasyncfixture10mainStringySSSi_SbtYaKFTu"
	symMainRecordAFP = "$s17swiftasyncfixture10mainRecordyAA05AsyncC0VSiYaKFTu"
)

func recordType(t *testing.T, rt *swiftruntime.Runtime) swiftruntime.Type {
	t.Helper()
	var a [7]uintptr
	metaPtr, _, _, _, err := swiftcall.Call(fixtureSym(t, symAsyncRecordMeta), 0, &a, 1)
	if err != nil || metaPtr == 0 {
		t.Fatalf("AsyncRecord metadata accessor: ptr=%#x err=%v", metaPtr, err)
	}
	typ, err := rt.TypeFromPointer(metaPtr)
	if err != nil {
		t.Fatalf("TypeFromPointer(AsyncRecord): %v", err)
	}
	return typ
}

func readRecordFields(t *testing.T, mv *swiftruntime.ManagedValue) (tagVal, labelLen int) {
	t.Helper()
	var args [7]uintptr
	tv, _, _, _, err := swiftcall.Call(fixtureSym(t, symAsyncRecordTagValue), uintptr(mv.Pointer()), &args, 0)
	if err != nil {
		t.Fatalf("AsyncRecord.tagValue: %v", err)
	}
	ll, _, _, _, err := swiftcall.Call(fixtureSym(t, symAsyncRecordLabelLen), uintptr(mv.Pointer()), &args, 0)
	if err != nil {
		t.Fatalf("AsyncRecord.labelLen: %v", err)
	}
	return int(tv), int(ll)
}

func TestAsyncDirectStringAndThrows(t *testing.T) {
	art, _ := openTestRuntime(t)
	ctx := context.Background()

	strFn, err := art.Lookup(symAsyncStringAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncString): %v", err)
	}
	strPlan := swiftasync.Plan{Symbol: "asyncString", Args: 2, Result: swiftasync.ResultString}

	// Small inline String (<= 15 bytes).
	shortGot, err := art.CallString(ctx, strPlan, strFn, 0, 42, 0)
	if err != nil {
		t.Fatalf("CallString(short): %v", err)
	}
	if shortGot != "ok-42" {
		t.Fatalf("asyncString(42, false) = %q, want %q", shortGot, "ok-42")
	}

	// Heap-allocated String (> 15 bytes).
	longGot, err := art.CallString(ctx, strPlan, strFn, 0, 99, 1)
	if err != nil {
		t.Fatalf("CallString(long): %v", err)
	}
	wantLong := "swiftasync-heap-string-payload-99-0123456789abcdef"
	if longGot != wantLong {
		t.Fatalf("asyncString(99, true) = %q, want %q", longGot, wantLong)
	}

	// Throwing async String: both success and throw paths.
	throwsFn, err := art.Lookup(symAsyncStringThrowsAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncStringThrows): %v", err)
	}
	throwsPlan := swiftasync.Plan{Symbol: "asyncStringThrows", Args: 2, Result: swiftasync.ResultString, Throws: true}

	okStr, err := art.CallString(ctx, throwsPlan, throwsFn, 0, 7, 1)
	if err != nil {
		t.Fatalf("asyncStringThrows(7, true): %v", err)
	}
	if want := "swiftasync-heap-throws-payload-7-0123456789abcdef"; okStr != want {
		t.Fatalf("asyncStringThrows(7, true) = %q, want %q", okStr, want)
	}

	beforeErr := syncCallInt(t, symReadDetailedErrorDeinits)
	_, err = art.CallString(ctx, throwsPlan, throwsFn, 0, ^uintptr(6) /* -7 */, 1)
	if err == nil {
		t.Fatal("asyncStringThrows(-7) succeeded, want error")
	}
	var asyncErr *swiftasync.Error
	if !errors.As(err, &asyncErr) {
		t.Fatalf("error = %T (%v), want *swiftasync.Error", err, err)
	}
	if asyncErr.TypeName != "swiftasyncfixture.DetailedError" {
		t.Errorf("TypeName = %q, want swiftasyncfixture.DetailedError", asyncErr.TypeName)
	}
	if asyncErr.Description != "detailed async error -7" {
		t.Errorf("Description = %q, want %q", asyncErr.Description, "detailed async error -7")
	}
	var swiftErr *swiftruntime.SwiftError
	if !errors.As(err, &swiftErr) || swiftErr.Ptr == 0 {
		t.Errorf("errors.As(*swiftruntime.SwiftError) failed for %v", err)
	}
	if delta := syncCallInt(t, symReadDetailedErrorDeinits) - beforeErr; delta != 1 {
		t.Fatalf("DetailedError deinit delta = %d, want 1", delta)
	}

	// Passing a Swift.String parameter borrowed across suspension.
	lenFn, err := art.Lookup(symAsyncStringLenAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncStringLen): %v", err)
	}
	lenPlan := swiftasync.Plan{Symbol: "asyncStringLen", Args: 2, Result: swiftasync.ResultWord}
	for _, sample := range []string{"short", "a-heap-allocated-utf8-string-passed-across-task-yield-🚀"} {
		s, err := swiftstring.FromUTF8(sample)
		if err != nil {
			t.Fatalf("FromUTF8(%q): %v", sample, err)
		}
		gotLen, callErr := art.CallWord(ctx, lenPlan, lenFn, 0, uintptr(s.CountAndFlags), s.Object)
		relErr := s.Release()
		if callErr != nil {
			t.Fatalf("asyncStringLen(%q): %v", sample, callErr)
		}
		if relErr != nil {
			t.Fatalf("Release(%q): %v", sample, relErr)
		}
		if int(gotLen) != len(sample) {
			t.Fatalf("asyncStringLen(%q) = %d, want %d", sample, int(gotLen), len(sample))
		}
	}

	// Ownership balance: CallString on heap Strings must leak zero malloc blocks
	// against a deliberately leaking 2-word CallDirect control.
	directStrPlan := swiftasync.Plan{Symbol: "asyncStringDirect", Args: 2, Result: swiftasync.ResultDirect, ResultWords: 2}
	assertAsyncBalance(t, 640,
		func(n int) {
			for i := range n {
				s, err := art.CallString(ctx, strPlan, strFn, 0, uintptr(i), 1)
				if err != nil || len(s) == 0 {
					t.Fatalf("balanced CallString(%d): %q, %v", i, s, err)
				}
			}
		},
		func(n int) {
			for i := range n {
				// Deliberately skip swiftstring.String.Release() to prove
				// heap String storage leaks when unreleased.
				if _, err := art.CallDirect(ctx, directStrPlan, strFn, 0, []uintptr{uintptr(i), 1}, nil); err != nil {
					t.Fatalf("leaking CallDirect(%d): %v", i, err)
				}
			}
		},
	)
}

func TestAsyncMultiWordAndFloatDirectReturns(t *testing.T) {
	art, _ := openTestRuntime(t)
	ctx := context.Background()

	// 2-word direct integer tuple (x0, x1).
	pairFn, err := art.Lookup(symAsyncPairIntsAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncPairInts): %v", err)
	}
	res, err := art.CallDirect(ctx, swiftasync.Plan{
		Symbol: "asyncPairInts", Args: 1, Result: swiftasync.ResultDirect, ResultWords: 2,
	}, pairFn, 0, []uintptr{21}, nil)
	if err != nil {
		t.Fatalf("asyncPairInts(21): %v", err)
	}
	if int(res.Words[0]) != 22 || int(res.Words[1]) != 42 {
		t.Fatalf("asyncPairInts(21) = (%d, %d), want (22, 42)", int(res.Words[0]), int(res.Words[1]))
	}

	// 4-word direct integer tuple (x0..x3).
	quadFn, err := art.Lookup(symAsyncQuadIntsAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncQuadInts): %v", err)
	}
	res, err = art.CallDirect(ctx, swiftasync.Plan{
		Symbol: "asyncQuadInts", Args: 1, Result: swiftasync.ResultDirect, ResultWords: 4,
	}, quadFn, 0, []uintptr{5}, nil)
	if err != nil {
		t.Fatalf("asyncQuadInts(5): %v", err)
	}
	wantQuad := [4]int{5, 15, 25, 35}
	for i, w := range wantQuad {
		if int(res.Words[i]) != w {
			t.Fatalf("asyncQuadInts(5).Words[%d] = %d, want %d", i, int(res.Words[i]), w)
		}
	}

	// Throwing 4-word direct tuple: success and throw.
	quadThrowsFn, err := art.Lookup(symAsyncQuadIntsThrowsAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncQuadIntsThrows): %v", err)
	}
	quadThrowsPlan := swiftasync.Plan{
		Symbol: "asyncQuadIntsThrows", Args: 1, Result: swiftasync.ResultDirect, ResultWords: 4, Throws: true,
	}
	res, err = art.CallDirect(ctx, quadThrowsPlan, quadThrowsFn, 0, []uintptr{3}, nil)
	if err != nil {
		t.Fatalf("asyncQuadIntsThrows(3): %v", err)
	}
	if int(res.Words[0]) != 3 || int(res.Words[1]) != 6 || int(res.Words[2]) != 9 || int(res.Words[3]) != 12 {
		t.Fatalf("asyncQuadIntsThrows(3) = %v, want [3 6 9 12]", res.Words)
	}
	beforeErr := syncCallInt(t, symReadDetailedErrorDeinits)
	_, err = art.CallDirect(ctx, quadThrowsPlan, quadThrowsFn, 0, []uintptr{^uintptr(2) /* -3 */}, nil)
	if err == nil {
		t.Fatal("asyncQuadIntsThrows(-3) succeeded, want error")
	}
	if delta := syncCallInt(t, symReadDetailedErrorDeinits) - beforeErr; delta != 1 {
		t.Fatalf("DetailedError deinit delta = %d, want 1", delta)
	}

	// Single Double arg (d0) and return (d0).
	dblFn, err := art.Lookup(symAsyncDoubleAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncDouble): %v", err)
	}
	res, err = art.CallDirect(ctx, swiftasync.Plan{
		Symbol: "asyncDouble", FloatArgs: 1, Result: swiftasync.ResultDirect, ResultFloats: 1,
	}, dblFn, 0, nil, []float64{3.25})
	if err != nil {
		t.Fatalf("asyncDouble(3.25): %v", err)
	}
	if res.Floats[0] != 7.0 {
		t.Fatalf("asyncDouble(3.25) = %v, want 7.0", res.Floats[0])
	}

	// Two Double args (d0, d1) and two Double returns (d0, d1).
	dblPairFn, err := art.Lookup(symAsyncDoublePairAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncDoublePair): %v", err)
	}
	res, err = art.CallDirect(ctx, swiftasync.Plan{
		Symbol: "asyncDoublePair", FloatArgs: 2, Result: swiftasync.ResultDirect, ResultFloats: 2,
	}, dblPairFn, 0, nil, []float64{10.5, 2.25})
	if err != nil {
		t.Fatalf("asyncDoublePair(10.5, 2.25): %v", err)
	}
	if res.Floats[0] != 12.75 || res.Floats[1] != 8.25 {
		t.Fatalf("asyncDoublePair(10.5, 2.25) = (%v, %v), want (12.75, 8.25)", res.Floats[0], res.Floats[1])
	}

	// Mixed integer + float args (x0, d0) and returns (x0, d0), non-throwing and throwing.
	mixedFn, err := art.Lookup(symAsyncMixedAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncMixed): %v", err)
	}
	res, err = art.CallDirect(ctx, swiftasync.Plan{
		Symbol: "asyncMixed", Args: 1, FloatArgs: 1, Result: swiftasync.ResultDirect, ResultWords: 1, ResultFloats: 1,
	}, mixedFn, 0, []uintptr{7}, []float64{1.5})
	if err != nil {
		t.Fatalf("asyncMixed(7, 1.5): %v", err)
	}
	if int(res.Words[0]) != 107 || math.Abs(res.Floats[0]-4.5) > 1e-12 {
		t.Fatalf("asyncMixed(7, 1.5) = (%d, %v), want (107, 4.5)", int(res.Words[0]), res.Floats[0])
	}

	mixedThrowsFn, err := art.Lookup(symAsyncMixedThrowsAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncMixedThrows): %v", err)
	}
	mixedThrowsPlan := swiftasync.Plan{
		Symbol: "asyncMixedThrows", Args: 1, FloatArgs: 1, Result: swiftasync.ResultDirect, ResultWords: 1, ResultFloats: 1, Throws: true,
	}
	beforeErr = syncCallInt(t, symReadDetailedErrorDeinits)
	_, err = art.CallDirect(ctx, mixedThrowsPlan, mixedThrowsFn, 0, []uintptr{^uintptr(4) /* -5 */}, []float64{2.0})
	if err == nil {
		t.Fatal("asyncMixedThrows(-5, 2.0) succeeded, want error")
	}
	var asyncErr *swiftasync.Error
	if !errors.As(err, &asyncErr) || asyncErr.Description != "detailed async error -5" {
		t.Fatalf("asyncMixedThrows(-5) error = %v, want detailed async error -5", err)
	}
	if delta := syncCallInt(t, symReadDetailedErrorDeinits) - beforeErr; delta != 1 {
		t.Fatalf("DetailedError deinit delta = %d, want 1", delta)
	}

	// Void return with floatArgs via CallDirect (ResultWords == 0 && ResultFloats == 0).
	voidFloatFn, err := art.Lookup(symAsyncVoidFloatAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncVoidFloat): %v", err)
	}
	syncCallVoid(t, symResetCounters)
	res, err = art.CallDirect(ctx, swiftasync.Plan{
		Symbol: "asyncVoidFloat", FloatArgs: 1, Result: swiftasync.ResultDirect,
	}, voidFloatFn, 0, nil, []float64{3.25})
	if err != nil {
		t.Fatalf("CallDirect(asyncVoidFloat, 3.25): %v", err)
	}
	if res != (swiftasync.Result{}) {
		t.Fatalf("CallDirect(asyncVoidFloat) result = %+v, want zero", res)
	}
	if got := syncCallInt(t, symReadVoidCount); got != 325 {
		t.Fatalf("readVoidCount() after asyncVoidFloat(3.25) = %d, want 325", got)
	}
}

func TestAsyncIndirectWithFloats(t *testing.T) {
	art, rt := openTestRuntime(t)
	ctx := context.Background()
	recType := recordType(t, rt)

	fn, err := art.Lookup(symAsyncMakeRecordFloatAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncMakeRecordFloat): %v", err)
	}
	plan := swiftasync.Plan{
		Symbol:    "asyncMakeRecordFloat",
		Args:      1,
		FloatArgs: 1,
		Result:    swiftasync.ResultIndirect,
	}

	beforeRefs := syncCallInt(t, symReadPayloadRefDeinits)
	mv, err := art.CallIndirectWithFloats(ctx, plan, fn, 0, recType, []uintptr{10}, []float64{5.0})
	if err != nil {
		t.Fatalf("CallIndirectWithFloats(asyncMakeRecordFloat): %v", err)
	}
	tv, ll := readRecordFields(t, mv)
	wantLabel := "resilient-record-float-15-heap-allocated-string"
	if tv != 15*10+16 || ll != len(wantLabel) {
		mv.Destroy()
		t.Fatalf("AsyncRecord(10, 5.0) = (tagValue=%d, labelLen=%d), want (%d, %d)", tv, ll, 15*10+16, len(wantLabel))
	}
	if err := mv.Destroy(); err != nil {
		t.Fatalf("mv.Destroy: %v", err)
	}
	if delta := syncCallInt(t, symReadPayloadRefDeinits) - beforeRefs; delta != 1 {
		t.Fatalf("PayloadRef deinit delta after Destroy = %d, want 1", delta)
	}
}

func TestRuntimeNilReceiverWrapsErrClosed(t *testing.T) {
	var nilRT *swiftasync.Runtime
	ctx := context.Background()
	if _, err := nilRT.Lookup("x"); !errors.Is(err, swiftasync.ErrClosed) || !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("nil Lookup error = %v, want ErrClosed", err)
	}
	if err := nilRT.CallVoid(ctx, swiftasync.Plan{Symbol: "f", Result: swiftasync.ResultVoid}, swiftasync.Function{}, 0); !errors.Is(err, swiftasync.ErrClosed) || !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("nil CallVoid error = %v, want ErrClosed", err)
	}
	if _, _, err := nilRT.OpenAsyncIterator(nil); !errors.Is(err, swiftasync.ErrClosed) || !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("nil OpenAsyncIterator error = %v, want ErrClosed", err)
	}
	if _, _, err := nilRT.OpenAsyncSequence(nil); !errors.Is(err, swiftasync.ErrClosed) || !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("nil OpenAsyncSequence error = %v, want ErrClosed", err)
	}
	if got := swiftasync.CallsLive(); got < 0 {
		t.Fatalf("CallsLive() = %d, want >= 0", got)
	}
}

func TestAsyncNonTrivialIndirectRecordAndBalance(t *testing.T) {
	art, rt := openTestRuntime(t)
	ctx := context.Background()
	recType := recordType(t, rt)

	makeFn, err := art.Lookup(symAsyncMakeRecordAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncMakeRecord): %v", err)
	}
	makePlan := swiftasync.Plan{Symbol: "asyncMakeRecord", Args: 1, Result: swiftasync.ResultIndirect}

	beforeRefs := syncCallInt(t, symReadPayloadRefDeinits)
	mv, err := art.CallIndirect(ctx, makePlan, makeFn, 0, recType, 12)
	if err != nil {
		t.Fatalf("CallIndirect(asyncMakeRecord): %v", err)
	}
	tv, ll := readRecordFields(t, mv)
	wantLabel := "resilient-record-payload-12-heap-allocated-string"
	if tv != 12*10+13 || ll != len(wantLabel) {
		mv.Destroy()
		t.Fatalf("AsyncRecord(12) = (tagValue=%d, labelLen=%d), want (%d, %d)", tv, ll, 12*10+13, len(wantLabel))
	}
	if delta := syncCallInt(t, symReadPayloadRefDeinits) - beforeRefs; delta != 0 {
		mv.Destroy()
		t.Fatalf("PayloadRef deinited before Destroy (delta=%d)", delta)
	}
	if err := mv.Destroy(); err != nil {
		t.Fatalf("mv.Destroy: %v", err)
	}
	if delta := syncCallInt(t, symReadPayloadRefDeinits) - beforeRefs; delta != 1 {
		t.Fatalf("PayloadRef deinit delta after Destroy = %d, want 1", delta)
	}

	// Throwing non-trivial indirect result: verify success and throw balance.
	throwsFn, err := art.Lookup(symAsyncMakeRecordThrowsAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncMakeRecordThrows): %v", err)
	}
	throwsPlan := swiftasync.Plan{Symbol: "asyncMakeRecordThrows", Args: 1, Result: swiftasync.ResultIndirect, Throws: true}

	beforeRefs = syncCallInt(t, symReadPayloadRefDeinits)
	okMV, err := art.CallIndirect(ctx, throwsPlan, throwsFn, 0, recType, 8)
	if err != nil {
		t.Fatalf("asyncMakeRecordThrows(8): %v", err)
	}
	tv, _ = readRecordFields(t, okMV)
	if tv != 8*10+8 {
		okMV.Destroy()
		t.Fatalf("asyncMakeRecordThrows(8).tagValue = %d, want 88", tv)
	}
	if err := okMV.Destroy(); err != nil {
		t.Fatalf("okMV.Destroy: %v", err)
	}
	if delta := syncCallInt(t, symReadPayloadRefDeinits) - beforeRefs; delta != 1 {
		t.Fatalf("success PayloadRef deinit delta = %d, want 1", delta)
	}

	beforeRefs = syncCallInt(t, symReadPayloadRefDeinits)
	beforeErrs := syncCallInt(t, symReadDetailedErrorDeinits)
	badMV, err := art.CallIndirect(ctx, throwsPlan, throwsFn, 0, recType, ^uintptr(8) /* -9 */)
	if err == nil || badMV != nil {
		t.Fatalf("asyncMakeRecordThrows(-9) = (%v, %v), want (nil, error)", badMV, err)
	}
	var asyncErr *swiftasync.Error
	if !errors.As(err, &asyncErr) || asyncErr.TypeName != "swiftasyncfixture.DetailedError" || asyncErr.Description != "detailed async error -9" {
		t.Fatalf("unexpected error: %v", err)
	}
	if delta := syncCallInt(t, symReadDetailedErrorDeinits) - beforeErrs; delta != 1 {
		t.Fatalf("throw DetailedError deinit delta = %d, want 1", delta)
	}
	if delta := syncCallInt(t, symReadPayloadRefDeinits) - beforeRefs; delta != 1 {
		t.Fatalf("throw transient PayloadRef deinit delta = %d, want 1", delta)
	}

	// Ownership balance on non-trivial resilient indirect struct (String + class ref).
	assertAsyncBalance(t, 640,
		func(n int) {
			for i := range n {
				mv, err := art.CallIndirect(ctx, makePlan, makeFn, 0, recType, uintptr(i))
				if err != nil {
					t.Fatalf("balanced CallIndirect(%d): %v", i, err)
				}
				if err := mv.Destroy(); err != nil {
					t.Fatalf("Destroy(%d): %v", i, err)
				}
			}
		},
		func(n int) {
			for i := range n {
				mv, err := art.CallIndirect(ctx, makePlan, makeFn, 0, recType, uintptr(i))
				if err != nil {
					t.Fatalf("leaking CallIndirect(%d): %v", i, err)
				}
				// Discard unpins Go memory without running VWT destroy, leaking
				// the Swift String and PayloadRef inside AsyncRecord.
				mv.Discard()
			}
		},
	)
}

func TestAsyncExactSwiftErrorExtractionAndBalance(t *testing.T) {
	art, _ := openTestRuntime(t)
	ctx := context.Background()

	// Plain Error class (no LocalizedError).
	plainFn, err := art.Lookup(symAsyncThrowsAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncThrows): %v", err)
	}
	plainPlan := swiftasync.Plan{Symbol: "asyncThrows", Args: 1, Result: swiftasync.ResultWord, Throws: true}

	beforePlain := syncCallInt(t, symReadErrorDeinits)
	_, err = art.CallWord(ctx, plainPlan, plainFn, 0, ^uintptr(0))
	if err == nil {
		t.Fatal("asyncThrows(-1) succeeded, want error")
	}
	var asyncErr *swiftasync.Error
	if !errors.As(err, &asyncErr) {
		t.Fatalf("error = %T (%v), want *swiftasync.Error", err, err)
	}
	if asyncErr.TypeName != "swiftasyncfixture.BoxedError" {
		t.Errorf("plain TypeName = %q, want swiftasyncfixture.BoxedError", asyncErr.TypeName)
	}
	if !strings.Contains(asyncErr.Description, "BoxedError") {
		t.Errorf("plain Description = %q, want it to mention BoxedError", asyncErr.Description)
	}
	if delta := syncCallInt(t, symReadErrorDeinits) - beforePlain; delta != 1 {
		t.Fatalf("plain BoxedError deinit delta = %d, want 1", delta)
	}

	// LocalizedError class with exact errorDescription.
	detailedFn, err := art.Lookup(symAsyncThrowsDetailedAFP)
	if err != nil {
		t.Fatalf("Lookup(asyncThrowsDetailed): %v", err)
	}
	detailedPlan := swiftasync.Plan{Symbol: "asyncThrowsDetailed", Args: 1, Result: swiftasync.ResultWord, Throws: true}

	beforeDetailed := syncCallInt(t, symReadDetailedErrorDeinits)
	_, err = art.CallWord(ctx, detailedPlan, detailedFn, 0, ^uintptr(41) /* -42 */)
	if err == nil {
		t.Fatal("asyncThrowsDetailed(-42) succeeded, want error")
	}
	asyncErr = nil
	if !errors.As(err, &asyncErr) {
		t.Fatalf("error = %T (%v), want *swiftasync.Error", err, err)
	}
	if asyncErr.TypeName != "swiftasyncfixture.DetailedError" {
		t.Errorf("detailed TypeName = %q, want swiftasyncfixture.DetailedError", asyncErr.TypeName)
	}
	if asyncErr.Description != "detailed async error -42" {
		t.Errorf("detailed Description = %q, want %q", asyncErr.Description, "detailed async error -42")
	}
	var swiftErr *swiftruntime.SwiftError
	if !errors.As(err, &swiftErr) || swiftErr.Ptr != asyncErr.Ptr {
		t.Errorf("wrapped *swiftruntime.SwiftError mismatch: %v vs %+v", swiftErr, asyncErr)
	}
	if delta := syncCallInt(t, symReadDetailedErrorDeinits) - beforeDetailed; delta != 1 {
		t.Fatalf("DetailedError deinit delta = %d, want 1", delta)
	}

	// Balance check on throwing path (error extraction + autorelease pool + single swift_errorRelease)
	// and on success path (zero leak on non-throwing return).
	leakControl := func(n int) {
		for i := range n {
			_, err := swiftstring.FromUTF8(fmt.Sprintf("deliberate-leak-control-payload-%d-0123456789", i))
			if err != nil {
				t.Fatalf("FromUTF8: %v", err)
			}
		}
	}
	t.Run("ThrowBalance", func(t *testing.T) {
		assertAsyncBalance(t, 640, func(n int) {
			before := syncCallInt(t, symReadDetailedErrorDeinits)
			for i := range n {
				if _, err := art.CallWord(ctx, detailedPlan, detailedFn, 0, ^uintptr(i)); err == nil {
					t.Fatalf("asyncThrowsDetailed(%d) succeeded, want error", -i-1)
				}
			}
			if got := syncCallInt(t, symReadDetailedErrorDeinits) - before; got != n {
				t.Fatalf("DetailedError deinit delta = %d, want %d", got, n)
			}
		}, leakControl)
	})
	t.Run("SuccessBalance", func(t *testing.T) {
		assertAsyncBalance(t, 640, func(n int) {
			for i := range n {
				got, err := art.CallWord(ctx, detailedPlan, detailedFn, 0, uintptr(i))
				if err != nil || int(got) != i*7+2 {
					t.Fatalf("asyncThrowsDetailed(%d) = (%d, %v), want (%d, nil)", i, int(got), err, i*7+2)
				}
			}
		}, leakControl)
	})
}

func TestAsyncActorNonTrivialReturnsThrowsAndSelfBalance(t *testing.T) {
	art, rt := openTestRuntime(t)
	ctx := context.Background()
	recType := recordType(t, rt)

	beforeCounters := syncCallInt(t, symReadCounterDeinits)
	counter := uintptr(syncCallInt(t, symMakeCounter))
	if counter == 0 {
		t.Fatal("makeCounter returned nil")
	}

	greetFn, err := art.Lookup(symCounterGreetAFP)
	if err != nil {
		rt.Release(counter)
		t.Fatalf("Lookup(AsyncCounter.greet): %v", err)
	}
	recordFn, err := art.Lookup(symCounterMakeRecordAFP)
	if err != nil {
		rt.Release(counter)
		t.Fatalf("Lookup(AsyncCounter.makeRecord): %v", err)
	}
	throwsFn, err := art.Lookup(symCounterStepThrowsAFP)
	if err != nil {
		rt.Release(counter)
		t.Fatalf("Lookup(AsyncCounter.stepThrows): %v", err)
	}
	yieldFn, err := art.Lookup(symCounterYieldAFP)
	if err != nil {
		rt.Release(counter)
		t.Fatalf("Lookup(AsyncCounter.stepYield): %v", err)
	}

	syncCallVoid(t, symResetCounters)
	beforeRefs := syncCallInt(t, symReadPayloadRefDeinits)
	beforeErrs := syncCallInt(t, symReadDetailedErrorDeinits)

	const workers = 16
	done := make(chan struct{})
	var readyWg sync.WaitGroup
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range workers {
		readyWg.Add(1)
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			readyWg.Done()
			<-start

			// Actor reentrant stepYield.
			got, err := art.CallWord(ctx, swiftasync.Plan{
				Symbol: "AsyncCounter.stepYield", Args: 1, Result: swiftasync.ResultWord, Self: true,
			}, yieldFn, counter, uintptr(i))
			if err != nil || int(got) != i+1 {
				t.Errorf("stepYield(%d) = (%d, %v), want (%d, nil)", i, int(got), err, i+1)
			}

			// Actor direct heap String return.
			s, err := art.CallString(ctx, swiftasync.Plan{
				Symbol: "AsyncCounter.greet", Args: 2, Result: swiftasync.ResultString, Self: true,
			}, greetFn, counter, uintptr(i), 1)
			wantS := fmt.Sprintf("actor-greeting-heap-payload-%d-0123456789abcdef", i)
			if err != nil || s != wantS {
				t.Errorf("greet(%d) = (%q, %v), want (%q, nil)", i, s, err, wantS)
			}

			// Actor indirect non-trivial resilient struct (success + throw).
			recPlan := swiftasync.Plan{
				Symbol: "AsyncCounter.makeRecord", Args: 1, Result: swiftasync.ResultIndirect, Throws: true, Self: true,
			}
			mv, err := art.CallIndirect(ctx, recPlan, recordFn, counter, recType, uintptr(i))
			if err != nil {
				t.Errorf("makeRecord(%d): %v", i, err)
			} else {
				tv, _ := readRecordFields(t, mv)
				if want := i*10 + i + 2; tv != want {
					t.Errorf("makeRecord(%d).tagValue = %d, want %d", i, tv, want)
				}
				if err := mv.Destroy(); err != nil {
					t.Errorf("makeRecord(%d).Destroy: %v", i, err)
				}
			}
			if badMV, err := art.CallIndirect(ctx, recPlan, recordFn, counter, recType, ^uintptr(i)); err == nil || badMV != nil {
				t.Errorf("makeRecord(%d) throw = (%v, %v), want (nil, error)", -i-1, badMV, err)
			}

			// Actor throwing word return (throw path).
			if _, err := art.CallWord(ctx, swiftasync.Plan{
				Symbol: "AsyncCounter.stepThrows", Args: 1, Result: swiftasync.ResultWord, Throws: true, Self: true,
			}, throwsFn, counter, ^uintptr(i)); err == nil {
				t.Errorf("stepThrows(%d) succeeded, want error", -i-1)
			}
		}(i)
	}
	readyWg.Wait()
	close(start)
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("concurrent actor workload timed out")
	}

	// If heavy parallel -race load happened to serialize the initial stepYield
	// calls, run bounded barrier-synchronized stepYield waves to verify
	// reentrancy without perturbing PayloadRef or DetailedError counts.
	reenters := syncCallInt(t, symReadActorReenters)
	for wave := 0; wave < 4 && reenters == 0; wave++ {
		var rwg, wwg sync.WaitGroup
		wstart := make(chan struct{})
		for i := range workers {
			rwg.Add(1)
			wwg.Add(1)
			go func(i int) {
				defer wwg.Done()
				rwg.Done()
				<-wstart
				got, err := art.CallWord(ctx, swiftasync.Plan{
					Symbol: "AsyncCounter.stepYield", Args: 1, Result: swiftasync.ResultWord, Self: true,
				}, yieldFn, counter, uintptr(i))
				if err != nil || int(got) != i+1 {
					t.Errorf("reentry wave %d stepYield(%d) = (%d, %v), want (%d, nil)", wave, i, int(got), err, i+1)
				}
			}(i)
		}
		rwg.Wait()
		close(wstart)
		wwg.Wait()
		reenters = syncCallInt(t, symReadActorReenters)
	}

	if got := syncCallInt(t, symReadActorOverlaps); got != 0 {
		t.Fatalf("actorOverlaps = %d, want 0", got)
	}
	if reenters == 0 {
		t.Fatal("actorReenters = 0, want > 0")
	}
	if delta := syncCallInt(t, symReadPayloadRefDeinits) - beforeRefs; delta != workers {
		t.Fatalf("PayloadRef deinit delta = %d, want %d", delta, workers)
	}
	if delta := syncCallInt(t, symReadDetailedErrorDeinits) - beforeErrs; delta != workers*2 {
		t.Fatalf("DetailedError deinit delta = %d, want %d", delta, workers*2)
	}

	// Releasing caller's +1 must deinit the actor, proving balanced self retains across all calls.
	rt.Release(counter)
	if delta := syncCallInt(t, symReadCounterDeinits) - beforeCounters; delta != 1 {
		t.Fatalf("AsyncCounter deinit delta = %d, want 1", delta)
	}
}

func TestAsyncMainActorNonTrivialBurstsAndControls(t *testing.T) {
	art, rt := openTestRuntime(t)
	ctx := context.Background()
	recType := recordType(t, rt)

	mainStrFn, err := art.Lookup(symMainStringAFP)
	if err != nil {
		t.Fatalf("Lookup(mainString): %v", err)
	}
	mainRecFn, err := art.Lookup(symMainRecordAFP)
	if err != nil {
		t.Fatalf("Lookup(mainRecord): %v", err)
	}

	syncCallVoid(t, symResetCounters)
	beforeRefs := syncCallInt(t, symReadPayloadRefDeinits)
	beforeErrs := syncCallInt(t, symReadDetailedErrorDeinits)

	const workers = 16
	done := make(chan struct{})
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			if swiftmainloop.OnMainThread() {
				t.Errorf("worker %d unexpectedly on main thread", i)
				return
			}

			// @MainActor heap String success + throw.
			strPlan := swiftasync.Plan{Symbol: "mainString", Args: 2, Result: swiftasync.ResultString, Throws: true}
			gotStr, err := art.CallString(ctx, strPlan, mainStrFn, 0, uintptr(i), 1)
			wantStr := fmt.Sprintf("main-actor-heap-string-%d-0123456789abcdef", i)
			if err != nil || gotStr != wantStr {
				t.Errorf("mainString(%d) = (%q, %v), want (%q, nil)", i, gotStr, err, wantStr)
			}
			if _, err := art.CallString(ctx, strPlan, mainStrFn, 0, ^uintptr(i), 1); err == nil {
				t.Errorf("mainString(%d) succeeded, want error", -i-1)
			}

			// @MainActor resilient non-trivial struct success + throw.
			recPlan := swiftasync.Plan{Symbol: "mainRecord", Args: 1, Result: swiftasync.ResultIndirect, Throws: true}
			mv, err := art.CallIndirect(ctx, recPlan, mainRecFn, 0, recType, uintptr(i))
			if err != nil {
				t.Errorf("mainRecord(%d): %v", i, err)
			} else {
				tv, _ := readRecordFields(t, mv)
				if want := i*10 + i + 3; tv != want {
					t.Errorf("mainRecord(%d).tagValue = %d, want %d", i, tv, want)
				}
				if err := mv.Destroy(); err != nil {
					t.Errorf("mainRecord(%d).Destroy: %v", i, err)
				}
			}
			if badMV, err := art.CallIndirect(ctx, recPlan, mainRecFn, 0, recType, ^uintptr(i)); err == nil || badMV != nil {
				t.Errorf("mainRecord(%d) throw = (%v, %v), want (nil, error)", -i-1, badMV, err)
			}
		}(i)
	}
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("@MainActor burst timed out")
	}

	const totalMainCalls = workers * 4
	if got := syncCallInt(t, symReadMainRuns); got != totalMainCalls {
		t.Fatalf("mainRuns = %d, want %d", got, totalMainCalls)
	}
	if got := syncCallInt(t, symReadOffMainRuns); got != 0 {
		t.Fatalf("offMainRuns = %d, want 0", got)
	}
	if got := syncCallInt(t, symReadMainResumedOnMain); got != totalMainCalls {
		t.Fatalf("mainResumedOnMain = %d, want %d", got, totalMainCalls)
	}
	if got := syncCallInt(t, symReadMainResumedOff); got != 0 {
		t.Fatalf("mainResumedOffMain = %d, want 0", got)
	}
	if delta := syncCallInt(t, symReadPayloadRefDeinits) - beforeRefs; delta != workers {
		t.Fatalf("PayloadRef deinit delta = %d, want %d", delta, workers)
	}
	if delta := syncCallInt(t, symReadDetailedErrorDeinits) - beforeErrs; delta != workers*2 {
		t.Fatalf("DetailedError deinit delta = %d, want %d", delta, workers*2)
	}

	// Control 1: zero AppKit / NSApplication load (no focus activation).
	const rtldNoLoad = 0x10
	if h, err := dl.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", rtldNoLoad); err == nil && h != 0 {
		t.Fatalf("AppKit was unexpectedly loaded (%#x); @MainActor + swiftmainloop must not activate AppKit", h)
	}

	// Control 2: zero global-executor takeover on Go threads.
	conc, err := swiftruntime.OpenConcurrency()
	if err != nil {
		t.Fatalf("OpenConcurrency: %v", err)
	}
	var a [7]uintptr
	cur, _, _, _, err := swiftcall.Call(conc.TaskGetCurrent(), 0, &a, 0)
	if err != nil {
		t.Fatalf("swift_task_getCurrent: %v", err)
	}
	if cur != 0 {
		t.Fatalf("swift_task_getCurrent() on Go goroutine = %#x, want 0 (no global-executor thread takeover)", cur)
	}

	// Control 3: process-wide async registry is completely clean.
	stats := swiftasync.RuntimeStats()
	if stats.Live != 0 || stats.DoubleCompletions != 0 || stats.OrphanCompletions != 0 {
		t.Fatalf("RuntimeStats = %+v, want all zero", stats)
	}
}
