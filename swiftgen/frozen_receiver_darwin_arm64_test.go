//go:build darwin && arm64

package swiftgen

import (
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

const swiftUICoreLibrary = "/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore"

// TestFrozenEventModifiersUsesX0ForSelf records the receiver convention that
// keeps frozen structs out of the current x20 receiver wrappers. The
// initializer makes EventModifiers(rawValue: 37); its rawValue getter receives
// that value in x0, not x20. The two zero reads are controls for the rejected
// convention, rather than incidental results.
func TestFrozenEventModifiersUsesX0ForSelf(t *testing.T) {
	image, err := swiftcall.Open(swiftUICoreLibrary)
	if err != nil {
		t.Fatalf("open SwiftUICore: %v", err)
	}
	metadata := frozenSymbol(t, image, "$s7SwiftUI14EventModifiersVMa")
	initializer := frozenSymbol(t, image, "$s7SwiftUI14EventModifiersV8rawValueACSi_tcfC")
	getter := frozenSymbol(t, image, "$s7SwiftUI14EventModifiersV8rawValueSivg")

	metatype, _, _, _, err := swiftcall.Call(metadata, 0, nil, 0)
	if err != nil {
		t.Fatalf("EventModifiers metadata: %v", err)
	}
	var args [7]uintptr
	args[0] = 37
	value, _, _, _, err := swiftcall.Call(initializer, metatype, &args, 1)
	if err != nil {
		t.Fatalf("EventModifiers init(rawValue:): %v", err)
	}

	x20Word, _, _, _, err := swiftcall.Call(getter, value, nil, 0)
	if err != nil {
		t.Fatalf("rawValue with x20 word: %v", err)
	}
	x20Pointer, _, _, _, err := swiftcall.Call(getter, uintptr(unsafe.Pointer(&value)), nil, 0)
	if err != nil {
		t.Fatalf("rawValue with x20 pointer: %v", err)
	}
	var getterArgs [7]uintptr
	getterArgs[0] = value
	x0, _, _, _, err := swiftcall.Call(getter, 0, &getterArgs, 1)
	if err != nil {
		t.Fatalf("rawValue with x0: %v", err)
	}

	if got := x20Word; got != 0 {
		t.Errorf("rawValue with x20 word = %d, want 0", got)
	}
	if got := x20Pointer; got != 0 {
		t.Errorf("rawValue with x20 pointer = %d, want 0", got)
	}
	if got := x0; got != 37 {
		t.Errorf("rawValue with x0 = %d, want 37", got)
	}
}

func frozenSymbol(t *testing.T, image *swiftcall.Image, name string) uintptr {
	t.Helper()
	symbol, err := image.Symbol(name)
	if err != nil {
		t.Fatalf("resolve %s: %v", name, err)
	}
	return symbol
}
