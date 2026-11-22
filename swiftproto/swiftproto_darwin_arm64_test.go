//go:build darwin && arm64

package swiftproto_test

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftexistential"
	"github.com/tmc/swiftgo/swiftproto"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

type protoEnv struct {
	rt *swiftruntime.Runtime

	intType    swiftruntime.Type
	doubleType swiftruntime.Type
	boolType   swiftruntime.Type
	stringType swiftruntime.Type

	myProto          swiftruntime.Protocol
	helperProto      swiftruntime.Protocol
	defaultOnlyProto swiftruntime.Protocol
	floatProto       swiftruntime.Protocol

	helperBoxType swiftruntime.Type
	helperBoxMn   uintptr
	helperBoxPWT  uintptr
	genericBoxMa  uintptr
	genericBoxMn  uintptr

	reqAssocConf     uintptr
	reqAssocType     uintptr
	reqDirectScore   uintptr
	reqMakeAssoc     uintptr
	reqFormatSummary uintptr
	reqFloatCombine  uintptr

	fnInvokeGeneric        uintptr
	fnInvokeExistential    uintptr
	fnInvokeGenericSummary uintptr
	fnInvokeExistentialSum uintptr
	fnCopyAndInvokeExist   uintptr
	fnInvokeDefaultOnly    uintptr
	fnInvokeFloat          uintptr
	fnInspectMirror        uintptr
	fnCheckOptional        uintptr
	fnRoundtripCopyAssign  uintptr
	fnHelperBoxInit        uintptr
}

var (
	envOnce sync.Once
	envVal  *protoEnv
	envErr  error
)

func loadProtoEnv(t *testing.T) *protoEnv {
	t.Helper()
	envOnce.Do(func() {
		_, self, _, ok := runtime.Caller(0)
		if !ok {
			envErr = errors.New("cannot locate test file")
			return
		}
		src := filepath.Join(filepath.Dir(self), "testdata", "protofixture.swift")
		dir, err := fixture.BuildAs("ProtoFixture", src)
		if err != nil {
			envErr = err
			return
		}
		rt, err := swiftruntime.Open()
		if err != nil {
			envErr = err
			return
		}
		libPath := filepath.Join(dir, "libProtoFixture.dylib")
		if err := rt.Load(libPath); err != nil {
			envErr = err
			return
		}

		e := &protoEnv{rt: rt}
		mustType := func(mangled string) swiftruntime.Type {
			if envErr != nil {
				return swiftruntime.Type{}
			}
			typ, err := rt.TypeByMangledName(mangled)
			if err != nil {
				envErr = fmt.Errorf("type %s: %w", mangled, err)
			}
			return typ
		}
		mustProto := func(sym string) swiftruntime.Protocol {
			if envErr != nil {
				return swiftruntime.Protocol{}
			}
			p, err := rt.ProtocolBySymbol(sym)
			if err != nil {
				envErr = fmt.Errorf("proto %s: %w", sym, err)
			}
			return p
		}
		mustSym := func(sym string) uintptr {
			if envErr != nil {
				return 0
			}
			p, err := rt.Symbol(sym)
			if err != nil {
				envErr = fmt.Errorf("symbol %s: %w", sym, err)
			}
			return p
		}

		e.intType = mustType("Si")
		e.doubleType = mustType("Sd")
		e.boolType = mustType("Sb")
		e.stringType = mustType("SS")

		e.myProto = mustProto("$s12ProtoFixture02MyA0Mp")
		e.helperProto = mustProto("$s12ProtoFixture06HelperA0Mp")
		e.defaultOnlyProto = mustProto("$s12ProtoFixture011DefaultOnlyA0Mp")
		e.floatProto = mustProto("$s12ProtoFixture05FloatA0Mp")

		e.helperBoxType, err = rt.TypeBySymbol("$s12ProtoFixture9HelperBoxVN")
		if err != nil && envErr == nil {
			envErr = err
		}
		e.helperBoxMn = mustSym("$s12ProtoFixture9HelperBoxVMn")
		e.helperBoxPWT = mustSym("$s12ProtoFixture9HelperBoxVAA0cA0AAWP")
		e.genericBoxMa = mustSym("$s12ProtoFixture10GenericBoxVMa")
		e.genericBoxMn = mustSym("$s12ProtoFixture10GenericBoxVMn")

		e.reqAssocConf = mustSym("$s12ProtoFixture02MyA0P10AssociatedAC_AA06HelperA0Tn")
		e.reqAssocType = mustSym("$s10Associated12ProtoFixture02MyB0PTl")
		e.reqDirectScore = mustSym("$s12ProtoFixture02MyA0P11directScore5deltaS2i_tFTq")
		e.reqMakeAssoc = mustSym("$s12ProtoFixture02MyA0P14makeAssociated0E0QzyFTq")
		e.reqFormatSummary = mustSym("$s12ProtoFixture02MyA0P13formatSummary6prefixS2S_tFTq")
		e.reqFloatCombine = mustSym("$s12ProtoFixture05FloatA0P7combineyS2d_SdtFTq")

		e.fnInvokeGeneric = mustSym("$s12ProtoFixture13invokeGeneric_5deltaSix_SitAA02MyA0RzlF")
		e.fnInvokeExistential = mustSym("$s12ProtoFixture17invokeExistential_5deltaSiAA02MyA0_p_SitF")
		e.fnInvokeGenericSummary = mustSym("$s12ProtoFixture20invokeGenericSummary_6prefixSSx_SStAA02MyA0RzlF")
		e.fnInvokeExistentialSum = mustSym("$s12ProtoFixture24invokeExistentialSummary_6prefixSSAA02MyA0_p_SStF")
		e.fnCopyAndInvokeExist = mustSym("$s12ProtoFixture24copyAndInvokeExistential_5deltaSiAA02MyA0_p_SitF")
		e.fnInvokeDefaultOnly = mustSym("$s12ProtoFixture17invokeDefaultOnlyySixAA0deA0RzlF")
		e.fnInvokeFloat = mustSym("$s12ProtoFixture11invokeFloatySdx_S2dtAA0dA0RzlF")
		e.fnInspectMirror = mustSym("$s12ProtoFixture13inspectMirrorySSxlF")
		e.fnCheckOptional = mustSym("$s12ProtoFixture13checkOptionalySixSglF")
		e.fnRoundtripCopyAssign = mustSym("$s12ProtoFixture19roundtripCopyAssignyxx_xtlF")
		e.fnHelperBoxInit = mustSym("$s12ProtoFixture9HelperBoxV5valueACSi_tcfC")

		envVal = e
	})
	if envErr != nil {
		fixture.SkipOrFail(t, "load ProtoFixture: %v", envErr)
	}
	return envVal
}

