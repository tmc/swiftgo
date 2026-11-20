//go:build darwin && arm64

package swiftcall

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall/capturestub"
)

const coroThrowsModule = "corothrows"

const coroThrowsSource = `
public final class Tracker {
    public static var liveCount = 0
    public static var destroyCount = 0
    public let id: Int
    public init(id: Int) {
        self.id = id
        Tracker.liveCount += 1
    }
    deinit {
        Tracker.liveCount -= 1
        Tracker.destroyCount += 1
    }
}

public func getTrackerStats() -> (Int, Int) {
    return (Tracker.liveCount, Tracker.destroyCount)
}

public var normalResumeCount = 0
public var abortCount = 0

public func getCoroStats() -> (Int, Int) {
    return (normalResumeCount, abortCount)
}

@frozen
public struct FrozenBox {
    public var x: Int
    public var y: Int
    public init(x: Int, y: Int) { self.x = x; self.y = y }

    public var prop: Int {
        _read {
            yield x
        }
        _modify {
            var tmp = x
            var committed = false
            defer {
                if committed {
                    normalResumeCount += 1
                } else {
                    abortCount += 1
                }
            }
            yield &tmp
            x = tmp
            committed = true
        }
    }

    public subscript(index: Int) -> Int {
        _read {
            yield index == 0 ? x : y
        }
        _modify {
            if index == 0 {
                yield &x
            } else {
                yield &y
            }
        }
    }
}

@frozen
public struct PairVal {
    public var a: Int
    public var b: Int
    public init(a: Int, b: Int) { self.a = a; self.b = b }
}

public struct ResilientVal {
    public var lo: Int
    public var hi: Int
    public init(lo: Int, hi: Int) { self.lo = lo; self.hi = hi }
}

public struct ResilientBox {
    public var a: Int
    public var b: Int
    public var tracker: Tracker
    public var pair: PairVal
    public var nested: ResilientVal

    public init(a: Int, b: Int, id: Int) {
        self.a = a
        self.b = b
        self.tracker = Tracker(id: id)
        self.pair = PairVal(a: a * 10, b: b * 10)
        self.nested = ResilientVal(lo: a + 1, hi: b + 1)
    }

    public var prop: Int {
        _read {
            yield a
        }
        _modify {
            var tmp = a
            var committed = false
            defer {
                if committed {
                    normalResumeCount += 1
                } else {
                    abortCount += 1
                }
            }
            yield &tmp
            a = tmp
            committed = true
        }
    }

    public var doubleProp: Double {
        _read {
            yield Double(a) + 0.25
        }
        _modify {
            var d = Double(a) + 0.25
            yield &d
            a = Int(d)
        }
    }

    public var pairProp: PairVal {
        _read {
            yield pair
        }
        _modify {
            yield &pair
        }
    }

    public var nestedProp: ResilientVal {
        _read {
            yield nested
        }
        _modify {
            yield &nested
        }
    }

    public var tempTracker: Tracker {
        _read {
            let t = Tracker(id: a)
            yield t
        }
    }

    public subscript(idx: Int) -> Int {
        _read {
            yield idx == 0 ? a : b
        }
        _modify {
            if idx == 0 {
                yield &a
            } else {
                yield &b
            }
        }
    }
}

public final class ClassBox {
    public var value: Int
    public init(value: Int) { self.value = value }

    public var prop: Int {
        _read {
            yield value
        }
        _modify {
            var committed = false
            defer {
                if committed {
                    normalResumeCount += 1
                } else {
                    abortCount += 1
                }
            }
            yield &value
            committed = true
        }
    }
}

// --- Swift 6 Typed Throws ---

@frozen
public enum SmallErr: Error {
    case alpha
    case beta
}

@frozen
public enum PayloadErr: Error {
    case code(Int)
    case pair(Int, Int)
}

@frozen
public struct FrozenStructErr: Error {
    public var code: Int
    public init(code: Int) { self.code = code }
}

@frozen
public struct FourWordErr: Error {
    public var w0, w1, w2, w3: Int
    public init(_ w0: Int, _ w1: Int, _ w2: Int, _ w3: Int) {
        self.w0 = w0; self.w1 = w1; self.w2 = w2; self.w3 = w3
    }
}

@frozen
public struct FrozenBigErr: Error {
    public var w0, w1, w2, w3, w4: Int
    public init(_ w0: Int, _ w1: Int, _ w2: Int, _ w3: Int, _ w4: Int) {
        self.w0 = w0; self.w1 = w1; self.w2 = w2; self.w3 = w3; self.w4 = w4
    }
}

@frozen
public struct FloatErr: Error {
    public var f: Double
    public init(f: Double) { self.f = f }
}

public struct ResilientStructErr: Error {
    public var code: Int
    public var tag: Int
    public init(code: Int, tag: Int) { self.code = code; self.tag = tag }
}

public enum ResilientEnumErr: Error {
    case empty
    case detailed(Int, Tracker)
}

public final class ClassErr: Error {
    public let code: Int
    public init(code: Int) { self.code = code }
}

public func readResilientStructErr(_ e: ResilientStructErr) -> (Int, Int) {
    return (e.code, e.tag)
}

public func readResilientEnumErr(_ e: ResilientEnumErr) -> (Int, Int) {
    switch e {
    case .empty:
        return (0, 0)
    case .detailed(let n, let t):
        return (n, t.id)
    }
}

public func readResilientVal(_ v: ResilientVal) -> (Int, Int) {
    return (v.lo, v.hi)
}

public func readResilientBoxFields(_ b: ResilientBox) -> (Int, Int, Int) {
    return (b.a, b.b, b.tracker.id)
}

public func readClassErrCode(_ e: ClassErr) -> Int {
    return e.code
}

public func throwSmall(_ flag: Int) throws(SmallErr) -> Int {
    if flag == 1 { throw .alpha }
    if flag == 2 { throw .beta }
    return flag + 100
}

public func throwSmallVoid(_ flag: Int) throws(SmallErr) {
    if flag != 0 { throw .beta }
}

public func throwSmallFromFloat(_ flag: Int) throws(SmallErr) -> Double {
    if flag != 0 { throw .beta }
    return 9.5
}

public func throwPayload(_ flag: Int) throws(PayloadErr) -> Int {
    if flag == 1 { throw .code(42) }
    if flag == 2 { throw .pair(7, 9) }
    return flag + 200
}

public func throwFrozenStruct(_ flag: Int) throws(FrozenStructErr) -> Int {
    if flag != 0 { throw FrozenStructErr(code: flag * 10) }
    return 77
}

public func throwFourWord(_ flag: Int) throws(FourWordErr) -> Int {
    if flag != 0 { throw FourWordErr(10, 20, 30, flag) }
    return 88
}

public func throwFrozenBig(_ flag: Int) throws(FrozenBigErr) -> Int {
    if flag != 0 { throw FrozenBigErr(1, 2, 3, 4, flag) }
    return 99
}

public func throwFloatErr(_ flag: Int) throws(FloatErr) -> Double {
    if flag != 0 { throw FloatErr(f: 3.5) }
    return 1.25
}

public func throwResilientStruct(_ flag: Int) throws(ResilientStructErr) -> Int {
    if flag != 0 { throw ResilientStructErr(code: flag, tag: flag + 1000) }
    return 55
}

public func throwResilientEnum(_ flag: Int) throws(ResilientEnumErr) -> Int {
    if flag == 1 { throw .empty }
    if flag == 2 { throw .detailed(55, Tracker(id: 999)) }
    return 111
}

public func throwClass(_ flag: Int) throws(ClassErr) -> Int {
    if flag != 0 { throw ClassErr(code: flag) }
    return 222
}

public func throwSmallIndirectResult(_ flag: Int) throws(SmallErr) -> ResilientVal {
    if flag != 0 { throw .beta }
    return ResilientVal(lo: 11, hi: 22)
}

public func throwResilientIndirectResult(_ flag: Int) throws(ResilientStructErr) -> ResilientVal {
    if flag != 0 { throw ResilientStructErr(code: flag, tag: 777) }
    return ResilientVal(lo: 33, hi: 44)
}

public func throwGeneric<E: Error>(_ val: Int, err: E, shouldThrow: Bool) throws(E) -> Int {
    if shouldThrow { throw err }
    return val + 1
}

public struct ErrorHost {
    public var base: Int
    public init(base: Int) { self.base = base }

    public func methodThrow8Args(
        _ a0: Int, _ a1: Int, _ a2: Int, _ a3: Int,
        _ a4: Int, _ a5: Int, _ a6: Int, _ a7: Int
    ) throws(ResilientStructErr) -> Int {
        if a0 != 0 { throw ResilientStructErr(code: a7, tag: base) }
        return a0 + a1 + a2 + a3 + a4 + a5 + a6 + a7 + base
    }
}
`

