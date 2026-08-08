//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	buttonTextMangled = "7SwiftUI6ButtonVyAA4TextVG"
	localizedKeyInit  = "$s7SwiftUI18LocalizedStringKeyV13stringLiteralACSS_tcfC"
	buttonTextInit    = "$s7SwiftUI6ButtonVA2A4TextVRszrlE_6actionACyAEGAA18LocalizedStringKeyV_yyctcfC"
)

// TestT10ButtonConstruction establishes only that a stock Swift context can
// be retained by Button's thick-closure storage. It is not an event-callback
// proof: stock SwiftUI exposes no direct tap driver for this Button.
func TestT10ButtonConstruction(t *testing.T) {
	onMain(t, func(t *testing.T) {
		rt := openSwiftUI(t)
		if err := rt.Load(swiftFoundationPath); err != nil {
			t.Fatal(err)
		}
		decoderInit, err := rt.Symbol("$s10Foundation11JSONDecoderCACycfC")
		if err != nil {
			t.Fatal(err)
		}
		decoderType, err := rt.TypeByMangledName("10Foundation11JSONDecoderC")
		if err != nil {
			t.Fatal(err)
		}
		context, err := swiftcall.Invoke(decoderInit, decoderType.Pointer(), 0, nil)
		if err != nil || context.R1 == 0 {
			t.Fatalf("JSONDecoder.init: %#x, %v", context.R1, err)
		}
		defer rt.Release(context.R1)
		if os.Getenv("SWIFTUI_T10_RELEASE_EARLY") == "1" {
			defer fmt.Fprintln(os.Stderr, "swiftgo T10 release-early mutation active")
		} else if _, err := rt.Retain(context.R1); err != nil {
			t.Fatal(err)
		}

		keyInit, err := rt.Symbol(localizedKeyInit)
		if err != nil {
			t.Fatal(err)
		}
		s, err := swiftstring.FromUTF8("callback")
		if err != nil {
			t.Fatal(err)
		}
		key, err := swiftcall.Invoke(keyInit, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(s.CountAndFlags)), swiftcall.Int(s.Object)})
		if err != nil {
			t.Fatal(err)
		}
		buttonType, err := rt.TypeByMangledName(buttonTextMangled)
		if err != nil {
			t.Fatal(err)
		}
		button, err := swiftruntime.NewManagedValue(buttonType)
		if err != nil {
			t.Fatal(err)
		}
		defer button.Destroy()
		init, err := rt.Symbol(buttonTextInit)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := swiftcall.Invoke(init, 0, uintptr(button.Pointer()), []swiftcall.Arg{
			swiftcall.Int(key.R1), swiftcall.Int(key.R2), swiftcall.Int(key.R3), swiftcall.Int(key.R4),
			swiftcall.Int(t10ButtonCallbackAddress()), swiftcall.Int(context.R1),
		}); err != nil {
			t.Fatalf("Button.init(_:action:): %v", err)
		}
		button.SetInitialized()
		runtime.GC()
	})
}

func TestT10ButtonConstructionMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT10ButtonConstruction$", "-test.timeout=10s")
	cmd.Env = append(os.Environ(),
		"SWIFTUI_T10_RELEASE_EARLY=1",
		"MallocScribble=1",
		"MallocNanoZone=0",
		"DYLD_INSERT_LIBRARIES=/usr/lib/libgmalloc.dylib",
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("release-early mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo T10 release-early mutation active")) {
		t.Fatalf("release-early mutation failed before its ownership assertion: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("release-early mutation timed out: %s", out)
	}
}

func directT10ButtonAnyView(t *testing.T, rt *swiftruntime.Runtime, callback uintptr) (*swiftruntime.ManagedValue, uintptr) {
	t.Helper()
	if err := rt.Load(swiftFoundationPath); err != nil {
		t.Fatal(err)
	}
	decoderInit, err := rt.Symbol("$s10Foundation11JSONDecoderCACycfC")
	if err != nil {
		t.Fatal(err)
	}
	decoderType, err := rt.TypeByMangledName("10Foundation11JSONDecoderC")
	if err != nil {
		t.Fatal(err)
	}
	context, err := swiftcall.Invoke(decoderInit, decoderType.Pointer(), 0, nil)
	if err != nil || context.R1 == 0 {
		t.Fatalf("JSONDecoder.init: %#x, %v", context.R1, err)
	}
	if _, err := rt.Retain(context.R1); err != nil {
		t.Fatal(err)
	}
	keyInit, err := rt.Symbol(localizedKeyInit)
	if err != nil {
		t.Fatal(err)
	}
	s, err := swiftstring.FromUTF8("callback")
	if err != nil {
		t.Fatal(err)
	}
	key, err := swiftcall.Invoke(keyInit, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(s.CountAndFlags)), swiftcall.Int(s.Object)})
	if err != nil {
		t.Fatal(err)
	}
	buttonType, err := rt.TypeByMangledName(buttonTextMangled)
	if err != nil {
		t.Fatal(err)
	}
	button, err := swiftruntime.NewManagedValue(buttonType)
	if err != nil {
		t.Fatal(err)
	}
	init, err := rt.Symbol(buttonTextInit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(init, 0, uintptr(button.Pointer()), []swiftcall.Arg{
		swiftcall.Int(key.R1), swiftcall.Int(key.R2), swiftcall.Int(key.R3), swiftcall.Int(key.R4),
		swiftcall.Int(callback), swiftcall.Int(context.R1),
	}); err != nil {
		t.Fatalf("Button.init(_:action:): %v", err)
	}
	button.SetInitialized()
	view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		t.Fatal(err)
	}
	witness, ok := buttonType.Conformance(view)
	if !ok {
		t.Fatal("Button<Text> does not conform to View")
	}
	anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		t.Fatal(err)
	}
	anyInit, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
	if err != nil {
		t.Fatal(err)
	}
	result, err := swiftcall.Invoke(anyInit, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(button.Pointer())), swiftcall.Int(buttonType.Pointer()), swiftcall.Int(witness),
	})
	if err != nil || result.R1 == 0 {
		t.Fatalf("AnyView.init(Button): %#x, %v", result.R1, err)
	}
	button.Discard()
	any, err := swiftruntime.NewManagedValue(anyType)
	if err != nil {
		t.Fatal(err)
	}
	*(*uintptr)(any.Pointer()) = result.R1
	any.SetInitialized()
	return any, context.R1
}