func readI64(base uintptr, off uintptr) int64 {
	var buf [8]byte
	swiftproto.ReadBytes(base+off, buf[:])
	return int64(binary.LittleEndian.Uint64(buf[:]))
}

func writeI64(base uintptr, off uintptr, v int64) {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(v))
	swiftproto.WriteBytes(base+off, buf[:])
}

func callInspectMirror(t *testing.T, env *protoEnv, mv *swiftruntime.ManagedValue) string {
	t.Helper()
	args := [7]uintptr{uintptr(mv.Pointer()), mv.Type().Pointer()}
	r1, r2, _, _, err := swiftcall.Call(env.fnInspectMirror, 0, &args, 2)
	runtime.KeepAlive(mv)
	if err != nil {
		t.Fatalf("inspectMirror: %v", err)
	}
	s := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
	defer s.Release()
	goStr, err := s.GoString()
	if err != nil {
		t.Fatalf("inspectMirror GoString: %v", err)
	}
	return goStr
}

func TestStructAndResilientConformanceGenericAndExistential(t *testing.T) {
	env := loadProtoEnv(t)

	st, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{
		Module: "GoSynth",
		Name:   "ScoreBox",
		Fields: []swiftproto.Field{
			{Name: "id", Type: env.intType},
			{Name: "scale", Type: env.intType},
		},
	})
	if err != nil {
		t.Fatalf("DefineStruct: %v", err)
	}

	typ := st.Type()
	if got, want := typ.Name(), "GoSynth.ScoreBox"; got != want {
		t.Fatalf("Type.Name() = %q, want %q", got, want)
	}
	if got, want := typ.Kind(), swiftruntime.KindStruct; got != want {
		t.Fatalf("Type.Kind() = %v, want %v", got, want)
	}
	layout := st.Layout()
	if layout.Size != 16 || layout.Stride != 16 || layout.Alignment != 8 || !layout.Trivial || !layout.BitwiseTakable || !layout.Inline {
		t.Fatalf("unexpected layout: %+v", layout)
	}
	offs, err := typ.FieldOffsets()
	if err != nil {
		t.Fatalf("Type.FieldOffsets: %v", err)
	}
	if len(offs) != 2 || offs[0] != 0 || offs[1] != 8 {
		t.Fatalf("Type.FieldOffsets = %v, want [0 8]", offs)
	}
	idOff, ok := st.FieldOffset("id")
	if !ok || idOff != 0 {
		t.Fatalf("FieldOffset(id) = (%d, %v), want (0, true)", idOff, ok)
	}
	scaleOff, ok := st.FieldOffset("scale")
	if !ok || scaleOff != 8 {
		t.Fatalf("FieldOffset(scale) = (%d, %v), want (8, true)", scaleOff, ok)
	}

	conf, err := swiftproto.RegisterConformance(env.rt, swiftproto.ConformanceSpec{
		Type:     st,
		Protocol: env.myProto,
		Witnesses: []swiftproto.Witness{
			swiftproto.AssociatedConformanceWitness(env.reqAssocConf, env.helperBoxPWT),
			swiftproto.AssociatedTypeWitness(env.reqAssocType, env.helperBoxType),
			swiftproto.MethodWitness(env.reqDirectScore, func(f *swiftproto.Frame) {
				id := readI64(f.Self, idOff)
				scale := readI64(f.Self, scaleOff)
				delta := int64(f.X[0])
				f.X[0] = uintptr(id*scale + delta)
			}),
			swiftproto.MethodWitness(env.reqMakeAssoc, func(f *swiftproto.Frame) {
				id := readI64(f.Self, idOff)
				// HelperBox is a resilient struct; its init writes directly into x8 (f.Ret).
				initArgs := [7]uintptr{uintptr(id * 100)}
				if _, _, _, _, err := swiftcall.CallIndirect(env.fnHelperBoxInit, 0, f.Ret, &initArgs, 1); err != nil {
					panic(err)
				}
			}),
			swiftproto.MethodWitness(env.reqFormatSummary, func(f *swiftproto.Frame) {
				id := readI64(f.Self, idOff)
				scale := readI64(f.Self, scaleOff)
				prefix := swiftstring.String{CountAndFlags: uint64(f.X[0]), Object: f.X[1]}
				ps, err := prefix.GoString()
				if err != nil {
					panic(err)
				}
				out, err := swiftstring.FromUTF8(fmt.Sprintf("%s:%d*%d", ps, id, scale))
				if err != nil {
					panic(err)
				}
				f.X[0] = uintptr(out.CountAndFlags)
				f.X[1] = out.Object
			}),
		},
	})
	if err != nil {
		t.Fatalf("RegisterConformance: %v", err)
	}
	defer conf.Close()

	pwt, err := typ.WitnessTable(env.myProto)
	if err != nil {
		t.Fatalf("WitnessTable: %v", err)
	}
	if pwt == 0 || pwt != conf.WitnessTable() {
		t.Fatalf("WitnessTable mismatch: typ=%#x conf=%#x", pwt, conf.WitnessTable())
	}

	mv, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		t.Fatalf("NewManagedValue: %v", err)
	}
	defer mv.Destroy()
	writeI64(uintptr(mv.Pointer()), idOff, 7)
	writeI64(uintptr(mv.Pointer()), scaleOff, 3)
	mv.SetInitialized()

	// 1. Mirror reflection verifies FieldDescriptor + FieldOffsetVector.
	if got, want := callInspectMirror(t, env, mv), "id=7,scale=3"; got != want {
		t.Fatalf("inspectMirror = %q, want %q", got, want)
	}

	// 2. Generic dispatch: directScore(5)=7*3+5=26, makeAssociated().helperValue()=700, defaultBonus()=77 => 803.
	genArgs := [7]uintptr{uintptr(mv.Pointer()), 5, typ.Pointer(), pwt}
	r1, _, _, _, err := swiftcall.Call(env.fnInvokeGeneric, 0, &genArgs, 4)
	runtime.KeepAlive(mv)
	if err != nil {
		t.Fatalf("invokeGeneric: %v", err)
	}
	if got, want := int64(r1), int64(803); got != want {
		t.Fatalf("invokeGeneric = %d, want %d", got, want)
	}

	// 3. Generic String method dispatch.
	prefixStr, err := swiftstring.FromUTF8("gen")
	if err != nil {
		t.Fatalf("FromUTF8: %v", err)
	}
	defer prefixStr.Release()
	sumArgs := [7]uintptr{uintptr(mv.Pointer()), uintptr(prefixStr.CountAndFlags), prefixStr.Object, typ.Pointer(), pwt}
	sr1, sr2, _, _, err := swiftcall.Call(env.fnInvokeGenericSummary, 0, &sumArgs, 5)
	runtime.KeepAlive(mv)
	if err != nil {
		t.Fatalf("invokeGenericSummary: %v", err)
	}
	outStr := swiftstring.String{CountAndFlags: uint64(sr1), Object: sr2}
	gotSum, err := outStr.GoString()
	outStr.Release()
	if err != nil {
		t.Fatalf("GoString: %v", err)
	}
	if want := "gen:7*3"; gotSum != want {
		t.Fatalf("invokeGenericSummary = %q, want %q", gotSum, want)
	}

	// 4. Existential (any MyProto) dispatch via swiftexistential.Builder.Pack.
	eb, err := swiftexistential.NewBuilderForProtocol(env.rt, env.myProto)
	if err != nil {
		t.Fatalf("NewBuilderForProtocol: %v", err)
	}
	exVal, err := eb.Pack(mv, env.myProto)
	if err != nil {
		t.Fatalf("Pack: %v", err)
	}
	defer exVal.Destroy()

	exArgs := [7]uintptr{uintptr(exVal.Pointer()), 9}
	er1, _, _, _, err := swiftcall.Call(env.fnInvokeExistential, 0, &exArgs, 2)
	runtime.KeepAlive(exVal)
	if err != nil {
		t.Fatalf("invokeExistential: %v", err)
	}
	// 7*3+9 + 700 + 77 = 807.
	if got, want := int64(er1), int64(807); got != want {
		t.Fatalf("invokeExistential = %d, want %d", got, want)
	}

	exSumArgs := [7]uintptr{uintptr(exVal.Pointer()), uintptr(prefixStr.CountAndFlags), prefixStr.Object}
	es1, es2, _, _, err := swiftcall.Call(env.fnInvokeExistentialSum, 0, &exSumArgs, 3)
	runtime.KeepAlive(exVal)
	if err != nil {
		t.Fatalf("invokeExistentialSummary: %v", err)
	}
	exOutStr := swiftstring.String{CountAndFlags: uint64(es1), Object: es2}
	gotExSum, err := exOutStr.GoString()
	exOutStr.Release()
	if err != nil {
		t.Fatalf("existential GoString: %v", err)
	}
	if want := "gen:7*3"; gotExSum != want {
		t.Fatalf("invokeExistentialSummary = %q, want %q", gotExSum, want)
	}

	if conf.Err() != nil {
		t.Fatalf("unexpected Conformance.Err: %v", conf.Err())
	}
}

