//go:build darwin && arm64

package swiftruntime_test

import (
	"errors"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

func FuzzRuntimeDemangle(f *testing.F) {
	rt, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open: %v", err)
	}
	f.Cleanup(func() { _ = rt.Close() })

	seeds := []string{
		"",
		"$s",
		"_$s",
		"$S",
		"_T",
		"$sSiN",
		"$sSS5countSivg",
		"_objc_msgSend",
		"not_a_swift_symbol",
		"$s\x00SiN",
		"$sSi\x00N",
		"$s1\x00",
		"\x00\x00\x00",
		"$s" + strings.Repeat("Say", 40) + "SS" + strings.Repeat("G", 40) + "N",
		"$s" + strings.Repeat("Say", 200) + "SS" + strings.Repeat("G", 200) + "N",
		"$s" + strings.Repeat("999999999", 8),
		"$s12swiftfixture\x01\x02\x03\x04",
		strings.Repeat("$s", 256),
		strings.Repeat("A", 4096),
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, mangled string) {
		// Cap extreme fuzzer-generated strings to avoid O(n^2) demangler
		// stalls while still exercising multi-KiB inputs.
		if len(mangled) > 16384 {
			mangled = mangled[:16384]
		}
		got, err := rt.Demangle(mangled)
		if mangled == "" {
			if err == nil {
				t.Fatalf("Demangle(%q) = (%q, nil), want error", mangled, got)
			}
			return
		}
		if err != nil {
			t.Fatalf("Demangle(%q) unexpected error: %v", mangled, err)
		}
		// Non-Swift symbols are returned unchanged; valid Swift symbols return
		// a non-empty demangled string.
		if got == "" {
			t.Fatalf("Demangle(%q) returned empty string with nil error", mangled)
		}
	})
}

func TestRuntimeDemangleBalance(t *testing.T) {
	rt := open(t)
	// Keep balance inputs within the 512-byte scratch buffer so macOS 15's
	// xzone medium-block deferred magazine does not inflate BlocksInUse on
	// freed >512B internal Demangler allocations; the >512B overflow path is
	// verified separately in TestRuntimeDemangleOverflow.
	longIdent := strings.Repeat("a", 200)
	inputs := []string{
		"$sSS5countSivg",
		"$sSiN",
		"$s1M200" + longIdent + "yyF",
		"_objc_msgSend",
		"$s\x01corrupt",
	}
	// Verify Demangle frees every libswiftCore-allocated buffer by balancing
	// against a leaking Tracker control.
	_, hnd := loadVWTFixture(t)
	if hnd == 0 {
		return
	}
	makeTracker := vwtSym(t, hnd, "$s8vwtenums11makeTrackeryAA0C0CSiF")

	fixturebuild.Balance(t, 400,
		func(n int) {
			for i := 0; i < n; i++ {
				if _, err := rt.Demangle(inputs[i%len(inputs)]); err != nil {
					t.Fatalf("Demangle: %v", err)
				}
			}
		},
		func(n int) {
			for i := 0; i < n; i++ {
				_, _, _ = vwtCall(t, makeTracker, uintptr(i))
			}
		},
	)
}

func TestRuntimeDemangleOverflow(t *testing.T) {
	rt := open(t)
	longIdent := strings.Repeat("a", 600)
	got, err := rt.Demangle("$s1M600" + longIdent + "yyF")
	if err != nil {
		t.Fatalf("Demangle overflow: %v", err)
	}
	want := "M." + longIdent + "() -> ()"
	if got != want {
		t.Fatalf("Demangle overflow len=%d, want len=%d", len(got), len(want))
	}
}

func FuzzTypeByMangledName(f *testing.F) {
	rt, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open: %v", err)
	}
	f.Cleanup(func() { _ = rt.Close() })

	closedRT, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open (closed): %v", err)
	}
	closedRT.Close()

	seeds := []string{
		"",
		"_",
		"$s",
		"_$s",
		"$",
		"$1_",
		"$n1_",
		"Say$G",
		"Say$1_G",
		"Si_$1_t",
		"Si_$n1_t",
		"$sN",
		"$sMa",
		"Si",
		"SS",
		"Sb",
		"$sSiN",
		"_$sSSMa",
		"SaySiG",
		"SiSg",
		"SS_Sit",
		"So\x01\x00\x00\x00\x00",
		"$sSi\x00N",
		"6NoSuchModule6NoSuchV",
		strings.Repeat("Say", 64) + "Si" + strings.Repeat("G", 64),
		strings.Repeat("x", 4096),
		"9999999999999999999999V",
		"\xff\xfe\xfd",
		"Si_Si_Si_Si_Si_Si_Si_Sit",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, mangled string) {
		if len(mangled) > 8192 {
			mangled = mangled[:8192]
		}
		if _, err := closedRT.TypeByMangledName(mangled); err == nil {
			t.Fatalf("closed runtime TypeByMangledName(%q) succeeded", mangled)
		}

		typ, err := rt.TypeByMangledName(mangled)
		if err != nil {
			return
		}
		if !typ.Valid() || typ.Pointer() == 0 {
			t.Fatalf("TypeByMangledName(%q) returned invalid Type", mangled)
		}
		_ = typ.Kind().String()
		_ = typ.Name()
		_ = typ.UnqualifiedName()
		_ = typ.Layout()
		_ = typ.HasEnumWitnesses()
	})
}

