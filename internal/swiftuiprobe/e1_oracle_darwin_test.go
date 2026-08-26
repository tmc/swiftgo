//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

type bridge struct {
	box, empty, text, button, buttonCallback, oracleHostingView, identityNew, identityBreakNew, identityResetCounter, identityForEachNew, identityKeyedForEachNew, intSelfKeyPath, observationNew, observationBreakNew, observationSet, observationViewForExisting, observationMetadata, observationValueKeyPath, observationRegistrarAddress, observationValueAddress, observationRegistrarSize, padding, paddingEdge, opacity, offset, frame, aspect, shadow, foreground, disabled, bold, italic, blur, scale, rotation, monospacedDigit, vstack, conditionalVStack, release, render uintptr
}

func openBridge(t testT) bridge {
	t.Helper()
	path := bridgePath(t)
	handle, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("load SwiftUI bridge %s: %v", path, err)
	}
	lookup := func(name string) uintptr {
		t.Helper()
		p, err := dl.Dlsym(handle, name)
		if err != nil {
			t.Fatalf("resolve bridge %s: %v", name, err)
		}
		return p
	}
	return bridge{
		box:                         lookup("SUIBoxAnyView"),
		empty:                       lookup("SUIEmptyView"),
		text:                        lookup("SUIText"),
		button:                      lookup("SUIButton"),
		buttonCallback:              lookup("SUISetButtonCallback"),
		oracleHostingView:           lookup("SUIOracleHostingView"),
		identityNew:                 lookup("SUIIdentityNew"),
		identityBreakNew:            lookup("SUIIdentityBreakNew"),
		identityResetCounter:        lookup("SUIIdentityResetCounter"),
		identityForEachNew:          lookup("SUIIdentityForEachNew"),
		identityKeyedForEachNew:     lookup("SUIIdentityKeyedForEachNew"),
		intSelfKeyPath:              lookup("SUIIntSelfKeyPath"),
		observationNew:              lookup("SUIObservationNew"),
		observationBreakNew:         lookup("SUIObservationBreakNew"),
		observationSet:              lookup("SUIObservationSet"),
		observationViewForExisting:  lookup("SUIObservationViewForExisting"),
		observationMetadata:         lookup("SUIObservationMetadata"),
		observationValueKeyPath:     lookup("SUIObservationValueKeyPath"),
		observationRegistrarAddress: lookup("SUIObservationRegistrarAddress"),
		observationValueAddress:     lookup("SUIObservationValueAddress"),
		observationRegistrarSize:    lookup("SUIObservationRegistrarSize"),
		padding:                     lookup("SUIViewPadding"),
		paddingEdge:                 lookup("SUIViewPaddingEdge"),
		opacity:                     lookup("SUIViewOpacity"),
		offset:                      lookup("SUIViewOffset"),
		frame:                       lookup("SUIViewFrame"),
		aspect:                      lookup("SUIViewAspectRatio"),
		shadow:                      lookup("SUIViewShadow"),
		foreground:                  lookup("SUIViewForegroundStyle"),
		disabled:                    lookup("SUIViewDisabled"),
		bold:                        lookup("SUIViewBold"),
		italic:                      lookup("SUIViewItalic"),
		blur:                        lookup("SUIViewBlur"),
		scale:                       lookup("SUIViewScaleEffect"),
		rotation:                    lookup("SUIViewRotationEffect"),
		monospacedDigit:             lookup("SUIViewMonospacedDigit"),
		vstack:                      lookup("SUIVStack"),
		conditionalVStack:           lookup("SUIConditionalVStack"),
		release:                     lookup("SUIRelease"),
		render:                      lookup("SUIRenderPNG"),
	}
}

func (b bridge) conditionalVStackView(t testT, first, second uintptr, branch bool) uintptr {
	t.Helper()
	which := uintptr(0)
	if branch {
		which = 1
	}
	result, err := swiftcall.Invoke(b.conditionalVStack, 0, 0, []swiftcall.Arg{
		swiftcall.Int(first), swiftcall.Int(second), swiftcall.Int(which),
	})
	if err != nil {
		t.Fatalf("SUIConditionalVStack: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIConditionalVStack returned nil")
	}
	return result.R1
}