func TestCompositeNonPODStructAndLeakBalance(t *testing.T) {
	env := loadProtoEnv(t)

	// Struct with Bool (1B, align 1), String (16B, align 8, non-POD), Int (8B, align 8):
	// Offsets: flag=0, label=8, count=24 => total size=32 (non-inline > 24 bytes!), stride=32, align=8.
	st, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{
		Module: "GoSynth",
		Name:   "CompositeRecord",
		Fields: []swiftproto.Field{
			{Name: "flag", Type: env.boolType},
			{Name: "label", Type: env.stringType},
			{Name: "count", Type: env.intType},
		},
	})
	if err != nil {
		t.Fatalf("DefineStruct: %v", err)
	}

	layout := st.Layout()
	if layout.Size != 32 || layout.Stride != 32 || layout.Alignment != 8 {
		t.Fatalf("unexpected layout: %+v", layout)
	}
	if layout.Trivial {
		t.Fatalf("expected non-POD layout for String-bearing struct")
	}
	if layout.Inline {
		t.Fatalf("expected non-inline layout for 32-byte struct")
	}
	offs := st.FieldOffsets()
	if len(offs) != 3 || offs[0] != 0 || offs[1] != 8 || offs[2] != 24 {
		t.Fatalf("FieldOffsets = %v, want [0 8 24]", offs)
	}

	// Register MyProto using AssociatedTypeSymbolicWitness + AssociatedConformanceFuncWitness.
	var dynAssocCalls atomic.Int64
	conf, err := swiftproto.RegisterConformance(env.rt, swiftproto.ConformanceSpec{
		Type:     st,
		Protocol: env.myProto,
		Witnesses: []swiftproto.Witness{
			swiftproto.AssociatedConformanceFuncWitness(env.reqAssocConf, func(assocMeta, selfMeta, selfPWT uintptr) uintptr {
				dynAssocCalls.Add(1)
				return env.helperBoxPWT
			}),
			swiftproto.AssociatedTypeSymbolicWitness(env.reqAssocType, env.helperBoxMn, ""),
			swiftproto.MethodWitness(env.reqDirectScore, func(f *swiftproto.Frame) {
				count := readI64(f.Self, 24)
				f.X[0] = uintptr(count + int64(f.X[0]))
			}),
			swiftproto.MethodWitness(env.reqMakeAssoc, func(f *swiftproto.Frame) {
				// Read the String field's byte length!
				s := swiftstring.String{
					CountAndFlags: uint64(readI64(f.Self, 8)),
					Object:        uintptr(readI64(f.Self, 16)),
				}
				gs, err := s.GoString()
				if err != nil {
					panic(err)
				}
				writeI64(f.Ret, 0, int64(len(gs)))
			}),
			swiftproto.MethodWitness(env.reqFormatSummary, func(f *swiftproto.Frame) {
				s := swiftstring.String{
					CountAndFlags: uint64(readI64(f.Self, 8)),
					Object:        uintptr(readI64(f.Self, 16)),
				}
				gs, err := s.GoString()
				if err != nil {
					panic(err)
				}
				out, err := swiftstring.FromUTF8(gs)
				if err != nil {
					panic(err)
				}
				f.X[0] = uintptr(out.CountAndFlags)
				f.X[1] = out.Object
			}),
		},
	})
	if err != nil {
		t.Fatalf("RegisterConformance: %v", err)
	}
	defer conf.Close()

	makeVal := func(flag byte, text string, count int64) *swiftruntime.ManagedValue {
		mv, err := swiftruntime.NewManagedValue(st.Type())
		if err != nil {
			t.Fatalf("NewManagedValue: %v", err)
		}
		// Use a heap-allocated (>15 byte) Swift String to exercise real ARC retain/release.
		swStr, err := swiftstring.FromUTF8(text)
		if err != nil {
			mv.Discard()
			t.Fatalf("FromUTF8: %v", err)
		}
		base := uintptr(mv.Pointer())
		*(*byte)(mv.Pointer()) = flag
		writeI64(base, 8, int64(swStr.CountAndFlags))
		writeI64(base, 16, int64(swStr.Object))
		writeI64(base, 24, count)
		mv.SetInitialized()
		return mv
	}

	a := makeVal(1, "a-long-heap-backed-swift-string-alpha", 10)
	b := makeVal(0, "a-long-heap-backed-swift-string-beta!!", 20)
	defer a.Destroy()
	defer b.Destroy()

	// Verify Mirror reflection on composite non-POD struct.
	gotMirror := callInspectMirror(t, env, a)
	wantMirror := "flag=true,label=a-long-heap-backed-swift-string-alpha,count=10"
	if gotMirror != wantMirror {
		t.Fatalf("inspectMirror = %q, want %q", gotMirror, wantMirror)
	}

	// Verify roundtripCopyAssign in Swift (exercises InitializeWithCopy, AssignWithCopy, InitializeWithTake, Destroy).
	out, err := swiftruntime.NewManagedValue(st.Type())
	if err != nil {
		t.Fatalf("NewManagedValue out: %v", err)
	}
	defer out.Destroy()
	rtArgs := [7]uintptr{uintptr(a.Pointer()), uintptr(b.Pointer()), st.Type().Pointer()}
	if _, _, _, _, err := swiftcall.CallIndirect(env.fnRoundtripCopyAssign, 0, uintptr(out.Pointer()), &rtArgs, 3); err != nil {
		t.Fatalf("roundtripCopyAssign: %v", err)
	}
	out.SetInitialized()
	runtime.KeepAlive(a)
	runtime.KeepAlive(b)
	if got := callInspectMirror(t, env, out); got != "flag=false,label=a-long-heap-backed-swift-string-beta!!,count=20" {
		t.Fatalf("roundtripCopyAssign mirror = %q", got)
	}

	// Verify boxed (>24B non-inline) existential pack + copyAndInvokeExistential!
	eb, err := swiftexistential.NewBuilderForProtocol(env.rt, env.myProto)
	if err != nil {
		t.Fatalf("NewBuilderForProtocol: %v", err)
	}
	ex, err := eb.Pack(a, env.myProto)
	if err != nil {
		t.Fatalf("Pack non-inline: %v", err)
	}
	defer ex.Destroy()
	if boxed, err := ex.Boxed(); err != nil || !boxed {
		t.Fatalf("expected 32-byte struct to be boxed in existential (boxed=%v, err=%v)", boxed, err)
	}

	// copyAndInvokeExistential copies the boxed existential multiple times
	// (calling vwtInitBufWithCopyOfBuf -> swift_retain + swift_projectBox) and calls MyProto twice.
	// Per call: directScore(3)=13, makeAssociated().helperValue()=len(label)=37, defaultBonus()=77 => 127; twice => 254.
	ceArgs := [7]uintptr{uintptr(ex.Pointer()), 3}
	cr1, _, _, _, err := swiftcall.Call(env.fnCopyAndInvokeExist, 0, &ceArgs, 2)
	runtime.KeepAlive(ex)
	if err != nil {
		t.Fatalf("copyAndInvokeExistential: %v", err)
	}
	if got, want := int64(cr1), int64(254); got != want {
		t.Fatalf("copyAndInvokeExistential = %d, want %d", got, want)
	}
	if dynAssocCalls.Load() == 0 {
		t.Fatalf("expected dynamic associated conformance callback to be invoked")
	}

	// Malloc-zone leak balance check: creating, copying, packing into boxed existentials,
	// invoking Swift, and destroying composite heap-String structs must leak zero blocks.
	longText := strings.Repeat("swiftproto-arc-balance-", 4) // 92 bytes (heap Swift.String)
	fixture.Balance(t, 400,
		func(n int) {
			for i := 0; i < n; i++ {
				v := makeVal(1, longText, int64(i))
				exV, err := eb.Pack(v, env.myProto)
				if err != nil {
					t.Fatalf("Pack: %v", err)
				}
				args := [7]uintptr{uintptr(exV.Pointer()), 1}
				_, _, _, _, _ = swiftcall.Call(env.fnCopyAndInvokeExist, 0, &args, 2)
				runtime.KeepAlive(exV)
				exV.Destroy()
				v.Destroy()
			}
		},
		func(n int) {
			for i := 0; i < n; i++ {
				// Deliberately leak the heap-backed Swift.String inside an un-destroyed value.
				v := makeVal(1, longText, int64(i))
				v.Discard()
			}
		},
	)
}

