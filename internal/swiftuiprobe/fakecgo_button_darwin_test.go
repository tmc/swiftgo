//go:build darwin && arm64 && fakecgoprobe

package swiftuiprobe

import (
	"fmt"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	swiftFoundationPath = "/System/Library/Frameworks/Foundation.framework/Foundation"
	buttonTextMangled   = "7SwiftUI6ButtonVyAA4TextVG"
	localizedKeyInit    = "$s7SwiftUI18LocalizedStringKeyV13stringLiteralACSS_tcfC"
	buttonTextInit      = "$s7SwiftUI6ButtonVA2A4TextVRszrlE_6actionACyAEGAA18LocalizedStringKeyV_yyctcfC"
)

// TestFakeCGOButtonAction proves that a SwiftUI Button action callback can be
// routed through purego.NewCallback when CGO_ENABLED=0 (using fakecgo).
func TestFakeCGOButtonAction(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	defer rt.Close()

	if err := rt.Load("/System/Library/Frameworks/SwiftUI.framework/SwiftUI"); err != nil {
		t.Fatalf("load SwiftUI: %v", err)
	}
	if err := rt.Load(swiftFoundationPath); err != nil {
		t.Fatalf("load Foundation: %v", err)
	}

	decoderInit, err := rt.Symbol("$s10Foundation11JSONDecoderCACycfC")
	if err != nil {
		t.Fatalf("JSONDecoder.init symbol: %v", err)
	}
	decoderType, err := rt.TypeByMangledName("10Foundation11JSONDecoderC")
	if err != nil {
		t.Fatalf("JSONDecoder type: %v", err)
	}
	context, err := swiftcall.Invoke(decoderInit, decoderType.Pointer(), 0, nil)
	if err != nil || context.R1 == 0 {
		t.Fatalf("JSONDecoder.init: %#x, %v", context.R1, err)
	}
	defer rt.Release(context.R1)
	if _, err := rt.Retain(context.R1); err != nil {
		t.Fatalf("Retain context: %v", err)
	}

	keyInit, err := rt.Symbol(localizedKeyInit)
	if err != nil {
		t.Fatalf("LocalizedStringKey.init symbol: %v", err)
	}
	s, err := swiftstring.FromUTF8("fakecgo_button")
	if err != nil {
		t.Fatalf("swiftstring.FromUTF8: %v", err)
	}
	key, err := swiftcall.Invoke(keyInit, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(s.CountAndFlags)), swiftcall.Int(s.Object)})
	if err != nil {
		t.Fatalf("LocalizedStringKey.init invoke: %v", err)
	}

	buttonType, err := rt.TypeByMangledName(buttonTextMangled)
	if err != nil {
		t.Fatalf("Button<Text> type: %v", err)
	}
	button, err := swiftruntime.NewManagedValue(buttonType)
	if err != nil {
		t.Fatalf("NewManagedValue Button: %v", err)
	}
	defer button.Destroy()

	init, err := rt.Symbol(buttonTextInit)
	if err != nil {
		t.Fatalf("Button.init symbol: %v", err)
	}

	var actionCounter int
	cb := purego.NewCallback(func() {
		actionCounter++
	})

	if _, err := swiftcall.Invoke(init, 0, uintptr(button.Pointer()), []swiftcall.Arg{
		swiftcall.Int(key.R1), swiftcall.Int(key.R2), swiftcall.Int(key.R3), swiftcall.Int(key.R4),
		swiftcall.Int(cb), swiftcall.Int(context.R1),
	}); err != nil {
		t.Fatalf("Button.init(_:action:): %v", err)
	}
	button.SetInitialized()

	// Extract closure function pointer & context stored in Button struct layout.
	// Button<Text> layout: LocalizedStringKey (4 words) + action closure (2 words: fn, context)
	buttonPtr := button.Pointer()
	words := (*[8]uintptr)(unsafe.Pointer(buttonPtr))
	fnPtr := words[1]
	ctxPtr := words[2]

	if fnPtr != cb {
		t.Fatalf("extracted action fnPtr = %#x, want %#x (cb)", fnPtr, cb)
	}
	if ctxPtr != context.R1 {
		t.Fatalf("extracted action ctxPtr = %#x, want %#x (context)", ctxPtr, context.R1)
	}

	// Invoke the callback directly via purego.SyscallN (simulating foreign execution of action.fn)
	purego.SyscallN(fnPtr)

	if actionCounter == 0 {
		t.Fatalf("actionCounter = 0 after callback invocation, want > 0")
	}

	fmt.Printf("SUCCESS: fakecgo button action callback passed! actionCounter = %d\n", actionCounter)
}
