//go:build darwin && arm64 && d2b3probe

package swiftobjc

import (
	"testing"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// D2b-3 asks whether Go can realize an Objective-C class at runtime that
// compiled Swift will accept as a conformer to an @objc protocol. This file
// measures that and asserts nothing about the generator; it is the evidence
// half, run on its own before anything is emitted, because a negative answer
// refutes the slice rather than complicating it.
//
// The fixture already carries the shape and already refuses it for exactly the
// mechanism under test: internal/fixture/fixture.swift declares
//
//	@objc public protocol T2axObjC { func t2axObjCCode() -> Int }
//	public func t2axCallObjC(_ v: any T2axObjC) -> Int { return v.t2axObjCCode() }
//
// The open question is what `any T2axObjC` costs at the boundary. If it is a
// bare object reference, a class built with objc_allocateClassPair and
// class_addMethod is enough. If Swift consults class_conformsToProtocol or
// wants the compiler-emitted Protocol object, Go has to FIND that object -- and
// nm reports __PROTOCOL__TtP12swiftfixture8T2axObjC_ as a LOCAL symbol, so
// dlsym cannot. Whether objc_getProtocol reaches it by name anyway is the first
// thing measured here.
//
// Run with: go test -tags d2b3probe -run TestD2b3 -v ./swiftobjc/

// t2axCallObjCSym is the Swift entry taking `any T2axObjC` and returning Int.
const t2axCallObjCSym = "$s12swiftfixture12t2axCallObjCySiAA04T2axD1C_pF"

// objcProtocolName is the Objective-C name of the Swift @objc protocol.
const objcProtocolName = "_TtP12swiftfixture8T2axObjC_"

// realizedCode is what the Go-realized method returns. It is not a round
// number, so a zero or a stray small integer cannot be mistaken for it.
const realizedCode = 424242

// TestD2b3ProtocolObjectReachability answers the go/no-go the whole slice turns
// on, in both directions: the compiler-emitted Protocol object is a local
// symbol, so dlsym must FAIL, and the question is whether the runtime interned
// it by name at image load so objc_getProtocol can still reach it.
func TestD2b3ProtocolObjectReachability(t *testing.T) {
	h := loadFixtureImage(t)

	if sym, err := dl.Dlsym(h, "__PROTOCOL__TtP12swiftfixture8T2axObjC_"); err == nil {
		t.Logf("UNEXPECTED: dlsym reached the protocol object at %#x; nm reported "+
			"it as a local symbol", sym)
	} else {
		t.Logf("dlsym cannot reach the protocol object, as nm predicted: %v", err)
	}

	proto := getProtocol(t, objcProtocolName)
	if proto == 0 {
		t.Fatalf("objc_getProtocol(%q) returned nil: the compiler-emitted "+
			"Protocol object is reachable by neither symbol nor name, so a "+
			"Go-realized class cannot be made to answer class_conformsToProtocol",
			objcProtocolName)
	}
	t.Logf("objc_getProtocol(%q) = %#x", objcProtocolName, proto)
}

// TestD2b3SwiftAcceptsARealizedClass is the measurement. Go builds a class,
// adds the protocol's one requirement, registers it, instantiates it, and hands
// the instance to compiled Swift as `any T2axObjC`. Swift calls the requirement
// by selector; the value that comes back is the discriminator.
func TestD2b3SwiftAcceptsARealizedClass(t *testing.T) {
	h := loadFixtureImage(t)
	obj := realizeConformer(t, "GoT2axConformer_accept", true)

	call := fixtureSym(t, h, t2axCallObjCSym)
	var args [7]uintptr
	args[0] = obj
	got, _, _, _, err := swiftcall.Call(call, 0, &args, 0)
	if err != nil {
		t.Fatalf("t2axCallObjC: %v", err)
	}
	if int(got) != realizedCode {
		t.Fatalf("t2axCallObjC returned %d, want %d: Swift did not reach the "+
			"Go-realized method", int(got), realizedCode)
	}
	t.Logf("Swift called into a Go-realized @objc conformer and got %d", int(got))
}

// TestD2b3IsConformanceConsulted asks whether the protocol has to be attached
// at all, by realizing a class that answers the selector WITHOUT calling
// class_addProtocol. If Swift accepts it, `any T2axObjC` is a bare object
// reference and conformance is not consulted at the boundary -- which is what
// swiftgen/shape.go:455 asserts. If Swift rejects it, conformance is
// load-bearing and the slice depends on the reachability measured above.
//
// This is the discriminating control: the two outcomes mean different things
// for what the generator must emit, and a passing TestD2b3SwiftAcceptsARealized
// Class alone cannot tell them apart.
func TestD2b3IsConformanceConsulted(t *testing.T) {
	h := loadFixtureImage(t)
	obj := realizeConformer(t, "GoT2axConformer_noproto", false)

	call := fixtureSym(t, h, t2axCallObjCSym)
	var args [7]uintptr
	args[0] = obj
	got, _, _, _, err := swiftcall.Call(call, 0, &args, 0)
	if err != nil {
		t.Logf("without class_addProtocol, t2axCallObjC failed: %v", err)
		t.Log("CONFORMANCE IS LOAD-BEARING at the boundary")
		return
	}
	if int(got) == realizedCode {
		t.Log("without class_addProtocol, Swift still reached the method: " +
			"`any T2axObjC` is a bare object reference and conformance is NOT " +
			"consulted at the boundary")
		return
	}
	t.Fatalf("without class_addProtocol, t2axCallObjC returned %d, want either a "+
		"failure or %d; a third answer means the boundary is doing something "+
		"neither reading predicts", int(got), realizedCode)
}

// TestD2b3WrongEncodingIsDetectable probes the tooth the D2 row asks for --
// "register the wrong method encoding" -- BEFORE relying on it. The Objective-C
// runtime does not consult a type encoding on an ordinary objc_msgSend, so this
// mutation may well be invisible, in which case the tooth the roadmap names is
// vacuous and the encoding has to be checked by something that reads it.
func TestD2b3WrongEncodingIsDetectable(t *testing.T) {
	h := loadFixtureImage(t)
	obj := realizeConformer(t, "GoT2axConformer_badenc", true, "v@:")

	call := fixtureSym(t, h, t2axCallObjCSym)
	var args [7]uintptr
	args[0] = obj
	got, _, _, _, err := swiftcall.Call(call, 0, &args, 0)
	switch {
	case err != nil:
		t.Logf("wrong encoding \"v@:\" produced a failure: %v", err)
		t.Log("the roadmap's encoding tooth CAN be behavioural")
	case int(got) == realizedCode:
		t.Log("wrong encoding \"v@:\" changed NOTHING: the value came back " +
			"correct anyway")
		t.Log("the roadmap's encoding tooth is VACUOUS on this path and must be " +
			"checked by something that reads the encoding, e.g. " +
			"method_getTypeEncoding or a forwarding path")
	default:
		t.Logf("wrong encoding \"v@:\" returned %d, want %d", int(got), realizedCode)
	}
}

// --- helpers, all through the Objective-C runtime, no cgo ---

var (
	objcAllocateClassPair func(uintptr, string, uintptr) uintptr
	objcRegisterClassPair func(uintptr)
	classAddMethod        func(uintptr, uintptr, uintptr, string) bool
	classAddProtocol      func(uintptr, uintptr) bool
	objcGetProtocol       func(string) uintptr
	classConforms         func(uintptr, uintptr) bool
)

func loadObjCRuntime(t *testing.T) {
	t.Helper()
	if objcAllocateClassPair != nil {
		return
	}
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen libobjc: %v", err)
	}
	purego.RegisterLibFunc(&objcAllocateClassPair, lib, "objc_allocateClassPair")
	purego.RegisterLibFunc(&objcRegisterClassPair, lib, "objc_registerClassPair")
	purego.RegisterLibFunc(&classAddMethod, lib, "class_addMethod")
	purego.RegisterLibFunc(&classAddProtocol, lib, "class_addProtocol")
	purego.RegisterLibFunc(&objcGetProtocol, lib, "objc_getProtocol")
	purego.RegisterLibFunc(&classConforms, lib, "class_conformsToProtocol")
}