func TestOptionalSinglePayloadTagging(t *testing.T) {
	env := loadProtoEnv(t)

	st, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{
		Module: "GoSynth",
		Name:   "OptPayload",
		Fields: []swiftproto.Field{
			{Name: "x", Type: env.intType},
		},
	})
	if err != nil {
		t.Fatalf("DefineStruct: %v", err)
	}

	optType, err := env.rt.OptionalType(st.Type())
	if err != nil {
		t.Fatalf("OptionalType: %v", err)
	}
	if optType.Layout().Size != 9 {
		t.Fatalf("Optional<OptPayload> size = %d, want 9 (8B payload + 1B tag)", optType.Layout().Size)
	}

	// Case 1: .none
	optNone, err := swiftruntime.NewManagedValue(optType)
	if err != nil {
		t.Fatalf("NewManagedValue none: %v", err)
	}
	defer optNone.Destroy()
	if err := st.Type().StoreSinglePayloadTag(optNone.Pointer(), 1, 1); err != nil {
		t.Fatalf("StoreSinglePayloadTag(none): %v", err)
	}
	optNone.SetInitialized()

	argsNone := [7]uintptr{uintptr(optNone.Pointer()), st.Type().Pointer()}
	rNone, _, _, _, err := swiftcall.Call(env.fnCheckOptional, 0, &argsNone, 2)
	runtime.KeepAlive(optNone)
	if err != nil {
		t.Fatalf("checkOptional(none): %v", err)
	}
	if rNone != 0 {
		t.Fatalf("checkOptional(none) = %d, want 0", rNone)
	}

	// Case 2: .some(42)
	optSome, err := swiftruntime.NewManagedValue(optType)
	if err != nil {
		t.Fatalf("NewManagedValue some: %v", err)
	}
	defer optSome.Destroy()
	writeI64(uintptr(optSome.Pointer()), 0, 42)
	if err := st.Type().StoreSinglePayloadTag(optSome.Pointer(), 0, 1); err != nil {
		t.Fatalf("StoreSinglePayloadTag(some): %v", err)
	}
	optSome.SetInitialized()

	tag, err := st.Type().SinglePayloadTag(optSome.Pointer(), 1)
	if err != nil {
		t.Fatalf("SinglePayloadTag(some): %v", err)
	}
	if tag != 0 {
		t.Fatalf("SinglePayloadTag(some) = %d, want 0", tag)
	}

	argsSome := [7]uintptr{uintptr(optSome.Pointer()), st.Type().Pointer()}
	rSome, _, _, _, err := swiftcall.Call(env.fnCheckOptional, 0, &argsSome, 2)
	runtime.KeepAlive(optSome)
	if err != nil {
		t.Fatalf("checkOptional(some): %v", err)
	}
	if rSome != 1 {
		t.Fatalf("checkOptional(some) = %d, want 1", rSome)
	}
}

