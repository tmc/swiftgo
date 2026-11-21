//go:build darwin && arm64

package swiftobjc

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

// FuzzPlanAndDelegateValidation fuzzes Plan.Resolve, Plan.Send, Class,
// Selector, Protocol, MethodIMP, MethodEncoding, and DelegatePlan.Realize
// validation against arbitrary strings, embedded NULs, invalid arg counts, and
// malformed inputs. Must never panic and must reject NUL truncation cleanly.
func FuzzPlanAndDelegateValidation(f *testing.F) {
	f.Add("NSObject", "hash", 0, true, 0)
	f.Add("NSObject\x00garbage", "hash", 0, true, 0)
	f.Add("NSObject", "hash\x00:", 1, true, 1)
	f.Add("", "", 0, false, 0)
	f.Add("NoSuchClass", "foo:bar:", 2, true, 2)
	f.Add("NSObject", "a:b:c:d:e:f:g:", 7, false, 7)
	f.Add("NSObject", "foo:", -1, true, 0)
	f.Add("GoDelegate_fuzz_invalid\x00x", "foo:", 1, true, 1)
	f.Add("GoDelegate_fuzz_badproto", "foo", 0, true, 4)
	f.Add("\xff\xfe", "\x00\xff:", 1, false, 1)

	// Pre-lookup NSObject and a real selector for MethodIMP/MethodEncoding edge tests.
	nsObjectCls, err := Class("NSObject")
	if err != nil {
		f.Fatal(err)
	}
	hashSel, err := Selector("hash")
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, clsName, selName string, planArgs int, result bool, sendArgCount int) {
		if len(clsName) > 4096 {
			clsName = clsName[:4096]
		}
		if len(selName) > 4096 {
			selName = selName[:4096]
		}

		// Class and Protocol must reject empty strings and embedded NULs cleanly.
		if c, err := Class(clsName); err == nil {
			if clsName == "" || strings.ContainsRune(clsName, 0) {
				t.Fatalf("Class(%q) succeeded (%#x), must reject empty/NUL", clsName, c)
			}
		}
		if p, err := Protocol(clsName); err == nil {
			if clsName == "" || strings.ContainsRune(clsName, 0) {
				t.Fatalf("Protocol(%q) succeeded (%#x), must reject empty/NUL", clsName, p)
			}
		}

		// Selector must reject empty and embedded NULs (avoid interning arbitrary
		// unique selector strings into libobjc's global table during fuzzing).
		if selName == "" || strings.ContainsRune(selName, 0) {
			if s, err := Selector(selName); err == nil {
				t.Fatalf("Selector(%q) succeeded (%#x), must reject empty/NUL", selName, s)
			}
		}

		// Plan.Resolve: if clsName is not a known class or selName has NUL/empty
		// or arity disagrees, Resolve must return an error cleanly.
		p := Plan{
			Class:    clsName,
			Selector: selName,
			Args:     planArgs,
			Result:   result,
		}
		// Only call Resolve when either class is not NSObject (fails before
		// sel_registerName) or selector is empty/NUL/arity-mismatched/known,
		// so we don't intern millions of random selector strings in libobjc.
		safeToResolve := clsName != "NSObject" ||
			selName == "" ||
			strings.ContainsRune(selName, 0) ||
			planArgs < 0 || planArgs > maxArgs ||
			strings.Count(selName, ":") != planArgs ||
			selName == "hash" || selName == "description"
		if safeToResolve {
			c, s, err := p.Resolve()
			if err == nil {
				if clsName == "" || strings.ContainsRune(clsName, 0) {
					t.Fatalf("Plan.Resolve accepted invalid class %q", clsName)
				}
				if selName == "" || strings.ContainsRune(selName, 0) {
					t.Fatalf("Plan.Resolve accepted invalid selector %q", selName)
				}
				if planArgs < 0 || planArgs > maxArgs || strings.Count(selName, ":") != planArgs {
					t.Fatalf("Plan.Resolve accepted bad args: sel=%q args=%d", selName, planArgs)
				}
				if c == 0 || s == 0 {
					t.Fatalf("Plan.Resolve returned zero class/sel without error")
				}
			}
		}

		// Plan.Send validation: nil receiver and wrong argument count must fail
		// cleanly without dispatching.
		if _, err := p.Send(0); err == nil {
			t.Fatalf("Plan.Send(0) succeeded for %+v", p)
		}
		if sendArgCount < 0 {
			sendArgCount = 0
		}
		if sendArgCount > 10 {
			sendArgCount = 10
		}
		if sendArgCount != planArgs {
			callArgs := make([]uintptr, sendArgCount)
			if _, err := p.Send(1, callArgs...); err == nil {
				t.Fatalf("Plan.Send with %d args succeeded when Plan.Args=%d", sendArgCount, planArgs)
			}
		}

		// MethodIMP / MethodEncoding nil guards.
		if _, err := MethodIMP(0, hashSel); err == nil {
			t.Fatal("MethodIMP(0, sel) succeeded")
		}
		if _, err := MethodIMP(nsObjectCls, 0); err == nil {
			t.Fatal("MethodIMP(cls, 0) succeeded")
		}
		if _, err := MethodEncoding(0, hashSel); err == nil {
			t.Fatal("MethodEncoding(0, sel) succeeded")
		}
		if _, err := MethodEncoding(nsObjectCls, 0); err == nil {
			t.Fatal("MethodEncoding(cls, 0) succeeded")
		}

		// DelegatePlan.Realize validation on invalid plans (must never panic and
		// must never leak DelegatesLive or ObjC class pairs).
		liveBefore := DelegatesLive()
		invalidPlans := []struct {
			plan  DelegatePlan
			impls map[string]Impl
		}{
			{
				// Empty or NUL class name
				plan: DelegatePlan{
					Class:   clsName,
					Methods: []Method{{Selector: "fuzzValidSel", Args: 0, Result: true}},
				},
				impls: map[string]Impl{"fuzzValidSel": func([]uintptr) uintptr { return 1 }},
			},
			{
				// Invalid arity (4 args > supported 0..3) or mismatched selector
				plan: DelegatePlan{
					Class:   "GoDelegate_fuzz_invalid_arity",
					Methods: []Method{{Selector: "a:b:c:d:", Args: 4, Result: true}},
				},
				impls: map[string]Impl{"a:b:c:d:": func([]uintptr) uintptr { return 1 }},
			},
			{
				// Duplicate selector in Methods
				plan: DelegatePlan{
					Class: "GoDelegate_fuzz_dup_sel",
					Methods: []Method{
						{Selector: "dupSel", Args: 0, Result: true},
						{Selector: "dupSel", Args: 0, Result: true},
					},
				},
				impls: map[string]Impl{
					"dupSel": func([]uintptr) uintptr { return 1 },
					"extra":  func([]uintptr) uintptr { return 2 },
				},
			},
			{
				// Invalid/NUL protocol name
				plan: DelegatePlan{
					Class:    "GoDelegate_fuzz_bad_proto",
					Protocol: "NoSuchProtocol_" + clsName,
					Methods:  []Method{{Selector: "fuzzValidSel", Args: 0, Result: true}},
				},
				impls: map[string]Impl{"fuzzValidSel": func([]uintptr) uintptr { return 1 }},
			},
			{
				// Nil impl
				plan: DelegatePlan{
					Class:   "GoDelegate_fuzz_nil_impl",
					Methods: []Method{{Selector: "fuzzValidSel", Args: 0, Result: true}},
				},
				impls: map[string]Impl{"fuzzValidSel": nil},
			},
		}
		for i, tc := range invalidPlans {
			// Skip case 0 if clsName happens to be a valid unregistered ASCII name
			// so we don't register arbitrary ObjC classes during fuzzing.
			if i == 0 && clsName != "" && !strings.ContainsRune(clsName, 0) && clsName != "NSObject" {
				continue
			}
			d, err := tc.plan.Realize(tc.impls)
			if err == nil {
				_ = d.Close()
				t.Fatalf("invalid DelegatePlan case %d (%+v) unexpectedly succeeded", i, tc.plan)
			}
		}
		if DelegatesLive() != liveBefore {
			t.Fatalf("DelegatesLive() = %d after invalid Realize calls, want %d", DelegatesLive(), liveBefore)
		}
	})
}