func FuzzManagedValueStateMachine(f *testing.F) {
	rt, hnd := loadVWTFixture(f)
	if rt == nil {
		return
	}

	// Prepare a closed runtime and a type from it to exercise closed-runtime
	// guards on every fuzz run without reopening dylibs per iteration.
	closedRT, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open (closed): %v", err)
	}
	closedInt, err := closedRT.TypeByMangledName("Si")
	if err != nil {
		closedRT.Close()
		f.Fatalf("closedRT TypeByMangledName(Si): %v", err)
	}
	closedPreAlloc, err := swiftruntime.NewManagedValue(closedInt)
	if err != nil {
		closedRT.Close()
		f.Fatalf("closedRT NewManagedValue: %v", err)
	}
	*(*int64)(closedPreAlloc.Pointer()) = 7
	closedPreAlloc.SetInitialized()
	closedRT.Close()
	f.Cleanup(func() { _ = closedPreAlloc.Destroy() })

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		f.Fatal(err)
	}
	strType, err := rt.TypeByMangledName("SS")
	if err != nil {
		f.Fatal(err)
	}
	ownedType, err := rt.InstantiateGeneric(vwtSym(f, hnd, "$s8vwtenums14ResilientOwnedVMa"))
	if err != nil {
		f.Fatal(err)
	}
	trackerType, err := rt.InstantiateGeneric(vwtSym(f, hnd, "$s8vwtenums7TrackerCMa"))
	if err != nil {
		f.Fatal(err)
	}
	twoRefType, err := rt.InstantiateGeneric(vwtSym(f, hnd, "$s8vwtenums6TwoRefOMa"))
	if err != nil {
		f.Fatal(err)
	}
	loadStateType, err := rt.InstantiateGeneric(vwtSym(f, hnd, "$s8vwtenums9LoadStateOMa"))
	if err != nil {
		f.Fatal(err)
	}
	dirType, err := rt.InstantiateGeneric(vwtSym(f, hnd, "$s8vwtenums9DirectionOMa"))
	if err != nil {
		f.Fatal(err)
	}
	optOwnedType, err := rt.OptionalType(ownedType)
	if err != nil {
		f.Fatal(err)
	}
	optIntType, err := rt.OptionalType(intType)
	if err != nil {
		f.Fatal(err)
	}

	initStr := vwtSym(f, hnd, "$s8vwtenums14initLongStringyySi_SpySSGtF")
	initOwned := vwtSym(f, hnd, "$s8vwtenums18initResilientOwnedyySi_SiSpyAA0cD0VGtF")
	makeTracker := vwtSym(f, hnd, "$s8vwtenums11makeTrackeryAA0C0CSiF")
	initTwoRef := vwtSym(f, hnd, "$s8vwtenums10initTwoRefyySi_SiSpyAA0cD0OGtF")
	initLoadState := vwtSym(f, hnd, "$s8vwtenums13initLoadStateyySi_SiSpyAA0cD0OGtF")

	tagTwoLeft := vwtEnumTag(f, hnd, "$s8vwtenums6TwoRefO4leftyAcA7TrackerCcACmFWC")
	tagTwoRight := vwtEnumTag(f, hnd, "$s8vwtenums6TwoRefO5rightyAcA7TrackerCcACmFWC")
	tagTwoEmpty := vwtEnumTag(f, hnd, "$s8vwtenums6TwoRefO5emptyyA2CmFWC")
	tagDirNorth := vwtEnumTag(f, hnd, "$s8vwtenums9DirectionO5northyA2CmFWC")
	tagDirWest := vwtEnumTag(f, hnd, "$s8vwtenums9DirectionO4westyA2CmFWC")

	// Compact regression seeds covering allocate, copy, take, enum project/inject,
	// optional some/none/copy/take, disown, discard, destroy, duplicates, and closed-runtime ops.
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15})
	f.Add([]byte{0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f})
	f.Add([]byte{0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xa0, 0xb0, 0xc0})
	f.Add([]byte{0x03, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x11, 0x12, 0x13})

	type slotKind uint8
	const (
		kindEmpty slotKind = iota
		kindInt
		kindString
		kindOwned
		kindTracker
		kindTwoRefPayload
		kindTwoRefEmpty
		kindTwoRefProjected
		kindLoadStateLoaded
		kindLoadStateEmpty
		kindDirection
		kindOptOwnedSome
		kindOptOwnedNone
		kindOptIntSome
		kindOptIntNone
		kindUninitOwned
		kindUninitTwoRef
		kindUninitDir
	)
	type slot struct {
		mv   *swiftruntime.ManagedValue
		kind slotKind
	}

	f.Fuzz(func(t *testing.T, ops []byte) {
		if len(ops) > 96 {
			ops = ops[:96]
		}
		before := vwtDestroyCount(t, hnd)
		createdTrackers := 0
		var disownedTrackers []uintptr

		const nSlots = 6
		var slots [nSlots]slot

		destroySlot := func(idx int) {
			s := &slots[idx]
			if s.mv != nil {
				if err := s.mv.Destroy(); err != nil {
					t.Fatalf("slot %d Destroy: %v", idx, err)
				}
				// Duplicate Destroy must always be a safe no-op.
				if err := s.mv.Destroy(); err != nil {
					t.Fatalf("slot %d second Destroy: %v", idx, err)
				}
				// SetInitialized after Destroy must stay a no-op.
				s.mv.SetInitialized()
				if s.mv.Initialized() {
					t.Fatalf("slot %d SetInitialized re-marked destroyed ManagedValue", idx)
				}
			}
			s.mv = nil
			s.kind = kindEmpty
		}

		// Always clean up all slots and disowned class references on every path.
		defer func() {
			for i := range slots {
				destroySlot(i)
			}
			for _, obj := range disownedTrackers {
				rt.Release(obj)
			}
		}()

		for step, b := range ops {
			idx := int(b>>5) % nSlots
			dstIdx := (idx + 1) % nSlots
			op := b & 0x1f

			switch op {
			case 0: // Allocate uninitialized ResilientOwned
				destroySlot(idx)
				mv, err := swiftruntime.NewManagedValue(ownedType)
				if err != nil {
					t.Fatalf("NewManagedValue(owned): %v", err)
				}
				slots[idx] = slot{mv: mv, kind: kindUninitOwned}

			case 1: // Allocate and initialize ResilientOwned (1 Tracker)
				destroySlot(idx)
				mv, err := swiftruntime.NewManagedValue(ownedType)
				if err != nil {
					t.Fatalf("NewManagedValue(owned): %v", err)
				}
				vwtCall(t, initOwned, uintptr(step+1), uintptr(step*3), uintptr(mv.Pointer()))
				mv.SetInitialized()
				// Duplicate SetInitialized on live value is harmless.
				mv.SetInitialized()
				createdTrackers++
				slots[idx] = slot{mv: mv, kind: kindOwned}

			case 2: // Allocate and initialize Tracker class (1 Tracker)
				destroySlot(idx)
				mv, err := swiftruntime.NewManagedValue(trackerType)
				if err != nil {
					t.Fatalf("NewManagedValue(tracker): %v", err)
				}
				obj, _, _ := vwtCall(t, makeTracker, uintptr(step+10))
				*(*uintptr)(mv.Pointer()) = obj
				mv.SetInitialized()
				createdTrackers++
				slots[idx] = slot{mv: mv, kind: kindTracker}

			case 3: // Allocate and initialize TwoRef payload case (1 Tracker)
				destroySlot(idx)
				mv, err := swiftruntime.NewManagedValue(twoRefType)
				if err != nil {
					t.Fatalf("NewManagedValue(twoRef): %v", err)
				}
				which := uintptr(step & 1)
				vwtCall(t, initTwoRef, which, uintptr(step+20), uintptr(mv.Pointer()))
				mv.SetInitialized()
				createdTrackers++
				slots[idx] = slot{mv: mv, kind: kindTwoRefPayload}

			case 4: // Allocate empty TwoRef via NewEnumEmpty
				destroySlot(idx)
				mv, err := swiftruntime.NewEnumEmpty(twoRefType, tagTwoEmpty)
				if err != nil {
					t.Fatalf("NewEnumEmpty(twoRef): %v", err)
				}
				slots[idx] = slot{mv: mv, kind: kindTwoRefEmpty}

			case 5: // Allocate LoadState (.loaded String or empty)
				destroySlot(idx)
				mv, err := swiftruntime.NewManagedValue(loadStateType)
				if err != nil {
					t.Fatalf("NewManagedValue(loadState): %v", err)
				}
				which := uintptr(step % 4)
				vwtCall(t, initLoadState, which, uintptr(step), uintptr(mv.Pointer()))
				mv.SetInitialized()
				if which == 0 {
					slots[idx] = slot{mv: mv, kind: kindLoadStateLoaded}
				} else {
					slots[idx] = slot{mv: mv, kind: kindLoadStateEmpty}
				}

			case 6: // Allocate uninitialized Direction + InjectEnumTag
				destroySlot(idx)
				mv, err := swiftruntime.NewManagedValue(dirType)
				if err != nil {
					t.Fatalf("NewManagedValue(direction): %v", err)
				}
				slots[idx] = slot{mv: mv, kind: kindUninitDir}

			case 7: // Allocate Int or String
				destroySlot(idx)
				if step&1 == 0 {
					mv, err := swiftruntime.NewManagedValue(intType)
					if err != nil {
						t.Fatalf("NewManagedValue(int): %v", err)
					}
					*(*int64)(mv.Pointer()) = int64(step)
					mv.SetInitialized()
					slots[idx] = slot{mv: mv, kind: kindInt}
				} else {
					mv, err := swiftruntime.NewManagedValue(strType)
					if err != nil {
						t.Fatalf("NewManagedValue(string): %v", err)
					}
					vwtCall(t, initStr, uintptr(step), uintptr(mv.Pointer()))
					mv.SetInitialized()
					slots[idx] = slot{mv: mv, kind: kindString}
				}

			case 8: // Copy via InitializeCopy
				src := slots[idx]
				if src.mv == nil || !src.mv.Initialized() {
					// Verify InitializeCopy rejects nil/uninit/closed cleanly.
					if src.mv != nil {
						_ = src.mv.InitializeCopy(nil)
					}
					continue
				}
				// Reject double-initialization on src itself.
				if err := src.mv.InitializeCopy(src.mv.Pointer()); err == nil {
					t.Fatalf("InitializeCopy on already-initialized slot %d succeeded", idx)
				}
				destroySlot(dstIdx)
				dst, err := swiftruntime.NewManagedValue(src.mv.Type())
				if err != nil {
					t.Fatalf("NewManagedValue(copy): %v", err)
				}
				if err := dst.InitializeCopy(src.mv.Pointer()); err != nil {
					dst.Discard()
					t.Fatalf("InitializeCopy: %v", err)
				}
				runtime.KeepAlive(src.mv)
				dstKind := src.kind
				if dstKind == kindTwoRefProjected {
					// src.mv.Type() is trackerType while projected.
					dstKind = kindTracker
				}
				slots[dstIdx] = slot{mv: dst, kind: dstKind}

			case 9: // Take via Type.Take + Disown
				src := slots[idx]
				if src.mv == nil || !src.mv.Initialized() || src.kind == kindTwoRefProjected {
					continue
				}
				destroySlot(dstIdx)
				dst, err := swiftruntime.NewManagedValue(src.mv.Type())
				if err != nil {
					t.Fatalf("NewManagedValue(take): %v", err)
				}
				if err := src.mv.Type().Take(dst.Pointer(), src.mv.Pointer()); err != nil {
					dst.Discard()
					t.Fatalf("Type.Take: %v", err)
				}
				runtime.KeepAlive(src.mv)
				dst.SetInitialized()
				src.mv.Discard()
				// Duplicate Disown must be a safe no-op.
				src.mv.Discard()
				slots[idx] = slot{}
				slots[dstIdx] = slot{mv: dst, kind: src.kind}

			case 10: // ProjectEnumData
				s := &slots[idx]
				switch s.kind {
				case kindTwoRefPayload:
					if err := s.mv.ProjectEnumData(trackerType); err != nil {
						t.Fatalf("ProjectEnumData(TwoRef): %v", err)
					}
					s.kind = kindTwoRefProjected
					// Duplicate ProjectEnumData must fail.
					if err := s.mv.ProjectEnumData(trackerType); err == nil {
						t.Fatal("duplicate ProjectEnumData succeeded")
					}
					// EnumTag while projected must fail.
					if _, err := s.mv.EnumTag(); err == nil {
						t.Fatal("EnumTag while projected succeeded")
					}
				default:
					// Invalid/non-enum/uninit/projected/oversized calls must fail cleanly.
					if s.mv != nil && (s.kind == kindInt || s.kind == kindOwned || s.kind == kindUninitOwned || s.kind == kindTwoRefProjected) {
						if err := s.mv.ProjectEnumData(trackerType); err == nil {
							t.Fatalf("ProjectEnumData unexpectedly succeeded on kind %d", s.kind)
						}
					}
				}

			case 11: // InjectEnumTag
				s := &slots[idx]
				switch s.kind {
				case kindTwoRefProjected:
					tag := tagTwoLeft
					if step&1 != 0 {
						tag = tagTwoRight
					}
					if err := s.mv.InjectEnumTag(tag); err != nil {
						t.Fatalf("InjectEnumTag(projected TwoRef): %v", err)
					}
					s.kind = kindTwoRefPayload
					gotTag, err := s.mv.EnumTag()
					if err != nil || gotTag != tag {
						t.Fatalf("EnumTag after InjectEnumTag = (%d, %v), want %d", gotTag, err, tag)
					}
				case kindUninitDir:
					tag := tagDirNorth
					if step&1 != 0 {
						tag = tagDirWest
					}
					if err := s.mv.InjectEnumTag(tag); err != nil {
						t.Fatalf("InjectEnumTag(uninit Direction): %v", err)
					}
					s.kind = kindDirection
				case kindUninitTwoRef:
					if err := s.mv.InjectEnumTag(tagTwoEmpty); err != nil {
						t.Fatalf("InjectEnumTag(uninit TwoRef empty): %v", err)
					}
					s.kind = kindTwoRefEmpty
				default:
					if s.mv != nil && s.mv.Initialized() && s.kind != kindTwoRefProjected {
						if err := s.mv.InjectEnumTag(0); err == nil {
							t.Fatalf("InjectEnumTag succeeded on already-initialized kind %d", s.kind)
						}
					}
				}

			case 12: // CopyEnumPayload / TakeEnumPayload
				s := &slots[idx]
				if s.kind == kindTwoRefPayload {
					if step&1 == 0 {
						cp, err := s.mv.CopyEnumPayload(trackerType)
						if err != nil {
							t.Fatalf("CopyEnumPayload(TwoRef): %v", err)
						}
						destroySlot(dstIdx)
						slots[dstIdx] = slot{mv: cp, kind: kindTracker}
					} else {
						tk, err := s.mv.TakeEnumPayload(trackerType)
						if err != nil {
							t.Fatalf("TakeEnumPayload(TwoRef): %v", err)
						}
						// Source is consumed; Destroy must be a no-op.
						if err := s.mv.Destroy(); err != nil {
							t.Fatalf("Destroy after TakeEnumPayload: %v", err)
						}
						slots[idx] = slot{}
						destroySlot(dstIdx)
						slots[dstIdx] = slot{mv: tk, kind: kindTracker}
					}
				} else if s.kind == kindLoadStateLoaded {
					cp, err := s.mv.CopyEnumPayload(strType)
					if err != nil {
						t.Fatalf("CopyEnumPayload(LoadState): %v", err)
					}
					destroySlot(dstIdx)
					slots[dstIdx] = slot{mv: cp, kind: kindString}
				} else if s.mv != nil && (s.kind == kindInt || s.kind == kindTwoRefProjected || s.kind == kindUninitOwned) {
					if _, err := s.mv.CopyEnumPayload(intType); err == nil {
						t.Fatalf("CopyEnumPayload succeeded on kind %d", s.kind)
					}
					if _, err := s.mv.TakeEnumPayload(intType); err == nil {
						t.Fatalf("TakeEnumPayload succeeded on kind %d", s.kind)
					}
				}

			case 13: // NewOptionalNone / NewOptionalSome / NewOptionalSomeTake
				s := &slots[idx]
				if s.kind == kindOwned {
					if step&1 == 0 {
						opt, err := rt.NewOptionalSome(s.mv)
						if err != nil {
							t.Fatalf("NewOptionalSome(owned): %v", err)
						}
						destroySlot(dstIdx)
						slots[dstIdx] = slot{mv: opt, kind: kindOptOwnedSome}
					} else {
						opt, err := rt.NewOptionalSomeTake(s.mv)
						if err != nil {
							t.Fatalf("NewOptionalSomeTake(owned): %v", err)
						}
						slots[idx] = slot{}
						destroySlot(dstIdx)
						slots[dstIdx] = slot{mv: opt, kind: kindOptOwnedSome}
					}
				} else if s.kind == kindInt {
					opt, err := rt.NewOptionalSome(s.mv)
					if err != nil {
						t.Fatalf("NewOptionalSome(int): %v", err)
					}
					destroySlot(dstIdx)
					slots[dstIdx] = slot{mv: opt, kind: kindOptIntSome}
				} else {
					destroySlot(dstIdx)
					var opt *swiftruntime.ManagedValue
					var err error
					if step&1 == 0 {
						opt, err = rt.NewOptionalNone(ownedType)
						if err != nil {
							t.Fatalf("NewOptionalNone(owned): %v", err)
						}
						slots[dstIdx] = slot{mv: opt, kind: kindOptOwnedNone}
					} else {
						opt, err = rt.NewOptionalNone(intType)
						if err != nil {
							t.Fatalf("NewOptionalNone(int): %v", err)
						}
						slots[dstIdx] = slot{mv: opt, kind: kindOptIntNone}
					}
				}

			case 14: // OptionalIsSome / OptionalCopy / OptionalTake
				s := &slots[idx]
				switch s.kind {
				case kindOptOwnedSome, kindOptOwnedNone:
					wantSome := s.kind == kindOptOwnedSome
					gotSome, err := s.mv.OptionalIsSome(ownedType)
					if err != nil || gotSome != wantSome {
						t.Fatalf("OptionalIsSome(owned) = (%v, %v), want (%v, nil)", gotSome, err, wantSome)
					}
					// Wrong element type must fail cleanly.
					if _, err := s.mv.OptionalIsSome(intType); err == nil {
						t.Fatal("OptionalIsSome with wrong elem type succeeded")
					}
					if step&1 == 0 {
						cp, ok, err := s.mv.OptionalCopy(ownedType)
						if err != nil || ok != wantSome {
							t.Fatalf("OptionalCopy(owned) = (%v, %v, %v), want ok=%v", cp, ok, err, wantSome)
						}
						if ok {
							destroySlot(dstIdx)
							slots[dstIdx] = slot{mv: cp, kind: kindOwned}
						}
					} else {
						tk, ok, err := s.mv.OptionalTake(ownedType)
						if err != nil || ok != wantSome {
							t.Fatalf("OptionalTake(owned) = (%v, %v, %v), want ok=%v", tk, ok, err, wantSome)
						}
						// Source is consumed in both some and none cases.
						if err := s.mv.Destroy(); err != nil {
							t.Fatalf("Destroy after OptionalTake: %v", err)
						}
						slots[idx] = slot{}
						if ok {
							destroySlot(dstIdx)
							slots[dstIdx] = slot{mv: tk, kind: kindOwned}
						}
					}
				case kindOptIntSome, kindOptIntNone:
					wantSome := s.kind == kindOptIntSome
					gotSome, err := s.mv.OptionalIsSome(intType)
					if err != nil || gotSome != wantSome {
						t.Fatalf("OptionalIsSome(int) = (%v, %v), want (%v, nil)", gotSome, err, wantSome)
					}
					tk, ok, err := s.mv.OptionalTake(intType)
					if err != nil || ok != wantSome {
						t.Fatalf("OptionalTake(int) = (%v, %v, %v), want ok=%v", tk, ok, err, wantSome)
					}
					slots[idx] = slot{}
					if ok {
						destroySlot(dstIdx)
						slots[dstIdx] = slot{mv: tk, kind: kindInt}
					}
				default:
					if s.mv != nil {
						if _, err := s.mv.OptionalIsSome(ownedType); err == nil {
							t.Fatalf("OptionalIsSome succeeded on non-optional kind %d", s.kind)
						}
					}
				}

			case 15: // TakeClassReference or Disown on Tracker
				s := &slots[idx]
				if s.kind == kindTracker {
					if step&1 == 0 {
						obj, err := s.mv.TakeClassReference()
						if err != nil || obj == 0 {
							t.Fatalf("TakeClassReference(Tracker) = (%#x, %v)", obj, err)
						}
						disownedTrackers = append(disownedTrackers, obj)
						slots[idx] = slot{}
					} else {
						obj := *(*uintptr)(s.mv.Pointer())
						s.mv.Discard()
						s.mv.Discard()
						disownedTrackers = append(disownedTrackers, obj)
						slots[idx] = slot{}
					}
				} else if s.mv != nil && s.kind != kindTwoRefProjected {
					if _, err := s.mv.TakeClassReference(); err == nil {
						t.Fatalf("TakeClassReference succeeded on non-class kind %d", s.kind)
					}
				}

			case 16: // Discard on uninitialized or already-closed slot
				s := &slots[idx]
				switch s.kind {
				case kindUninitOwned, kindUninitTwoRef, kindUninitDir:
					s.mv.Discard()
					// Duplicate Discard and Destroy must be safe no-ops.
					s.mv.Discard()
					if err := s.mv.Destroy(); err != nil {
						t.Fatalf("Destroy after Discard: %v", err)
					}
					slots[idx] = slot{}
				case kindEmpty:
					var nilMV *swiftruntime.ManagedValue
					nilMV.Discard()
					nilMV.Discard()
					nilMV.SetInitialized()
					if err := nilMV.Destroy(); err != nil {
						t.Fatalf("nil Destroy: %v", err)
					}
					if nilMV.Pointer() != nil || nilMV.Initialized() || nilMV.Type().Valid() {
						t.Fatal("nil ManagedValue getters returned non-zero")
					}
				}

			case 17: // Destroy slot + duplicate Destroy + post-destroy guard checks
				s := slots[idx]
				destroySlot(idx)
				if s.mv != nil {
					if _, err := s.mv.EnumTag(); err == nil {
						t.Fatal("EnumTag on destroyed ManagedValue succeeded")
					}
					if err := s.mv.ProjectEnumData(intType); err == nil {
						t.Fatal("ProjectEnumData on destroyed ManagedValue succeeded")
					}
					if err := s.mv.InjectEnumTag(0); err == nil {
						t.Fatal("InjectEnumTag on destroyed ManagedValue succeeded")
					}
					if _, err := s.mv.OptionalIsSome(intType); err == nil {
						t.Fatal("OptionalIsSome on destroyed ManagedValue succeeded")
					}
					if err := s.mv.InitializeCopy(nil); err == nil {
						t.Fatal("InitializeCopy on destroyed ManagedValue succeeded")
					}
				}

			case 18: // NewEnumPayload / NewEnumPayloadTake from Tracker
				s := &slots[idx]
				if s.kind == kindTracker {
					tag := tagTwoLeft
					if step&1 != 0 {
						tag = tagTwoRight
					}
					var ev *swiftruntime.ManagedValue
					var err error
					if step&2 == 0 {
						ev, err = swiftruntime.NewEnumPayload(twoRefType, tag, s.mv)
					} else {
						ev, err = swiftruntime.NewEnumPayloadTake(twoRefType, tag, s.mv)
						if err == nil {
							slots[idx] = slot{}
						}
					}
					if err != nil {
						t.Fatalf("NewEnumPayload: %v", err)
					}
					destroySlot(dstIdx)
					slots[dstIdx] = slot{mv: ev, kind: kindTwoRefPayload}
				}

			case 19: // Allocate uninitialized TwoRef
				destroySlot(idx)
				mv, err := swiftruntime.NewManagedValue(twoRefType)
				if err != nil {
					t.Fatalf("NewManagedValue(uninit TwoRef): %v", err)
				}
				slots[idx] = slot{mv: mv, kind: kindUninitTwoRef}

			case 20: // Closed-runtime operations must fail cleanly without panicking
				if _, err := swiftruntime.NewManagedValue(closedInt); err == nil {
					t.Fatal("NewManagedValue on closed runtime succeeded")
				}
				if _, err := closedRT.NewOptionalNone(closedInt); err == nil {
					t.Fatal("NewOptionalNone on closed runtime succeeded")
				}
				if _, err := closedRT.OptionalType(closedInt); err == nil {
					t.Fatal("OptionalType on closed runtime succeeded")
				}
				if _, err := closedPreAlloc.OptionalIsSome(closedInt); err == nil {
					t.Fatal("OptionalIsSome on closed runtime succeeded")
				}
				if _, err := closedPreAlloc.EnumTag(); err == nil {
					t.Fatal("EnumTag on closed runtime succeeded")
				}
				if err := closedPreAlloc.ProjectEnumData(closedInt); err == nil {
					t.Fatal("ProjectEnumData on closed runtime succeeded")
				}
				if err := closedPreAlloc.InjectEnumTag(0); err == nil {
					t.Fatal("InjectEnumTag on closed runtime succeeded")
				}
				if _, err := closedPreAlloc.TakeClassReference(); err == nil {
					t.Fatal("TakeClassReference on closed runtime succeeded")
				}
				if err := closedPreAlloc.InitializeCopy(closedPreAlloc.Pointer()); err == nil {
					t.Fatal("InitializeCopy on closed runtime succeeded")
				}
				if _, err := closedPreAlloc.SinglePayloadTag(closedInt, 1); err == nil {
					t.Fatal("SinglePayloadTag on closed runtime succeeded")
				}
				if err := closedPreAlloc.StoreSinglePayloadTag(closedInt, 1, 1); err == nil {
					t.Fatal("StoreSinglePayloadTag on closed runtime succeeded")
				}

			case 21: // SinglePayloadTag / StoreSinglePayloadTag on OptInt
				if step&1 == 0 {
					destroySlot(idx)
					mv, err := swiftruntime.NewManagedValue(optIntType)
					if err != nil {
						t.Fatalf("NewManagedValue(optInt): %v", err)
					}
					if err := mv.StoreSinglePayloadTag(intType, 1, 1); err != nil {
						mv.Discard()
						t.Fatalf("StoreSinglePayloadTag(none): %v", err)
					}
					tag, err := mv.SinglePayloadTag(intType, 1)
					if err != nil || tag != 1 {
						mv.Discard()
						t.Fatalf("SinglePayloadTag = (%d, %v), want 1", tag, err)
					}
					slots[idx] = slot{mv: mv, kind: kindOptIntNone}
				} else if slots[idx].kind == kindOptOwnedSome || slots[idx].kind == kindOptOwnedNone {
					tag, err := slots[idx].mv.SinglePayloadTag(ownedType, 1)
					if err != nil {
						t.Fatalf("SinglePayloadTag(optOwned): %v", err)
					}
					wantTag := uint32(0)
					if slots[idx].kind == kindOptOwnedNone {
						wantTag = 1
					}
					if tag != wantTag {
						t.Fatalf("SinglePayloadTag(optOwned) = %d, want %d", tag, wantTag)
					}
				}

			default: // Exercise zero/nil guards on Type and ManagedValue
				var zeroT swiftruntime.Type
				if err := zeroT.Copy(nil, nil); err == nil {
					t.Fatal("zero Type.Copy succeeded")
				}
				if err := zeroT.Take(nil, nil); err == nil {
					t.Fatal("zero Type.Take succeeded")
				}
				if err := zeroT.Destroy(nil); err == nil {
					t.Fatal("zero Type.Destroy succeeded")
				}
				if err := intType.Copy(nil, nil); err == nil {
					t.Fatal("Type.Copy(nil, nil) succeeded")
				}
				if err := intType.Take(nil, nil); err == nil {
					t.Fatal("Type.Take(nil, nil) succeeded")
				}
				if err := intType.Destroy(nil); err == nil {
					t.Fatal("Type.Destroy(nil) succeeded")
				}
				_ = optOwnedType.OptionalPayload()
			}
		}

		// Explicit drain before asserting exact Tracker destroy balance.
		for i := range slots {
			destroySlot(i)
		}
		for _, obj := range disownedTrackers {
			rt.Release(obj)
		}
		disownedTrackers = nil

		if got := vwtDestroyCount(t, hnd); got != before+createdTrackers {
			t.Fatalf("Tracker destroy count = %d, want %d (created %d; leak or double-destroy)",
				got, before+createdTrackers, createdTrackers)
		}
	})
}

