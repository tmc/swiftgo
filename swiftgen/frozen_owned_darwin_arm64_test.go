//go:build darwin && arm64

package swiftgen

import (
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// TestFrozenReceiverOwnedValue constructs a shipping frozen value, copies it
// through its value witness, destroys the original, and calls a getter on the
// surviving copy. This establishes one trivial layout, not general lowering.
func TestFrozenReceiverOwnedValue(t *testing.T) {
	image, err := swiftcall.Open(swiftUICoreLibrary)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	metadata := frozenSymbol(t, image, "$s7SwiftUI14EventModifiersVMa")
	initializer := frozenSymbol(t, image, "$s7SwiftUI14EventModifiersV8rawValueACSi_tcfC")
	getter := frozenSymbol(t, image, "$s7SwiftUI14EventModifiersV8rawValueSivg")
	metatype, _, _, _, err := swiftcall.Call(metadata, 0, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	typ, err := rt.TypeFromPointer(metatype)
	if err != nil {
		t.Fatal(err)
	}
	layout := typ.Layout()
	if layout.Size != unsafe.Sizeof(uintptr(0)) || !layout.Trivial {
		t.Fatalf("EventModifiers layout = %+v, want one trivial word", layout)
	}
	for _, want := range []uintptr{1, 37, 129} {
		original, err := swiftruntime.NewManagedValue(typ)
		if err != nil {
			t.Fatal(err)
		}
		defer original.Destroy()
		copy, err := swiftruntime.NewManagedValue(typ)
		if err != nil {
			t.Fatal(err)
		}
		defer copy.Destroy()
		args := [7]uintptr{want}
		value, _, _, _, err := swiftcall.Call(initializer, metatype, &args, 1)
		if err != nil {
			t.Fatal(err)
		}
		if value != want {
			t.Fatalf("initializer returned %d, want %d", value, want)
		}
		*(*uintptr)(original.Pointer()) = value
		original.SetInitialized()
		if err := typ.Copy(copy.Pointer(), original.Pointer()); err != nil {
			t.Fatal(err)
		}
		copy.SetInitialized()
		if err := original.Destroy(); err != nil {
			t.Fatal(err)
		}
		getterArgs := [7]uintptr{*(*uintptr)(copy.Pointer())}
		got, _, _, _, err := swiftcall.Call(getter, 0, &getterArgs, 1)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("getter on owned copy = %d, want %d", got, want)
		}
		if err := copy.Destroy(); err != nil {
			t.Fatal(err)
		}
		t.Logf("constructed, copied, read, destroyed EventModifiers(%d); size=%d trivial=%t", want, layout.Size, layout.Trivial)
	}
}