func TestEmptyStructAndDefaultOnlyProtocolAndFloats(t *testing.T) {
	env := loadProtoEnv(t)

	// 0-field struct (size=0, stride=1, align=1).
	emptySt, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{
		Name: "ZeroTag",
	})
	if err != nil {
		t.Fatalf("DefineStruct empty: %v", err)
	}
	if got, want := emptySt.Type().Name(), "SwiftGo.ZeroTag"; got != want {
		t.Fatalf("default module Name() = %q, want %q", got, want)
	}
	l := emptySt.Layout()
	if l.Size != 0 || l.Stride != 1 || l.Alignment != 1 || !l.Trivial || !l.Inline {
		t.Fatalf("unexpected empty struct layout: %+v", l)
	}

	// 0-witness conformance to DefaultOnlyProto (Swift populates constant() -> 1234).
	defConf, err := swiftproto.RegisterConformance(env.rt, swiftproto.ConformanceSpec{
		Type:     emptySt,
		Protocol: env.defaultOnlyProto,
	})
	if err != nil {
		t.Fatalf("RegisterConformance(DefaultOnlyProto): %v", err)
	}
	defer defConf.Close()

	var dummy byte
	var pinner runtime.Pinner
	pinner.Pin(&dummy)
	defer pinner.Unpin()
	defArgs := [7]uintptr{uintptr(unsafe.Pointer(&dummy)), emptySt.Type().Pointer(), defConf.WitnessTable()}
	dr1, _, _, _, err := swiftcall.Call(env.fnInvokeDefaultOnly, 0, &defArgs, 3)
	runtime.KeepAlive(&dummy)
	if err != nil {
		t.Fatalf("invokeDefaultOnly: %v", err)
	}
	if got, want := int64(dr1), int64(1234); got != want {
		t.Fatalf("invokeDefaultOnly = %d, want %d", got, want)
	}

	// FloatProto tests floating-point register capture/restore (d0..d7).
	floatConf, err := swiftproto.RegisterConformance(env.rt, swiftproto.ConformanceSpec{
		Type:     emptySt,
		Protocol: env.floatProto,
		Witnesses: []swiftproto.Witness{
			swiftproto.MethodWitness(env.reqFloatCombine, func(f *swiftproto.Frame) {
				a := math.Float64frombits(f.F[0])
				b := math.Float64frombits(f.F[1])
				f.F[0] = math.Float64bits(a*10.0 + b)
			}),
		},
	})
	if err != nil {
		t.Fatalf("RegisterConformance(FloatProto): %v", err)
	}
	defer floatConf.Close()

	res, err := swiftcall.Invoke(env.fnInvokeFloat, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(&dummy))),
		swiftcall.Float64(3.5),
		swiftcall.Float64(0.25),
		swiftcall.Int(emptySt.Type().Pointer()),
		swiftcall.Int(floatConf.WitnessTable()),
	})
	runtime.KeepAlive(&dummy)
	if err != nil {
		t.Fatalf("invokeFloat: %v", err)
	}
	gotFloat := math.Float64frombits(uint64(res.F[0][0]))
	if want := 35.25; math.Abs(gotFloat-want) > 1e-12 {
		t.Fatalf("invokeFloat = %v, want %v", gotFloat, want)
	}
}

