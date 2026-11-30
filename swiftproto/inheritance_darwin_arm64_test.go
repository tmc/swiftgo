//go:build darwin && arm64

package swiftproto_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/internal/machoexport"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftproto"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const inheritFixtureSource = `
import Foundation

public protocol BaseProto {
	func baseValue() -> Int
}

public protocol SubProto: BaseProto {
	associatedtype AssocObj: NSObject
	func subValue() -> Int
	func makeObj() -> AssocObj
}

public func callBaseViaSub<T: SubProto>(_ x: T) -> Int {
	return x.baseValue() + x.subValue()
}

public func describeAssocObj<T: SubProto>(_ x: T) -> String {
	let obj = x.makeObj()
	return "\(T.AssocObj.self):\(type(of: obj))"
}
`

func findExport(t *testing.T, dylibPath, prefix, contains, suffix string) string {
	t.Helper()
	exports, err := machoexport.ReadImage(dylibPath, prefix)
	if err != nil {
		t.Fatalf("ReadImage(%s): %v", prefix, err)
	}
	for _, exp := range exports {
		if strings.Contains(exp.Name, contains) && strings.HasSuffix(exp.Name, suffix) {
			return strings.TrimPrefix(exp.Name, "_")
		}
	}
	t.Fatalf("export matching prefix=%q contains=%q suffix=%q not found", prefix, contains, suffix)
	return ""
}