var (
	coroThrowsOnce sync.Once
	coroThrowsImg  *Image
	coroThrowsLib  string
	coroThrowsErr  error
)

func coroThrowsFixture(t *testing.T) *Image {
	t.Helper()
	coroThrowsOnce.Do(func() {
		dir, err := os.MkdirTemp("", "swiftcall-corothrows-src-")
		if err != nil {
			coroThrowsErr = err
			return
		}
		defer os.RemoveAll(dir)
		src := filepath.Join(dir, "corothrows.swift")
		if err := os.WriteFile(src, []byte(coroThrowsSource), 0o644); err != nil {
			coroThrowsErr = err
			return
		}
		built, err := fixturebuild.BuildAs(coroThrowsModule, src)
		if err != nil {
			coroThrowsErr = err
			return
		}
		coroThrowsLib = filepath.Join(built, "lib"+coroThrowsModule+".dylib")
		coroThrowsImg, coroThrowsErr = Open(coroThrowsLib)
	})
	if coroThrowsErr != nil {
		t.Fatalf("build/open corothrows fixture: %v", coroThrowsErr)
	}
	return coroThrowsImg
}

func coroSym(t *testing.T, img *Image, name string) uintptr {
	t.Helper()
	addr, err := img.Symbol(name)
	if err != nil {
		t.Fatalf("symbol %s: %v", name, err)
	}
	return addr
}