func TestGenericFieldDescriptorAndMangledAssociatedType(t *testing.T) {
	env := loadProtoEnv(t)

	genBoxIntType, err := env.rt.InstantiateGeneric(env.genericBoxMa, env.intType.Pointer())
	if err != nil {
		t.Fatalf("InstantiateGeneric(GenericBox<Int>): %v", err)
	}

	// Define a struct carrying a GenericBox<Int> field using explicit TypeDescriptor + suffix "ySiG".
	st, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{
		Module: "GoSynth",
		Name:   "WithGenericField",
		Fields: []swiftproto.Field{
			{Name: "id", Type: env.intType, ReadOnly: true},
			{Name: "box", Type: genBoxIntType, TypeDescriptor: env.genericBoxMn, MangledType: "ySiG"},
		},
	})
	if err != nil {
		t.Fatalf("DefineStruct: %v", err)
	}

	mv, err := swiftruntime.NewManagedValue(st.Type())
	if err != nil {
		t.Fatalf("NewManagedValue: %v", err)
	}
	defer mv.Destroy()
	base := uintptr(mv.Pointer())
	writeI64(base, 0, 11)
	// GenericBox<Int> has two Int fields: first=22, tag=33.
	boxOff, _ := st.FieldOffset("box")
	writeI64(base, boxOff, 22)
	writeI64(base, boxOff+8, 33)
	mv.SetInitialized()

	gotMirror := callInspectMirror(t, env, mv)
	if !strings.Contains(gotMirror, "id=11") || !strings.Contains(gotMirror, "first: 22") || !strings.Contains(gotMirror, "tag: 33") {
		t.Fatalf("inspectMirror(WithGenericField) = %q, expected id=11 and GenericBox(first: 22, tag: 33)", gotMirror)
	}

	// Also verify AssociatedTypeMangledWitness works with plain mangled name.
	conf, err := swiftproto.RegisterConformance(env.rt, swiftproto.ConformanceSpec{
		Type:     st,
		Protocol: env.myProto,
		Witnesses: []swiftproto.Witness{
			swiftproto.AssociatedConformanceWitness(env.reqAssocConf, env.helperBoxPWT),
			swiftproto.AssociatedTypeMangledWitness(env.reqAssocType, "12ProtoFixture9HelperBoxV"),
			swiftproto.MethodWitness(env.reqDirectScore, func(f *swiftproto.Frame) {
				f.X[0] = uintptr(readI64(f.Self, 0) + int64(f.X[0]))
			}),
			swiftproto.MethodWitness(env.reqMakeAssoc, func(f *swiftproto.Frame) {
				writeI64(f.Ret, 0, readI64(f.Self, boxOff)+readI64(f.Self, boxOff+8))
			}),
			swiftproto.MethodWitness(env.reqFormatSummary, func(f *swiftproto.Frame) {
				out, _ := swiftstring.FromUTF8("ok")
				f.X[0] = uintptr(out.CountAndFlags)
				f.X[1] = out.Object
			}),
		},
	})
	if err != nil {
		t.Fatalf("RegisterConformance: %v", err)
	}
	defer conf.Close()

	args := [7]uintptr{uintptr(mv.Pointer()), 4, st.Type().Pointer(), conf.WitnessTable()}
	r1, _, _, _, err := swiftcall.Call(env.fnInvokeGeneric, 0, &args, 4)
	runtime.KeepAlive(mv)
	if err != nil {
		t.Fatalf("invokeGeneric: %v", err)
	}
	// directScore(4)=11+4=15, makeAssociated()=22+33=55, defaultBonus()=77 => 147.
	if got, want := int64(r1), int64(147); got != want {
		t.Fatalf("invokeGeneric = %d, want %d", got, want)
	}
}

