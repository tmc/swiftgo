//go:build darwin && arm64

package swiftruntime_test

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// errorValueResult mirrors swift::ErrorValueResult from
// swift/include/swift/Runtime/Error.h:56-60: value, type, errorConformance.
type errorValueResult struct {
	value          uintptr
	typ            uintptr
	errorConformer uintptr
}

func coreSymbol(t *testing.T, name string) uintptr {
	t.Helper()
	handle, err := dl.Dlopen("/usr/lib/swift/libswiftCore.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen libswiftCore: %v", err)
	}
	sym, err := dl.Dlsym(handle, name)
	if err != nil {
		t.Fatalf("Dlsym(%s): %v", name, err)
	}
	return sym
}

func defaultSymbol(t *testing.T, name string) uintptr {
	t.Helper()
	sym, err := dl.Dlsym(dl.RTLD_DEFAULT, name)
	if err != nil {
		t.Fatalf("Dlsym(%s): %v", name, err)
	}
	return sym
}

func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// cstring reads a NUL-terminated C string out of the process at p. It is only
// used on pointers the Swift runtime returned, which are process-lifetime.
func cstring(p uintptr) string {
	if p == 0 {
		return ""
	}
	base := rawPointer(p)
	var n int
	for ; n < 1<<16; n++ {
		if *(*byte)(unsafe.Add(base, n)) == 0 {
			break
		}
	}
	return string(unsafe.Slice((*byte)(base), n))
}

// throwFixture calls a throwing top-level fixture function and returns the
// error box from x21. The box is owned by the caller at +1.
func throwFixture(t *testing.T, symbol string, code int) uintptr {
	t.Helper()
	fn := fixtureSymbol(t, symbol)
	args := [7]uintptr{uintptr(code)}
	_, _, _, errSlot, err := swiftcall.Call(fn, 0, &args, 1)
	if err != nil {
		t.Fatalf("Call(%s): %v", symbol, err)
	}
	if errSlot == 0 {
		t.Fatalf("Call(%s, %d): x21 is zero, expected a thrown error", symbol, code)
	}
	return errSlot
}

// getErrorValue calls swift_getErrorValue on an error box. The scratch word and
// the out struct are pinned: swiftcall pins only the argument block, so Go
// memory an argument addresses must be pinned by the caller.
func getErrorValue(t *testing.T, errBox uintptr) errorValueResult {
	t.Helper()
	fn := coreSymbol(t, "swift_getErrorValue")

	var scratch uintptr
	var out errorValueResult
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&scratch)
	pin.Pin(&out)

	// swift_getErrorValue is plain C convention (no SWIFT_CC(swift) on its
	// declaration in Error.h:62-65), so there is no self register.
	args := [7]uintptr{errBox, uintptr(unsafe.Pointer(&scratch)), uintptr(unsafe.Pointer(&out))}
	if _, _, _, _, err := swiftcall.Call(fn, 0, &args, 3); err != nil {
		t.Fatalf("swift_getErrorValue: %v", err)
	}
	runtime.KeepAlive(&scratch)
	runtime.KeepAlive(&out)
	return out
}

// swiftTypeName calls swift_getTypeName(type, qualified) and decodes the
// (pointer, length) pair it returns in x0/x1.
func swiftTypeName(t *testing.T, metadata uintptr, qualified bool) string {
	t.Helper()
	fn := coreSymbol(t, "swift_getTypeName")
	q := uintptr(0)
	if qualified {
		q = 1
	}
	args := [7]uintptr{metadata, q}
	ptr, length, _, _, err := swiftcall.Call(fn, 0, &args, 2)
	if err != nil {
		t.Fatalf("swift_getTypeName: %v", err)
	}
	if ptr == 0 || length == 0 {
		t.Fatalf("swift_getTypeName returned (%#x, %d)", ptr, length)
	}
	return string(unsafe.Slice((*byte)(rawPointer(ptr)), int(length)))
}

func errorRelease(t *testing.T, errBox uintptr) {
	t.Helper()
	fn := coreSymbol(t, "swift_errorRelease")
	args := [7]uintptr{errBox}
	if _, _, _, _, err := swiftcall.Call(fn, 0, &args, 1); err != nil {
		t.Fatalf("swift_errorRelease: %v", err)
	}
}

func errorRetain(t *testing.T, errBox uintptr) uintptr {
	t.Helper()
	fn := coreSymbol(t, "swift_errorRetain")
	args := [7]uintptr{errBox}
	r1, _, _, _, err := swiftcall.Call(fn, 0, &args, 1)
	if err != nil {
		t.Fatalf("swift_errorRetain: %v", err)
	}
	return r1
}