// vwtLayout reads the value witness table size and destroy function for a type
// whose metadata accessor is metaSym.
func vwtLayout(t *testing.T, img *Image, metaSym string) (meta, size, destroyFn uintptr) {
	t.Helper()
	fn := coroSym(t, img, metaSym)
	var regs [7]uintptr
	m, _, _, _, err := Call(fn, 0, &regs, 0)
	if err != nil {
		t.Fatalf("metadata accessor %s: %v", metaSym, err)
	}
	vwt := *(*uintptr)(unsafe.Add(nil, m-8))
	// On arm64 Swift VWT: slot 1 (+8) is destroy, slot 8 (+64) is size.
	destroyFn = *(*uintptr)(unsafe.Add(nil, vwt+8))
	size = *(*uintptr)(unsafe.Add(nil, vwt+64))
	return m, size, destroyFn
}

func destroyValue(t *testing.T, destroyFn, ptr, meta uintptr) {
	t.Helper()
	args := [7]uintptr{ptr, meta}
	if _, _, _, _, err := Call(destroyFn, 0, &args, 2); err != nil {
		t.Fatalf("vwt destroy: %v", err)
	}
}

func swiftRelease(t *testing.T, obj uintptr) {
	t.Helper()
	if obj == 0 {
		return
	}
	fn := getSymbol(t, coroThrowsLib, "swift_release")
	args := [7]uintptr{obj}
	if _, _, _, _, err := Call(fn, 0, &args, 1); err != nil {
		t.Fatalf("swift_release: %v", err)
	}
}

func coroStats(t *testing.T, img *Image) (normal, aborted int) {
	t.Helper()
	var regs [7]uintptr
	r1, r2, _, _, err := Call(coroSym(t, img, "$s10corothrows12getCoroStatsSi_SityF"), 0, &regs, 0)
	if err != nil {
		t.Fatalf("getCoroStats: %v", err)
	}
	return int(r1), int(r2)
}

func trackerStats(t *testing.T, img *Image) (live, destroyed int) {
	t.Helper()
	var regs [7]uintptr
	r1, r2, _, _, err := Call(coroSym(t, img, "$s10corothrows15getTrackerStatsSi_SityF"), 0, &regs, 0)
	if err != nil {
		t.Fatalf("getTrackerStats: %v", err)
	}
	return int(r1), int(r2)
}

