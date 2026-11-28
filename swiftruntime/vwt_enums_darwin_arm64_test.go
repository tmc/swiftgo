//go:build darwin && arm64

package swiftruntime_test

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

var (
	vwtFixtureOnce sync.Once
	vwtFixtureLib  string
	vwtFixtureHnd  uintptr
	vwtFixtureErr  error
)

func loadVWTFixture(t testing.TB) (*swiftruntime.Runtime, uintptr) {
	t.Helper()
	vwtFixtureOnce.Do(func() {
		dir, err := fixturebuild.BuildAs("vwtenums", filepath.Join("testdata", "vwtenums.swift"))
		if err != nil {
			vwtFixtureErr = err
			return
		}
		vwtFixtureLib = filepath.Join(dir, "libvwtenums.dylib")
		vwtFixtureHnd, vwtFixtureErr = dl.Dlopen(vwtFixtureLib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	})
	if vwtFixtureErr != nil {
		fixturebuild.SkipOrFail(t, "vwtenums fixture: %v", vwtFixtureErr)
		return nil, 0
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	if err := rt.Load(vwtFixtureLib); err != nil {
		t.Fatalf("rt.Load(%s): %v", vwtFixtureLib, err)
	}
	return rt, vwtFixtureHnd
}

func vwtSym(t testing.TB, hnd uintptr, name string) uintptr {
	t.Helper()
	addr, err := dl.Dlsym(hnd, name)
	if err != nil {
		t.Fatalf("Dlsym(%s): %v", name, err)
	}
	return addr
}

func vwtCall(t testing.TB, fn uintptr, a ...uintptr) (uintptr, uintptr, uintptr) {
	t.Helper()
	var args [7]uintptr
	copy(args[:], a)
	r1, r2, r3, swiftErr, err := swiftcall.Call(fn, 0, &args, len(a))
	if err != nil {
		t.Fatalf("swiftcall(%#x): %v", fn, err)
	}
	if swiftErr != 0 {
		t.Fatalf("swiftcall(%#x) threw %#x", fn, swiftErr)
	}
	return r1, r2, r3
}

func vwtDestroyCount(t testing.TB, hnd uintptr) int {
	t.Helper()
	r1, _, _ := vwtCall(t, vwtSym(t, hnd, "$s8vwtenums12destroyCountSiyF"))
	return int(r1)
}

func vwtEnumTag(t testing.TB, hnd uintptr, sym string) uint32 {
	t.Helper()
	tag, err := swiftruntime.EnumCaseTag(vwtSym(t, hnd, sym))
	if err != nil {
		t.Fatalf("EnumCaseTag(%s): %v", sym, err)
	}
	return tag
}

func TestOptionalTypesAndVWT(t *testing.T) {
	rt, hnd := loadVWTFixture(t)
	if rt == nil {
		return
	}

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	boolType, err := rt.TypeByMangledName("Sb")
	if err != nil {
		t.Fatal(err)
	}
	strType, err := rt.TypeByMangledName("SS")
	if err != nil {
		t.Fatal(err)
	}
	pairType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums13ResilientPairVMa"))
	if err != nil {
		t.Fatalf("ResilientPair: %v", err)
	}
	ownedType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums14ResilientOwnedVMa"))
	if err != nil {
		t.Fatalf("ResilientOwned: %v", err)
	}

	// OptionalType via $sSqMa must match TypeByMangledName("...Sg") and
	// preserve Swift's exact extra-inhabitant layout for every payload shape.
	t.Run("OptionalType_via_sSqMa", func(t *testing.T) {
		cases := []struct {
			name      string
			elem      swiftruntime.Type
			mangled   string
			extraTag  bool // true when elem has 0 extra inhabitants
		}{
			{"Int", intType, "SiSg", true},
			{"Bool", boolType, "SbSg", false},
			{"String", strType, "SSSg", false},
			{"ResilientPair", pairType, "8vwtenums13ResilientPairVSg", true},
			{"ResilientOwned", ownedType, "8vwtenums14ResilientOwnedVSg", false},
		}
		for _, tc := range cases {
			opt, err := rt.OptionalType(tc.elem)
			if err != nil {
				t.Fatalf("OptionalType(%s): %v", tc.name, err)
			}
			byName, err := rt.TypeByMangledName(tc.mangled)
			if err != nil {
				t.Fatalf("TypeByMangledName(%s): %v", tc.mangled, err)
			}
			if opt.Pointer() != byName.Pointer() {
				t.Fatalf("OptionalType(%s) = %#x, want canonical %#x", tc.name, opt.Pointer(), byName.Pointer())
			}
			if opt.Kind() != swiftruntime.KindOptional {
				t.Fatalf("Optional<%s>.Kind() = %v, want optional", tc.name, opt.Kind())
			}
			if !opt.HasEnumWitnesses() {
				t.Fatalf("Optional<%s>.HasEnumWitnesses() = false, want true", tc.name)
			}
			el, ol := tc.elem.Layout(), opt.Layout()
			if tc.extraTag && ol.Size <= el.Size {
				t.Fatalf("Optional<%s> size=%d <= elem size=%d; expected extra tag byte", tc.name, ol.Size, el.Size)
			}
			if !tc.extraTag && ol.Size != el.Size {
				t.Fatalf("Optional<%s> size=%d != elem size=%d; expected extra inhabitant packing", tc.name, ol.Size, el.Size)
			}
		}
	})

	t.Run("Optional_Int", func(t *testing.T) {
		observe := vwtSym(t, hnd, "$s8vwtenums13observeOptIntySi_SitSPySiSgGF")

		// .none
		noneVal, err := rt.NewOptionalNone(intType)
		if err != nil {
			t.Fatal(err)
		}
		defer noneVal.Destroy()
		if some, err := noneVal.OptionalIsSome(intType); err != nil || some {
			t.Fatalf("Optional<Int>.none OptionalIsSome = (%v, %v), want (false, nil)", some, err)
		}
		if got, ok, err := noneVal.OptionalCopy(intType); err != nil || ok || got != nil {
			t.Fatalf("Optional<Int>.none OptionalCopy = (%v, %v, %v), want (nil, false, nil)", got, ok, err)
		}
		isSome, val, _ := vwtCall(t, observe, uintptr(noneVal.Pointer()))
		runtime.KeepAlive(noneVal)
		if isSome != 0 || val != 0 {
			t.Fatalf("observeOptInt(.none) = (%d, %d), want (0, 0)", isSome, val)
		}

		// .some(0) and .some(42)
		for _, want := range []int64{0, 42, -99} {
			p, err := swiftruntime.NewManagedValue(intType)
			if err != nil {
				t.Fatal(err)
			}
			*(*int64)(p.Pointer()) = want
			p.SetInitialized()

			opt, err := rt.NewOptionalSomeTake(p)
			if err != nil {
				t.Fatal(err)
			}
			if some, err := opt.OptionalIsSome(intType); err != nil || !some {
				t.Fatalf("Optional<Int>.some(%d) OptionalIsSome = (%v, %v), want (true, nil)", want, some, err)
			}
			isSome, got, _ := vwtCall(t, observe, uintptr(opt.Pointer()))
			runtime.KeepAlive(opt)
			if isSome != 1 || int64(got) != want {
				t.Fatalf("observeOptInt(.some(%d)) = (%d, %d)", want, isSome, int64(got))
			}

			copied, ok, err := opt.OptionalCopy(intType)
			if err != nil || !ok {
				t.Fatalf("OptionalCopy: ok=%v err=%v", ok, err)
			}
			if *(*int64)(copied.Pointer()) != want {
				t.Fatalf("copied Int = %d, want %d", *(*int64)(copied.Pointer()), want)
			}
			if err := copied.Destroy(); err != nil {
				t.Fatal(err)
			}

			taken, ok, err := opt.OptionalTake(intType)
			if err != nil || !ok {
				t.Fatalf("OptionalTake: ok=%v err=%v", ok, err)
			}
			if opt.Initialized() || opt.Pointer() != nil {
				t.Fatal("OptionalTake left source live")
			}
			if *(*int64)(taken.Pointer()) != want {
				t.Fatalf("taken Int = %d, want %d", *(*int64)(taken.Pointer()), want)
			}
			if err := taken.Destroy(); err != nil {
				t.Fatal(err)
			}
		}
	})

	t.Run("Optional_Bool", func(t *testing.T) {
		observe := vwtSym(t, hnd, "$s8vwtenums14observeOptBoolySiSPySbSgGF")
		// Extra inhabitant encoding: .some(false)=0x00, .some(true)=0x01, .none=0x02.
		noneVal, err := rt.NewOptionalNone(boolType)
		if err != nil {
			t.Fatal(err)
		}
		if gotByte := *(*byte)(noneVal.Pointer()); gotByte != 2 {
			t.Fatalf("Optional<Bool>.none raw byte = %#x, want 0x02", gotByte)
		}
		r1, _, _ := vwtCall(t, observe, uintptr(noneVal.Pointer()))
		runtime.KeepAlive(noneVal)
		if int64(r1) != -1 {
			t.Fatalf("observeOptBool(.none) = %d, want -1", int64(r1))
		}
		if taken, ok, err := noneVal.OptionalTake(boolType); err != nil || ok || taken != nil {
			t.Fatalf("Optional<Bool>.none OptionalTake = (%v, %v, %v), want (nil, false, nil)", taken, ok, err)
		}
		if noneVal.Pointer() != nil {
			t.Fatal("OptionalTake(.none) left source live")
		}

		for _, b := range []byte{0, 1} {
			p, err := swiftruntime.NewManagedValue(boolType)
			if err != nil {
				t.Fatal(err)
			}
			*(*byte)(p.Pointer()) = b
			p.SetInitialized()
			opt, err := rt.NewOptionalSomeTake(p)
			if err != nil {
				t.Fatal(err)
			}
			if some, err := opt.OptionalIsSome(boolType); err != nil || !some {
				t.Fatalf("Optional<Bool>.some(%d) OptionalIsSome = (%v, %v)", b, some, err)
			}
			r1, _, _ := vwtCall(t, observe, uintptr(opt.Pointer()))
			runtime.KeepAlive(opt)
			if r1 != uintptr(b) {
				t.Fatalf("observeOptBool(.some(%d)) = %d, want %d", b, r1, b)
			}
			taken, ok, err := opt.OptionalTake(boolType)
			if err != nil || !ok || *(*byte)(taken.Pointer()) != b {
				t.Fatalf("OptionalTake(.some(%d)): ok=%v err=%v", b, ok, err)
			}
			if err := taken.Destroy(); err != nil {
				t.Fatal(err)
			}
		}
	})

	t.Run("Optional_String", func(t *testing.T) {
		initStr := vwtSym(t, hnd, "$s8vwtenums14initLongStringyySi_SpySSGtF")
		strSum := vwtSym(t, hnd, "$s8vwtenums13stringSummaryySi_SitSPySSGF")
		observe := vwtSym(t, hnd, "$s8vwtenums16observeOptStringySi_SitSPySSSgGF")

		s, err := swiftruntime.NewManagedValue(strType)
		if err != nil {
			t.Fatal(err)
		}
		vwtCall(t, initStr, 12345, uintptr(s.Pointer()))
		s.SetInitialized()
		wantLen, wantSum, _ := vwtCall(t, strSum, uintptr(s.Pointer()))
		runtime.KeepAlive(s)

		opt, err := rt.NewOptionalSome(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Destroy(); err != nil {
			t.Fatal(err)
		}

		// Type-mismatch guard must refuse checking Optional<String> as Optional<Int>.
		if _, err := opt.OptionalIsSome(intType); err == nil {
			t.Fatal("OptionalIsSome(Int) on Optional<String> succeeded; want type mismatch error")
		}

		isSome, gotLen, _ := vwtCall(t, observe, uintptr(opt.Pointer()))
		runtime.KeepAlive(opt)
		if isSome != 1 || gotLen != wantLen {
			t.Fatalf("observeOptString = (%d, %d), want (1, %d)", isSome, gotLen, wantLen)
		}

		copied, ok, err := opt.OptionalCopy(strType)
		if err != nil || !ok {
			t.Fatalf("OptionalCopy(String): ok=%v err=%v", ok, err)
		}
		cLen, cSum, _ := vwtCall(t, strSum, uintptr(copied.Pointer()))
		runtime.KeepAlive(copied)
		if cLen != wantLen || cSum != wantSum {
			t.Fatalf("copied String summary = (%d, %d), want (%d, %d)", cLen, cSum, wantLen, wantSum)
		}
		if err := copied.Destroy(); err != nil {
			t.Fatal(err)
		}

		taken, ok, err := opt.OptionalTake(strType)
		if err != nil || !ok {
			t.Fatalf("OptionalTake(String): ok=%v err=%v", ok, err)
		}
		tLen, tSum, _ := vwtCall(t, strSum, uintptr(taken.Pointer()))
		runtime.KeepAlive(taken)
		if tLen != wantLen || tSum != wantSum {
			t.Fatalf("taken String summary = (%d, %d), want (%d, %d)", tLen, tSum, wantLen, wantSum)
		}
		if err := taken.Destroy(); err != nil {
			t.Fatal(err)
		}

		noneVal, err := rt.NewOptionalNone(strType)
		if err != nil {
			t.Fatal(err)
		}
		isSome, gotLen, _ = vwtCall(t, observe, uintptr(noneVal.Pointer()))
		runtime.KeepAlive(noneVal)
		if isSome != 0 || gotLen != 0 {
			t.Fatalf("observeOptString(.none) = (%d, %d), want (0, 0)", isSome, gotLen)
		}
		if err := noneVal.Destroy(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Optional_ResilientStructs", func(t *testing.T) {
		initPair := vwtSym(t, hnd, "$s8vwtenums17initResilientPairyySi_SiSpyAA0cD0VGtF")
		obsOptPair := vwtSym(t, hnd, "$s8vwtenums23observeOptResilientPairySi_S2itSPyAA0dE0VSgGF")

		p, err := swiftruntime.NewManagedValue(pairType)
		if err != nil {
			t.Fatal(err)
		}
		vwtCall(t, initPair, 11, 22, uintptr(p.Pointer()))
		p.SetInitialized()
		optPair, err := rt.NewOptionalSomeTake(p)
		if err != nil {
			t.Fatal(err)
		}
		sFlag, a, b := vwtCall(t, obsOptPair, uintptr(optPair.Pointer()))
		runtime.KeepAlive(optPair)
		if sFlag != 1 || a != 11 || b != 22 {
			t.Fatalf("observeOptResilientPair(.some) = (%d, %d, %d), want (1, 11, 22)", sFlag, a, b)
		}
		if err := optPair.Destroy(); err != nil {
			t.Fatal(err)
		}

		nonePair, err := rt.NewOptionalNone(pairType)
		if err != nil {
			t.Fatal(err)
		}
		sFlag, a, b = vwtCall(t, obsOptPair, uintptr(nonePair.Pointer()))
		runtime.KeepAlive(nonePair)
		if sFlag != 0 || a != 0 || b != 0 {
			t.Fatalf("observeOptResilientPair(.none) = (%d, %d, %d), want (0, 0, 0)", sFlag, a, b)
		}
		if err := nonePair.Destroy(); err != nil {
			t.Fatal(err)
		}

		// ResilientOwned carries a Tracker class reference + String + Int.
		initOwned := vwtSym(t, hnd, "$s8vwtenums18initResilientOwnedyySi_SiSpyAA0cD0VGtF")
		obsOwned := vwtSym(t, hnd, "$s8vwtenums21observeResilientOwnedySi_S2itSPyAA0cD0VGF")
		obsOptOwned := vwtSym(t, hnd, "$s8vwtenums24observeOptResilientOwnedySi_S2itSPyAA0dE0VSgGF")

		before := vwtDestroyCount(t, hnd)
		owned, err := swiftruntime.NewManagedValue(ownedType)
		if err != nil {
			t.Fatal(err)
		}
		vwtCall(t, initOwned, 77, 5, uintptr(owned.Pointer()))
		owned.SetInitialized()

		optOwned, err := rt.NewOptionalSome(owned)
		if err != nil {
			t.Fatal(err)
		}
		if err := owned.Destroy(); err != nil {
			t.Fatal(err)
		}
		if got := vwtDestroyCount(t, hnd); got != before {
			t.Fatalf("Tracker destroyed early after source destroy: %d != %d", got, before)
		}

		sFlag, id, scoreSum := vwtCall(t, obsOptOwned, uintptr(optOwned.Pointer()))
		runtime.KeepAlive(optOwned)
		if sFlag != 1 || id != 77 || scoreSum == 0 {
			t.Fatalf("observeOptResilientOwned = (%d, %d, %d), want (1, 77, >0)", sFlag, id, scoreSum)
		}

		taken, ok, err := optOwned.OptionalTake(ownedType)
		if err != nil || !ok {
			t.Fatalf("OptionalTake(ResilientOwned): ok=%v err=%v", ok, err)
		}
		if got := vwtDestroyCount(t, hnd); got != before {
			t.Fatalf("Tracker destroyed during OptionalTake: %d != %d", got, before)
		}
		tid, labelLen, score := vwtCall(t, obsOwned, uintptr(taken.Pointer()))
		runtime.KeepAlive(taken)
		if tid != 77 || labelLen == 0 || score != 5 {
			t.Fatalf("observeResilientOwned = (%d, %d, %d), want (77, >0, 5)", tid, labelLen, score)
		}
		if err := taken.Destroy(); err != nil {
			t.Fatal(err)
		}
		if got := vwtDestroyCount(t, hnd); got != before+1 {
			t.Fatalf("destroyCount = %d, want %d", got, before+1)
		}
	})
}

func TestNoPayloadAndSinglePayloadEnums(t *testing.T) {
	rt, hnd := loadVWTFixture(t)
	if rt == nil {
		return
	}

	t.Run("NoPayload_Direction", func(t *testing.T) {
		dirType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums9DirectionOMa"))
		if err != nil {
			t.Fatal(err)
		}
		if !dirType.HasEnumWitnesses() {
			t.Fatal("Direction.HasEnumWitnesses() = false")
		}
		initDir := vwtSym(t, hnd, "$s8vwtenums13initDirectionyySi_SpyAA0C0OGtF")
		obsDir := vwtSym(t, hnd, "$s8vwtenums16observeDirectionySiSPyAA0C0OGF")

		syms := []string{
			"$s8vwtenums9DirectionO5northyA2CmFWC",
			"$s8vwtenums9DirectionO5southyA2CmFWC",
			"$s8vwtenums9DirectionO4eastyA2CmFWC",
			"$s8vwtenums9DirectionO4westyA2CmFWC",
		}
		for i, sym := range syms {
			tag := vwtEnumTag(t, hnd, sym)
			if tag != uint32(i) {
				t.Fatalf("Direction tag %s = %d, want %d", sym, tag, i)
			}
			// Go -> Swift
			mv, err := swiftruntime.NewEnumEmpty(dirType, tag)
			if err != nil {
				t.Fatal(err)
			}
			gotTag, err := mv.EnumTag()
			if err != nil || gotTag != tag {
				t.Fatalf("mv.EnumTag() = (%d, %v), want %d", gotTag, err, tag)
			}
			obs, _, _ := vwtCall(t, obsDir, uintptr(mv.Pointer()))
			runtime.KeepAlive(mv)
			if obs != uintptr(i) {
				t.Fatalf("observeDirection(%d) = %d", i, obs)
			}
			if err := mv.Destroy(); err != nil {
				t.Fatal(err)
			}

			// Swift -> Go
			fromSwift, err := swiftruntime.NewManagedValue(dirType)
			if err != nil {
				t.Fatal(err)
			}
			vwtCall(t, initDir, uintptr(i), uintptr(fromSwift.Pointer()))
			fromSwift.SetInitialized()
			gotTag, err = fromSwift.EnumTag()
			if err != nil || gotTag != tag {
				t.Fatalf("Swift Direction(%d) EnumTag = (%d, %v), want %d", i, gotTag, err, tag)
			}
			if err := fromSwift.Destroy(); err != nil {
				t.Fatal(err)
			}
		}
	})

	t.Run("SinglePayload_LoadState", func(t *testing.T) {
		loadType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums9LoadStateOMa"))
		if err != nil {
			t.Fatal(err)
		}
		strType, err := rt.TypeByMangledName("SS")
		if err != nil {
			t.Fatal(err)
		}
		initLoad := vwtSym(t, hnd, "$s8vwtenums13initLoadStateyySi_SiSpyAA0cD0OGtF")
		obsLoad := vwtSym(t, hnd, "$s8vwtenums16observeLoadStateySi_SitSPyAA0cD0OGF")
		initStr := vwtSym(t, hnd, "$s8vwtenums14initLongStringyySi_SpySSGtF")
		strSum := vwtSym(t, hnd, "$s8vwtenums13stringSummaryySi_SitSPySSGF")

		tagLoaded := vwtEnumTag(t, hnd, "$s8vwtenums9LoadStateO6loadedyACSScACmFWC")
		tagIdle := vwtEnumTag(t, hnd, "$s8vwtenums9LoadStateO4idleyA2CmFWC")
		tagLoading := vwtEnumTag(t, hnd, "$s8vwtenums9LoadStateO7loadingyA2CmFWC")
		tagFailed := vwtEnumTag(t, hnd, "$s8vwtenums9LoadStateO6failedyA2CmFWC")
		if tagLoaded != 0 || tagIdle != 1 || tagLoading != 2 || tagFailed != 3 {
			t.Fatalf("LoadState tags = (%d, %d, %d, %d), want (0, 1, 2, 3)", tagLoaded, tagIdle, tagLoading, tagFailed)
		}

		// Empty cases via StoreSinglePayloadTag AND NewEnumEmpty.
		for _, tc := range []struct {
			name string
			tag  uint32
		}{
			{"idle", tagIdle},
			{"loading", tagLoading},
			{"failed", tagFailed},
		} {
			mv, err := swiftruntime.NewManagedValue(loadType)
			if err != nil {
				t.Fatal(err)
			}
			if err := mv.StoreSinglePayloadTag(strType, tc.tag, 3); err != nil {
				t.Fatalf("StoreSinglePayloadTag(%s): %v", tc.name, err)
			}
			spTag, err := mv.SinglePayloadTag(strType, 3)
			if err != nil || spTag != tc.tag {
				t.Fatalf("SinglePayloadTag(%s) = (%d, %v), want %d", tc.name, spTag, err, tc.tag)
			}
			eTag, err := mv.EnumTag()
			if err != nil || eTag != tc.tag {
				t.Fatalf("EnumTag(%s) = (%d, %v), want %d", tc.name, eTag, err, tc.tag)
			}
			obsCase, obsLen, _ := vwtCall(t, obsLoad, uintptr(mv.Pointer()))
			runtime.KeepAlive(mv)
			if obsCase != uintptr(tc.tag) || obsLen != 0 {
				t.Fatalf("observeLoadState(%s) = (%d, %d), want (%d, 0)", tc.name, obsCase, obsLen, tc.tag)
			}
			if err := mv.Destroy(); err != nil {
				t.Fatal(err)
			}
		}

		// Payload case: Go -> Swift via NewEnumPayloadTake, then Swift -> Go via Copy/TakeEnumPayload.
		payload, err := swiftruntime.NewManagedValue(strType)
		if err != nil {
			t.Fatal(err)
		}
		vwtCall(t, initStr, 909, uintptr(payload.Pointer()))
		payload.SetInitialized()
		wantLen, wantSum, _ := vwtCall(t, strSum, uintptr(payload.Pointer()))
		runtime.KeepAlive(payload)

		loaded, err := swiftruntime.NewEnumPayloadTake(loadType, tagLoaded, payload)
		if err != nil {
			t.Fatal(err)
		}
		spTag, err := loaded.SinglePayloadTag(strType, 3)
		if err != nil || spTag != 0 {
			t.Fatalf("SinglePayloadTag(loaded) = (%d, %v), want 0", spTag, err)
		}
		obsCase, obsLen, _ := vwtCall(t, obsLoad, uintptr(loaded.Pointer()))
		runtime.KeepAlive(loaded)
		if obsCase != 0 || obsLen != wantLen {
			t.Fatalf("observeLoadState(loaded) = (%d, %d), want (0, %d)", obsCase, obsLen, wantLen)
		}
		copiedStr, err := loaded.CopyEnumPayload(strType)
		if err != nil {
			t.Fatal(err)
		}
		gotLen, gotSum, _ := vwtCall(t, strSum, uintptr(copiedStr.Pointer()))
		runtime.KeepAlive(copiedStr)
		if gotLen != wantLen || gotSum != wantSum {
			t.Fatalf("CopyEnumPayload(LoadState) = (%d, %d), want (%d, %d)", gotLen, gotSum, wantLen, wantSum)
		}
		if err := copiedStr.Destroy(); err != nil {
			t.Fatal(err)
		}
		if err := loaded.Destroy(); err != nil {
			t.Fatal(err)
		}

		// Swift-initialized LoadState.loaded -> Go TakeEnumPayload.
		fromSwift, err := swiftruntime.NewManagedValue(loadType)
		if err != nil {
			t.Fatal(err)
		}
		vwtCall(t, initLoad, 0, 55, uintptr(fromSwift.Pointer()))
		fromSwift.SetInitialized()
		if tag, err := fromSwift.EnumTag(); err != nil || tag != 0 {
			t.Fatalf("fromSwift.EnumTag() = (%d, %v), want 0", tag, err)
		}
		takenStr, err := fromSwift.TakeEnumPayload(strType)
		if err != nil {
			t.Fatal(err)
		}
		gotLen, _, _ = vwtCall(t, strSum, uintptr(takenStr.Pointer()))
		runtime.KeepAlive(takenStr)
		if gotLen == 0 {
			t.Fatal("taken LoadState string has length 0")
		}
		if err := takenStr.Destroy(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestMultiPayloadEnums(t *testing.T) {
	rt, hnd := loadVWTFixture(t)
	if rt == nil {
		return
	}

	trackerType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums7TrackerCMa"))
	if err != nil {
		t.Fatal(err)
	}
	makeTracker := vwtSym(t, hnd, "$s8vwtenums11makeTrackeryAA0C0CSiF")
	trackerID := vwtSym(t, hnd, "$s8vwtenums9trackerIDySiAA7TrackerCF")

	t.Run("TwoRef_SpareBitsAndProjectionTransitions", func(t *testing.T) {
		twoRefType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums6TwoRefOMa"))
		if err != nil {
			t.Fatal(err)
		}
		if twoRefType.Layout().Size != 8 {
			t.Fatalf("TwoRef size = %d, want 8 (spare-bit tag packing in pointer)", twoRefType.Layout().Size)
		}
		initTwoRef := vwtSym(t, hnd, "$s8vwtenums10initTwoRefyySi_SiSpyAA0cD0OGtF")
		obsTwoRef := vwtSym(t, hnd, "$s8vwtenums13observeTwoRefySi_SitSPyAA0cD0OGF")
		tagLeft := vwtEnumTag(t, hnd, "$s8vwtenums6TwoRefO4leftyAcA7TrackerCcACmFWC")
		tagRight := vwtEnumTag(t, hnd, "$s8vwtenums6TwoRefO5rightyAcA7TrackerCcACmFWC")
		tagEmpty := vwtEnumTag(t, hnd, "$s8vwtenums6TwoRefO5emptyyA2CmFWC")
		if tagLeft != 0 || tagRight != 1 || tagEmpty != 2 {
			t.Fatalf("TwoRef tags = (%d, %d, %d), want (0, 1, 2)", tagLeft, tagRight, tagEmpty)
		}

		// 1. Construct .left, .right, .empty from Go and observe in Swift.
		before := vwtDestroyCount(t, hnd)
		for _, tc := range []struct {
			tag uint32
			id  uintptr
		}{
			{tagLeft, 101},
			{tagRight, 202},
		} {
			tr, err := swiftruntime.NewManagedValue(trackerType)
			if err != nil {
				t.Fatal(err)
			}
			obj, _, _ := vwtCall(t, makeTracker, tc.id)
			*(*uintptr)(tr.Pointer()) = obj
			tr.SetInitialized()

			ev, err := swiftruntime.NewEnumPayloadTake(twoRefType, tc.tag, tr)
			if err != nil {
				t.Fatal(err)
			}
			gotTag, err := ev.EnumTag()
			if err != nil || gotTag != tc.tag {
				t.Fatalf("EnumTag = (%d, %v), want %d", gotTag, err, tc.tag)
			}
			obsCase, obsID, _ := vwtCall(t, obsTwoRef, uintptr(ev.Pointer()))
			runtime.KeepAlive(ev)
			if obsCase != uintptr(tc.tag) || obsID != tc.id {
				t.Fatalf("observeTwoRef = (%d, %d), want (%d, %d)", obsCase, obsID, tc.tag, tc.id)
			}

			// CopyEnumPayload keeps ev intact and returns an independent +1 Tracker.
			copied, err := ev.CopyEnumPayload(trackerType)
			if err != nil {
				t.Fatal(err)
			}
			gotID, _, _ := vwtCall(t, trackerID, *(*uintptr)(copied.Pointer()))
			runtime.KeepAlive(copied)
			if gotID != tc.id {
				t.Fatalf("copied trackerID = %d, want %d", gotID, tc.id)
			}
			if err := copied.Destroy(); err != nil {
				t.Fatal(err)
			}
			if err := ev.Destroy(); err != nil {
				t.Fatal(err)
			}
		}
		if got := vwtDestroyCount(t, hnd); got != before+2 {
			t.Fatalf("destroyCount after TwoRef left/right = %d, want %d", got, before+2)
		}

		// Empty case.
		emptyEv, err := swiftruntime.NewEnumEmpty(twoRefType, tagEmpty)
		if err != nil {
			t.Fatal(err)
		}
		if tag, err := emptyEv.EnumTag(); err != nil || tag != tagEmpty {
			t.Fatalf("empty TwoRef EnumTag = (%d, %v), want %d", tag, err, tagEmpty)
		}
		obsCase, obsID, _ := vwtCall(t, obsTwoRef, uintptr(emptyEv.Pointer()))
		runtime.KeepAlive(emptyEv)
		if obsCase != 2 || obsID != 0 {
			t.Fatalf("observeTwoRef(.empty) = (%d, %d), want (2, 0)", obsCase, obsID)
		}
		if err := emptyEv.Destroy(); err != nil {
			t.Fatal(err)
		}

		// 2. Swift constructs .right(Tracker(777)). Prove destructiveProjectEnumData
		// strips spare-bit tag bits in place, guards EnumTag while projected, and
		// InjectEnumTag transitions cleanly to .left(Tracker(777)).
		before = vwtDestroyCount(t, hnd)
		ev, err := swiftruntime.NewManagedValue(twoRefType)
		if err != nil {
			t.Fatal(err)
		}
		vwtCall(t, initTwoRef, 1, 777, uintptr(ev.Pointer()))
		ev.SetInitialized()
		rawBefore := *(*uintptr)(ev.Pointer())

		if err := ev.ProjectEnumData(trackerType); err != nil {
			t.Fatalf("ProjectEnumData: %v", err)
		}
		if ev.Type().Pointer() != trackerType.Pointer() {
			t.Fatalf("projected Type = %s, want %s", ev.Type().Name(), trackerType.Name())
		}
		rawAfter := *(*uintptr)(ev.Pointer())
		if rawAfter == rawBefore {
			t.Fatalf("TwoRef.right pointer unchanged by ProjectEnumData (%#x); expected spare-bit tag stripping", rawAfter)
		}
		if _, err := ev.EnumTag(); err == nil {
			t.Fatal("EnumTag succeeded on projected ManagedValue; want error")
		}
		gotID, _, _ := vwtCall(t, trackerID, rawAfter)
		runtime.KeepAlive(ev)
		if gotID != 777 {
			t.Fatalf("projected trackerID = %d, want 777", gotID)
		}

		// Re-inject as .left and verify Swift sees .left(777).
		if err := ev.InjectEnumTag(tagLeft); err != nil {
			t.Fatalf("InjectEnumTag(left): %v", err)
		}
		if ev.Type().Pointer() != twoRefType.Pointer() {
			t.Fatalf("restored Type = %s, want %s", ev.Type().Name(), twoRefType.Name())
		}
		// Calling InjectEnumTag again while already initialized must fail.
		if err := ev.InjectEnumTag(tagRight); err == nil {
			t.Fatal("InjectEnumTag on already-initialized non-projected enum succeeded; want error")
		}
		obsCase, obsID, _ = vwtCall(t, obsTwoRef, uintptr(ev.Pointer()))
		runtime.KeepAlive(ev)
		if obsCase != 0 || obsID != 777 {
			t.Fatalf("observeTwoRef after re-inject(.left) = (%d, %d), want (0, 777)", obsCase, obsID)
		}

		// 3. Project again and Destroy WITHOUT re-injecting: Destroy must invoke
		// trackerType's destroy witness cleanly without corrupting or leaking.
		if err := ev.ProjectEnumData(trackerType); err != nil {
			t.Fatalf("second ProjectEnumData: %v", err)
		}
		if err := ev.Destroy(); err != nil {
			t.Fatalf("Destroy while projected: %v", err)
		}
		if got := vwtDestroyCount(t, hnd); got != before+1 {
			t.Fatalf("destroyCount after Destroy-while-projected = %d, want %d", got, before+1)
		}
	})

	t.Run("MultiValue_MixedPayloads", func(t *testing.T) {
		mvType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums10MultiValueOMa"))
		if err != nil {
			t.Fatal(err)
		}
		strType, err := rt.TypeByMangledName("SS")
		if err != nil {
			t.Fatal(err)
		}
		intType, err := rt.TypeByMangledName("Si")
		if err != nil {
			t.Fatal(err)
		}
		ownedType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums14ResilientOwnedVMa"))
		if err != nil {
			t.Fatal(err)
		}

		initMV := vwtSym(t, hnd, "$s8vwtenums14initMultiValueyySi_SiSpyAA0cD0OGtF")
		obsMV := vwtSym(t, hnd, "$s8vwtenums17observeMultiValueySi_SitSPyAA0cD0OGF")
		obsOwned := vwtSym(t, hnd, "$s8vwtenums21observeResilientOwnedySi_S2itSPyAA0cD0VGF")
		strSum := vwtSym(t, hnd, "$s8vwtenums13stringSummaryySi_SitSPySSGF")

		tagText := vwtEnumTag(t, hnd, "$s8vwtenums10MultiValueO4textyACSScACmFWC")
		tagOwned := vwtEnumTag(t, hnd, "$s8vwtenums10MultiValueO5ownedyAcA14ResilientOwnedVcACmFWC")
		tagNumber := vwtEnumTag(t, hnd, "$s8vwtenums10MultiValueO6numberyACSicACmFWC")
		tagEmptyA := vwtEnumTag(t, hnd, "$s8vwtenums10MultiValueO6emptyAyA2CmFWC")
		tagEmptyB := vwtEnumTag(t, hnd, "$s8vwtenums10MultiValueO6emptyByA2CmFWC")

		before := vwtDestroyCount(t, hnd)

		// Swift -> Go TakeEnumPayload on .text, .owned, .number; EnumTag on .emptyA, .emptyB.
		for _, tc := range []struct {
			which   uintptr
			id      uintptr
			wantTag uint32
		}{
			{0, 12, tagText},
			{1, 34, tagOwned},
			{2, 56, tagNumber},
			{3, 0, tagEmptyA},
			{4, 0, tagEmptyB},
		} {
			ev, err := swiftruntime.NewManagedValue(mvType)
			if err != nil {
				t.Fatal(err)
			}
			vwtCall(t, initMV, tc.which, tc.id, uintptr(ev.Pointer()))
			ev.SetInitialized()
			gotTag, err := ev.EnumTag()
			if err != nil || gotTag != tc.wantTag {
				t.Fatalf("MultiValue(%d) EnumTag = (%d, %v), want %d", tc.which, gotTag, err, tc.wantTag)
			}
			switch gotTag {
			case tagText:
				p, err := ev.TakeEnumPayload(strType)
				if err != nil {
					t.Fatal(err)
				}
				n, _, _ := vwtCall(t, strSum, uintptr(p.Pointer()))
				runtime.KeepAlive(p)
				if n == 0 {
					t.Fatal("MultiValue.text payload empty")
				}
				// Re-wrap into MultiValue via NewEnumPayloadTake and observe in Swift.
				rewrapped, err := swiftruntime.NewEnumPayloadTake(mvType, tagText, p)
				if err != nil {
					t.Fatal(err)
				}
				oc, ol, _ := vwtCall(t, obsMV, uintptr(rewrapped.Pointer()))
				runtime.KeepAlive(rewrapped)
				if oc != 0 || ol != n {
					t.Fatalf("observeMultiValue(rewrapped text) = (%d, %d), want (0, %d)", oc, ol, n)
				}
				if err := rewrapped.Destroy(); err != nil {
					t.Fatal(err)
				}
			case tagOwned:
				p, err := ev.TakeEnumPayload(ownedType)
				if err != nil {
					t.Fatal(err)
				}
				tid, labelLen, score := vwtCall(t, obsOwned, uintptr(p.Pointer()))
				runtime.KeepAlive(p)
				if tid != 34 || labelLen == 0 || score != 102 {
					t.Fatalf("MultiValue.owned payload = (%d, %d, %d), want (34, >0, 102)", tid, labelLen, score)
				}
				if err := p.Destroy(); err != nil {
					t.Fatal(err)
				}
			case tagNumber:
				p, err := ev.TakeEnumPayload(intType)
				if err != nil {
					t.Fatal(err)
				}
				if got := *(*int64)(p.Pointer()); got != 56 {
					t.Fatalf("MultiValue.number = %d, want 56", got)
				}
				if err := p.Destroy(); err != nil {
					t.Fatal(err)
				}
			default:
				if err := ev.Destroy(); err != nil {
					t.Fatal(err)
				}
			}
		}
		if got := vwtDestroyCount(t, hnd); got != before+1 {
			t.Fatalf("destroyCount after MultiValue cases = %d, want %d", got, before+1)
		}
	})
}

func TestGenericInstantiationAndConditionalConformance(t *testing.T) {
	rt, hnd := loadVWTFixture(t)
	if rt == nil {
		return
	}

	boolType, err := rt.TypeByMangledName("Sb")
	if err != nil {
		t.Fatal(err)
	}
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	strType, err := rt.TypeByMangledName("SS")
	if err != nil {
		t.Fatal(err)
	}
	pairResilient, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums13ResilientPairVMa"))
	if err != nil {
		t.Fatal(err)
	}
	ownedType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums14ResilientOwnedVMa"))
	if err != nil {
		t.Fatal(err)
	}
	scoredType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums10ScoredItemVMa"))
	if err != nil {
		t.Fatal(err)
	}
	plainType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums9PlainItemVMa"))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("GenericPair_TwoLayoutSubstitutions", func(t *testing.T) {
		pairAcc := vwtSym(t, hnd, "$s8vwtenums11GenericPairVMa")

		small, err := rt.InstantiateGeneric(pairAcc, boolType.Pointer(), intType.Pointer())
		if err != nil {
			t.Fatalf("GenericPair<Bool, Int>: %v", err)
		}
		large, err := rt.InstantiateGeneric(pairAcc, strType.Pointer(), ownedType.Pointer())
		if err != nil {
			t.Fatalf("GenericPair<String, ResilientOwned>: %v", err)
		}
		if small.Pointer() == large.Pointer() {
			t.Fatal("distinct generic instantiations share metadata pointer")
		}
		if small.Kind() != swiftruntime.KindStruct || large.Kind() != swiftruntime.KindStruct {
			t.Fatalf("kinds = (%v, %v), want struct", small.Kind(), large.Kind())
		}
		sl, ll := small.Layout(), large.Layout()
		if !sl.Trivial || ll.Trivial {
			t.Fatalf("Trivial = (small=%v, large=%v), want (true, false)", sl.Trivial, ll.Trivial)
		}
		if sl.Size >= ll.Size {
			t.Fatalf("expected GenericPair<Bool, Int> size (%d) < GenericPair<String, ResilientOwned> size (%d)", sl.Size, ll.Size)
		}
		smallOffs, err := small.FieldOffsets()
		if err != nil || len(smallOffs) != 2 || smallOffs[0] != 0 || smallOffs[1] != 8 {
			t.Fatalf("GenericPair<Bool, Int> FieldOffsets = %v, %v; want [0 8]", smallOffs, err)
		}
		largeOffs, err := large.FieldOffsets()
		if err != nil || len(largeOffs) != 2 || largeOffs[0] != 0 || largeOffs[1] != 16 {
			t.Fatalf("GenericPair<String, ResilientOwned> FieldOffsets = %v, %v; want [0 16]", largeOffs, err)
		}
		// Re-instantiating the same arguments returns the canonical cached metadata.
		smallAgain, err := rt.InstantiateGeneric(pairAcc, boolType.Pointer(), intType.Pointer())
		if err != nil || smallAgain.Pointer() != small.Pointer() {
			t.Fatalf("repeat GenericPair<Bool, Int> = (%#x, %v), want %#x", smallAgain.Pointer(), err, small.Pointer())
		}
	})

	t.Run("Generic4Args_IndirectBufferABI", func(t *testing.T) {
		quadAcc := vwtSym(t, hnd, "$s8vwtenums11GenericQuadVMa")
		quad, err := rt.InstantiateGeneric(
			quadAcc,
			boolType.Pointer(),
			intType.Pointer(),
			strType.Pointer(),
			pairResilient.Pointer(),
		)
		if err != nil {
			t.Fatalf("GenericQuad<Bool, Int, String, ResilientPair>: %v", err)
		}
		offs, err := quad.FieldOffsets()
		if err != nil || len(offs) != 4 {
			t.Fatalf("GenericQuad FieldOffsets = %v, %v; want 4 fields", offs, err)
		}
		if offs[0] != 0 || offs[1] != 8 || offs[2] != 16 || offs[3] != 32 {
			t.Fatalf("GenericQuad FieldOffsets = %v, want [0 8 16 32]", offs)
		}
	})

	t.Run("ConditionalConformance_PresentAndAbsent", func(t *testing.T) {
		scoreable, err := rt.ProtocolBySymbol("$s8vwtenums9ScoreableMp")
		if err != nil {
			t.Fatal(err)
		}
		boxAcc := vwtSym(t, hnd, "$s8vwtenums3BoxVMa")
		boxScored, err := rt.InstantiateGeneric(boxAcc, scoredType.Pointer())
		if err != nil {
			t.Fatal(err)
		}
		boxPlain, err := rt.InstantiateGeneric(boxAcc, plainType.Pointer())
		if err != nil {
			t.Fatal(err)
		}

		// Present conditional conformance: Box<ScoredItem>: Scoreable.
		wt, err := boxScored.WitnessTable(scoreable)
		if err != nil || wt == 0 {
			t.Fatalf("Box<ScoredItem>.WitnessTable(Scoreable) = (%#x, %v)", wt, err)
		}
		wtAgain, err := boxScored.WitnessTable(scoreable)
		if err != nil || wtAgain != wt {
			t.Fatalf("repeat Box<ScoredItem>.WitnessTable = (%#x, %v), want %#x", wtAgain, err, wt)
		}

		// Dispatch callScore<Box<ScoredItem>> using our instantiated metadata + witness table!
		boxVal, err := swiftruntime.NewManagedValue(boxScored)
		if err != nil {
			t.Fatal(err)
		}
		defer boxVal.Destroy()
		offs, err := boxScored.FieldOffsets()
		if err != nil || len(offs) != 1 || offs[0] != 0 {
			t.Fatalf("Box<ScoredItem> FieldOffsets = %v, %v", offs, err)
		}
		*(*int64)(unsafe.Add(boxVal.Pointer(), offs[0])) = 21
		boxVal.SetInitialized()

		callScore := vwtSym(t, hnd, "$s8vwtenums9callScoreySiSPyxGAA9ScoreableRzlF")
		gotScore, _, _ := vwtCall(t, callScore, uintptr(boxVal.Pointer()), boxScored.Pointer(), wt)
		runtime.KeepAlive(boxVal)
		if want := uintptr(21*2 + 10); gotScore != want {
			t.Fatalf("callScore(Box(ScoredItem(21))) = %d, want %d", gotScore, want)
		}

		// Also instantiate ConstrainedPair<ScoredItem, Box<ScoredItem>> (2 metadata + 2 witness tables = 4 args!).
		scoredWT, err := scoredType.WitnessTable(scoreable)
		if err != nil {
			t.Fatalf("ScoredItem.WitnessTable: %v", err)
		}
		cpAcc := vwtSym(t, hnd, "$s8vwtenums15ConstrainedPairVMa")
		cpType, err := rt.InstantiateGeneric(cpAcc, scoredType.Pointer(), boxScored.Pointer(), scoredWT, wt)
		if err != nil {
			t.Fatalf("ConstrainedPair<ScoredItem, Box<ScoredItem>>: %v", err)
		}
		if cpOffs, err := cpType.FieldOffsets(); err != nil || len(cpOffs) != 2 || cpOffs[0] != 0 || cpOffs[1] != 8 {
			t.Fatalf("ConstrainedPair FieldOffsets = %v, %v; want [0 8]", cpOffs, err)
		}

		// Absent conditional conformance: Box<PlainItem>: Scoreable must fail with ErrNoConformance.
		if boxPlain.Conforms(scoreable) {
			t.Fatal("Box<PlainItem>.Conforms(Scoreable) = true, want false")
		}
		if absentWT, err := boxPlain.WitnessTable(scoreable); err == nil || absentWT != 0 {
			t.Fatalf("Box<PlainItem>.WitnessTable = (%#x, %v), want error", absentWT, err)
		} else {
			if !errors.Is(err, swiftruntime.ErrNoConformance) {
				t.Fatalf("Box<PlainItem>.WitnessTable error = %v, want errors.Is(ErrNoConformance)", err)
			}
			if !strings.Contains(err.Error(), "Box") || !strings.Contains(err.Error(), "$s8vwtenums9ScoreableMp") {
				t.Fatalf("Box<PlainItem>.WitnessTable error %q lacks type/protocol context", err.Error())
			}
		}

		// Validation errors (not ErrNoConformance).
		if _, err := (swiftruntime.Type{}).WitnessTable(scoreable); err == nil || errors.Is(err, swiftruntime.ErrNoConformance) {
			t.Fatalf("invalid Type WitnessTable error = %v, want non-ErrNoConformance validation error", err)
		}
		if _, err := boxScored.WitnessTable(swiftruntime.Protocol{}); err == nil || errors.Is(err, swiftruntime.ErrNoConformance) {
			t.Fatalf("invalid Protocol WitnessTable error = %v, want non-ErrNoConformance validation error", err)
		}
		if _, err := rt.InstantiateGeneric(0); err == nil {
			t.Fatal("InstantiateGeneric(0) succeeded; want error")
		}
		if _, err := rt.InstantiateGeneric(boxAcc, 0); err == nil {
			t.Fatal("InstantiateGeneric(boxAcc, 0) succeeded; want error")
		}
	})
}

func TestVWTEnumsAndOptionalBalance(t *testing.T) {
	rt, hnd := loadVWTFixture(t)
	if rt == nil {
		return
	}

	strType, err := rt.TypeByMangledName("SS")
	if err != nil {
		t.Fatal(err)
	}
	ownedType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums14ResilientOwnedVMa"))
	if err != nil {
		t.Fatal(err)
	}
	trackerType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums7TrackerCMa"))
	if err != nil {
		t.Fatal(err)
	}
	twoRefType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums6TwoRefOMa"))
	if err != nil {
		t.Fatal(err)
	}
	mvType, err := rt.InstantiateGeneric(vwtSym(t, hnd, "$s8vwtenums10MultiValueOMa"))
	if err != nil {
		t.Fatal(err)
	}

	initStr := vwtSym(t, hnd, "$s8vwtenums14initLongStringyySi_SpySSGtF")
	initOwned := vwtSym(t, hnd, "$s8vwtenums18initResilientOwnedyySi_SiSpyAA0cD0VGtF")
	makeTracker := vwtSym(t, hnd, "$s8vwtenums11makeTrackeryAA0C0CSiF")
	tagLeft := vwtEnumTag(t, hnd, "$s8vwtenums6TwoRefO4leftyAcA7TrackerCcACmFWC")
	tagRight := vwtEnumTag(t, hnd, "$s8vwtenums6TwoRefO5rightyAcA7TrackerCcACmFWC")
	tagOwned := vwtEnumTag(t, hnd, "$s8vwtenums10MultiValueO5ownedyAcA14ResilientOwnedVcACmFWC")

	t.Run("Optional_String_and_ResilientOwned", func(t *testing.T) {
		const cycles = 400
		before := vwtDestroyCount(t, hnd)

		runCycle := func(i int, leak bool) {
			// Optional<String>
			s, err := swiftruntime.NewManagedValue(strType)
			if err != nil {
				t.Fatal(err)
			}
			vwtCall(t, initStr, uintptr(i), uintptr(s.Pointer()))
			s.SetInitialized()
			optS, err := rt.NewOptionalSomeTake(s)
			if err != nil {
				t.Fatal(err)
			}
			copiedS, ok, err := optS.OptionalCopy(strType)
			if err != nil || !ok {
				t.Fatalf("OptionalCopy(String): ok=%v err=%v", ok, err)
			}
			takenS, ok, err := optS.OptionalTake(strType)
			if err != nil || !ok {
				t.Fatalf("OptionalTake(String): ok=%v err=%v", ok, err)
			}
			if leak {
				copiedS.Discard()
				takenS.Discard()
			} else {
				if err := copiedS.Destroy(); err != nil {
					t.Fatal(err)
				}
				if err := takenS.Destroy(); err != nil {
					t.Fatal(err)
				}
			}

			// Optional<ResilientOwned>
			o, err := swiftruntime.NewManagedValue(ownedType)
			if err != nil {
				t.Fatal(err)
			}
			vwtCall(t, initOwned, uintptr(i), 7, uintptr(o.Pointer()))
			o.SetInitialized()
			optO, err := rt.NewOptionalSomeTake(o)
			if err != nil {
				t.Fatal(err)
			}
			takenO, ok, err := optO.OptionalTake(ownedType)
			if err != nil || !ok {
				t.Fatalf("OptionalTake(ResilientOwned): ok=%v err=%v", ok, err)
			}
			if leak {
				takenO.Discard()
			} else if err := takenO.Destroy(); err != nil {
				t.Fatal(err)
			}
		}

		// Exact ARC balance check first.
		for i := range 64 {
			runCycle(i, false)
		}
		if got := vwtDestroyCount(t, hnd); got != before+64 {
			t.Fatalf("Optional ARC destroyCount = %d, want %d", got, before+64)
		}

		fixturebuild.Balance(t, cycles,
			func(n int) {
				for i := range n {
					runCycle(i, false)
				}
			},
			func(n int) {
				for i := range n {
					runCycle(i, true)
				}
			},
		)
	})

	t.Run("MultiPayload_TwoRef_and_MultiValue", func(t *testing.T) {
		const cycles = 400
		before := vwtDestroyCount(t, hnd)

		runCycle := func(i int, leak bool) {
			// TwoRef: NewEnumPayloadTake -> CopyEnumPayload -> ProjectEnumData -> InjectEnumTag -> ProjectEnumData -> Destroy
			tr, err := swiftruntime.NewManagedValue(trackerType)
			if err != nil {
				t.Fatal(err)
			}
			obj, _, _ := vwtCall(t, makeTracker, uintptr(i))
			*(*uintptr)(tr.Pointer()) = obj
			tr.SetInitialized()

			ev, err := swiftruntime.NewEnumPayloadTake(twoRefType, tagRight, tr)
			if err != nil {
				t.Fatal(err)
			}
			copied, err := ev.CopyEnumPayload(trackerType)
			if err != nil {
				t.Fatal(err)
			}
			if err := ev.ProjectEnumData(trackerType); err != nil {
				t.Fatal(err)
			}
			if err := ev.InjectEnumTag(tagLeft); err != nil {
				t.Fatal(err)
			}
			if err := ev.ProjectEnumData(trackerType); err != nil {
				t.Fatal(err)
			}
			if leak {
				copied.Discard()
				ev.Discard()
			} else {
				if err := copied.Destroy(); err != nil {
					t.Fatal(err)
				}
				if err := ev.Destroy(); err != nil {
					t.Fatal(err)
				}
			}

			// MultiValue.owned: NewEnumPayloadTake -> TakeEnumPayload -> Destroy
			o, err := swiftruntime.NewManagedValue(ownedType)
			if err != nil {
				t.Fatal(err)
			}
			vwtCall(t, initOwned, uintptr(i), 9, uintptr(o.Pointer()))
			o.SetInitialized()
			mv, err := swiftruntime.NewEnumPayloadTake(mvType, tagOwned, o)
			if err != nil {
				t.Fatal(err)
			}
			taken, err := mv.TakeEnumPayload(ownedType)
			if err != nil {
				t.Fatal(err)
			}
			if leak {
				taken.Discard()
			} else if err := taken.Destroy(); err != nil {
				t.Fatal(err)
			}
		}

		for i := range 64 {
			runCycle(i, false)
		}
		if got := vwtDestroyCount(t, hnd); got != before+128 {
			t.Fatalf("MultiPayload ARC destroyCount = %d, want %d", got, before+128)
		}

		fixturebuild.Balance(t, cycles,
			func(n int) {
				for i := range n {
					runCycle(i, false)
				}
			},
			func(n int) {
				for i := range n {
					runCycle(i, true)
				}
			},
		)
	})
}