func (b bridge) vstackView(t testT, children []uintptr) uintptr {
	t.Helper()
	if len(children) == 0 {
		t.Fatal("SUIVStack needs at least one child")
	}
	var pinner runtime.Pinner
	pinner.Pin(&children[0])
	result, err := swiftcall.Invoke(b.vstack, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(&children[0]))),
		swiftcall.Int(uintptr(len(children))),
	})
	pinner.Unpin()
	runtime.KeepAlive(children)
	if err != nil {
		t.Fatalf("SUIVStack: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIVStack returned nil")
	}
	return result.R1
}

func (b bridge) boldView(t testT, view uintptr) uintptr {
	return b.unaryView(t, "SUIViewBold", b.bold, view)
}

func (b bridge) italicView(t testT, view uintptr) uintptr {
	return b.unaryView(t, "SUIViewItalic", b.italic, view)
}

func (b bridge) monospacedDigitView(t testT, view uintptr) uintptr {
	return b.unaryView(t, "SUIViewMonospacedDigit", b.monospacedDigit, view)
}

func (b bridge) unaryView(t testT, name string, fn, view uintptr) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{swiftcall.Int(view)})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if result.R1 == 0 {
		t.Fatalf("%s returned nil", name)
	}
	return result.R1
}

func (b bridge) blurredView(t testT, view uintptr, radius float64) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.blur, 0, 0, []swiftcall.Arg{swiftcall.Int(view), swiftcall.Float(math.Float64bits(radius))})
	if err != nil {
		t.Fatalf("SUIViewBlur: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewBlur returned nil")
	}
	return result.R1
}

func (b bridge) scaledView(t testT, view uintptr, scale float64) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.scale, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Float(math.Float64bits(scale)),
	})
	if err != nil {
		t.Fatalf("SUIViewScaleEffect: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewScaleEffect returned nil")
	}
	return result.R1
}

func (b bridge) rotatedView(t testT, view uintptr, degrees float64) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.rotation, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Float(math.Float64bits(degrees)),
	})
	if err != nil {
		t.Fatalf("SUIViewRotationEffect: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewRotationEffect returned nil")
	}
	return result.R1
}

func (b bridge) framedView(t testT, view uintptr, width, height float64) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.frame, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Float(math.Float64bits(width)),
		swiftcall.Float(math.Float64bits(height)),
	})
	if err != nil {
		t.Fatalf("SUIViewFrame: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewFrame returned nil")
	}
	return result.R1
}

func (b bridge) paddedEdgeView(t testT, view uintptr, edges int, amount float64) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.paddingEdge, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Int(uintptr(edges)),
		swiftcall.Float(math.Float64bits(amount)),
	})
	if err != nil {
		t.Fatalf("SUIViewPaddingEdge: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewPaddingEdge returned nil")
	}
	return result.R1
}

func (b bridge) aspectRatioView(t testT, view uintptr, ratio float64, mode int) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.aspect, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Float(math.Float64bits(ratio)),
		swiftcall.Int(uintptr(mode)),
	})
	if err != nil {
		t.Fatalf("SUIViewAspectRatio: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewAspectRatio returned nil")
	}
	return result.R1
}

func (b bridge) shadowView(t testT, view uintptr) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.shadow, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Float(math.Float64bits(1)),
		swiftcall.Float(0),
		swiftcall.Float(0),
		swiftcall.Float(math.Float64bits(1)),
		swiftcall.Float(math.Float64bits(3)),
		swiftcall.Float(math.Float64bits(1)),
		swiftcall.Float(math.Float64bits(1)),
	})
	if err != nil {
		t.Fatalf("SUIViewShadow: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewShadow returned nil")
	}
	return result.R1
}

func (b bridge) foregroundView(t testT, view uintptr) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.foreground, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Float(math.Float64bits(1)),
		swiftcall.Float(0),
		swiftcall.Float(0),
		swiftcall.Float(math.Float64bits(1)),
	})
	if err != nil {
		t.Fatalf("SUIViewForegroundStyle: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewForegroundStyle returned nil")
	}
	return result.R1
}

func (b bridge) disabledView(t testT, view uintptr) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.disabled, 0, 0, []swiftcall.Arg{swiftcall.Int(view), swiftcall.Int(1)})
	if err != nil {
		t.Fatalf("SUIViewDisabled: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewDisabled returned nil")
	}
	return result.R1
}

