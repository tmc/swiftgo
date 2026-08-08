//go:build darwin && arm64

package swiftuiprobe

import (
	"errors"
	"os"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const swiftUIPath = "/System/Library/Frameworks/SwiftUI.framework/SwiftUI"

func openSwiftUI(t *testing.T) *swiftruntime.Runtime {
	t.Helper()
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("open Swift runtime: %v", err)
	}
	t.Cleanup(rt.Close)
	if err := rt.Load(swiftUIPath); err != nil {
		t.Fatalf("load SwiftUI: %v", err)
	}
	return rt
}

// TestE0LoadSwiftUI proves the framework spelling used by every later probe.
func TestE0LoadSwiftUI(t *testing.T) {
	onMain(t, func(t *testing.T) {
		rt := openSwiftUI(t)
		if _, err := rt.Symbol("$s7SwiftUI9EmptyViewVACycfC"); err != nil {
			t.Fatalf("resolve EmptyView.init: %v", err)
		}
	})
}

// TestE1Conformance is E1's kill-criterion call. Do not replace it with a
// witness-table symbol lookup: direct runtime discovery is the capability
// every direct SwiftUI generic call needs.
func TestE1Conformance(t *testing.T) {
	onMain(t, func(t *testing.T) {
		rt := openSwiftUI(t)
		empty, err := rt.TypeByMangledName("7SwiftUI9EmptyViewV")
		if err != nil {
			t.Fatalf("EmptyView metadata: %v", err)
		}
		view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
		if err != nil {
			t.Fatalf("View protocol: %v", err)
		}
		witness, ok := empty.Conformance(view)
		if !ok || witness == 0 {
			t.Fatalf("EmptyView: View conformance = (%#x, %t), want a witness table", witness, ok)
		}

		anyView, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
		if err != nil {
			t.Fatalf("AnyView metadata: %v", err)
		}
		if layout := anyView.Layout(); layout.Size == 0 || layout.Stride == 0 {
			t.Fatalf("AnyView layout = %+v, want a materialized value layout", layout)
		} else {
			t.Logf("EmptyView: View witness %#x; AnyView layout %+v", witness, layout)
		}
	})
}

func TestE1SymbolsResolve(t *testing.T) {
	onMain(t, func(t *testing.T) {
		rt := openSwiftUI(t)
		for _, symbol := range []string{
			"$s7SwiftUI9EmptyViewVACycfC",
			"$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC",
		} {
			if _, err := rt.Symbol(symbol); err != nil {
				if errors.Is(err, swiftruntime.ErrNotFound) {
					t.Fatalf("SwiftUI did not export %s", symbol)
				}
				t.Fatalf("resolve %s: %v", symbol, err)
			}
		}
	})
}

// TestE1GenericDispatch constructs AnyView(EmptyView()) without compiled Swift
// on the call path. An addressable zero-size value still occupies the generic
// parameter position: Swift lowers the unspecialized parameter indirectly.
// Metadata and the View witness table follow it. AnyView is one word on the
// measured target and returns in x0.
//
// This test proves E1 steps 5 and 6, but deliberately is not its render
// oracle. SwiftUI's bridge expects an opaque Box<AnyView>, whose allocation
// convention is bridge-private and must not be guessed from Go.
func TestE1GenericDispatch(t *testing.T) {
	onMain(t, func(t *testing.T) {
		rt := openSwiftUI(t)
		empty, err := rt.TypeByMangledName("7SwiftUI9EmptyViewV")
		if err != nil {
			t.Fatalf("EmptyView metadata: %v", err)
		}
		view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
		if err != nil {
			t.Fatalf("View protocol: %v", err)
		}
		witness, ok := empty.Conformance(view)
		if !ok {
			t.Fatal("EmptyView does not conform to View")
		}
		anyView, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
		if err != nil {
			t.Fatalf("AnyView metadata: %v", err)
		}
		layout := anyView.Layout()
		if layout.Size != unsafe.Sizeof(uintptr(0)) || layout.Stride != unsafe.Sizeof(uintptr(0)) {
			t.Skipf("AnyView layout = %+v; direct one-word result handling is not measured", layout)
		}
		init, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
		if err != nil {
			t.Fatalf("resolve AnyView.init: %v", err)
		}
		var args []swiftcall.Arg
		var zero *byte
		var pinner runtime.Pinner
		if os.Getenv("SWIFTUI_E1_BAD_ARGUMENT_ORDER") == "1" {
			// Deliberately omit the indirect value slot. The mutation test runs
			// this in a subprocess because the Swift entry point faults rather
			// than returning a recoverable error.
			args = []swiftcall.Arg{swiftcall.Int(empty.Pointer()), swiftcall.Int(witness)}
		} else {
			zero = new(byte)
			pinner.Pin(zero)
			args = []swiftcall.Arg{
				swiftcall.Int(uintptr(unsafe.Pointer(zero))),
				swiftcall.Int(empty.Pointer()),
				swiftcall.Int(witness),
			}
		}
		result, err := swiftcall.Invoke(init, 0, 0, args)
		if zero != nil {
			pinner.Unpin()
			runtime.KeepAlive(zero)
		}
		if err != nil {
			t.Fatalf("AnyView.init: %v", err)
		}
		if result.R1 == 0 {
			t.Fatal("AnyView.init returned a nil one-word value")
		}

		value, err := swiftruntime.NewManagedValue(anyView)
		if err != nil {
			t.Fatalf("allocate AnyView: %v", err)
		}
		*(*uintptr)(value.Pointer()) = result.R1
		value.SetInitialized()
		if err := value.Destroy(); err != nil {
			t.Fatalf("destroy AnyView: %v", err)
		}
	})
}