// TestCoroutineFrozenStruct exercises _read and _modify coroutines for a
// trivial @frozen struct property and subscript, including normal Resume and
// Abort unwind semantics.
func TestCoroutineFrozenStruct(t *testing.T) {
	img := coroThrowsFixture(t)
	propRead := coroSym(t, img, "$s10corothrows9FrozenBoxV4propSivr")
	propModify := coroSym(t, img, "$s10corothrows9FrozenBoxV4propSivM")
	subRead := coroSym(t, img, "$s10corothrows9FrozenBoxVyS2icir")
	subModify := coroSym(t, img, "$s10corothrows9FrozenBoxVyS2iciM")

	type frozenBox struct{ x, y int64 }
	box := frozenBox{x: 10, y: 20}
	var pinner runtime.Pinner
	pinner.Pin(&box)
	defer pinner.Unpin()
	boxPtr := uintptr(unsafe.Pointer(&box))

	// Frozen non-mutating _read takes self by value in registers (x1, x2).
	co, err := BeginCoroutine(propRead, 0, []Arg{Int(uintptr(box.x)), Int(uintptr(box.y))})
	if err != nil {
		t.Fatalf("FrozenBox.prop._read Begin: %v", err)
	}
	if got := int64(co.Yielded()); got != 10 {
		t.Errorf("FrozenBox.prop._read yielded %d, want 10", got)
	}
	if err := co.Resume(); err != nil {
		t.Fatalf("FrozenBox.prop._read Resume: %v", err)
	}

	// Frozen subscript _read: index in x1, self in x2, x3.
	co, err = BeginCoroutine(subRead, 0, []Arg{Int(1), Int(uintptr(box.x)), Int(uintptr(box.y))})
	if err != nil {
		t.Fatalf("FrozenBox[1]._read Begin: %v", err)
	}
	if got := int64(co.Yielded()); got != 20 {
		t.Errorf("FrozenBox[1]._read yielded %d, want 20", got)
	}
	if err := co.Resume(); err != nil {
		t.Fatalf("FrozenBox[1]._read Resume: %v", err)
	}

	// Frozen _modify takes inout self pointer in x20 and yields a mutable ptr in x1.
	norm0, abort0 := coroStats(t, img)
	co, err = BeginCoroutine(propModify, boxPtr, nil)
	if err != nil {
		t.Fatalf("FrozenBox.prop._modify Begin: %v", err)
	}
	slot := (*int64)(co.YieldedPointer())
	if *slot != 10 {
		t.Errorf("FrozenBox.prop._modify yielded *ptr = %d, want 10", *slot)
	}
	*slot = 77
	if err := co.Resume(); err != nil {
		t.Fatalf("FrozenBox.prop._modify Resume: %v", err)
	}
	if box.x != 77 {
		t.Errorf("after Resume, box.x = %d, want 77", box.x)
	}
	norm1, abort1 := coroStats(t, img)
	if norm1-norm0 != 1 || abort1 != abort0 {
		t.Errorf("after Resume, stats delta = (%d normal, %d abort), want (1, 0)", norm1-norm0, abort1-abort0)
	}

	// Abort path: mutate yielded temporary, then Abort() -> defer runs abort branch and box.x is NOT updated!
	co, err = BeginCoroutine(propModify, boxPtr, nil)
	if err != nil {
		t.Fatalf("FrozenBox.prop._modify (abort) Begin: %v", err)
	}
	*(*int64)(co.YieldedPointer()) = 999
	if err := co.Abort(); err != nil {
		t.Fatalf("FrozenBox.prop._modify Abort: %v", err)
	}
	if box.x != 77 {
		t.Errorf("after Abort, box.x = %d, want unchanged 77", box.x)
	}
	norm2, abort2 := coroStats(t, img)
	if norm2 != norm1 || abort2-abort1 != 1 {
		t.Errorf("after Abort, stats delta = (%d normal, %d abort), want (0, 1)", norm2-norm1, abort2-abort1)
	}

	// Subscript _modify via Plan.BeginCoroutine (x1 = index, x20 = selfPtr).
	subPlan := Plan{
		Symbol:    "$s10corothrows9FrozenBoxVyS2iciM",
		Self:      SelfPointer,
		Coroutine: true,
		Args:      []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1}},
		Result:    ResultSpec{Kind: ResultInt, Reg: 1},
	}
	co, err = subPlan.BeginCoroutine(subModify, boxPtr, []Arg{Int(1)})
	if err != nil {
		t.Fatalf("FrozenBox[1]._modify Plan.BeginCoroutine: %v", err)
	}
	*(*int64)(co.YieldedPointer()) = 202
	if err := co.Resume(); err != nil {
		t.Fatalf("FrozenBox[1]._modify Resume: %v", err)
	}
	if box.y != 202 {
		t.Errorf("after subscript _modify, box.y = %d, want 202", box.y)
	}

	if live := CoroutinesLive(); live != 0 {
		t.Errorf("CoroutinesLive = %d, want 0", live)
	}
}