// TestErrorValueNativeStruct proves swift_getErrorValue decomposes a thrown
// native Swift error into a value pointer, type metadata and an Error witness
// table, and that the value pointer addresses the thrown struct's payload.
func TestErrorValueNativeStruct(t *testing.T) {
	errBox := throwFixture(t, "$s12swiftfixture17swifterrorxNativeyS2iKF", 7)
	defer errorRelease(t, errBox)

	out := getErrorValue(t, errBox)
	if out.value == 0 {
		t.Error("ErrorValueResult.value is nil")
	}
	if out.typ == 0 {
		t.Error("ErrorValueResult.type is nil")
	}
	if out.errorConformer == 0 {
		t.Error("ErrorValueResult.errorConformance is nil")
	}

	// SwifterrorxNativeError has a single stored Int, so the value pointer
	// addresses the code that was thrown.
	if got := *(*int)(rawPointer(out.value)); got != 7 {
		t.Errorf("value payload = %d, want 7", got)
	}

	// A native error's value is tail-allocated inside the box
	// (ErrorObject.h:112-123), so it must lie after the box header.
	if out.value <= errBox {
		t.Errorf("value %#x is not inside the box at %#x", out.value, errBox)
	}

	if name := swiftTypeName(t, out.typ, true); name != "swiftfixture.SwifterrorxNativeError" {
		t.Errorf("qualified type name = %q, want swiftfixture.SwifterrorxNativeError", name)
	}
	if name := swiftTypeName(t, out.typ, false); name != "SwifterrorxNativeError" {
		t.Errorf("unqualified type name = %q, want SwifterrorxNativeError", name)
	}
}

// TestErrorValuePureNSError proves the bridged-NSError branch of
// swift_getErrorValue: when the thrown value is already an NSError the box IS
// the value, so the runtime writes the box pointer into the caller's scratch
// word and returns a pointer to that scratch word as the value.
func TestErrorValuePureNSError(t *testing.T) {
	metaSym := fixtureSymbol(t, "$s12swiftfixture7CounterCMa")
	initSym := fixtureSymbol(t, "$s12swiftfixture7CounterCACycfC")
	bumpSym := fixtureSymbol(t, "$s12swiftfixture7CounterC4bump_4failS2i_SbtKFTj")

	var empty [7]uintptr
	meta, _, _, _, err := swiftcall.Call(metaSym, 0, &empty, 0)
	if err != nil {
		t.Fatalf("metadata accessor: %v", err)
	}
	inst, _, _, _, err := swiftcall.Call(initSym, meta, &empty, 0)
	if err != nil || inst == 0 {
		t.Fatalf("Counter init: %v inst=%#x", err, inst)
	}
	defer func() {
		release := coreSymbol(t, "swift_release")
		args := [7]uintptr{inst}
		swiftcall.Call(release, 0, &args, 1)
	}()

	args := [7]uintptr{5, 1}
	_, _, _, errBox, err := swiftcall.Call(bumpSym, inst, &args, 2)
	if err != nil {
		t.Fatalf("Counter.bump: %v", err)
	}
	if errBox == 0 {
		t.Fatal("Counter.bump(fail: true) did not set x21")
	}
	defer errorRelease(t, errBox)

	// The scratch word must survive the call for the returned value pointer
	// to be readable, so it is not the helper's stack temporary here.
	fn := coreSymbol(t, "swift_getErrorValue")
	var scratch uintptr
	var out errorValueResult
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&scratch)
	pin.Pin(&out)
	callArgs := [7]uintptr{errBox, uintptr(unsafe.Pointer(&scratch)), uintptr(unsafe.Pointer(&out))}
	if _, _, _, _, err := swiftcall.Call(fn, 0, &callArgs, 3); err != nil {
		t.Fatalf("swift_getErrorValue: %v", err)
	}

	if scratch != errBox {
		t.Errorf("scratch = %#x, want the box pointer %#x", scratch, errBox)
	}
	if out.value != uintptr(unsafe.Pointer(&scratch)) {
		t.Errorf("value = %#x, want the scratch address %#x", out.value, uintptr(unsafe.Pointer(&scratch)))
	}
	if out.typ == 0 || out.errorConformer == 0 {
		t.Errorf("type=%#x conformance=%#x, both must be non-nil", out.typ, out.errorConformer)
	}
	if name := swiftTypeName(t, out.typ, true); !strings.Contains(name, "NSError") {
		t.Errorf("type name = %q, want it to mention NSError", name)
	}
	runtime.KeepAlive(&scratch)
	runtime.KeepAlive(&out)
}