func TestManagedValueStateMachineBalance(t *testing.T) {
	rt, hnd := loadVWTFixture(t)
	if rt == nil {
		return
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
	initOwned := vwtSym(t, hnd, "$s8vwtenums18initResilientOwnedyySi_SiSpyAA0cD0VGtF")
	initTwoRef := vwtSym(t, hnd, "$s8vwtenums10initTwoRefyySi_SiSpyAA0cD0OGtF")
	tagLeft := vwtEnumTag(t, hnd, "$s8vwtenums6TwoRefO4leftyAcA7TrackerCcACmFWC")

	fixturebuild.Balance(t, 400,
		func(n int) {
			before := vwtDestroyCount(t, hnd)
			for i := 0; i < n; i++ {
				// Optional copy/take cycle.
				mv, err := swiftruntime.NewManagedValue(ownedType)
				if err != nil {
					t.Fatal(err)
				}
				vwtCall(t, initOwned, uintptr(i), uintptr(i), uintptr(mv.Pointer()))
				mv.SetInitialized()
				opt, err := rt.NewOptionalSomeTake(mv)
				if err != nil {
					t.Fatal(err)
				}
				cp, ok, err := opt.OptionalCopy(ownedType)
				if err != nil || !ok {
					t.Fatalf("OptionalCopy = (%v, %v)", ok, err)
				}
				_ = cp.Destroy()
				tk, ok, err := opt.OptionalTake(ownedType)
				if err != nil || !ok {
					t.Fatalf("OptionalTake = (%v, %v)", ok, err)
				}
				_ = tk.Destroy()
				_ = opt.Destroy()

				// Enum project -> inject -> destroy cycle.
				ev, err := swiftruntime.NewManagedValue(twoRefType)
				if err != nil {
					t.Fatal(err)
				}
				vwtCall(t, initTwoRef, 1, uintptr(i), uintptr(ev.Pointer()))
				ev.SetInitialized()
				if err := ev.ProjectEnumData(trackerType); err != nil {
					t.Fatal(err)
				}
				if err := ev.InjectEnumTag(tagLeft); err != nil {
					t.Fatal(err)
				}
				if err := ev.Destroy(); err != nil {
					t.Fatal(err)
				}
				_ = ev.Destroy()
			}
			if got := vwtDestroyCount(t, hnd); got != before+2*n {
				t.Fatalf("balanced loop destroyCount = %d, want %d", got, before+2*n)
			}
		},
		func(n int) {
			for i := 0; i < n; i++ {
				mv, err := swiftruntime.NewManagedValue(ownedType)
				if err != nil {
					t.Fatal(err)
				}
				vwtCall(t, initOwned, uintptr(i), uintptr(i), uintptr(mv.Pointer()))
				mv.SetInitialized()
				// Deliberately disown without destroying to form a leaking control.
				mv.Discard()
			}
		},
	)
}

func FuzzInstantiateGenericAndError(f *testing.F) {
	rt, hnd := loadVWTFixture(f)
	if rt == nil {
		return
	}

	closedRT, err := swiftruntime.Open()
	if err != nil {
		f.Fatal(err)
	}
	closedRT.Close()

	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		f.Fatal(err)
	}
	boolType, err := rt.TypeByMangledName("Sb")
	if err != nil {
		f.Fatal(err)
	}
	strType, err := rt.TypeByMangledName("SS")
	if err != nil {
		f.Fatal(err)
	}
	scoredType, err := rt.InstantiateGeneric(vwtSym(f, hnd, "$s8vwtenums10ScoredItemVMa"))
	if err != nil {
		f.Fatal(err)
	}
	scoreable, err := rt.ProtocolBySymbol("$s8vwtenums9ScoreableMp")
	if err != nil {
		f.Fatal(err)
	}
	scoredWT, err := scoredType.WitnessTable(scoreable)
	if err != nil {
		f.Fatal(err)
	}

	acc0 := vwtSym(f, hnd, "$s8vwtenums13ResilientPairVMa")
	acc1 := vwtSym(f, hnd, "$s8vwtenums3BoxVMa")
	acc2 := vwtSym(f, hnd, "$s8vwtenums11GenericPairVMa")
	acc4Quad := vwtSym(f, hnd, "$s8vwtenums11GenericQuadVMa")
	acc4Constrained := vwtSym(f, hnd, "$s8vwtenums15ConstrainedPairVMa")
	typePool := []uintptr{intType.Pointer(), boolType.Pointer(), strType.Pointer(), scoredType.Pointer()}

	f.Add(uint8(0), uint8(0), uint64(0), "Mod.MyError", "com.example", int64(42), "something failed")
	f.Add(uint8(1), uint8(1), uint64(0x12345), "", "NSCocoaErrorDomain", int64(260), "file not found")
	f.Add(uint8(2), uint8(2), uint64(0xffffffff), "Mod.Err", "", int64(-1), "")
	f.Add(uint8(3), uint8(3), uint64(0x100000001), "", "", int64(0), "")
	f.Add(uint8(4), uint8(4), uint64(0xdeadbeef), "A", "B", int64(1<<62), strings.Repeat("x", 1024))
	f.Add(uint8(5), uint8(6), uint64(1), "", "", int64(0), "desc only")

	f.Fuzz(func(t *testing.T, mode uint8, argSel uint8, rawPtr uint64, typeName, domain string, code int64, desc string) {
		if len(typeName) > 512 {
			typeName = typeName[:512]
		}
		if len(domain) > 512 {
			domain = domain[:512]
		}
		if len(desc) > 512 {
			desc = desc[:512]
		}

		// 1. InstantiateGeneric boundaries: 0, 1, 2, 3, 4, 5+, nil accessor, nil arg, nil/closed runtime.
		t0 := typePool[int(argSel)%len(typePool)]
		t1 := typePool[int(argSel>>2)%len(typePool)]
		t2 := typePool[int(argSel>>4)%len(typePool)]
		t3 := typePool[int(argSel>>6)%len(typePool)]

		switch mode % 9 {
		case 0: // 0 args
			typ, err := rt.InstantiateGeneric(acc0)
			if err != nil || !typ.Valid() {
				t.Fatalf("InstantiateGeneric(0 args) = (%v, %v)", typ, err)
			}
		case 1: // 1 arg
			typ, err := rt.InstantiateGeneric(acc1, t0)
			if err != nil || !typ.Valid() {
				t.Fatalf("InstantiateGeneric(1 arg) = (%v, %v)", typ, err)
			}
		case 2: // 2 args
			typ, err := rt.InstantiateGeneric(acc2, t0, t1)
			if err != nil || !typ.Valid() {
				t.Fatalf("InstantiateGeneric(2 args) = (%v, %v)", typ, err)
			}
		case 3: // 3 args boundary: nil argument rejected at every position 0..2
			pos := int(argSel) % 3
			args := []uintptr{t0, t1, t2}
			args[pos] = 0
			if _, err := rt.InstantiateGeneric(acc2, args...); err == nil {
				t.Fatalf("InstantiateGeneric(3 args with nil at %d) succeeded", pos)
			}
		case 4: // 4 args (indirect buffer ABI) - GenericQuad
			typ, err := rt.InstantiateGeneric(acc4Quad, t0, t1, t2, t3)
			if err != nil || !typ.Valid() {
				t.Fatalf("InstantiateGeneric(4 args quad) = (%v, %v)", typ, err)
			}
		case 5: // 4 args (indirect buffer ABI) - ConstrainedPair with witness tables
			typ, err := rt.InstantiateGeneric(acc4Constrained, scoredType.Pointer(), scoredType.Pointer(), scoredWT, scoredWT)
			if err != nil || !typ.Valid() {
				t.Fatalf("InstantiateGeneric(4 args constrained) = (%v, %v)", typ, err)
			}
		case 6: // 5+ args boundary with nil slot (must fail cleanly before call)
			n := 5 + int(argSel%6)
			args := make([]uintptr, n)
			for i := range args {
				args[i] = t0
			}
			args[int(argSel)%n] = 0
			if _, err := rt.InstantiateGeneric(acc4Quad, args...); err == nil {
				t.Fatalf("InstantiateGeneric(%d args with nil) succeeded", n)
			}
		case 7: // nil accessor
			if _, err := rt.InstantiateGeneric(0, t0, t1, t2, t3); err == nil {
				t.Fatal("InstantiateGeneric(nil accessor) succeeded")
			}
		case 8: // nil / closed runtime
			var nilRT *swiftruntime.Runtime
			if _, err := nilRT.InstantiateGeneric(acc0); err == nil {
				t.Fatal("nilRT.InstantiateGeneric succeeded")
			}
			if _, err := closedRT.InstantiateGeneric(acc0); err == nil {
				t.Fatal("closedRT.InstantiateGeneric succeeded")
			}
		}

		// 2. ExtractError safe pointers (0, < darwinPageZero, or unaligned non-tagged).
		// Never pass arbitrary plausible >= 4GiB aligned addresses since Swift
		// dereferences plausible error boxes.
		if rawPtr == 0 {
			if err := swiftruntime.ExtractError(0); err != nil {
				t.Fatalf("ExtractError(0) = %v, want nil", err)
			}
		} else {
			var safePtr uintptr
			if mode&1 == 0 {
				// Below darwinPageZero (0x100000000).
				safePtr = uintptr(rawPtr&0xffffffff) | 1
			} else {
				// Unaligned non-tagged address (>= 4 GiB, bit 63 clear, low bits != 0).
				safePtr = (uintptr(rawPtr) &^ (1 << 63)) | 0x100000000 | 3
			}
			err := swiftruntime.ExtractError(safePtr)
			se, ok := errors.AsType[*swiftruntime.SwiftError](err)
			if !ok || se.Ptr != safePtr {
				t.Fatalf("ExtractError(%#x) = (%v, ok=%v), want *SwiftError with Ptr=%#x", safePtr, err, ok, safePtr)
			}
			if se.Error() == "" {
				t.Fatalf("ExtractError(%#x).Error() is empty", safePtr)
			}
			if se.Unwrap() != nil {
				t.Fatalf("ExtractError(%#x).Unwrap() = %v, want nil", safePtr, se.Unwrap())
			}
		}

		// 3. SwiftError formatting and unwrapping on arbitrary fields.
		se := &swiftruntime.SwiftError{
			Ptr:         uintptr(rawPtr),
			TypeName:    typeName,
			Domain:      domain,
			Code:        int(code),
			Description: desc,
		}
		formatted := se.Error()
		if formatted == "" {
			t.Fatalf("SwiftError.Error() returned empty string for %+v", se)
		}
		if se.Unwrap() != nil {
			t.Fatalf("SwiftError.Unwrap() = %v, want nil", se.Unwrap())
		}
		var nilSE *swiftruntime.SwiftError
		if got := nilSE.Error(); got != "<nil>" {
			t.Fatalf("(*SwiftError)(nil).Error() = %q, want <nil>", got)
		}
		if nilSE.Unwrap() != nil {
			t.Fatal("(*SwiftError)(nil).Unwrap() != nil")
		}
	})
}