// TestCoroutineResilientStructAndClass exercises resilient non-trivial structs
// (scalar, Double, multi-word frozen PairVal, nested resilient ResilientVal,
// computed temporary Tracker with cleanup on resume, and subscript) plus a
// class with dynamic exclusivity access.
func TestCoroutineResilientStructAndClass(t *testing.T) {
	img := coroThrowsFixture(t)
	initBox := coroSym(t, img, "$s10corothrows12ResilientBoxV1a1b2idACSi_S2itcfC")
	readFields := coroSym(t, img, "$s10corothrows22readResilientBoxFieldsySi_S2itAA0cD0VF")
	readResVal := coroSym(t, img, "$s10corothrows16readResilientValySi_SitAA0cD0VF")
	propRead := coroSym(t, img, "$s10corothrows12ResilientBoxV4propSivr")
	propModify := coroSym(t, img, "$s10corothrows12ResilientBoxV4propSivM")
	doubleRead := coroSym(t, img, "$s10corothrows12ResilientBoxV10doublePropSdvr")
	doubleModify := coroSym(t, img, "$s10corothrows12ResilientBoxV10doublePropSdvM")
	pairRead := coroSym(t, img, "$s10corothrows12ResilientBoxV8pairPropAA7PairValVvr")
	nestedRead := coroSym(t, img, "$s10corothrows12ResilientBoxV10nestedPropAA0B3ValVvr")
	tempRead := coroSym(t, img, "$s10corothrows12ResilientBoxV11tempTrackerAA0E0Cvr")
	subRead := coroSym(t, img, "$s10corothrows12ResilientBoxVyS2icir")
	subModify := coroSym(t, img, "$s10corothrows12ResilientBoxVyS2iciM")

	boxMeta, boxSize, boxDestroy := vwtLayout(t, img, "$s10corothrows12ResilientBoxVMa")
	buf := make([]byte, boxSize)
	var pinner runtime.Pinner
	pinner.Pin(&buf[0])
	defer pinner.Unpin()
	boxPtr := uintptr(unsafe.Pointer(&buf[0]))

	if _, err := Invoke(initBox, 0, boxPtr, []Arg{Int(12), Int(34), Int(700)}); err != nil {
		t.Fatalf("ResilientBox.init: %v", err)
	}
	defer destroyValue(t, boxDestroy, boxPtr, boxMeta)

	// 1. Resilient scalar _read (x20 = selfPtr).
	co, err := BeginCoroutine(propRead, boxPtr, nil)
	if err != nil {
		t.Fatalf("ResilientBox.prop._read: %v", err)
	}
	if got := int(co.Yielded()); got != 12 {
		t.Errorf("ResilientBox.prop._read = %d, want 12", got)
	}
	if err := co.Resume(); err != nil {
		t.Fatalf("ResilientBox.prop._read Resume: %v", err)
	}

	// 2. Resilient scalar _modify (commit + abort).
	norm0, abort0 := coroStats(t, img)
	co, err = BeginCoroutine(propModify, boxPtr, nil)
	if err != nil {
		t.Fatalf("ResilientBox.prop._modify: %v", err)
	}
	*(*int64)(co.YieldedPointer()) = 55
	if err := co.Resume(); err != nil {
		t.Fatalf("ResilientBox.prop._modify Resume: %v", err)
	}
	co, err = BeginCoroutine(propModify, boxPtr, nil)
	if err != nil {
		t.Fatalf("ResilientBox.prop._modify abort: %v", err)
	}
	*(*int64)(co.YieldedPointer()) = 888
	if err := co.Abort(); err != nil {
		t.Fatalf("ResilientBox.prop._modify Abort: %v", err)
	}
	norm1, abort1 := coroStats(t, img)
	if norm1-norm0 != 1 || abort1-abort0 != 1 {
		t.Errorf("ResilientBox stats delta = (%d, %d), want (1, 1)", norm1-norm0, abort1-abort0)
	}

	// 3. Double _read (yielded in v0 / F[0][0]) and _modify (yielded pointer in x1).
	co, err = BeginCoroutine(doubleRead, boxPtr, nil)
	if err != nil {
		t.Fatalf("ResilientBox.doubleProp._read: %v", err)
	}
	if got := math.Float64frombits(uint64(co.Result().F[0][0])); got != 55.25 {
		t.Errorf("ResilientBox.doubleProp._read = %v, want 55.25", got)
	}
	if err := co.Resume(); err != nil {
		t.Fatalf("ResilientBox.doubleProp._read Resume: %v", err)
	}
	co, err = BeginCoroutine(doubleModify, boxPtr, nil)
	if err != nil {
		t.Fatalf("ResilientBox.doubleProp._modify: %v", err)
	}
	*(*float64)(co.YieldedPointer()) = 61.75
	if err := co.Resume(); err != nil {
		t.Fatalf("ResilientBox.doubleProp._modify Resume: %v", err)
	}

	// 4. Multi-word frozen struct _read (PairVal returned in x1, x2 -> R2, R3).
	co, err = BeginCoroutine(pairRead, boxPtr, nil)
	if err != nil {
		t.Fatalf("ResilientBox.pairProp._read: %v", err)
	}
	r := co.Result()
	if int(r.R2) != 120 || int(r.R3) != 340 {
		t.Errorf("ResilientBox.pairProp._read = (%d, %d), want (120, 340)", int(r.R2), int(r.R3))
	}
	if err := co.Resume(); err != nil {
		t.Fatalf("ResilientBox.pairProp._read Resume: %v", err)
	}

	// 5. Nested resilient struct _read yields borrowed pointer in x1.
	co, err = BeginCoroutine(nestedRead, boxPtr, nil)
	if err != nil {
		t.Fatalf("ResilientBox.nestedProp._read: %v", err)
	}
	resVal, err := Invoke(readResVal, 0, 0, []Arg{Int(co.Yielded())})
	if err != nil {
		t.Fatalf("readResilientVal: %v", err)
	}
	if int(resVal.R1) != 13 || int(resVal.R2) != 35 {
		t.Errorf("ResilientBox.nestedProp._read = (%d, %d), want (13, 35)", int(resVal.R1), int(resVal.R2))
	}
	if err := co.Resume(); err != nil {
		t.Fatalf("ResilientBox.nestedProp._read Resume: %v", err)
	}

	// 6. Computed temporary Tracker _read: object lives during suspension and is
	// released by the resume funclet on Resume().
	liveBefore, destBefore := trackerStats(t, img)
	co, err = BeginCoroutine(tempRead, boxPtr, nil)
	if err != nil {
		t.Fatalf("ResilientBox.tempTracker._read: %v", err)
	}
	liveDuring, _ := trackerStats(t, img)
	if liveDuring != liveBefore+1 {
		t.Errorf("during tempTracker._read suspension, live trackers = %d, want %d", liveDuring, liveBefore+1)
	}
	if err := co.Resume(); err != nil {
		t.Fatalf("ResilientBox.tempTracker._read Resume: %v", err)
	}
	liveAfter, destAfter := trackerStats(t, img)
	if liveAfter != liveBefore || destAfter != destBefore+1 {
		t.Errorf("after tempTracker._read Resume, live=%d (want %d), destroyed=%d (want %d)",
			liveAfter, liveBefore, destAfter, destBefore+1)
	}

	// 7. Resilient subscript _read and _modify.
	co, err = BeginCoroutine(subRead, boxPtr, []Arg{Int(1)})
	if err != nil {
		t.Fatalf("ResilientBox[1]._read: %v", err)
	}
	if got := int(co.Yielded()); got != 34 {
		t.Errorf("ResilientBox[1]._read = %d, want 34", got)
	}
	if err := co.Resume(); err != nil {
		t.Fatalf("ResilientBox[1]._read Resume: %v", err)
	}

	co, err = BeginCoroutine(subModify, boxPtr, []Arg{Int(1)})
	if err != nil {
		t.Fatalf("ResilientBox[1]._modify: %v", err)
	}
	*(*int64)(co.YieldedPointer()) = 91
	if err := co.Resume(); err != nil {
		t.Fatalf("ResilientBox[1]._modify Resume: %v", err)
	}

	fields, err := Invoke(readFields, 0, 0, []Arg{Int(boxPtr)})
	if err != nil {
		t.Fatalf("readResilientBoxFields: %v", err)
	}
	if int(fields.R1) != 61 || int(fields.R2) != 91 || int(fields.R3) != 700 {
		t.Errorf("ResilientBox fields = (%d, %d, %d), want (61, 91, 700)",
			int(fields.R1), int(fields.R2), int(fields.R3))
	}

	// 8. Class _modify (begins exclusive access on Begin, ends access on Resume/Abort).
	clsMeta := coroSym(t, img, "$s10corothrows8ClassBoxCMa")
	var regs [7]uintptr
	metaPtr, _, _, _, err := Call(clsMeta, 0, &regs, 0)
	if err != nil {
		t.Fatalf("ClassBox metadata: %v", err)
	}
	clsInit := coroSym(t, img, "$s10corothrows8ClassBoxC5valueACSi_tcfC")
	clsRes, err := Invoke(clsInit, metaPtr, 0, []Arg{Int(50)})
	if err != nil {
		t.Fatalf("ClassBox.init: %v", err)
	}
	clsObj := clsRes.R1
	defer swiftRelease(t, clsObj)

	clsModify := coroSym(t, img, "$s10corothrows8ClassBoxC4propSivM")
	clsRead := coroSym(t, img, "$s10corothrows8ClassBoxC4propSivr")
	co, err = BeginCoroutine(clsModify, clsObj, nil)
	if err != nil {
		t.Fatalf("ClassBox.prop._modify: %v", err)
	}
	*(*int64)(co.YieldedPointer()) = 505
	if err := co.Resume(); err != nil {
		t.Fatalf("ClassBox.prop._modify Resume: %v", err)
	}
	// If swift_endAccess did not run, a second exclusive access or _read would trap!
	co, err = BeginCoroutine(clsRead, clsObj, nil)
	if err != nil {
		t.Fatalf("ClassBox.prop._read: %v", err)
	}
	if got := int(co.Yielded()); got != 505 {
		t.Errorf("ClassBox.prop._read = %d, want 505", got)
	}
	if err := co.Resume(); err != nil {
		t.Fatalf("ClassBox.prop._read Resume: %v", err)
	}
}