// objcDescription bridges a Swift error box to NSError and reads
// -localizedDescription off it. The box is passed at +1 and the returned
// NSError is the same pointer at +1 (ErrorObject.mm:482-544), so the caller
// must release exactly one reference for the one it handed in.
func objcDescription(t *testing.T, errBox uintptr) string {
	t.Helper()
	bridge := coreSymbol(t, "_swift_stdlib_bridgeErrorToNSError")
	msgSend := defaultSymbol(t, "objc_msgSend")
	selReg := defaultSymbol(t, "sel_registerName")

	sel := func(name string) uintptr {
		b := append([]byte(name), 0)
		var pin runtime.Pinner
		defer pin.Unpin()
		pin.Pin(&b[0])
		args := [7]uintptr{uintptr(unsafe.Pointer(&b[0]))}
		s, _, _, _, err := swiftcall.Call(selReg, 0, &args, 1)
		if err != nil {
			t.Fatalf("sel_registerName(%s): %v", name, err)
		}
		return s
	}

	// Hand the bridge its own +1 reference so the caller's stays balanced.
	errorRetain(t, errBox)
	args := [7]uintptr{errBox}
	ns, _, _, _, err := swiftcall.Call(bridge, 0, &args, 1)
	if err != nil {
		t.Fatalf("_swift_stdlib_bridgeErrorToNSError: %v", err)
	}
	if ns == 0 {
		t.Fatal("bridge returned nil")
	}
	defer errorRelease(t, ns)

	descArgs := [7]uintptr{ns, sel("localizedDescription")}
	str, _, _, _, err := swiftcall.Call(msgSend, 0, &descArgs, 2)
	if err != nil {
		t.Fatalf("objc_msgSend(localizedDescription): %v", err)
	}
	if str == 0 {
		t.Fatal("localizedDescription returned nil")
	}
	utf8Args := [7]uintptr{str, sel("UTF8String")}
	cp, _, _, _, err := swiftcall.Call(msgSend, 0, &utf8Args, 2)
	if err != nil {
		t.Fatalf("objc_msgSend(UTF8String): %v", err)
	}
	return cstring(cp)
}

// TestErrorDescriptionViaNSErrorBridge proves a human-readable string can be
// obtained from a thrown error box using only dlsym'd runtime entry points:
// the bridge reaches the LocalizedError conformance when the thrown type has
// one, and falls back to a domain/code rendering that still names the type
// when it does not. No witness table requirement index is involved.
func TestErrorDescriptionViaNSErrorBridge(t *testing.T) {
	t.Run("LocalizedError", func(t *testing.T) {
		errBox := throwFixture(t, "$s12swiftfixture20swifterrorxLocalizedyS2iKF", 9)
		defer errorRelease(t, errBox)
		got := objcDescription(t, errBox)
		if want := "swifterrorx failed with code 9"; got != want {
			t.Errorf("localizedDescription = %q, want %q", got, want)
		}
	})

	t.Run("PlainError", func(t *testing.T) {
		errBox := throwFixture(t, "$s12swiftfixture17swifterrorxNativeyS2iKF", 4)
		defer errorRelease(t, errBox)
		got := objcDescription(t, errBox)
		// Without a LocalizedError conformance the bridge yields the default
		// NSError rendering, whose domain is the mangled type name.
		if !strings.Contains(got, "SwifterrorxNativeError") {
			t.Errorf("localizedDescription = %q, want it to name the thrown type", got)
		}
	})
}

// TestErrorBoxSurvivesBalancedBridge proves the retain/release accounting in
// objcDescription is balanced: after bridging and releasing, the box is still
// alive and swift_getErrorValue still decomposes it.
func TestErrorBoxSurvivesBalancedBridge(t *testing.T) {
	errBox := throwFixture(t, "$s12swiftfixture17swifterrorxNativeyS2iKF", 11)
	defer errorRelease(t, errBox)

	if got := objcDescription(t, errBox); got == "" {
		t.Fatal("empty description")
	}
	out := getErrorValue(t, errBox)
	if got := *(*int)(rawPointer(out.value)); got != 11 {
		t.Errorf("payload after bridge = %d, want 11", got)
	}
}