func TestSetHandlerPanicContainmentAndRevocation(t *testing.T) {
	env := loadProtoEnv(t)

	st, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{
		Module: "GoSynth",
		Name:   "LifecycleBox",
		Fields: []swiftproto.Field{{Name: "n", Type: env.intType}},
	})
	if err != nil {
		t.Fatalf("DefineStruct: %v", err)
	}

	var fallbackCalls atomic.Int64
	conf, err := swiftproto.RegisterConformance(env.rt, swiftproto.ConformanceSpec{
		Type:     st,
		Protocol: env.myProto,
		Witnesses: []swiftproto.Witness{
			swiftproto.AssociatedConformanceWitness(env.reqAssocConf, env.helperBoxPWT),
			swiftproto.AssociatedTypeWitness(env.reqAssocType, env.helperBoxType),
			swiftproto.MethodWitnessWithFallback(
				env.reqDirectScore,
				func(f *swiftproto.Frame) { f.X[0] = 10 },
				func(f *swiftproto.Frame) {
					fallbackCalls.Add(1)
					f.X[0] = 900
				},
			),
			swiftproto.MethodWitnessWithFallback(
				env.reqMakeAssoc,
				func(f *swiftproto.Frame) { writeI64(f.Ret, 0, 5) },
				func(f *swiftproto.Frame) { writeI64(f.Ret, 0, 0) },
			),
			swiftproto.MethodWitness(env.reqFormatSummary, func(f *swiftproto.Frame) {
				out, _ := swiftstring.FromUTF8("")
				f.X[0] = uintptr(out.CountAndFlags)
				f.X[1] = out.Object
			}),
		},
	})
	if err != nil {
		t.Fatalf("RegisterConformance: %v", err)
	}

	mv, err := swiftruntime.NewManagedValue(st.Type())
	if err != nil {
		t.Fatalf("NewManagedValue: %v", err)
	}
	defer mv.Destroy()
	writeI64(uintptr(mv.Pointer()), 0, 1)
	mv.SetInitialized()

	callGen := func() int64 {
		args := [7]uintptr{uintptr(mv.Pointer()), 0, st.Type().Pointer(), conf.WitnessTable()}
		r1, _, _, _, err := swiftcall.Call(env.fnInvokeGeneric, 0, &args, 4)
		runtime.KeepAlive(mv)
		if err != nil {
			t.Fatalf("invokeGeneric: %v", err)
		}
		return int64(r1)
	}

	// Initial: 10 + 5 + 77 = 92.
	if got := callGen(); got != 92 {
		t.Fatalf("initial = %d, want 92", got)
	}

	// Hot-swap handler via SetHandler.
	if err := conf.SetHandler(env.reqDirectScore, func(f *swiftproto.Frame) { f.X[0] = 200 }); err != nil {
		t.Fatalf("SetHandler: %v", err)
	}
	if got := callGen(); got != 282 {
		t.Fatalf("after SetHandler = %d, want 282", got)
	}

	// Panic containment: handler panics, fallback runs (900), Conformance.Err records the panic.
	sentinel := errors.New("boom-witness")
	if err := conf.SetHandler(env.reqDirectScore, func(f *swiftproto.Frame) { panic(sentinel) }); err != nil {
		t.Fatalf("SetHandler panic: %v", err)
	}
	if got := callGen(); got != 982 { // 900 + 5 + 77
		t.Fatalf("after panic = %d, want 982", got)
	}
	if !errors.Is(conf.Err(), sentinel) {
		t.Fatalf("Conformance.Err = %v, want wrapping %v", conf.Err(), sentinel)
	}
	if fallbackCalls.Load() != 1 {
		t.Fatalf("fallbackCalls = %d, want 1", fallbackCalls.Load())
	}

	// Close revokes all handlers; SetHandler fails with ErrRevoked; subsequent Swift calls hit Revoked() + fallback.
	beforeRevoked := swiftproto.Revoked()
	conf.Close()
	conf.Close() // idempotent

	if err := conf.SetHandler(env.reqDirectScore, func(f *swiftproto.Frame) {}); !errors.Is(err, swiftproto.ErrRevoked) {
		t.Fatalf("SetHandler after Close = %v, want ErrRevoked", err)
	}
	// directScore fallback=900, makeAssoc fallback=0, defaultBonus=77 => 977.
	if got := callGen(); got != 977 {
		t.Fatalf("after Close = %d, want 977", got)
	}
	if delta := swiftproto.Revoked() - beforeRevoked; delta != 2 {
		t.Fatalf("Revoked() delta = %d, want 2 (directScore + makeAssociated)", delta)
	}
}