// TestCoroutineDoubleResumeGuard verifies that Resume/Abort execute at most
// once, even under concurrent calls, and nil/zero Coroutines fail closed.
func TestCoroutineDoubleResumeGuard(t *testing.T) {
	img := coroThrowsFixture(t)
	propModify := coroSym(t, img, "$s10corothrows9FrozenBoxV4propSivM")

	// Nil and zero-value coroutines fail closed.
	var nilCo *Coroutine
	if !errors.Is(nilCo.Resume(), ErrCoroutineFinished) {
		t.Errorf("nil.Resume() != ErrCoroutineFinished")
	}
	if !errors.Is(nilCo.Abort(), ErrCoroutineFinished) {
		t.Errorf("nil.Abort() != ErrCoroutineFinished")
	}
	var zeroCo Coroutine
	if zeroCo.Active() {
		t.Errorf("zero Coroutine reported Active=true")
	}
	if !errors.Is(zeroCo.Resume(), ErrCoroutineFinished) {
		t.Errorf("zero.Resume() != ErrCoroutineFinished")
	}

	type frozenBox struct{ x, y int64 }
	box := frozenBox{x: 5, y: 6}
	var pinner runtime.Pinner
	pinner.Pin(&box)
	defer pinner.Unpin()
	boxPtr := uintptr(unsafe.Pointer(&box))

	// Sequential double-resume and abort-after-resume.
	co, err := BeginCoroutine(propModify, boxPtr, nil)
	if err != nil {
		t.Fatalf("BeginCoroutine: %v", err)
	}
	if !co.Active() || co.ResumeFunc() == 0 {
		t.Fatalf("expected active coroutine with non-nil resume func")
	}
	if err := co.Resume(); err != nil {
		t.Fatalf("first Resume: %v", err)
	}
	if co.Active() {
		t.Errorf("Active() = true after Resume")
	}
	if err := co.Resume(); !errors.Is(err, ErrCoroutineFinished) {
		t.Errorf("second Resume = %v, want ErrCoroutineFinished", err)
	}
	if err := co.Abort(); !errors.Is(err, ErrCoroutineFinished) {
		t.Errorf("Abort after Resume = %v, want ErrCoroutineFinished", err)
	}

	// Concurrent Resume/Abort race test: exactly one goroutine succeeds.
	co2, err := BeginCoroutine(propModify, boxPtr, nil)
	if err != nil {
		t.Fatalf("BeginCoroutine (race): %v", err)
	}
	const workers = 8
	var wg sync.WaitGroup
	var okCount, finCount atomic.Int32
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		abort := i%2 == 1
		go func() {
			defer wg.Done()
			<-start
			// Also read immutable getters concurrently with Resume/Abort.
			_ = co2.Yielded()
			_ = co2.ResumeFunc()
			_ = co2.Result()
			_ = co2.Active()
			var e error
			if abort {
				e = co2.Abort()
			} else {
				e = co2.Resume()
			}
			switch {
			case e == nil:
				okCount.Add(1)
			case errors.Is(e, ErrCoroutineFinished):
				finCount.Add(1)
			default:
				t.Errorf("unexpected error: %v", e)
			}
		}()
	}
	close(start)
	wg.Wait()
	if okCount.Load() != 1 || finCount.Load() != workers-1 {
		t.Errorf("concurrent finish: ok=%d finished=%d, want 1 and %d", okCount.Load(), finCount.Load(), workers-1)
	}
}