var (
	fuzzDelegatePlansOnce sync.Once
	fuzzDelegatePlan0     DelegatePlan
	fuzzDelegatePlan2     DelegatePlan
	fuzzSendPlan0         Plan
	fuzzSendPlan2         Plan
	retainSel             uintptr
	releaseSel            uintptr
)

func initFuzzDelegatePlans(tb testing.TB) {
	tb.Helper()
	if err := initBlocks(); err != nil {
		tb.Fatal(err)
	}
	if err := loadRuntime(); err != nil {
		tb.Fatal(err)
	}
	fuzzDelegatePlansOnce.Do(func() {
		fuzzDelegatePlan0 = DelegatePlan{
			Class: "GoDelegate_fuzz_lifecycle0",
			Methods: []Method{
				{Selector: "fuzzZero", Args: 0, Result: true},
			},
		}
		fuzzDelegatePlan2 = DelegatePlan{
			Class: "GoDelegate_fuzz_lifecycle2",
			Methods: []Method{
				{Selector: "fuzzAdd:with:", Args: 2, Result: true},
			},
		}
		fuzzSendPlan0 = Plan{Class: fuzzDelegatePlan0.Class, Selector: "fuzzZero", Args: 0, Result: true}
		fuzzSendPlan2 = Plan{Class: fuzzDelegatePlan2.Class, Selector: "fuzzAdd:with:", Args: 2, Result: true}
		var err error
		retainSel, err = Selector("retain")
		if err != nil {
			panic(err)
		}
		releaseSel, err = Selector("release")
		if err != nil {
			panic(err)
		}
	})
}