func (b bridge) offsetView(t testT, view uintptr, x, y float64) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.offset, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view), swiftcall.Float(math.Float64bits(x)), swiftcall.Float(math.Float64bits(y)),
	})
	if err != nil {
		t.Fatalf("SUIViewOffset: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewOffset returned nil")
	}
	return result.R1
}

func (b bridge) opacityView(t testT, view uintptr, opacity float64) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.opacity, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Float(math.Float64bits(opacity)),
	})
	if err != nil {
		t.Fatalf("SUIViewOpacity: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewOpacity returned nil")
	}
	return result.R1
}

func (b bridge) textView(t testT, text string) uintptr {
	t.Helper()
	input := append([]byte(text), 0)
	var pinner runtime.Pinner
	pinner.Pin(unsafe.SliceData(input))
	result, err := swiftcall.Invoke(b.text, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(unsafe.SliceData(input)))),
	})
	pinner.Unpin()
	runtime.KeepAlive(input)
	if err != nil {
		t.Fatalf("SUIText: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIText returned nil")
	}
	return result.R1
}

func (b bridge) buttonView(t testT, label string, callbackID uintptr) uintptr {
	t.Helper()
	input := append([]byte(label), 0)
	var pinner runtime.Pinner
	pinner.Pin(unsafe.SliceData(input))
	result, err := swiftcall.Invoke(b.button, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(unsafe.SliceData(input)))),
		swiftcall.Int(callbackID),
	})
	pinner.Unpin()
	runtime.KeepAlive(input)
	if err != nil {
		t.Fatalf("SUIButton: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIButton returned nil")
	}
	return result.R1
}

func (b bridge) setButtonCallback(t testT, callback uintptr) {
	t.Helper()
	if _, err := swiftcall.Invoke(b.buttonCallback, 0, 0, []swiftcall.Arg{swiftcall.Int(callback)}); err != nil {
		t.Fatalf("SUISetButtonCallback: %v", err)
	}
}

func (b bridge) hostingView(t testT, view uintptr) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.oracleHostingView, 0, 0, []swiftcall.Arg{swiftcall.Int(view)})
	if err != nil {
		t.Fatalf("SUIOracleHostingView: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIOracleHostingView returned nil")
	}
	return result.R1
}

func (b bridge) paddedView(t testT, view uintptr, amount float64) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.padding, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Float(math.Float64bits(amount)),
	})
	if err != nil {
		t.Fatalf("SUIViewPadding: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIViewPadding returned nil")
	}
	return result.R1
}

func bridgePath(t testT) string {
	t.Helper()
	if path := os.Getenv("SWIFTUI_ORACLE_BRIDGE_PATH"); path != "" {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("SwiftUI oracle bridge override %s: %v", path, err)
		}
		return path
	}
	oracleBridgeOnce.Do(buildOracleBridge)
	if oracleBridgeAbsent != nil && os.Getenv("SWIFTUI_ORACLE_REQUIRED") != "1" {
		t.Skipf("%v", oracleBridgeAbsent)
	}
	if oracleBridgeErr != nil {
		t.Fatalf("build SwiftUI oracle bridge: %v", oracleBridgeErr)
	}
	return oracleBridgeDylib
}

var (
	oracleBridgeOnce  sync.Once
	oracleBridgeDylib string
	oracleBridgeErr   error
	// oracleBridgeAbsent is set, and equal to oracleBridgeErr, only when the
	// github.com/tmc/swiftui checkout itself is missing. A checkout that is
	// present but whose bridge fails to build leaves it nil, so that stays a
	// failure.
	oracleBridgeAbsent error
)