// TestCoroutinePlanCaptureStub verifies Plan.BeginCoroutine places the pinned
// coroutine buffer in x0, explicit args in x1.., self in x20, zeroes x21, and
// preserves the 64-byte zeroed inline stack invariant; verifies Resume/Abort
// pass (buffer, 0/1); and verifies ErrCoroutineNilResume and Execute refusal.
func TestCoroutinePlanCaptureStub(t *testing.T) {
	p := Plan{
		Symbol:    "$sCoroSubscript",
		Self:      SelfPointer,
		Coroutine: true,
		Args:      []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1}},
		Result:    ResultSpec{Kind: ResultInt, Reg: 1},
	}

	// Plan.Execute must refuse a coroutine plan.
	if _, err := p.Execute(capturestub.CaptureAddr(), 0x2000, 0, []Arg{Int(42)}); err == nil {
		t.Fatal("Plan.Execute accepted a coroutine plan")
	}

	// Nil continuation pointer from begin must fail closed with ErrCoroutineNilResume.
	capturestub.SetResult([4]uint64{0, 0, 0, 0}, 0, [4][2]uint64{})
	if _, err := p.BeginCoroutine(capturestub.ResultAddr(), 0x2000, []Arg{Int(0x1234)}); !errors.Is(err, ErrCoroutineNilResume) {
		t.Fatalf("BeginCoroutine(nil resume) = %v, want ErrCoroutineNilResume", err)
	}
	if live := CoroutinesLive(); live != 0 {
		t.Fatalf("CoroutinesLive = %d after ErrCoroutineNilResume, want 0", live)
	}

	// Capture Begin register + stack image, then redirect resumeFn to CaptureAddr
	// to verify Resume passes (buffer, 0) and Abort passes (buffer, 1).
	for _, abort := range []bool{false, true} {
		capturestub.Reset()
		co, err := p.BeginCoroutine(capturestub.CaptureAddr(), 0x2000, []Arg{Int(0x1234)})
		if err != nil {
			t.Fatalf("BeginCoroutine(capturestub): %v", err)
		}
		im := capturestub.Read()
		bufAddr := im.X[0]
		if bufAddr == 0 {
			t.Errorf("begin x0 (coroutine buffer ptr) = 0, want non-zero pinned address")
		}
		if im.X[1] != 0x1234 {
			t.Errorf("begin x1 = %#x, want 0x1234", im.X[1])
		}
		if im.X20 != 0x2000 {
			t.Errorf("begin x20 = %#x, want 0x2000", im.X20)
		}
		if im.X21 != 0 {
			t.Errorf("begin x21 = %#x, want 0", im.X21)
		}
		for i, w := range im.Stack {
			if w != 0 {
				t.Errorf("begin inline stack[%d] = %#x, want 0", i, w)
			}
		}

		// Point the captured coroutine's continuation at capturestub to verify
		// the resume/abort call ABI directly.
		co.resumeFn = capturestub.CaptureAddr()
		capturestub.Reset()
		if abort {
			if err := co.Abort(); err != nil {
				t.Fatalf("Abort(capturestub): %v", err)
			}
		} else {
			if err := co.Resume(); err != nil {
				t.Fatalf("Resume(capturestub): %v", err)
			}
		}
		rim := capturestub.Read()
		wantFlag := uint64(0)
		if abort {
			wantFlag = 1
		}
		if rim.X[0] != bufAddr || rim.X[1] != wantFlag || rim.X21 != 0 {
			t.Errorf("finish(abort=%v) = (x0=%#x, x1=%d, x21=%#x), want (x0=%#x, x1=%d, x21=0)",
				abort, rim.X[0], rim.X[1], rim.X21, bufAddr, wantFlag)
		}
		for i, w := range rim.Stack {
			if w != 0 {
				t.Errorf("finish(abort=%v) inline stack[%d] = %#x, want 0", abort, i, w)
			}
		}
	}
	if live := CoroutinesLive(); live != 0 {
		t.Errorf("CoroutinesLive = %d, want 0", live)
	}
}