func TestRuntimeNilAndClosedGuards(t *testing.T) {
	var nilRT *swiftruntime.Runtime
	nilRT.Close()
	nilRT.Release(0x1000)
	nilRT.ErrorRelease(0x1000)
	if nilRT.Missing() != nil {
		t.Fatal("nil Runtime.Missing() != nil")
	}
	if err := nilRT.Load("/usr/lib/swift/libswiftCore.dylib"); err == nil {
		t.Fatal("nil Runtime.Load succeeded")
	}
	if _, err := nilRT.TypeByMangledName("Si"); err == nil {
		t.Fatal("nil Runtime.TypeByMangledName succeeded")
	}
	if _, err := nilRT.TypeBySymbol("$sSiN"); err == nil {
		t.Fatal("nil Runtime.TypeBySymbol succeeded")
	}
	if _, err := nilRT.TypeFromPointer(0x1000); err == nil {
		t.Fatal("nil Runtime.TypeFromPointer succeeded")
	}
	if _, err := nilRT.TypeForObjCClass(0x1000); err == nil {
		t.Fatal("nil Runtime.TypeForObjCClass succeeded")
	}
	if _, err := nilRT.ProtocolBySymbol("$sSHMp"); err == nil {
		t.Fatal("nil Runtime.ProtocolBySymbol succeeded")
	}
	if _, err := nilRT.Symbol("$sSiN"); err == nil {
		t.Fatal("nil Runtime.Symbol succeeded")
	}
	if _, err := nilRT.InstantiateGeneric(0x1000); err == nil {
		t.Fatal("nil Runtime.InstantiateGeneric succeeded")
	}
	if _, err := nilRT.OpaqueType(0x1000, nil, 0); err == nil {
		t.Fatal("nil Runtime.OpaqueType succeeded")
	}
	if _, err := nilRT.Demangle("$sSiN"); err == nil {
		t.Fatal("nil Runtime.Demangle succeeded")
	}
	if _, err := nilRT.Retain(0x1000); err == nil {
		t.Fatal("nil Runtime.Retain succeeded")
	}
	if _, err := nilRT.RetainCount(0x1000); err == nil {
		t.Fatal("nil Runtime.RetainCount succeeded")
	}
	if _, err := nilRT.ObjectType(0x1000); err == nil {
		t.Fatal("nil Runtime.ObjectType succeeded")
	}

	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Symbol("$sSiN\x00extra"); err == nil {
		t.Fatal("Symbol with embedded NUL succeeded")
	}
	rt.Close()
	if err := rt.Load("/usr/lib/swift/libswiftCore.dylib"); err == nil {
		t.Fatal("closed Runtime.Load succeeded")
	}
	if _, err := rt.Demangle("$sSiN"); err == nil {
		t.Fatal("closed Runtime.Demangle succeeded")
	}
	if _, err := rt.Retain(0x1000); err == nil {
		t.Fatal("closed Runtime.Retain succeeded")
	}
	if _, err := rt.RetainCount(0x1000); err == nil {
		t.Fatal("closed Runtime.RetainCount succeeded")
	}
	if _, err := rt.ObjectType(0x1000); err == nil {
		t.Fatal("closed Runtime.ObjectType succeeded")
	}

	var nilConc *swiftruntime.Concurrency
	if nilConc.TaskCreate() != 0 || nilConc.TaskEnqueueGlobal() != 0 ||
		nilConc.TaskAlloc() != 0 || nilConc.TaskDealloc() != 0 ||
		nilConc.TaskCancel() != 0 || nilConc.TaskGetCurrent() != 0 {
		t.Fatal("nil Concurrency returned non-zero symbol")
	}

	// Ensure real Swift error extraction stays balanced across throwing calls.
	fn := fixtureSymbol(t, "$s12swiftfixture20swifterrorxLocalizedyS2iKF")
	var args [7]uintptr
	args[0] = 7
	_, _, _, errBox, err := swiftcall.Call(fn, 0, &args, 1)
	if err != nil || errBox == 0 {
		t.Fatalf("throw fixture failed: err=%v errBox=%#x", err, errBox)
	}
	extracted := swiftruntime.ExtractError(errBox)
	errorRelease(t, errBox)
	se, ok := errors.AsType[*swiftruntime.SwiftError](extracted)
	if !ok || se.Description == "" {
		t.Fatalf("ExtractError = %v, want populated *SwiftError", extracted)
	}
	_ = unsafe.Pointer(nil)
}