func getProtocol(t *testing.T, name string) uintptr {
	t.Helper()
	loadObjCRuntime(t)
	return objcGetProtocol(name)
}

// loadFixtureImage loads the fixture dylib, skipping if it is unavailable.
func loadFixtureImage(t *testing.T) uintptr {
	t.Helper()
	if libPath == "" {
		t.Skipf("fixture unavailable: %v", fixtureErr)
	}
	h, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen: %v", err)
	}
	return h
}

// realizeConformer builds an Objective-C class from Go answering
// t2axObjCCode, optionally attaching the protocol, and returns an instance.
//
// encoding defaults to "q@:" -- a long return, self, _cmd.
func realizeConformer(t *testing.T, name string, addProtocol bool, encoding ...string) uintptr {
	t.Helper()
	loadObjCRuntime(t)

	enc := "q@:"
	if len(encoding) > 0 {
		enc = encoding[0]
	}

	root, err := Class("NSObject")
	if err != nil {
		t.Fatalf("Class(NSObject): %v", err)
	}
	cls := objcAllocateClassPair(root, name, 0)
	if cls == 0 {
		t.Fatalf("objc_allocateClassPair(%s) returned nil; a name already "+
			"registered in this process would do that", name)
	}

	imp := purego.NewCallback(func(self uintptr, cmd uintptr) uintptr {
		return uintptr(realizedCode)
	})
	sel, err := Selector("t2axObjCCode")
	if err != nil {
		t.Fatalf("Selector: %v", err)
	}
	if !classAddMethod(cls, sel, imp, enc) {
		t.Fatalf("class_addMethod failed for %s", name)
	}

	if addProtocol {
		proto := objcGetProtocol(objcProtocolName)
		if proto == 0 {
			t.Skipf("objc_getProtocol(%q) returned nil, so this case cannot be "+
				"set up; see TestD2b3ProtocolObjectReachability", objcProtocolName)
		}
		if !classAddProtocol(cls, proto) {
			t.Fatalf("class_addProtocol failed for %s", name)
		}
	}

	objcRegisterClassPair(cls)

	if addProtocol {
		proto := objcGetProtocol(objcProtocolName)
		if !classConforms(cls, proto) {
			t.Fatalf("%s does not report conformance after class_addProtocol", name)
		}
	}

	// Instantiate through the runtime, not through Swift.
	allocSel, err := Selector("alloc")
	if err != nil {
		t.Fatal(err)
	}
	initSel, err := Selector("init")
	if err != nil {
		t.Fatal(err)
	}
	obj := msgSend(cls, allocSel)
	if obj == 0 {
		t.Fatalf("[%s alloc] returned nil", name)
	}
	obj = msgSend(obj, initSel)
	if obj == 0 {
		t.Fatalf("[%s init] returned nil", name)
	}
	return obj
}

// msgSend sends a zero-argument selector.
func msgSend(recv, sel uintptr) uintptr {
	var args [7]uintptr
	args[0] = recv
	args[1] = sel
	r, _, _, _, err := swiftcall.Call(msgSendFn, 0, &args, 0)
	if err != nil {
		return 0
	}
	return r
}