// TestCoroutineBalance proves yield_once coroutine begin + resume/abort cycles
// (including heap-allocated coroutine frames via swift_coroFrameAlloc and
// computed temporary Tracker instances) leave zero live heap block growth.
func TestCoroutineBalance(t *testing.T) {
	img := coroThrowsFixture(t)
	initBox := coroSym(t, img, "$s10corothrows12ResilientBoxV1a1b2idACSi_S2itcfC")
	propModify := coroSym(t, img, "$s10corothrows12ResilientBoxV4propSivM")
	tempRead := coroSym(t, img, "$s10corothrows12ResilientBoxV11tempTrackerAA0E0Cvr")
	trackerMetaSym := coroSym(t, img, "$s10corothrows7TrackerCMa")
	trackerInit := coroSym(t, img, "$s10corothrows7TrackerC2idACSi_tcfC")

	var regs [7]uintptr
	trackerMeta, _, _, _, err := Call(trackerMetaSym, 0, &regs, 0)
	if err != nil {
		t.Fatalf("Tracker metadata: %v", err)
	}

	boxMeta, boxSize, boxDestroy := vwtLayout(t, img, "$s10corothrows12ResilientBoxVMa")
	buf := make([]byte, boxSize)
	var pinner runtime.Pinner
	pinner.Pin(&buf[0])
	defer pinner.Unpin()
	boxPtr := uintptr(unsafe.Pointer(&buf[0]))

	if _, err := Invoke(initBox, 0, boxPtr, []Arg{Int(1), Int(2), Int(3)}); err != nil {
		t.Fatalf("ResilientBox.init: %v", err)
	}
	defer destroyValue(t, boxDestroy, boxPtr, boxMeta)

	balanced := func(n int) {
		for i := 0; i < n; i++ {
			co, err := BeginCoroutine(propModify, boxPtr, nil)
			if err != nil {
				t.Fatalf("prop._modify: %v", err)
			}
			*(*int64)(co.YieldedPointer()) = int64(i)
			if i%2 == 0 {
				if err := co.Resume(); err != nil {
					t.Fatalf("Resume: %v", err)
				}
			} else {
				if err := co.Abort(); err != nil {
					t.Fatalf("Abort: %v", err)
				}
			}

			rco, err := BeginCoroutine(tempRead, boxPtr, nil)
			if err != nil {
				t.Fatalf("tempTracker._read: %v", err)
			}
			if err := rco.Resume(); err != nil {
				t.Fatalf("tempTracker Resume: %v", err)
			}
		}
	}
	leaking := func(n int) {
		for i := 0; i < n; i++ {
			if _, err := Invoke(trackerInit, trackerMeta, 0, []Arg{Int(uintptr(i))}); err != nil {
				t.Fatalf("Tracker.init: %v", err)
			}
		}
	}

	fixturebuild.Balance(t, 800, balanced, leaking)
	if live := CoroutinesLive(); live != 0 {
		t.Errorf("CoroutinesLive = %d, want 0", live)
	}
}