func objcRetain(tb testing.TB, obj uintptr) {
	tb.Helper()
	regs := [7]uintptr{obj, retainSel}
	if _, _, _, _, err := swiftcall.Call(msgSendFn, 0, &regs, 0); err != nil {
		tb.Fatalf("objc retain(%#x): %v", obj, err)
	}
}

func objcRelease(tb testing.TB, obj uintptr) {
	tb.Helper()
	regs := [7]uintptr{obj, releaseSel}
	if _, _, _, _, err := swiftcall.Call(msgSendFn, 0, &regs, 0); err != nil {
		tb.Fatalf("objc release(%#x): %v", obj, err)
	}
}

type blockSlotState struct {
	b        *IntBlock
	id       int
	closed   bool
	panicked bool
	calls    *atomic.Int64
	mode     *atomic.Int32 // 0=ok, 1=panic
	extRefs  int
}

type blockRefState struct {
	owner *blockSlotState
	ptr   uintptr
}

type delegateSlotState struct {
	d       *Delegate
	kind    int // 0 or 2 args
	id      int
	closed  bool
	calls   *atomic.Int64
	mode    *atomic.Int32 // 0=ok, 1=panic
	extRefs int
}

type delegateRefState struct {
	owner *delegateSlotState
	obj   uintptr
}