// buildOracleBridge builds the sibling bridge with its hand-owned oracle
// exports. Normal bridge builds do not carry these exports, so a consumer can
// never link the test fixture by accident.
func buildOracleBridge() {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		oracleBridgeErr = fmt.Errorf("locate oracle source")
		return
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "swiftui")
	origin := "the default location beside this module"
	if sibling := os.Getenv("SWIFTUI_SIBLING_REPO"); sibling != "" {
		root, origin = sibling, "$SWIFTUI_SIBLING_REPO"
	}
	swiftui := filepath.Join(root, "internal", "swift")
	if _, err := os.Stat(filepath.Join(swiftui, "Package.swift")); err != nil {
		oracleBridgeAbsent = fmt.Errorf("swiftui render oracle unavailable: no Package.swift under %s (from %s): %v; "+
			"the oracle is the SwiftUIBridge product of github.com/tmc/swiftui, a separate repository: "+
			"clone it and run with SWIFTUI_SIBLING_REPO=<checkout>, where <checkout>/internal/swift/Package.swift exists",
			swiftui, origin, err)
		oracleBridgeErr = oracleBridgeAbsent
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		oracleBridgeErr = err
		return
	}
	scratch := filepath.Join(home, "tmp", "claude-tmp", "swiftui-oracle-bridge")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		oracleBridgeErr = err
		return
	}
	cmd := exec.Command("swift", "build", "-c", "release", "--quiet", "--product", "SwiftUIBridge", "--scratch-path", scratch, "-Xswiftc", "-D", "-Xswiftc", "SWIFTUI_ORACLE")
	cmd.Dir = swiftui
	if output, err := cmd.CombinedOutput(); err != nil {
		oracleBridgeErr = fmt.Errorf("swift build: %w: %s", err, output)
		return
	}
	oracleBridgeDylib = filepath.Join(scratch, "arm64-apple-macosx", "release", "libSwiftUIBridge.dylib")
	if _, err := os.Stat(oracleBridgeDylib); err != nil {
		oracleBridgeErr = fmt.Errorf("find oracle dylib: %w", err)
	}
}

func directEmptyAnyView(t testT, rt *swiftruntime.Runtime) *swiftruntime.ManagedValue {
	t.Helper()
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
	if layout := anyView.Layout(); layout.Size != unsafe.Sizeof(uintptr(0)) || layout.Stride != unsafe.Sizeof(uintptr(0)) {
		t.Fatalf("AnyView layout = %+v, want a one-word value", layout)
	}
	init, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
	if err != nil {
		t.Fatalf("resolve AnyView.init: %v", err)
	}
	zero := new(byte)
	var pinner runtime.Pinner
	pinner.Pin(zero)
	result, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(zero))),
		swiftcall.Int(empty.Pointer()),
		swiftcall.Int(witness),
	})
	pinner.Unpin()
	runtime.KeepAlive(zero)
	if err != nil {
		t.Fatalf("AnyView.init: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("AnyView.init returned nil")
	}
	value, err := swiftruntime.NewManagedValue(anyView)
	if err != nil {
		t.Fatalf("allocate AnyView: %v", err)
	}
	*(*uintptr)(value.Pointer()) = result.R1
	value.SetInitialized()
	return value
}

func (b bridge) boxAnyView(t testT, value *swiftruntime.ManagedValue) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.box, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(value.Pointer()))})
	if err != nil {
		t.Fatalf("SUIBoxAnyView: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIBoxAnyView returned nil")
	}
	return result.R1
}

func (b bridge) emptyView(t testT) uintptr {
	t.Helper()
	result, err := swiftcall.Invoke(b.empty, 0, 0, nil)
	if err != nil {
		t.Fatalf("SUIEmptyView: %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("SUIEmptyView returned nil")
	}
	return result.R1
}

func (b bridge) releaseView(t testT, view uintptr) {
	t.Helper()
	if _, err := swiftcall.Invoke(b.release, 0, 0, []swiftcall.Arg{swiftcall.Int(view)}); err != nil {
		t.Fatalf("SUIRelease: %v", err)
	}
}

func (b bridge) renderPNG(t testT, view uintptr, path string) {
	b.renderPNGSize(t, view, path, 32, 32)
}

func (b bridge) renderPNGSize(t testT, view uintptr, path string, width, height float64) {
	t.Helper()
	cpath := append([]byte(path), 0)
	var pinner runtime.Pinner
	pinner.Pin(unsafe.SliceData(cpath))
	result, err := swiftcall.Invoke(b.render, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Int(uintptr(unsafe.Pointer(unsafe.SliceData(cpath)))),
		swiftcall.Float(math.Float64bits(width)),
		swiftcall.Float(math.Float64bits(height)),
		swiftcall.Float(math.Float64bits(1)),
	})
	pinner.Unpin()
	runtime.KeepAlive(cpath)
	if err != nil {
		t.Fatalf("SUIRenderPNG: %v", err)
	}
	if result.R1 != 0 {
		t.Fatalf("SUIRenderPNG: bridge returned error at %#x", result.R1)
	}
}
