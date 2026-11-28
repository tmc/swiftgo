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
	tupleFixtureOnce sync.Once
	tupleFixtureLib  string
	tupleFixtureHnd  uintptr
	tupleFixtureErr  error
)

func loadTupleFixture(t testing.TB) (*swiftruntime.Runtime, uintptr) {
	t.Helper()
	tupleFixtureOnce.Do(func() {
		dir, err := fixturebuild.BuildAs("tupletypes", filepath.Join("testdata", "tupletypes.swift"))
		if err != nil {
			tupleFixtureErr = err
			return
		}
		tupleFixtureLib = filepath.Join(dir, "libtupletypes.dylib")
		tupleFixtureHnd, tupleFixtureErr = dl.Dlopen(tupleFixtureLib, dl.RTLD_NOW|dl.RTLD_LOCAL)
	})
	if tupleFixtureErr != nil {
		fixturebuild.SkipOrFail(t, "tupletypes fixture: %v", tupleFixtureErr)
		return nil, 0
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	if err := rt.Load(tupleFixtureLib); err != nil {
		t.Fatalf("rt.Load(%s): %v", tupleFixtureLib, err)
	}
	return rt, tupleFixtureHnd
}

func tupleSym(t testing.TB, hnd uintptr, name string) uintptr {
	t.Helper()
	addr, err := dl.Dlsym(hnd, name)
	if err != nil {
		t.Fatalf("Dlsym(%s): %v", name, err)
	}
	return addr
}

func tupleCall(t testing.TB, fn uintptr, a ...uintptr) (uintptr, uintptr, uintptr, uintptr) {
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
	return r1, r2, r3, swiftErr
}

func tupleDestroyCount(t testing.TB, hnd uintptr) int {
	t.Helper()
	r1, _, _, _ := tupleCall(t, tupleSym(t, hnd, "$s10tupletypes17tupleDestroyCountSiyF"))
	return int(r1)
}

func TestTupleTypeAndOffsets(t *testing.T) {
	rt, hnd := loadTupleFixture(t)
	if rt == nil {
		return
	}

	int8Type, err := rt.TypeByMangledName("s4Int8V")
	if err != nil {
		t.Fatal(err)
	}
	int32Type, err := rt.TypeByMangledName("s5Int32V")
	if err != nil {
		t.Fatal(err)
	}
	int64Type, err := rt.TypeByMangledName("Si")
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
	voidType, err := rt.TypeByMangledName("yt")
	if err != nil {
		t.Fatal(err)
	}
	trackerType, err := rt.InstantiateGeneric(tupleSym(t, hnd, "$s10tupletypes12TupleTrackerCMa"))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("EmptyTupleVoid", func(t *testing.T) {
		tup, err := rt.TupleType()
		if err != nil {
			t.Fatalf("TupleType(): %v", err)
		}
		if tup.Pointer() != voidType.Pointer() {
			t.Fatalf("TupleType() = %#x, want canonical Void %#x", tup.Pointer(), voidType.Pointer())
		}
		if tup.Kind() != swiftruntime.KindTuple {
			t.Fatalf("Kind = %v, want tuple", tup.Kind())
		}
		offs, err := tup.TupleElementOffsets()
		if err != nil {
			t.Fatalf("TupleElementOffsets(): %v", err)
		}
		if len(offs) != 0 {
			t.Fatalf("TupleElementOffsets() = %v, want empty", offs)
		}
	})

	t.Run("ZeroSizeElements", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			elems []swiftruntime.Type
			want  []uintptr
		}{
			{"(Int, ())", []swiftruntime.Type{int64Type, voidType}, []uintptr{0, 8}},
			{"((), Int)", []swiftruntime.Type{voidType, int64Type}, []uintptr{0, 0}},
			{"((), ())", []swiftruntime.Type{voidType, voidType}, []uintptr{0, 0}},
		} {
			tup, err := rt.TupleType(tc.elems...)
			if err != nil {
				t.Fatalf("%s: TupleType: %v", tc.name, err)
			}
			offs, err := tup.TupleElementOffsets()
			if err != nil {
				t.Fatalf("%s: TupleElementOffsets: %v", tc.name, err)
			}
			if len(offs) != len(tc.want) || offs[0] != tc.want[0] || offs[1] != tc.want[1] {
				t.Fatalf("%s: offsets = %v, want %v", tc.name, offs, tc.want)
			}
		}
	})

	t.Run("CanonicalPointersMatchMangledNames", func(t *testing.T) {
		cases := []struct {
			name    string
			mangled string
			elems   []swiftruntime.Type
		}{
			{"2-elem", "s4Int8V_Sit", []swiftruntime.Type{int8Type, int64Type}},
			{"3-elem", "Sb_s5Int32V10tupletypes12TupleTrackerCt", []swiftruntime.Type{boolType, int32Type, trackerType}},
			{"4-elem", "s4Int8V_SiSbs5Int32Vt", []swiftruntime.Type{int8Type, int64Type, boolType, int32Type}},
			{"5-elem", "s4Int8V_SiSbs5Int32VSSt", []swiftruntime.Type{int8Type, int64Type, boolType, int32Type, strType}},
		}
		for _, tc := range cases {
			tup, err := rt.TupleType(tc.elems...)
			if err != nil {
				t.Fatalf("%s: TupleType: %v", tc.name, err)
			}
			byName, err := rt.TypeByMangledName(tc.mangled)
			if err != nil {
				t.Fatalf("%s: TypeByMangledName(%s): %v", tc.name, tc.mangled, err)
			}
			if tup.Pointer() != byName.Pointer() {
				t.Fatalf("%s: TupleType = %#x, want canonical %#x", tc.name, tup.Pointer(), byName.Pointer())
			}
		}
	})

	t.Run("Tuple5MatchesSwiftMemoryLayoutAndOffsetsOracle", func(t *testing.T) {
		tup5, err := rt.TupleType(int8Type, int64Type, boolType, int32Type, strType)
		if err != nil {
			t.Fatal(err)
		}
		layout := tup5.Layout()
		wantSize, wantStride, wantAlign, _ := tupleCall(t, tupleSym(t, hnd, "$s10tupletypes18tuple5LayoutOracleSi_S2ityF"))
		if layout.Size != wantSize || layout.Stride != wantStride || layout.Alignment != wantAlign {
			t.Fatalf("tuple5 Layout = (size=%d stride=%d align=%d), Swift oracle = (%d %d %d)",
				layout.Size, layout.Stride, layout.Alignment, wantSize, wantStride, wantAlign)
		}

		offs, err := tup5.TupleElementOffsets()
		if err != nil {
			t.Fatalf("TupleElementOffsets: %v", err)
		}
		var oracleOffs [5]int64
		var pin runtime.Pinner
		pin.Pin(&oracleOffs[0])
		defer pin.Unpin()
		tupleCall(t, tupleSym(t, hnd, "$s10tupletypes19tuple5OffsetsOracleyySpySiGF"), uintptr(unsafe.Pointer(&oracleOffs[0])))
		runtime.KeepAlive(&oracleOffs)

		if len(offs) != 5 {
			t.Fatalf("len(offs) = %d, want 5", len(offs))
		}
		for i := range offs {
			if offs[i] != uintptr(oracleOffs[i]) {
				t.Fatalf("tuple5 offset[%d] = %d, Swift oracle = %d (all=%v)", i, offs[i], oracleOffs[i], offs)
			}
		}
	})

	t.Run("PackUnpackRoundTrip2_3_4_5", func(t *testing.T) {
		// 2-element: (Int8, Int64)
		tup2, err := rt.TupleType(int8Type, int64Type)
		if err != nil {
			t.Fatal(err)
		}
		offs2, err := tup2.TupleElementOffsets()
		if err != nil {
			t.Fatal(err)
		}
		mv2, err := swiftruntime.NewManagedValue(tup2)
		if err != nil {
			t.Fatal(err)
		}
		*(*int8)(unsafe.Add(mv2.Pointer(), offs2[0])) = -42
		*(*int64)(unsafe.Add(mv2.Pointer(), offs2[1])) = 123456789
		mv2.SetInitialized()
		a2, b2, _, _ := tupleCall(t, tupleSym(t, hnd, "$s10tupletypes10readTuple2ySi_SitSPys4Int8V_s5Int64VtGF"), uintptr(mv2.Pointer()))
		runtime.KeepAlive(mv2)
		if int64(a2) != -42 || int64(b2) != 123456789 {
			t.Fatalf("readTuple2 = (%d, %d), want (-42, 123456789)", int64(a2), int64(b2))
		}
		if err := mv2.Destroy(); err != nil {
			t.Fatal(err)
		}

		// 3-element with tracked class reference: (Bool, Int32, TupleTracker)
		before := tupleDestroyCount(t, hnd)
		tup3, err := rt.TupleType(boolType, int32Type, trackerType)
		if err != nil {
			t.Fatal(err)
		}
		offs3, err := tup3.TupleElementOffsets()
		if err != nil {
			t.Fatal(err)
		}
		mv3, err := swiftruntime.NewManagedValue(tup3)
		if err != nil {
			t.Fatal(err)
		}
		trObj, _, _, _ := tupleCall(t, tupleSym(t, hnd, "$s10tupletypes16makeTupleTrackeryAA0cD0CSiF"), 909)
		*(*bool)(unsafe.Add(mv3.Pointer(), offs3[0])) = true
		*(*int32)(unsafe.Add(mv3.Pointer(), offs3[1])) = -77
		*(*uintptr)(unsafe.Add(mv3.Pointer(), offs3[2])) = trObj
		mv3.SetInitialized()

		f3, m3, id3, _ := tupleCall(t, tupleSym(t, hnd, "$s10tupletypes10readTuple3ySi_S2itSPySb_s5Int32VAA12TupleTrackerCtGF"), uintptr(mv3.Pointer()))
		runtime.KeepAlive(mv3)
		if f3 != 1 || int64(m3) != -77 || id3 != 909 {
			t.Fatalf("readTuple3 = (%d, %d, %d), want (1, -77, 909)", f3, int64(m3), id3)
		}
		if err := mv3.Destroy(); err != nil {
			t.Fatal(err)
		}
		if got := tupleDestroyCount(t, hnd); got != before+1 {
			t.Fatalf("tupleDestroyCount after 3-elem destroy = %d, want %d", got, before+1)
		}

		// 4-element: Swift writes -> Go unpacks via TupleElementOffsets.
		tup4, err := rt.TupleType(int8Type, int64Type, boolType, int32Type)
		if err != nil {
			t.Fatal(err)
		}
		offs4, err := tup4.TupleElementOffsets()
		if err != nil {
			t.Fatal(err)
		}
		mv4, err := swiftruntime.NewManagedValue(tup4)
		if err != nil {
			t.Fatal(err)
		}
		tupleCall(t, tupleSym(t, hnd, "$s10tupletypes10initTuple4yys4Int8V_s5Int64VSbs5Int32VSpyAD_AFSbAHtGtF"),
			uintptr(byte(17)), 999999, 1, uintptr(uint32(321)), uintptr(mv4.Pointer()))
		mv4.SetInitialized()
		if *(*int8)(unsafe.Add(mv4.Pointer(), offs4[0])) != 17 ||
			*(*int64)(unsafe.Add(mv4.Pointer(), offs4[1])) != 999999 ||
			!*(*bool)(unsafe.Add(mv4.Pointer(), offs4[2])) ||
			*(*int32)(unsafe.Add(mv4.Pointer(), offs4[3])) != 321 {
			t.Fatalf("unpacked tuple4 mismatch at offsets %v", offs4)
		}
		if err := mv4.Destroy(); err != nil {
			t.Fatal(err)
		}

		// 5-element mixed-alignment with heap String: Go packs via VWT Copy -> Swift reads -> Go unpacks via VWT Copy.
		tup5, err := rt.TupleType(int8Type, int64Type, boolType, int32Type, strType)
		if err != nil {
			t.Fatal(err)
		}
		offs5, err := tup5.TupleElementOffsets()
		if err != nil {
			t.Fatal(err)
		}
		srcStr, err := swiftruntime.NewManagedValue(strType)
		if err != nil {
			t.Fatal(err)
		}
		tupleCall(t, tupleSym(t, hnd, "$s10tupletypes15initTupleStringyySi_SpySSGtF"), 55, uintptr(srcStr.Pointer()))
		srcStr.SetInitialized()

		mv5, err := swiftruntime.NewManagedValue(tup5)
		if err != nil {
			_ = srcStr.Destroy()
			t.Fatal(err)
		}
		*(*int8)(unsafe.Add(mv5.Pointer(), offs5[0])) = 12
		*(*int64)(unsafe.Add(mv5.Pointer(), offs5[1])) = 340
		*(*bool)(unsafe.Add(mv5.Pointer(), offs5[2])) = true
		*(*int32)(unsafe.Add(mv5.Pointer(), offs5[3])) = 56
		if err := strType.Copy(unsafe.Add(mv5.Pointer(), offs5[4]), srcStr.Pointer()); err != nil {
			_ = srcStr.Destroy()
			mv5.Discard()
			t.Fatal(err)
		}
		runtime.KeepAlive(srcStr)
		mv5.SetInitialized()
		_ = srcStr.Destroy()

		sum5, strLen5, gotA5, _ := tupleCall(t, tupleSym(t, hnd, "$s10tupletypes10readTuple5ySi_S3itSPys4Int8V_s5Int64VSbs5Int32VSStGF"), uintptr(mv5.Pointer()))
		runtime.KeepAlive(mv5)
		wantSum := 12 + 340 + 1000 + 56
		if int(sum5) != wantSum || strLen5 == 0 || int(gotA5) != 12 {
			t.Fatalf("readTuple5 = (sum=%d len=%d a=%d), want (%d, >0, 12)", sum5, strLen5, gotA5, wantSum)
		}

		// Copy the String element back out via VWT Copy, then destroy both cleanly.
		unpackedStr, err := swiftruntime.NewManagedValue(strType)
		if err != nil {
			_ = mv5.Destroy()
			t.Fatal(err)
		}
		if err := unpackedStr.InitializeCopy(unsafe.Add(mv5.Pointer(), offs5[4])); err != nil {
			unpackedStr.Discard()
			_ = mv5.Destroy()
			t.Fatal(err)
		}
		runtime.KeepAlive(mv5)
		if err := unpackedStr.Destroy(); err != nil {
			t.Fatal(err)
		}
		if err := mv5.Destroy(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestTuple5Balance(t *testing.T) {
	rt, hnd := loadTupleFixture(t)
	if rt == nil {
		return
	}

	int8Type, err := rt.TypeByMangledName("s4Int8V")
	if err != nil {
		t.Fatal(err)
	}
	boolType, err := rt.TypeByMangledName("Sb")
	if err != nil {
		t.Fatal(err)
	}
	int32Type, err := rt.TypeByMangledName("s5Int32V")
	if err != nil {
		t.Fatal(err)
	}
	strType, err := rt.TypeByMangledName("SS")
	if err != nil {
		t.Fatal(err)
	}
	trackerType, err := rt.InstantiateGeneric(tupleSym(t, hnd, "$s10tupletypes12TupleTrackerCMa"))
	if err != nil {
		t.Fatal(err)
	}

	tup5Tracked, err := rt.TupleType(int8Type, trackerType, boolType, int32Type, strType)
	if err != nil {
		t.Fatal(err)
	}
	offs, err := tup5Tracked.TupleElementOffsets()
	if err != nil {
		t.Fatal(err)
	}

	init5 := tupleSym(t, hnd, "$s10tupletypes17initTuple5Trackedyys4Int8V_SiSbs5Int32VSiSpyAD_AA12TupleTrackerCSbAFSStGtF")
	read5 := tupleSym(t, hnd, "$s10tupletypes17readTuple5TrackedySi_S2itSPys4Int8V_AA12TupleTrackerCSbs5Int32VSStGF")

	fixturebuild.Balance(t, 400,
		func(n int) {
			before := tupleDestroyCount(t, hnd)
			for i := 0; i < n; i++ {
				mv, err := swiftruntime.NewManagedValue(tup5Tracked)
				if err != nil {
					t.Fatal(err)
				}
				tupleCall(t, init5, 5, uintptr(i+1), 1, 7, uintptr(i), uintptr(mv.Pointer()))
				mv.SetInitialized()

				_, gotID, gotLen, _ := tupleCall(t, read5, uintptr(mv.Pointer()))
				runtime.KeepAlive(mv)
				if int(gotID) != i+1 || gotLen == 0 {
					_ = mv.Destroy()
					t.Fatalf("readTuple5Tracked = (id=%d len=%d), want (%d, >0)", gotID, gotLen, i+1)
				}

				// Copy both non-trivial elements out via VWT using TupleElementOffsets.
				trCopy, err := swiftruntime.NewManagedValue(trackerType)
				if err != nil {
					_ = mv.Destroy()
					t.Fatal(err)
				}
				if err := trCopy.InitializeCopy(unsafe.Add(mv.Pointer(), offs[1])); err != nil {
					trCopy.Discard()
					_ = mv.Destroy()
					t.Fatal(err)
				}
				strCopy, err := swiftruntime.NewManagedValue(strType)
				if err != nil {
					_ = trCopy.Destroy()
					_ = mv.Destroy()
					t.Fatal(err)
				}
				if err := strCopy.InitializeCopy(unsafe.Add(mv.Pointer(), offs[4])); err != nil {
					strCopy.Discard()
					_ = trCopy.Destroy()
					_ = mv.Destroy()
					t.Fatal(err)
				}
				runtime.KeepAlive(mv)

				if err := trCopy.Destroy(); err != nil {
					t.Fatal(err)
				}
				if err := strCopy.Destroy(); err != nil {
					t.Fatal(err)
				}
				if err := mv.Destroy(); err != nil {
					t.Fatal(err)
				}
			}
			if got := tupleDestroyCount(t, hnd); got != before+n {
				t.Fatalf("tupleDestroyCount = %d, want %d", got, before+n)
			}
		},
		func(n int) {
			for i := 0; i < n; i++ {
				mv, err := swiftruntime.NewManagedValue(tup5Tracked)
				if err != nil {
					t.Fatal(err)
				}
				tupleCall(t, init5, 5, uintptr(i+1), 1, 7, uintptr(i), uintptr(mv.Pointer()))
				mv.SetInitialized()
				// Deliberately disown without running destroy witness as leaking control.
				mv.Discard()
			}
		},
	)
}

func TestTupleGuardsAndProtocolFromPointer(t *testing.T) {
	rt, hnd := loadTupleFixture(t)
	if rt == nil {
		return
	}
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	otherRT, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	otherInt, err := otherRT.TypeByMangledName("Si")
	if err != nil {
		otherRT.Close()
		t.Fatal(err)
	}
	defer otherRT.Close()

	closedRT, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	closedTuple, err := closedRT.TupleType(func() swiftruntime.Type {
		x, err := closedRT.TypeByMangledName("Si")
		if err != nil {
			t.Fatal(err)
		}
		return x
	}(), func() swiftruntime.Type {
		x, err := closedRT.TypeByMangledName("Sb")
		if err != nil {
			t.Fatal(err)
		}
		return x
	}())
	if err != nil {
		closedRT.Close()
		t.Fatal(err)
	}
	closedRT.Close()

	// TupleType validation errors.
	var nilRT *swiftruntime.Runtime
	if _, err := nilRT.TupleType(); err == nil {
		t.Fatal("nil Runtime.TupleType succeeded")
	}
	if _, err := closedRT.TupleType(); err == nil {
		t.Fatal("closed Runtime.TupleType succeeded")
	}
	if _, err := rt.TupleType(intType); err == nil {
		t.Fatal("1-element TupleType succeeded, want error")
	}
	if _, err := rt.TupleType(intType, swiftruntime.Type{}); err == nil {
		t.Fatal("TupleType with invalid element succeeded")
	}
	if _, err := rt.TupleType(intType, otherInt); err == nil {
		t.Fatal("TupleType with foreign runtime element succeeded")
	}
	tooMany := make([]swiftruntime.Type, 0x10000)
	for i := range tooMany {
		tooMany[i] = intType
	}
	if _, err := rt.TupleType(tooMany...); err == nil {
		t.Fatal("TupleType with 65536 elements succeeded, want error")
	}

	// TupleElementOffsets validation errors.
	if _, err := (swiftruntime.Type{}).TupleElementOffsets(); err == nil {
		t.Fatal("zero Type.TupleElementOffsets succeeded")
	}
	if _, err := intType.TupleElementOffsets(); err == nil {
		t.Fatal("Int.TupleElementOffsets succeeded, want non-tuple error")
	}
	if _, err := closedTuple.TupleElementOffsets(); err == nil {
		t.Fatal("closed Tuple.TupleElementOffsets succeeded")
	}

	// ProtocolFromPointer: zero pointer is invalid; real private-image descriptor works for conformances.
	zeroProto := swiftruntime.ProtocolFromPointer(0)
	if zeroProto.Valid() || zeroProto.Pointer() != 0 || zeroProto.String() != "<invalid protocol>" {
		t.Fatalf("ProtocolFromPointer(0) = %+v (%q)", zeroProto, zeroProto.String())
	}
	if _, err := intType.WitnessTable(zeroProto); err == nil {
		t.Fatal("WitnessTable(ProtocolFromPointer(0)) succeeded")
	}

	protoAddr := tupleSym(t, hnd, "$s10tupletypes13TupleTagProtoMp")
	proto := swiftruntime.ProtocolFromPointer(protoAddr)
	if !proto.Valid() || proto.Pointer() != protoAddr {
		t.Fatalf("ProtocolFromPointer(%#x) valid=%v ptr=%#x", protoAddr, proto.Valid(), proto.Pointer())
	}
	if !strings.HasPrefix(proto.String(), "<protocol 0x") {
		t.Fatalf("ProtocolFromPointer.String() = %q, want <protocol 0x...>", proto.String())
	}

	conformer, err := rt.InstantiateGeneric(tupleSym(t, hnd, "$s10tupletypes17TupleTagConformerVMa"))
	if err != nil {
		t.Fatal(err)
	}
	nonConformer, err := rt.InstantiateGeneric(tupleSym(t, hnd, "$s10tupletypes20TupleTagNonConformerVMa"))
	if err != nil {
		t.Fatal(err)
	}
	if wt, err := conformer.WitnessTable(proto); err != nil || wt == 0 {
		t.Fatalf("conformer.WitnessTable(ProtocolFromPointer) = (%#x, %v)", wt, err)
	}
	if !conformer.Conforms(proto) {
		t.Fatal("conformer.Conforms(ProtocolFromPointer) = false, want true")
	}
	if _, err := nonConformer.WitnessTable(proto); !errors.Is(err, swiftruntime.ErrNoConformance) {
		t.Fatalf("nonConformer.WitnessTable(ProtocolFromPointer) err = %v, want ErrNoConformance", err)
	}
}

func FuzzTupleTypeAndOffsets(f *testing.F) {
	rt, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open: %v", err)
	}
	f.Cleanup(func() { _ = rt.Close() })

	mangledPool := []string{"yt", "Sb", "s4Int8V", "s5Int16V", "s5Int32V", "Si", "Sd", "SS", "SiSg"}
	pool := make([]swiftruntime.Type, len(mangledPool))
	for i, m := range mangledPool {
		typ, err := rt.TypeByMangledName(m)
		if err != nil {
			f.Fatalf("TypeByMangledName(%s): %v", m, err)
		}
		pool[i] = typ
	}

	f.Add([]byte{})
	f.Add([]byte{0})
	f.Add([]byte{1, 5})
	f.Add([]byte{2, 5, 1})
	f.Add([]byte{2, 5, 1, 4, 7})
	f.Add([]byte{0, 5, 0, 7, 8, 2, 3, 6})

	f.Fuzz(func(t *testing.T, sel []byte) {
		if len(sel) > 8 {
			sel = sel[:8]
		}
		elems := make([]swiftruntime.Type, len(sel))
		for i, b := range sel {
			elems[i] = pool[int(b)%len(pool)]
		}
		tup, err := rt.TupleType(elems...)
		if len(elems) == 1 {
			if err == nil {
				t.Fatal("1-element TupleType succeeded")
			}
			return
		}
		if err != nil {
			t.Fatalf("TupleType(%d elems): %v", len(elems), err)
		}
		if tup.Kind() != swiftruntime.KindTuple {
			t.Fatalf("Kind = %v, want tuple", tup.Kind())
		}
		offs, err := tup.TupleElementOffsets()
		if err != nil {
			t.Fatalf("TupleElementOffsets: %v", err)
		}
		if len(offs) != len(elems) {
			t.Fatalf("len(offs) = %d, want %d", len(offs), len(elems))
		}
		layout := tup.Layout()
		var prevEnd uintptr
		for i, off := range offs {
			el := elems[i].Layout()
			if el.Alignment > 0 && off%el.Alignment != 0 {
				t.Fatalf("elem %d offset %d not aligned to %d", i, off, el.Alignment)
			}
			if off < prevEnd {
				t.Fatalf("elem %d offset %d overlaps previous end %d", i, off, prevEnd)
			}
			if off > layout.Stride || el.Size > layout.Stride-off {
				t.Fatalf("elem %d [%d..%d) exceeds stride %d", i, off, off+el.Size, layout.Stride)
			}
			prevEnd = off + el.Size
		}
	})
}