func runBlockAndDelegateLifecycleOps(tb testing.TB, ops []byte) {
	tb.Helper()
	initFuzzDelegatePlans(tb)

	startBlocks := BlocksLive()
	startBlockObjs := BlockObjectsLive()
	startDelegates := DelegatesLive()
	startPromoted := BlockPromoted()

	const maxSlots = 4
	const maxRefs = 6
	var bSlots [maxSlots]*blockSlotState
	var bRefs [maxRefs]*blockRefState
	var dSlots [maxSlots]*delegateSlotState
	var dRefs [maxRefs]*delegateRefState
	nextID := 1

	blockCopyPtr := func(p uintptr) uintptr {
		r, err := swiftcall.Invoke(blockCopyAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(p)})
		if err != nil {
			tb.Fatalf("_Block_copy(%#x): %v", p, err)
		}
		return r.R1
	}
	blockReleasePtr := func(p uintptr) {
		if _, err := swiftcall.Invoke(blockReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(p)}); err != nil {
			tb.Fatalf("_Block_release(%#x): %v", p, err)
		}
	}
	blockInvokePtr := func(p uintptr, arg int64) int64 {
		l := (*blockLayout)(unsafe.Add(nil, p))
		r, err := swiftcall.Invoke(l.invoke, 0, 0, []swiftcall.Arg{swiftcall.Int(p), swiftcall.Int(uintptr(arg))})
		if err != nil {
			tb.Fatalf("block invoke(%#x): %v", p, err)
		}
		return int64(r.R1)
	}

	defer func() {
		for i := range bRefs {
			if bRefs[i] != nil {
				blockReleasePtr(bRefs[i].ptr)
				bRefs[i].owner.extRefs--
				bRefs[i] = nil
			}
		}
		for i := range bSlots {
			if bSlots[i] != nil {
				b := bSlots[i].b
				b.Close()
				if !b.Disposed() {
					tb.Fatalf("block %d not disposed after all refs released", bSlots[i].id)
				}
				if b.Pointer() != 0 {
					tb.Fatalf("block %d Pointer() != 0 after dispose", bSlots[i].id)
				}
				if _, ok := b.RetainWord(); ok {
					tb.Fatalf("block %d RetainWord ok after dispose", bSlots[i].id)
				}
				if _, ok := b.Flags(); ok {
					tb.Fatalf("block %d Flags ok after dispose", bSlots[i].id)
				}
				bSlots[i] = nil
			}
		}
		for i := range dRefs {
			if dRefs[i] != nil {
				objcRelease(tb, dRefs[i].obj)
				dRefs[i].owner.extRefs--
				dRefs[i] = nil
			}
		}
		for i := range dSlots {
			if dSlots[i] != nil {
				if err := dSlots[i].d.Close(); err != nil {
					tb.Fatalf("delegate %d Close: %v", dSlots[i].id, err)
				}
				dSlots[i] = nil
			}
		}

		if got := BlockPromoted(); got != startPromoted {
			tb.Fatalf("BlockPromoted() = %d, want %d", got, startPromoted)
		}
		if got := BlocksLive(); got != startBlocks {
			tb.Fatalf("BlocksLive() = %d, want %d", got, startBlocks)
		}
		if got := BlockObjectsLive(); got != startBlockObjs {
			tb.Fatalf("BlockObjectsLive() = %d, want %d", got, startBlockObjs)
		}
		if got := DelegatesLive(); got != startDelegates {
			tb.Fatalf("DelegatesLive() = %d, want %d", got, startDelegates)
		}
	}()

	limit := len(ops)
	if limit > 80 {
		limit = 80
	}
	for step := 0; step+1 < limit; step += 2 {
		op := ops[step] % 14
		arg := ops[step+1]
		si := int(arg) % maxSlots
		ri := int(arg>>2) % maxRefs

		switch op {
		// --- IntBlock ops (0..6) ---
		case 0: // Create/replace IntBlock in bSlots[si]
			if bSlots[si] != nil {
				bSlots[si].b.Close()
				bSlots[si].closed = true
				bSlots[si] = nil
			}
			id := nextID
			nextID++
			calls := &atomic.Int64{}
			mode := &atomic.Int32{}
			b, err := LendIntBlock(func(x int) int {
				calls.Add(1)
				if mode.Load() == 1 {
					panic(fmt.Sprintf("block-panic-%d", id))
				}
				return id*100 + x
			})
			if err != nil {
				tb.Fatalf("LendIntBlock: %v", err)
			}
			bSlots[si] = &blockSlotState{b: b, id: id, calls: calls, mode: mode}

		case 1: // Copy (_Block_copy) live block into bRefs[ri]
			bs := bSlots[si]
			if bs == nil || bs.closed {
				continue
			}
			if bRefs[ri] != nil {
				blockReleasePtr(bRefs[ri].ptr)
				bRefs[ri].owner.extRefs--
				bRefs[ri] = nil
			}
			p := bs.b.Pointer()
			if p == 0 {
				tb.Fatalf("live block %d has zero pointer", bs.id)
			}
			cp := blockCopyPtr(p)
			if cp != p {
				tb.Fatalf("_Block_copy promoted block %#x -> %#x", p, cp)
			}
			bs.extRefs++
			bRefs[ri] = &blockRefState{owner: bs, ptr: cp}

		case 2: // Toggle panic mode on block
			if bs := bSlots[si]; bs != nil {
				bs.mode.Store(int32(arg>>4) % 2)
			}

		case 3: // Invoke block via bRefs[ri] (covers live, panicked, and multi-gen revoked!)
			ref := bRefs[ri]
			if ref == nil {
				continue
			}
			bs := ref.owner
			callsBefore := bs.calls.Load()
			revBefore := BlockRevoked()
			x := int64(int8(arg))
			got := blockInvokePtr(ref.ptr, x)
			if bs.closed {
				if got != 0 || bs.calls.Load() != callsBefore {
					tb.Fatalf("revoked block %d returned %d (calls %d -> %d)", bs.id, got, callsBefore, bs.calls.Load())
				}
				if BlockRevoked() != revBefore+1 {
					tb.Fatalf("BlockRevoked did not increment on revoked block %d", bs.id)
				}
				if !bs.panicked && !errors.Is(bs.b.Err(), ErrBlockRevoked) {
					tb.Fatalf("revoked block %d Err() = %v, want ErrBlockRevoked", bs.id, bs.b.Err())
				}
			} else if bs.panicked {
				if got != 0 || bs.calls.Load() != callsBefore {
					tb.Fatalf("poisoned block %d returned %d", bs.id, got)
				}
			} else if bs.mode.Load() == 1 {
				bs.panicked = true
				if got != 0 || bs.b.Err() == nil {
					tb.Fatalf("panicking block %d: got=%d err=%v", bs.id, got, bs.b.Err())
				}
			} else {
				want := int64(bs.id*100) + x
				if got != want {
					tb.Fatalf("live block %d(%d) = %d, want %d", bs.id, x, got, want)
				}
			}

		case 4: // Close block (with optional double-Close)
			if bs := bSlots[si]; bs != nil {
				bs.b.Close()
				bs.closed = true
				if arg&1 != 0 {
					bs.b.Close()
				}
				if bs.extRefs > 0 {
					if bs.b.Disposed() {
						tb.Fatalf("block %d disposed while %d external refs remain", bs.id, bs.extRefs)
					}
					if rw, ok := bs.b.RetainWord(); !ok || rw != uint32(bs.extRefs*blockRefCountStep) {
						tb.Fatalf("block %d RetainWord = (%d, %v), want (%d, true)", bs.id, rw, ok, bs.extRefs*blockRefCountStep)
					}
				} else {
					if !bs.b.Disposed() {
						tb.Fatalf("block %d not disposed after final Close", bs.id)
					}
				}
			}

		case 5: // Release block ref
			if ref := bRefs[ri]; ref != nil {
				owner := ref.owner
				blockReleasePtr(ref.ptr)
				owner.extRefs--
				bRefs[ri] = nil
				if owner.closed && owner.extRefs == 0 && !owner.b.Disposed() {
					tb.Fatalf("block %d not disposed after final external release", owner.id)
				}
			}

		case 6: // Check block RetainWord/Flags on live slot
			if bs := bSlots[si]; bs != nil && !bs.closed {
				wantRefs := uint32((1 + bs.extRefs) * blockRefCountStep)
				if rw, ok := bs.b.RetainWord(); !ok || rw != wantRefs {
					tb.Fatalf("live block %d RetainWord = (%d, %v), want (%d, true)", bs.id, rw, ok, wantRefs)
				}
				wantFlags := uint32(blockNeedsFree | blockHasCopyDispose | blockHasSignature)
				if fl, ok := bs.b.Flags(); !ok || fl != wantFlags {
					tb.Fatalf("live block %d Flags = (%#x, %v), want (%#x, true)", bs.id, fl, ok, wantFlags)
				}
			}

		// --- Delegate ops (7..13) ---
		case 7: // Realize/replace Delegate in dSlots[si]
			if dSlots[si] != nil {
				if err := dSlots[si].d.Close(); err != nil {
					tb.Fatalf("delegate Close: %v", err)
				}
				dSlots[si].closed = true
				dSlots[si] = nil
			}
			id := nextID
			nextID++
			calls := &atomic.Int64{}
			mode := &atomic.Int32{}
			var d *Delegate
			var err error
			kind := 0
			if arg&0x10 != 0 {
				kind = 2
				d, err = fuzzDelegatePlan2.Realize(map[string]Impl{
					"fuzzAdd:with:": func(args []uintptr) uintptr {
						calls.Add(1)
						if mode.Load() == 1 {
							panic(fmt.Sprintf("delegate-panic-%d", id))
						}
						return uintptr(id*1000) + args[0] + args[1]
					},
				})
			} else {
				d, err = fuzzDelegatePlan0.Realize(map[string]Impl{
					"fuzzZero": func([]uintptr) uintptr {
						calls.Add(1)
						if mode.Load() == 1 {
							panic(fmt.Sprintf("delegate-panic-%d", id))
						}
						return uintptr(id * 1000)
					},
				})
			}
			if err != nil {
				tb.Fatalf("Realize kind=%d: %v", kind, err)
			}
			dSlots[si] = &delegateSlotState{d: d, kind: kind, id: id, calls: calls, mode: mode}

		case 8: // Retain Delegate into dRefs[ri]
			ds := dSlots[si]
			if ds == nil || ds.closed {
				continue
			}
			if dRefs[ri] != nil {
				objcRelease(tb, dRefs[ri].obj)
				dRefs[ri].owner.extRefs--
				dRefs[ri] = nil
			}
			obj, err := ds.d.Pointer()
			if err != nil {
				tb.Fatalf("live delegate Pointer: %v", err)
			}
			objcRetain(tb, obj)
			ds.extRefs++
			dRefs[ri] = &delegateRefState{owner: ds, obj: obj}

		case 9: // Toggle panic mode on delegate
			if ds := dSlots[si]; ds != nil {
				ds.mode.Store(int32(arg>>4) % 2)
			}

		case 10: // Invoke Delegate via dRefs[ri] (live, panicked, or revoked while retained!)
			ref := dRefs[ri]
			if ref == nil {
				continue
			}
			ds := ref.owner
			callsBefore := ds.calls.Load()
			var got uintptr
			var err error
			a0, a1 := uintptr(arg&0x0f), uintptr((arg>>4)&0x0f)
			if ds.kind == 2 {
				got, err = fuzzSendPlan2.Send(ref.obj, a0, a1)
			} else {
				got, err = fuzzSendPlan0.Send(ref.obj)
			}
			if err != nil {
				tb.Fatalf("Send to delegate %d: %v", ds.id, err)
			}
			if ds.closed {
				if got != 0 || ds.calls.Load() != callsBefore {
					tb.Fatalf("closed delegate %d returned %d (calls %d -> %d)", ds.id, got, callsBefore, ds.calls.Load())
				}
			} else if ds.mode.Load() == 1 {
				if got != 0 {
					tb.Fatalf("panicking delegate %d returned %d, want 0", ds.id, got)
				}
			} else {
				want := uintptr(ds.id * 1000)
				if ds.kind == 2 {
					want += a0 + a1
				}
				if got != want {
					tb.Fatalf("live delegate %d returned %d, want %d", ds.id, got, want)
				}
			}

		case 11: // Close Delegate (including idempotent double-Close)
			if ds := dSlots[si]; ds != nil {
				if err := ds.d.Close(); err != nil {
					tb.Fatalf("delegate %d Close: %v", ds.id, err)
				}
				ds.closed = true
				if arg&1 != 0 {
					if err := ds.d.Close(); err != nil {
						tb.Fatalf("delegate %d double Close: %v", ds.id, err)
					}
				}
				if _, err := ds.d.Pointer(); !errors.Is(err, swiftcall.ErrClosed) {
					tb.Fatalf("closed delegate Pointer err = %v, want ErrClosed", err)
				}
				if _, err := ds.d.Class(); !errors.Is(err, swiftcall.ErrClosed) {
					tb.Fatalf("closed delegate Class err = %v, want ErrClosed", err)
				}
			}

		case 12: // Release retained Delegate ref
			if ref := dRefs[ri]; ref != nil {
				objcRelease(tb, ref.obj)
				ref.owner.extRefs--
				dRefs[ri] = nil
			}

		case 13: // Verify exact live counters against model
			wantBlocks := 0
			blockObjs := make(map[*blockSlotState]bool)
			for _, bs := range bSlots {
				if bs != nil && !bs.closed {
					wantBlocks++
					blockObjs[bs] = true
				} else if bs != nil && bs.extRefs > 0 {
					blockObjs[bs] = true
				}
			}
			for _, ref := range bRefs {
				if ref != nil {
					blockObjs[ref.owner] = true
				}
			}
			wantDelegates := 0
			for _, ds := range dSlots {
				if ds != nil && !ds.closed {
					wantDelegates++
				}
			}
			if got := BlocksLive() - startBlocks; got != wantBlocks {
				tb.Fatalf("BlocksLive delta = %d, want %d", got, wantBlocks)
			}
			if got := BlockObjectsLive() - startBlockObjs; got != len(blockObjs) {
				tb.Fatalf("BlockObjectsLive delta = %d, want %d", got, len(blockObjs))
			}
			if got := DelegatesLive() - startDelegates; got != wantDelegates {
				tb.Fatalf("DelegatesLive delta = %d, want %d", got, wantDelegates)
			}
		}
	}
}