func TestInheritedProtocolAndObjCAssocType(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "InheritMod.swift")
	if err := os.WriteFile(srcPath, []byte(inheritFixtureSource), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	built, err := fixture.BuildAs("InheritMod", srcPath, "-enable-library-evolution")
	if err != nil {
		fixture.SkipOrFail(t, "build InheritMod: %v", err)
	}
	dylibPath := filepath.Join(built, "libInheritMod.dylib")

	img, err := swiftcall.Open(dylibPath)
	if err != nil {
		t.Fatalf("swiftcall.Open: %v", err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	defer rt.Close()
	if err := rt.Load(dylibPath); err != nil {
		t.Fatalf("rt.Load: %v", err)
	}

	// Dynamically register an ObjC NSObject subclass (just like a dynamic
	// FSUnaryFileSystem subclass) and obtain its Swift ObjC-class metadata.
	libObjC, err := dl.Dlopen("/usr/lib/libobjc.A.dylib", dl.RTLD_LAZY|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen libobjc: %v", err)
	}
	objcGetClass, err := dl.Dlsym(libObjC, "objc_getClass")
	if err != nil {
		t.Fatalf("dlsym objc_getClass: %v", err)
	}
	objcAllocPair, err := dl.Dlsym(libObjC, "objc_allocateClassPair")
	if err != nil {
		t.Fatalf("dlsym objc_allocateClassPair: %v", err)
	}
	objcRegisterPair, err := dl.Dlsym(libObjC, "objc_registerClassPair")
	if err != nil {
		t.Fatalf("dlsym objc_registerClassPair: %v", err)
	}

	nsObjectName := append([]byte("NSObject"), 0)
	var a [7]uintptr
	a[0] = uintptr(unsafe.Pointer(&nsObjectName[0]))
	nsObjectCls, _, _, _, err := swiftcall.Call(objcGetClass, 0, &a, 1)
	if err != nil || nsObjectCls == 0 {
		t.Fatalf("objc_getClass(NSObject) = (%#x, %v)", nsObjectCls, err)
	}

	dynName := append([]byte("SwiftProtoDynObjCSubclass"), 0)
	a[0] = uintptr(unsafe.Pointer(&dynName[0]))
	dynCls, _, _, _, err := swiftcall.Call(objcGetClass, 0, &a, 1)
	if err != nil {
		t.Fatalf("objc_getClass(dyn): %v", err)
	}
	if dynCls == 0 {
		a[0] = nsObjectCls
		a[1] = uintptr(unsafe.Pointer(&dynName[0]))
		a[2] = 0
		dynCls, _, _, _, err = swiftcall.Call(objcAllocPair, 0, &a, 3)
		if err != nil || dynCls == 0 {
			t.Fatalf("objc_allocateClassPair = (%#x, %v)", dynCls, err)
		}
		a[0] = dynCls
		if _, _, _, _, err := swiftcall.Call(objcRegisterPair, 0, &a, 1); err != nil {
			t.Fatalf("objc_registerClassPair: %v", err)
		}
	}

	dynType, err := rt.TypeForObjCClass(dynCls)
	if err != nil {
		t.Fatalf("TypeForObjCClass: %v", err)
	}
	if dynType.Kind() != swiftruntime.KindObjCClassWrapper {
		t.Fatalf("dynType.Kind() = %v, want KindObjCClassWrapper", dynType.Kind())
	}

	// Synthesize a Swift struct conforming to both BaseProto and SubProto.
	st, err := swiftproto.DefineStruct(rt, swiftproto.StructSpec{
		Module: "InheritTest",
		Name:   "GoSubImpl",
	})
	if err != nil {
		t.Fatalf("DefineStruct: %v", err)
	}

	baseProtoSym := findExport(t, dylibPath, "_$s10InheritMod", "9BaseProtoMp", "Mp")
	baseProto, err := rt.ProtocolBySymbol(baseProtoSym)
	if err != nil {
		t.Fatalf("ProtocolBySymbol(BaseProto): %v", err)
	}
	baseValReq, err := img.Symbol(findExport(t, dylibPath, "_$s10InheritMod", "baseValue", "Tq"))
	if err != nil {
		t.Fatalf("Symbol(baseValue Tq): %v", err)
	}

	baseConf, err := swiftproto.RegisterConformance(rt, swiftproto.ConformanceSpec{
		Type:     st,
		Protocol: baseProto,
		Witnesses: []swiftproto.Witness{
			swiftproto.MethodWitness(baseValReq, func(f *swiftproto.Frame) {
				f.X[0] = 100
			}),
		},
	})
	if err != nil {
		t.Fatalf("RegisterConformance(BaseProto): %v", err)
	}
	defer baseConf.Close()

	subProtoSym := findExport(t, dylibPath, "_$s10InheritMod", "8SubProtoMp", "Mp")
	subProto, err := rt.ProtocolBySymbol(subProtoSym)
	if err != nil {
		t.Fatalf("ProtocolBySymbol(SubProto): %v", err)
	}
	baseProtoReq, err := img.Symbol(findExport(t, dylibPath, "_$s10InheritMod", "SubProto", "Tb"))
	if err != nil {
		t.Fatalf("Symbol(BaseProto Tb): %v", err)
	}
	assocObjReq, err := img.Symbol(findExport(t, dylibPath, "_$s", "AssocObj", "Tl"))
	if err != nil {
		t.Fatalf("Symbol(AssocObj Tl): %v", err)
	}
	subValReq, err := img.Symbol(findExport(t, dylibPath, "_$s10InheritMod", "subValue", "Tq"))
	if err != nil {
		t.Fatalf("Symbol(subValue Tq): %v", err)
	}
	makeObjReq, err := img.Symbol(findExport(t, dylibPath, "_$s10InheritMod", "makeObj", "Tq"))
	if err != nil {
		t.Fatalf("Symbol(makeObj Tq): %v", err)
	}

	// Create a live instance of our dynamic ObjC subclass to return from makeObj().
	selRegister, err := dl.Dlsym(libObjC, "sel_registerName")
	if err != nil {
		t.Fatalf("dlsym sel_registerName: %v", err)
	}
	objcMsgSend, err := dl.Dlsym(libObjC, "objc_msgSend")
	if err != nil {
		t.Fatalf("dlsym objc_msgSend: %v", err)
	}
	newName := append([]byte("new"), 0)
	a[0] = uintptr(unsafe.Pointer(&newName[0]))
	newSel, _, _, _, err := swiftcall.Call(selRegister, 0, &a, 1)
	if err != nil || newSel == 0 {
		t.Fatalf("sel_registerName(new) = (%#x, %v)", newSel, err)
	}

	subConf, err := swiftproto.RegisterConformance(rt, swiftproto.ConformanceSpec{
		Type:     st,
		Protocol: subProto,
		Witnesses: []swiftproto.Witness{
			swiftproto.BaseProtocolWitness(baseProtoReq, baseConf.WitnessTable()),
			swiftproto.AssociatedTypeWitness(assocObjReq, dynType),
			swiftproto.MethodWitness(subValReq, func(f *swiftproto.Frame) {
				f.X[0] = 23
			}),
			swiftproto.MethodWitness(makeObjReq, func(f *swiftproto.Frame) {
				var ma [7]uintptr
				ma[0] = dynCls
				ma[1] = newSel
				obj, _, _, _, err := swiftcall.Call(objcMsgSend, 0, &ma, 2)
				if err != nil {
					t.Errorf("objc_msgSend(new): %v", err)
					return
				}
				f.X[0] = obj
			}),
		},
	})
	if err != nil {
		t.Fatalf("RegisterConformance(SubProto): %v", err)
	}
	defer subConf.Close()

	// 1. Verify BaseProtocol inheritance works through SubProto witness table.
	callBaseSym, err := img.Symbol(findExport(t, dylibPath, "_$s10InheritMod", "callBaseViaSub", "F"))
	if err != nil {
		t.Fatalf("Symbol(callBaseViaSub): %v", err)
	}
	var dummy byte
	r, err := swiftcall.Invoke(callBaseSym, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(&dummy))),
		swiftcall.Int(st.Type().Pointer()),
		swiftcall.Int(subConf.WitnessTable()),
	})
	if err != nil {
		t.Fatalf("Invoke(callBaseViaSub): %v", err)
	}
	if int(r.R1) != 123 {
		t.Fatalf("callBaseViaSub = %d, want 123 (100 + 23)", int(r.R1))
	}

	// 2. Verify AssociatedType bound to dynamic ObjC subclass works end-to-end.
	descSym, err := img.Symbol(findExport(t, dylibPath, "_$s10InheritMod", "describeAssocObj", "F"))
	if err != nil {
		t.Fatalf("Symbol(describeAssocObj): %v", err)
	}
	r2, err := swiftcall.Invoke(descSym, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(&dummy))),
		swiftcall.Int(st.Type().Pointer()),
		swiftcall.Int(subConf.WitnessTable()),
	})
	if err != nil {
		t.Fatalf("Invoke(describeAssocObj): %v", err)
	}
	s := swiftstring.String{CountAndFlags: uint64(r2.R1), Object: r2.R2}
	defer s.Release()
	gotDesc, err := s.UTF8()
	if err != nil {
		t.Fatalf("s.UTF8: %v", err)
	}
	const wantDesc = "SwiftProtoDynObjCSubclass:SwiftProtoDynObjCSubclass"
	if gotDesc != wantDesc {
		t.Fatalf("describeAssocObj = %q, want %q", gotDesc, wantDesc)
	}
}