func TestConcurrentDispatchAndRegistration(t *testing.T) {
	env := loadProtoEnv(t)

	st, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{
		Module: "GoSynth",
		Name:   "ConcurrentBox",
		Fields: []swiftproto.Field{{Name: "val", Type: env.intType}},
	})
	if err != nil {
		t.Fatalf("DefineStruct: %v", err)
	}

	conf, err := swiftproto.RegisterConformance(env.rt, swiftproto.ConformanceSpec{
		Type:     st,
		Protocol: env.myProto,
		Witnesses: []swiftproto.Witness{
			swiftproto.AssociatedConformanceWitness(env.reqAssocConf, env.helperBoxPWT),
			swiftproto.AssociatedTypeWitness(env.reqAssocType, env.helperBoxType),
			swiftproto.MethodWitness(env.reqDirectScore, func(f *swiftproto.Frame) {
				f.X[0] = uintptr(readI64(f.Self, 0) + int64(f.X[0]))
			}),
			swiftproto.MethodWitness(env.reqMakeAssoc, func(f *swiftproto.Frame) {
				writeI64(f.Ret, 0, readI64(f.Self, 0)*2)
			}),
			swiftproto.MethodWitness(env.reqFormatSummary, func(f *swiftproto.Frame) {
				out, _ := swiftstring.FromUTF8("c")
				f.X[0] = uintptr(out.CountAndFlags)
				f.X[1] = out.Object
			}),
		},
	})
	if err != nil {
		t.Fatalf("RegisterConformance: %v", err)
	}
	defer conf.Close()

	eb, err := swiftexistential.NewBuilderForProtocol(env.rt, env.myProto)
	if err != nil {
		t.Fatalf("NewBuilderForProtocol: %v", err)
	}

	const goroutines = 8
	const iters = 50
	var wg sync.WaitGroup
	errCh := make(chan error, goroutines)
	for g := 0; g < goroutines; g++ {
		g := g
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				v := int64(g*100 + i)
				mv, err := swiftruntime.NewManagedValue(st.Type())
				if err != nil {
					errCh <- err
					return
				}
				writeI64(uintptr(mv.Pointer()), 0, v)
				mv.SetInitialized()

				// Generic call: (v + 3) + (v * 2) + 77 = 3*v + 80
				args := [7]uintptr{uintptr(mv.Pointer()), 3, st.Type().Pointer(), conf.WitnessTable()}
				r1, _, _, _, err := swiftcall.Call(env.fnInvokeGeneric, 0, &args, 4)
				runtime.KeepAlive(mv)
				if err != nil {
					mv.Destroy()
					errCh <- err
					return
				}
				if got, want := int64(r1), 3*v+80; got != want {
					mv.Destroy()
					errCh <- fmt.Errorf("generic(%d) = %d, want %d", v, got, want)
					return
				}

				// Existential call
				ex, err := eb.Pack(mv, env.myProto)
				if err != nil {
					mv.Destroy()
					errCh <- err
					return
				}
				exArgs := [7]uintptr{uintptr(ex.Pointer()), 5}
				er1, _, _, _, err := swiftcall.Call(env.fnInvokeExistential, 0, &exArgs, 2)
				runtime.KeepAlive(ex)
				ex.Destroy()
				mv.Destroy()
				if err != nil {
					errCh <- err
					return
				}
				if got, want := int64(er1), 3*v+82; got != want {
					errCh <- fmt.Errorf("existential(%d) = %d, want %d", v, got, want)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}

func TestValidationErrors(t *testing.T) {
	env := loadProtoEnv(t)

	cases := []struct {
		name string
		fn   func() error
	}{
		{
			name: "nil runtime DefineStruct",
			fn: func() error {
				_, err := swiftproto.DefineStruct(nil, swiftproto.StructSpec{Name: "A"})
				return err
			},
		},
		{
			name: "empty struct name",
			fn: func() error {
				_, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{})
				return err
			},
		},
		{
			name: "NUL in module name",
			fn: func() error {
				_, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{Module: "A\x00B", Name: "X"})
				return err
			},
		},
		{
			name: "duplicate field name",
			fn: func() error {
				_, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{
					Name: "Dup",
					Fields: []swiftproto.Field{
						{Name: "x", Type: env.intType},
						{Name: "x", Type: env.intType},
					},
				})
				return err
			},
		},
		{
			name: "invalid field type",
			fn: func() error {
				_, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{
					Name:   "BadField",
					Fields: []swiftproto.Field{{Name: "x"}},
				})
				return err
			},
		},
		{
			name: "nil runtime RegisterConformance",
			fn: func() error {
				_, err := swiftproto.RegisterConformance(nil, swiftproto.ConformanceSpec{})
				return err
			},
		},
		{
			name: "nil StructType RegisterConformance",
			fn: func() error {
				_, err := swiftproto.RegisterConformance(env.rt, swiftproto.ConformanceSpec{Protocol: env.myProto})
				return err
			},
		},
		{
			name: "invalid Protocol RegisterConformance",
			fn: func() error {
				st, err := swiftproto.DefineStruct(env.rt, swiftproto.StructSpec{Name: "ValidForBadProto"})
				if err != nil {
					return nil // unexpected
				}
				_, err = swiftproto.RegisterConformance(env.rt, swiftproto.ConformanceSpec{Type: st})
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.fn(); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