// FuzzBlockAndDelegateLifecycle fuzzes stateful IntBlock and Delegate lifecycle
// sequences (create, copy/retain, invoke, panic, revoke/close, multi-gen slot
// reuse, release/dispose) and verifies live counts return to baseline.
func FuzzBlockAndDelegateLifecycle(f *testing.F) {
	initFuzzDelegatePlans(f)

	// Multi-generation block slot reuse: gen 1 held while gen 2 and gen 3 reuse
	// the same slot; invoking gen 1 must still report ErrBlockRevoked on gen 1!
	f.Add([]byte{
		0, 0x00, // create block gen 1 in slot 0
		1, 0x00, // copy gen 1 into ref 0
		4, 0x00, // close gen 1
		0, 0x00, // create block gen 2 in slot 0 (reuses slot 0)
		1, 0x04, // copy gen 2 into ref 1
		4, 0x00, // close gen 2
		0, 0x00, // create block gen 3 in slot 0
		3, 0x00, // invoke gen 1 (2 generations old!) -> must set gen1.Err() = ErrBlockRevoked
		3, 0x04, // invoke gen 2
		5, 0x00, // release gen 1
		5, 0x04, // release gen 2
		13, 0x00,
	})
	// Delegate create, retain, invoke, panic, close, invoke-after-close, release.
	f.Add([]byte{
		7, 0x10, // realize 2-arg delegate in slot 0
		8, 0x00, // retain into ref 0
		10, 0x00, // invoke live (ri=0)
		9, 0x10, // panic mode on slot 0
		10, 0x00, // invoke panicking (ri=0) -> contained, returns 0
		11, 0x00, // close slot 0
		11, 0x00, // double close slot 0
		10, 0x00, // invoke after close (ri=0) -> returns 0
		12, 0x00, // release ref 0
		13, 0x00,
	})
	// Interleaved block + delegate lifecycle.
	f.Add([]byte{
		0, 0x01, 7, 0x01, 1, 0x01, 8, 0x01,
		3, 0x01, 10, 0x01, 6, 0x01, 13, 0x00,
		4, 0x01, 11, 0x01, 3, 0x01, 10, 0x01,
		5, 0x01, 12, 0x01, 13, 0x00,
	})

	f.Fuzz(func(t *testing.T, ops []byte) {
		runBlockAndDelegateLifecycleOps(t, ops)
	})
}

// TestBlockAndDelegateLifecycleRaceAndBalance verifies -race cleanliness under
// concurrent IntBlock/Delegate operations and proves zero malloc leaks with
// fixture.Balance.
func TestBlockAndDelegateLifecycleRaceAndBalance(t *testing.T) {
	initFuzzDelegatePlans(t)

	startBlocks := BlocksLive()
	startBlockObjs := BlockObjectsLive()
	startDelegates := DelegatesLive()
	t.Cleanup(func() {
		if got := BlocksLive(); got != startBlocks {
			t.Errorf("BlocksLive() = %d, want %d", got, startBlocks)
		}
		if got := BlockObjectsLive(); got != startBlockObjs {
			t.Errorf("BlockObjectsLive() = %d, want %d", got, startBlockObjs)
		}
		if got := DelegatesLive(); got != startDelegates {
			t.Errorf("DelegatesLive() = %d, want %d", got, startDelegates)
		}
	})

	// 0. Nil/zero receiver safety and mismatched plan re-realization guard.
	(*IntBlock)(nil).Close()
	(&IntBlock{}).Close()
	if (*IntBlock)(nil).Pointer() != 0 {
		t.Error("nil IntBlock.Pointer() != 0")
	}
	if _, ok := (*IntBlock)(nil).RetainWord(); ok {
		t.Error("nil IntBlock.RetainWord() ok")
	}
	if _, ok := (*IntBlock)(nil).Flags(); ok {
		t.Error("nil IntBlock.Flags() ok")
	}
	if err := (*Delegate)(nil).Close(); err != nil {
		t.Errorf("nil Delegate.Close() = %v", err)
	}
	if err := (&Delegate{}).Close(); err != nil {
		t.Errorf("zero Delegate.Close() = %v", err)
	}
	// Realize fuzzDelegatePlan0 once so its class is cached, then verify
	// re-realizing the same class name with a different method set is refused.
	d0, err := fuzzDelegatePlan0.Realize(map[string]Impl{"fuzzZero": func([]uintptr) uintptr { return 1 }})
	if err != nil {
		t.Fatal(err)
	}
	if err := d0.Close(); err != nil {
		t.Fatal(err)
	}
	mismatch := DelegatePlan{
		Class:   fuzzDelegatePlan0.Class,
		Methods: []Method{{Selector: "otherSel:", Args: 1, Result: true}},
	}
	if dBad, err := mismatch.Realize(map[string]Impl{"otherSel:": func([]uintptr) uintptr { return 1 }}); err == nil {
		_ = dBad.Close()
		t.Error("Realize accepted mismatched plan for already-realized class name")
	}

	// 1. Concurrent IntBlock invoke + RetainWord + Flags + Close + release.
	for round := range 24 {
		b, err := LendIntBlock(func(x int) int { return x + round })
		if err != nil {
			t.Fatal(err)
		}
		p := b.Pointer()
		const workers = 4
		for range workers {
			if cp := blockCopy(t, p); cp != p {
				t.Fatalf("_Block_copy promoted %#x -> %#x", p, cp)
			}
		}

		var wg sync.WaitGroup
		wg.Add(workers + 2)
		for range workers {
			go func() {
				defer wg.Done()
				defer blockRelease(t, p)
				for i := range 8 {
					_ = blockInvoke(t, p, int64(i))
				}
			}()
		}
		go func() {
			defer wg.Done()
			for range 8 {
				_, _ = b.RetainWord()
				_, _ = b.Flags()
			}
		}()
		go func() {
			defer wg.Done()
			b.Close()
			b.Close()
		}()
		wg.Wait()

		if !b.Disposed() {
			t.Fatalf("round %d: block not disposed", round)
		}
	}

	// 2. Concurrent Delegate invoke + Pointer + Class + Close + release.
	for round := range 24 {
		d, err := fuzzDelegatePlan2.Realize(map[string]Impl{
			"fuzzAdd:with:": func(args []uintptr) uintptr {
				return uintptr(round) + args[0] + args[1]
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		obj, err := d.Pointer()
		if err != nil {
			t.Fatal(err)
		}
		const workers = 4
		for range workers {
			objcRetain(t, obj)
		}

		var wg sync.WaitGroup
		wg.Add(workers + 3)
		for range workers {
			go func() {
				defer wg.Done()
				defer objcRelease(t, obj)
				for i := range 8 {
					_, _ = fuzzSendPlan2.Send(obj, uintptr(i), 1)
				}
			}()
		}
		go func() {
			defer wg.Done()
			for range 8 {
				_, _ = d.Pointer()
				_, _ = d.Class()
			}
		}()
		go func() {
			defer wg.Done()
			_ = d.Close()
		}()
		go func() {
			defer wg.Done()
			_ = d.Close()
		}()
		wg.Wait()
	}

	// 3. Zero-leak proof for IntBlock create/copy/invoke/close/release.
	var leakedBlocks []*IntBlock
	t.Cleanup(func() {
		for _, b := range leakedBlocks {
			b.Close()
		}
	})
	fixture.Balance(t, 800,
		func(n int) {
			for i := range n {
				b, err := LendIntBlock(func(x int) int { return x + i })
				if err != nil {
					t.Fatal(err)
				}
				p := b.Pointer()
				cp := blockCopy(t, p)
				_ = blockInvoke(t, cp, int64(i))
				b.Close()
				blockRelease(t, cp)
			}
		},
		func(n int) {
			for i := range n {
				b, err := LendIntBlock(func(x int) int { return x + i })
				if err != nil {
					t.Fatal(err)
				}
				leakedBlocks = append(leakedBlocks, b)
			}
		},
	)

	// 4. Zero-leak proof for Delegate Realize/retain/invoke/Close/release.
	var leakedDelegates []*Delegate
	t.Cleanup(func() {
		for _, d := range leakedDelegates {
			_ = d.Close()
		}
	})
	fixture.Balance(t, 800,
		func(n int) {
			for i := range n {
				d, err := fuzzDelegatePlan0.Realize(map[string]Impl{
					"fuzzZero": func([]uintptr) uintptr { return uintptr(i) },
				})
				if err != nil {
					t.Fatal(err)
				}
				obj, err := d.Pointer()
				if err != nil {
					t.Fatal(err)
				}
				objcRetain(t, obj)
				if _, err := fuzzSendPlan0.Send(obj); err != nil {
					t.Fatal(err)
				}
				if err := d.Close(); err != nil {
					t.Fatal(err)
				}
				objcRelease(t, obj)
			}
		},
		func(n int) {
			for i := range n {
				d, err := fuzzDelegatePlan0.Realize(map[string]Impl{
					"fuzzZero": func([]uintptr) uintptr { return uintptr(i) },
				})
				if err != nil {
					t.Fatal(err)
				}
				leakedDelegates = append(leakedDelegates, d)
			}
		},
	)
}
