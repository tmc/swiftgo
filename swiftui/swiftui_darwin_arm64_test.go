//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

func init() {
	runtime.LockOSThread()
	deferHostClose = true
	deferViewClose = true
}

var swiftuiMain = make(chan func())

// testT is the subset of testing.T used by helpers that run on the main
// thread. Fatal and Skip cannot run there: testing implements them with
// Goexit, which would terminate TestMain's event pump.
type testT interface {
	Cleanup(func())
	Errorf(string, ...any)
	Fatal(...any)
	Fatalf(string, ...any)
	Helper()
	Logf(string, ...any)
	Skip(...any)
	Skipf(string, ...any)
	TempDir() string
}

type mainAbort struct {
	skip bool
	text string
}

type mainT struct {
	t      *testing.T
	errors []string
	skip   string
}

func (t *mainT) Cleanup(f func()) { t.t.Cleanup(f) }
func (t *mainT) Errorf(format string, args ...any) {
	t.errors = append(t.errors, fmt.Sprintf(format, args...))
}
func (t *mainT) Fatal(args ...any) { panic(mainAbort{text: fmt.Sprint(args...)}) }
func (t *mainT) Fatalf(format string, args ...any) {
	panic(mainAbort{text: fmt.Sprintf(format, args...)})
}
func (t *mainT) Helper()                         {}
func (t *mainT) Logf(format string, args ...any) { t.t.Logf(format, args...) }
func (t *mainT) Skip(args ...any)                { panic(mainAbort{skip: true, text: fmt.Sprint(args...)}) }
func (t *mainT) Skipf(format string, args ...any) {
	panic(mainAbort{skip: true, text: fmt.Sprintf(format, args...)})
}
func (t *mainT) TempDir() string { return t.t.TempDir() }

func TestMain(m *testing.M) {
	result := make(chan int, 1)
	go func() { result <- m.Run() }()
	libObjC, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	var allocateClassPair func(super, name uintptr, extra uintptr) uintptr
	var addMethod func(cls, selector, imp uintptr, types *byte) bool
	var registerClassPair func(cls uintptr)
	purego.RegisterLibFunc(&allocateClassPair, libObjC, "objc_allocateClassPair")
	purego.RegisterLibFunc(&addMethod, libObjC, "class_addMethod")
	purego.RegisterLibFunc(&registerClassPair, libObjC, "objc_registerClassPair")
	name := []byte("SwiftgoTestPump\x00")
	cls := allocateClassPair(getClass("NSObject"), uintptr(unsafe.Pointer(&name[0])), 0)
	pumpSelector := sel("swiftgoTestPump:")
	types := []byte("v@:@\x00")
	var pump uintptr
	pumpCallback := purego.NewCallback(func(uintptr, uintptr, uintptr) {
		select {
		case f := <-swiftuiMain:
			f()
		default:
		}
		select {
		case code := <-result:
			os.Exit(code)
		default:
			msgSend(pump, sel("performSelector:withObject:afterDelay:"), pumpSelector, uintptr(0), 0.001)
		}
	})
	if !addMethod(cls, pumpSelector, pumpCallback, &types[0]) {
		panic("class_addMethod")
	}
	registerClassPair(cls)
	pump = msgSend(msgSend(cls, sel("alloc")), sel("init"))
	msgSend(pump, sel("performSelector:withObject:afterDelay:"), pumpSelector, uintptr(0), 0)
	app := msgSend(getClass("NSApplication"), sel("sharedApplication"))
	msgSend(app, sel("setActivationPolicy:"), uintptr(0))
	msgSend(app, sel("finishLaunching"))
	msgSend(app, sel("run"))
}

func onMain(t *testing.T, f func(t testT)) {
	t.Helper()
	done := make(chan *mainT, 1)
	swiftuiMain <- func() {
		main := &mainT{t: t}
		defer func() {
			if r := recover(); r != nil {
				abort, ok := r.(mainAbort)
				if !ok {
					panic(r)
				}
				if abort.skip {
					main.skip = abort.text
				} else {
					main.errors = append(main.errors, abort.text)
				}
			}
			done <- main
		}()
		f(main)
	}
	main := <-done
	for _, err := range main.errors {
		t.Error(err)
	}
	if len(main.errors) > 0 {
		t.FailNow()
	}
	if main.skip != "" {
		t.Skip(main.skip)
	}
}

func TestOnMainFailureReporting(t *testing.T) {
	if os.Getenv("SWIFTUI_ONMAIN_FAIL") != "1" {
		t.Skip("run by TestOnMainFailureReportingMutation")
	}
	onMain(t, func(t testT) {
		t.Fatalf("swiftui onMain failure mutation active")
	})
}

func TestOnMainFailureReportingMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestOnMainFailureReporting$", "-test.timeout=10s")
	cmd.Env = append(os.Environ(), "SWIFTUI_ONMAIN_FAIL=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("onMain failure mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftui onMain failure mutation active")) {
		t.Fatalf("onMain failure mutation failed before its assertion: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("onMain failure mutation timed out: %s", out)
	}
}

func TestModifierSourceAvailability(t *testing.T) {
	cmd := exec.Command("swiftc", "-target", "arm64-apple-macosx10.15", "-typecheck", "../internal/swiftuiprobe/testdata/v2/availability.swift")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("modifier source availability: %v: %s", err, out)
	}
}

func TestModifierSourceAvailabilityMutation(t *testing.T) {
	source, err := os.ReadFile("../internal/swiftuiprobe/testdata/v2/availability.swift")
	if err != nil {
		t.Fatal(err)
	}
	wrong := strings.Replace(string(source), "@available(macOS 13.0, *)", "@available(macOS 10.15, *)", 1)
	if wrong == string(source) {
		t.Fatal("modifier availability mutation did not change fixture")
	}
	path := filepath.Join(t.TempDir(), "availability.swift")
	if err := os.WriteFile(path, []byte(wrong), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("swiftc", "-target", "arm64-apple-macosx10.15", "-typecheck", path)
	out, err := cmd.CombinedOutput()
	want := []byte("only available in macOS 13.0 or newer")
	if err == nil || bytes.Count(out, want) < 2 || !bytes.Contains(out, []byte("'bold'")) || !bytes.Contains(out, []byte("'italic'")) {
		t.Fatalf("modifier availability mutation: %v: %s", err, out)
	}
}

var modifierSymbols = []string{
	"$s7SwiftUI4ViewPAAE7opacityyQrSdF",
	"$s7SwiftUI4ViewPAAE6offset1x1yQr12CoreGraphics7CGFloatV_AItF",
	"$s7SwiftUI4ViewPAAE4boldyQrSbF",
	"$s7SwiftUI4ViewPAAE6italicyQrSbF",
	"$s7SwiftUI4ViewPAAE11scaleEffect_6anchorQr12CoreGraphics7CGFloatV_AA9UnitPointVtF",
	"$s7SwiftUI4ViewPAAE14rotationEffect_6anchorQrAA5AngleV_AA9UnitPointVtF",
	"$s7SwiftUI4ViewPAAE5frame5width6height9alignmentQr12CoreGraphics7CGFloatVSg_AkA9AlignmentVtF",
	"$s7SwiftUI4ViewPAAE7paddingyQrAA4EdgeO3SetV_12CoreGraphics7CGFloatVSgtF",
	"$s7SwiftUI4ViewPAAE6shadow5color6radius1x1yQrAA5ColorV_12CoreGraphics7CGFloatVA2MtF",
	"$s7SwiftUI5ColorV_3red5green4blue7opacityA2C13RGBColorSpaceO_S4dtcfC",
	"$s7SwiftUI4ViewPAAE15foregroundStyleyQrqd__AA05ShapeE0Rd__lF",
}

func TestModifierSourceSymbols(t *testing.T) {
	sil, err := modifierSIL("../internal/swiftuiprobe/testdata/v2/availability.swift", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := checkModifierSymbols(sil); err != nil {
		t.Fatal(err)
	}
}

func TestModifierSourceSymbolsMutation(t *testing.T) {
	source, err := os.ReadFile("../internal/swiftuiprobe/testdata/v2/availability.swift")
	if err != nil {
		t.Fatal(err)
	}
	wrong := strings.Replace(string(source), "  _ = view.scaleEffect(1.5)\n", "", 1)
	if wrong == string(source) {
		t.Fatal("modifier symbol mutation did not change fixture")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "availability.swift")
	if err := os.WriteFile(path, []byte(wrong), 0o644); err != nil {
		t.Fatal(err)
	}
	sil, err := modifierSIL(path, dir)
	if err != nil {
		t.Fatal(err)
	}
	err = checkModifierSymbols(sil)
	if err == nil || !strings.Contains(err.Error(), "scaleEffect") {
		t.Fatalf("modifier symbol mutation: %v", err)
	}
}

func modifierSIL(source, dir string) ([]byte, error) {
	path := filepath.Join(dir, "availability.sil")
	cmd := exec.Command("swiftc", "-target", "arm64-apple-macosx10.15", "-emit-silgen", source, "-o", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("emit modifier SIL: %w: %s", err, out)
	}
	return os.ReadFile(path)
}

func checkModifierSymbols(sil []byte) error {
	for _, symbol := range modifierSymbols {
		if !bytes.Contains(sil, []byte(symbol)) {
			return fmt.Errorf("modifier source SIL does not reference %s", symbol)
		}
	}
	return nil
}

type textOracle struct {
	box, text, vstack, release, render                                                 uintptr
	opacity, offset, bold, italic, scale, rotation, frame, padding, shadow, foreground uintptr
}

func openTextOracle(t testT) textOracle {
	t.Helper()
	path := oraclePath(t)
	h, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	lookup := func(name string) uintptr {
		p, err := dl.Dlsym(h, name)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	return textOracle{
		box: lookup("SUIBoxAnyView"), text: lookup("SUIText"), vstack: lookup("SUIVStack"), release: lookup("SUIRelease"), render: lookup("SUIRenderPNG"),
		opacity: lookup("SUIViewOpacity"), offset: lookup("SUIViewOffset"), bold: lookup("SUIViewBold"), italic: lookup("SUIViewItalic"),
		scale: lookup("SUIViewScaleEffect"), rotation: lookup("SUIViewRotationEffect"), frame: lookup("SUIViewFrame"), padding: lookup("SUIViewPaddingEdge"),
		shadow: lookup("SUIViewShadow"), foreground: lookup("SUIViewForegroundStyle"),
	}
}

func (o textOracle) call(t testT, fn uintptr, args ...uintptr) uintptr {
	t.Helper()
	a := make([]swiftcall.Arg, len(args))
	for i := range args {
		a[i] = swiftcall.Int(args[i])
	}
	r, err := swiftcall.Invoke(fn, 0, 0, a)
	if err != nil || r.R1 == 0 {
		t.Fatalf("oracle call %#x: %#x, %v", fn, r.R1, err)
	}
	return r.R1
}

func (o textOracle) releaseView(t testT, view uintptr) {
	t.Helper()
	if _, err := swiftcall.Invoke(o.release, 0, 0, []swiftcall.Arg{swiftcall.Int(view)}); err != nil {
		t.Fatalf("SUIRelease: %v", err)
	}
}

func (o textOracle) view(t testT, name string, fn uintptr, args ...swiftcall.Arg) uintptr {
	t.Helper()
	r, err := swiftcall.Invoke(fn, 0, 0, args)
	if err != nil || r.R1 == 0 {
		t.Fatalf("%s: %#x, %v", name, r.R1, err)
	}
	return r.R1
}

func (o textOracle) opacityView(t testT, view uintptr, opacity float64) uintptr {
	return o.view(t, "SUIViewOpacity", o.opacity, swiftcall.Int(view), swiftcall.Float(math.Float64bits(opacity)))
}

func (o textOracle) offsetView(t testT, view uintptr, x, y float64) uintptr {
	return o.view(t, "SUIViewOffset", o.offset, swiftcall.Int(view), swiftcall.Float(math.Float64bits(x)), swiftcall.Float(math.Float64bits(y)))
}

func (o textOracle) boldView(t testT, view uintptr) uintptr {
	return o.view(t, "SUIViewBold", o.bold, swiftcall.Int(view))
}

func (o textOracle) italicView(t testT, view uintptr) uintptr {
	return o.view(t, "SUIViewItalic", o.italic, swiftcall.Int(view))
}

func (o textOracle) scaledView(t testT, view uintptr, scale float64) uintptr {
	return o.view(t, "SUIViewScaleEffect", o.scale, swiftcall.Int(view), swiftcall.Float(math.Float64bits(scale)))
}

func (o textOracle) rotatedView(t testT, view uintptr, degrees float64) uintptr {
	return o.view(t, "SUIViewRotationEffect", o.rotation, swiftcall.Int(view), swiftcall.Float(math.Float64bits(degrees)))
}

func (o textOracle) framedView(t testT, view uintptr, width, height float64) uintptr {
	return o.view(t, "SUIViewFrame", o.frame, swiftcall.Int(view), swiftcall.Float(math.Float64bits(width)), swiftcall.Float(math.Float64bits(height)))
}

func (o textOracle) paddedEdgeView(t testT, view uintptr, edges int, amount float64) uintptr {
	return o.view(t, "SUIViewPaddingEdge", o.padding, swiftcall.Int(view), swiftcall.Int(uintptr(edges)), swiftcall.Float(math.Float64bits(amount)))
}

func (o textOracle) shadowView(t testT, view uintptr) uintptr {
	return o.view(t, "SUIViewShadow", o.shadow, swiftcall.Int(view), swiftcall.Float(math.Float64bits(1)), swiftcall.Float(0), swiftcall.Float(0), swiftcall.Float(math.Float64bits(1)), swiftcall.Float(math.Float64bits(3)), swiftcall.Float(math.Float64bits(1)), swiftcall.Float(math.Float64bits(1)))
}

func (o textOracle) foregroundView(t testT, view uintptr) uintptr {
	return o.view(t, "SUIViewForegroundStyle", o.foreground, swiftcall.Int(view), swiftcall.Float(math.Float64bits(1)), swiftcall.Float(0), swiftcall.Float(0), swiftcall.Float(math.Float64bits(1)))
}

func (o textOracle) png(t testT, view uintptr, path string) []byte {
	return o.pngSize(t, view, path, 32)
}

func (o textOracle) pngSize(t testT, view uintptr, path string, size float64) []byte {
	t.Helper()
	input := append([]byte(path), 0)
	var p runtime.Pinner
	p.Pin(unsafe.SliceData(input))
	if _, err := swiftcall.Invoke(o.render, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view), swiftcall.Int(uintptr(unsafe.Pointer(unsafe.SliceData(input)))),
		swiftcall.Float(math.Float64bits(size)), swiftcall.Float(math.Float64bits(size)), swiftcall.Float(math.Float64bits(1)),
	}); err != nil {
		t.Fatalf("SUIRenderPNG: %v", err)
	}
	p.Unpin()
	runtime.KeepAlive(input)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func oraclePath(t testT) string {
	t.Helper()
	oracleOnce.Do(func() {
		_, file, _, _ := runtime.Caller(0)
		swift := filepath.Join(filepath.Dir(file), "..", "..", "swiftui", "internal", "swift")
		home, err := os.UserHomeDir()
		if err != nil {
			oracleErr = err
			return
		}
		scratch := filepath.Join(home, "tmp", "claude-tmp", "swiftui-oracle-bridge")
		cmd := exec.Command("swift", "build", "-c", "release", "--quiet", "--product", "SwiftUIBridge", "--scratch-path", scratch, "-Xswiftc", "-D", "-Xswiftc", "SWIFTUI_ORACLE")
		cmd.Dir = swift
		if out, err := cmd.CombinedOutput(); err != nil {
			oracleErr = fmt.Errorf("swift build: %w: %s", err, out)
			return
		}
		oracleDylib = filepath.Join(scratch, "arm64-apple-macosx", "release", "libSwiftUIBridge.dylib")
	})
	if oracleErr != nil {
		t.Fatal(oracleErr)
	}
	return oracleDylib
}

var (
	oracleOnce  sync.Once
	oracleDylib string
	oracleErr   error
)

func TestText(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_TEXT_CHILD") != "1" {
		t.Skip("run by TestTextOracle and TestTextMutation")
	}
	direct := "v2 text"
	if os.Getenv("SWIFTUI_V2_TEXT_WRONG") == "1" {
		direct = "wrong text"
	}
	textOracleTest(t, direct, "v2 text")
}

func TestTextOracle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestText$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_TEXT_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("swiftgo v2 Text oracle active")) || ctx.Err() != nil {
		t.Fatalf("Text oracle: %v: %s", err, out)
	}
}

func textOracleTest(t *testing.T, directText, bridgeText string) {
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			v, err := a.Text(directText)
			if err != nil {
				return err
			}
			direct := o.call(t, o.box, uintptr(v.pointer()))
			defer o.releaseView(t, direct)
			input := append([]byte(bridgeText), 0)
			var p runtime.Pinner
			p.Pin(unsafe.SliceData(input))
			bridge := o.call(t, o.text, uintptr(unsafe.Pointer(unsafe.SliceData(input))))
			p.Unpin()
			runtime.KeepAlive(input)
			defer o.releaseView(t, bridge)
			if !bytes.Equal(o.png(t, direct, filepath.Join(dir, "direct.png")), o.png(t, bridge, filepath.Join(dir, "bridge.png"))) {
				return fmt.Errorf("direct and bridge Text differ")
			}
			return nil
		})
		if err != nil {
			if os.Getenv("SWIFTUI_V2_TEXT_WRONG") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo v2 Text wrong-string mutation active")
				t.Fatalf("Text child: %v", err)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 Text oracle active")
	})
}

func TestTextMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestText$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_TEXT_CHILD=1", "SWIFTUI_V2_TEXT_WRONG=1")
	out, err := cmd.CombinedOutput()
	if err == nil || !bytes.Contains(out, []byte("swiftgo v2 Text wrong-string mutation active")) || ctx.Err() != nil {
		t.Fatalf("Text mutation: %v: %s", err, out)
	}
}

type modifierCase struct {
	name   string
	direct func(*View, bool) (*View, error)
	bridge func(testT, textOracle, uintptr) uintptr
}

var modifierCases = map[string]modifierCase{
	"Opacity": {
		name: "Opacity",
		direct: func(v *View, wrong bool) (*View, error) {
			if wrong {
				return v.Opacity(0.1)
			}
			return v.Opacity(0.5)
		},
		bridge: func(t testT, o textOracle, v uintptr) uintptr { return o.opacityView(t, v, 0.5) },
	},
	"Offset": {
		name: "Offset",
		direct: func(v *View, wrong bool) (*View, error) {
			if wrong {
				return v.Offset(7, 0)
			}
			return v.Offset(2, 0)
		},
		bridge: func(t testT, o textOracle, v uintptr) uintptr { return o.offsetView(t, v, 2, 0) },
	},
	"Bold": {
		name: "Bold",
		direct: func(v *View, wrong bool) (*View, error) {
			if wrong {
				return v.Italic()
			}
			return v.Bold()
		},
		bridge: func(t testT, o textOracle, v uintptr) uintptr { return o.boldView(t, v) },
	},
	"Italic": {
		name: "Italic",
		direct: func(v *View, wrong bool) (*View, error) {
			if wrong {
				return v.Bold()
			}
			return v.Italic()
		},
		bridge: func(t testT, o textOracle, v uintptr) uintptr { return o.italicView(t, v) },
	},
	"Scale": {
		name: "Scale",
		direct: func(v *View, wrong bool) (*View, error) {
			if wrong {
				return v.Scale(2)
			}
			return v.Scale(1.5)
		},
		bridge: func(t testT, o textOracle, v uintptr) uintptr { return o.scaledView(t, v, 1.5) },
	},
	"Rotate": {
		name: "Rotate",
		direct: func(v *View, wrong bool) (*View, error) {
			if wrong {
				return v.Rotate(30)
			}
			return v.Rotate(45)
		},
		bridge: func(t testT, o textOracle, v uintptr) uintptr { return o.rotatedView(t, v, 45) },
	},
	"Frame": {
		name: "Frame",
		direct: func(v *View, wrong bool) (*View, error) {
			if wrong {
				return v.Frame(32, 32)
			}
			return v.Frame(24, 24)
		},
		bridge: func(t testT, o textOracle, v uintptr) uintptr { return o.framedView(t, v, 24, 24) },
	},
	"Padding": {
		name: "Padding",
		direct: func(v *View, wrong bool) (*View, error) {
			if wrong {
				return v.Padding(8)
			}
			return v.Padding(4)
		},
		bridge: func(t testT, o textOracle, v uintptr) uintptr { return o.paddedEdgeView(t, v, 15, 4) },
	},
	"Shadow": {
		name: "Shadow",
		direct: func(v *View, wrong bool) (*View, error) {
			if wrong {
				return v.Shadow(7, 1, 1)
			}
			return v.Shadow(3, 1, 1)
		},
		bridge: func(t testT, o textOracle, v uintptr) uintptr { return o.shadowView(t, v) },
	},
	"Foreground": {
		name: "Foreground",
		direct: func(v *View, wrong bool) (*View, error) {
			if wrong {
				return v.Foreground(0, 0, 1, 1)
			}
			return v.Foreground(1, 0, 0, 1)
		},
		bridge: func(t testT, o textOracle, v uintptr) uintptr { return o.foregroundView(t, v) },
	},
}

func TestModifier(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_MODIFIER_CHILD") != "1" {
		t.Skip("run by modifier oracles and mutations")
	}
	name := os.Getenv("SWIFTUI_V2_MODIFIER")
	m, ok := modifierCases[name]
	if !ok {
		t.Fatalf("unknown modifier %q", name)
	}
	wrong := os.Getenv("SWIFTUI_V2_MODIFIER_WRONG") == "1"
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			v, err := a.Text("x")
			if err != nil {
				return err
			}
			direct, err := m.direct(v, wrong)
			if err != nil {
				return err
			}
			directBox := o.call(t, o.box, uintptr(direct.pointer()))
			defer o.releaseView(t, directBox)
			input := []byte{'x', 0}
			var p runtime.Pinner
			p.Pin(unsafe.SliceData(input))
			bridgeText := o.call(t, o.text, uintptr(unsafe.Pointer(unsafe.SliceData(input))))
			plain := o.call(t, o.text, uintptr(unsafe.Pointer(unsafe.SliceData(input))))
			p.Unpin()
			runtime.KeepAlive(input)
			defer o.releaseView(t, bridgeText)
			bridge := m.bridge(t, o, bridgeText)
			defer o.releaseView(t, bridge)
			defer o.releaseView(t, plain)
			blankInput := []byte{0}
			p.Pin(unsafe.SliceData(blankInput))
			blank := o.call(t, o.text, uintptr(unsafe.Pointer(unsafe.SliceData(blankInput))))
			p.Unpin()
			runtime.KeepAlive(blankInput)
			defer o.releaseView(t, blank)
			directPNG := o.png(t, directBox, filepath.Join(dir, "direct.png"))
			bridgePNG := o.png(t, bridge, filepath.Join(dir, "bridge.png"))
			plainPNG := o.png(t, plain, filepath.Join(dir, "plain.png"))
			blankPNG := o.png(t, blank, filepath.Join(dir, "blank.png"))
			if bytes.Equal(bridgePNG, plainPNG) {
				return fmt.Errorf("%s bridge control did not change rendering", m.name)
			}
			if !bytes.Equal(directPNG, bridgePNG) {
				return fmt.Errorf("direct and bridge %s differ", m.name)
			}
			if bytes.Equal(directPNG, blankPNG) {
				return fmt.Errorf("%s rendered blank canvas", m.name)
			}
			return nil
		})
		marker := "swiftgo v2 " + m.name + " oracle active"
		if wrong {
			marker = "swiftgo v2 " + m.name + " wrong mutation active"
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", marker, err)
			t.Fatalf("%s: %v", marker, err)
		}
		fmt.Fprintln(os.Stderr, marker)
	})
}

func modifierChild(t *testing.T, name string, wrong bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestModifier$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_MODIFIER_CHILD=1", "SWIFTUI_V2_MODIFIER="+name)
	if wrong {
		cmd.Env = append(cmd.Env, "SWIFTUI_V2_MODIFIER_WRONG=1")
	}
	out, err := cmd.CombinedOutput()
	marker := "swiftgo v2 " + name + " oracle active"
	if wrong {
		marker = "swiftgo v2 " + name + " wrong mutation active"
	}
	if (wrong && !bytes.Contains(out, []byte("direct and bridge "+name+" differ"))) || (wrong && err == nil) || (!wrong && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("%s child: %v: %s", name, err, out)
	}
}

func TestOpacityOracle(t *testing.T)    { modifierChild(t, "Opacity", false) }
func TestOpacityMutation(t *testing.T)  { modifierChild(t, "Opacity", true) }
func TestOffsetOracle(t *testing.T)     { modifierChild(t, "Offset", false) }
func TestOffsetMutation(t *testing.T)   { modifierChild(t, "Offset", true) }
func TestBoldOracle(t *testing.T)       { modifierChild(t, "Bold", false) }
func TestBoldMutation(t *testing.T)     { modifierChild(t, "Bold", true) }
func TestItalicOracle(t *testing.T)     { modifierChild(t, "Italic", false) }
func TestItalicMutation(t *testing.T)   { modifierChild(t, "Italic", true) }
func TestScaleOracle(t *testing.T)      { modifierChild(t, "Scale", false) }
func TestScaleMutation(t *testing.T)    { modifierChild(t, "Scale", true) }
func TestRotateOracle(t *testing.T)     { modifierChild(t, "Rotate", false) }
func TestRotateMutation(t *testing.T)   { modifierChild(t, "Rotate", true) }
func TestFrameOracle(t *testing.T)      { modifierChild(t, "Frame", false) }
func TestFrameMutation(t *testing.T)    { modifierChild(t, "Frame", true) }
func TestPaddingOracle(t *testing.T)    { modifierChild(t, "Padding", false) }
func TestPaddingMutation(t *testing.T)  { modifierChild(t, "Padding", true) }
func TestShadowOracle(t *testing.T)     { modifierChild(t, "Shadow", false) }
func TestShadowMutation(t *testing.T)   { modifierChild(t, "Shadow", true) }
func TestForegroundOracle(t *testing.T) { modifierChild(t, "Foreground", false) }
func TestForegroundMutation(t *testing.T) {
	modifierChild(t, "Foreground", true)
}

func TestVStack(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_VSTACK_CHILD") != "1" {
		t.Skip("run by TestVStackOracle and TestVStackMutation")
	}
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			var children []*View
			count := 4
			if os.Getenv("SWIFTUI_V2_VSTACK_DROP") == "1" {
				count--
			}
			for i := 0; i < count; i++ {
				v, err := a.Text(fmt.Sprintf("V%02d", i))
				if err != nil {
					return err
				}
				children = append(children, v)
			}
			direct, err := a.VStack(children...)
			if err != nil {
				return err
			}
			directBox := o.call(t, o.box, uintptr(direct.pointer()))
			defer o.releaseView(t, directBox)
			bridgeChildren := make([]uintptr, 4)
			for i := range bridgeChildren {
				input := append([]byte(fmt.Sprintf("V%02d", i)), 0)
				var p runtime.Pinner
				p.Pin(unsafe.SliceData(input))
				bridgeChildren[i] = o.call(t, o.text, uintptr(unsafe.Pointer(unsafe.SliceData(input))))
				p.Unpin()
				runtime.KeepAlive(input)
				defer o.releaseView(t, bridgeChildren[i])
			}
			var p runtime.Pinner
			p.Pin(&bridgeChildren[0])
			bridge := o.call(t, o.vstack, uintptr(unsafe.Pointer(&bridgeChildren[0])), 4)
			p.Unpin()
			defer o.releaseView(t, bridge)
			p.Pin(&bridgeChildren[0])
			previous := o.call(t, o.vstack, uintptr(unsafe.Pointer(&bridgeChildren[0])), 3)
			p.Unpin()
			defer o.releaseView(t, previous)
			if bytes.Equal(o.pngSize(t, bridge, filepath.Join(dir, "bridge.png"), 256), o.pngSize(t, previous, filepath.Join(dir, "previous.png"), 256)) {
				return errors.New("bridge cannot distinguish 4 and 3 VStack children")
			}
			if !bytes.Equal(o.pngSize(t, directBox, filepath.Join(dir, "direct.png"), 256), o.pngSize(t, bridge, filepath.Join(dir, "bridge.png"), 256)) {
				return errors.New("direct and bridge VStack differ")
			}
			return nil
		})
		if err != nil {
			if os.Getenv("SWIFTUI_V2_VSTACK_DROP") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo v2 VStack drop-child mutation active")
				t.Fatalf("VStack child: %v", err)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 VStack oracle active")
	})
}

func TestVStackOracle(t *testing.T) { vstackChild(t, nil, "swiftgo v2 VStack oracle active") }
func TestVStackMutation(t *testing.T) {
	vstackChild(t, []string{"SWIFTUI_V2_VSTACK_DROP=1"}, "swiftgo v2 VStack drop-child mutation active")
}
func vstackChild(t *testing.T, extra []string, marker string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestVStack$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_VSTACK_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (len(extra) == 0 && err != nil) || (len(extra) > 0 && err == nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("VStack child: %v: %s", err, out)
	}
}

func TestForEach(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_FOREACH_CHILD") != "1" {
		t.Skip("run by TestForEachOracle and TestForEachMutation")
	}
	wrong := os.Getenv("SWIFTUI_V2_FOREACH_WRONG") == "1"
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			forEach, err := a.ForEach(2, func(index int64) *View {
				text := fmt.Sprintf("F%02d", index)
				if wrong && index == 1 {
					text = "wrong"
				}
				v, err := a.Text(text)
				if err != nil {
					return nil
				}
				return v
			})
			if err != nil {
				return err
			}
			direct, err := a.VStack(forEach)
			if err != nil {
				return err
			}
			directBox := o.call(t, o.box, uintptr(direct.pointer()))
			defer o.releaseView(t, directBox)

			bridgeChildren := make([]uintptr, 2)
			for i := range bridgeChildren {
				input := append([]byte(fmt.Sprintf("F%02d", i)), 0)
				var p runtime.Pinner
				p.Pin(unsafe.SliceData(input))
				bridgeChildren[i] = o.call(t, o.text, uintptr(unsafe.Pointer(unsafe.SliceData(input))))
				p.Unpin()
				runtime.KeepAlive(input)
				defer o.releaseView(t, bridgeChildren[i])
			}
			var p runtime.Pinner
			p.Pin(&bridgeChildren[0])
			bridge := o.call(t, o.vstack, uintptr(unsafe.Pointer(&bridgeChildren[0])), 2)
			p.Unpin()
			defer o.releaseView(t, bridge)
			p.Pin(&bridgeChildren[0])
			previous := o.call(t, o.vstack, uintptr(unsafe.Pointer(&bridgeChildren[0])), 1)
			p.Unpin()
			defer o.releaseView(t, previous)

			bridgePNG := o.pngSize(t, bridge, filepath.Join(dir, "bridge.png"), 256)
			if bytes.Equal(bridgePNG, o.pngSize(t, previous, filepath.Join(dir, "previous.png"), 256)) {
				return errors.New("bridge cannot distinguish two and one ForEach children")
			}
			if !bytes.Equal(o.pngSize(t, directBox, filepath.Join(dir, "direct.png"), 256), bridgePNG) {
				return errors.New("direct and bridge ForEach differ")
			}
			return nil
		})
		if err != nil {
			if wrong {
				fmt.Fprintf(os.Stderr, "swiftgo v2 ForEach wrong-content mutation active: %v\n", err)
				t.Fatalf("ForEach child: %v", err)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 ForEach oracle active")
	})
}

func TestForEachOracle(t *testing.T) {
	forEachChild(t, nil, "swiftgo v2 ForEach oracle active", false)
}

func TestForEachMutation(t *testing.T) {
	forEachChild(t, []string{"SWIFTUI_V2_FOREACH_WRONG=1"}, "swiftgo v2 ForEach wrong-content mutation active", true)
}

func TestForEachDuplicateChild(t *testing.T) {
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			v, err := a.Text("duplicate")
			if err != nil {
				return err
			}
			_, err = a.ForEach(2, func(int64) *View { return v })
			if err == nil || !strings.Contains(err.Error(), "duplicate ForEach child") {
				return fmt.Errorf("ForEach duplicate child: %v", err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func forEachChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestForEach$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_FOREACH_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && (err == nil || !bytes.Contains(out, []byte("direct and bridge ForEach differ")))) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("ForEach child: %v: %s", err, out)
	}
}

// TestButton exercises two public Buttons in one folded VStack. A C callback
// control first establishes that the exact host and press route are live; the
// two Go closures must then receive their own presses without cross-talk.
func TestButton(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_BUTTON_CHILD") != "1" {
		t.Skip("run by TestButtonOracle and TestButtonMutation")
	}
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			control, err := a.buttonControl("control")
			if err != nil {
				return err
			}
			controlHost, err := a.Host(control)
			if err != nil {
				return err
			}
			if !controlHost.showForTest() {
				return errors.New("Button control host did not become visible")
			}
			cw, ch, _, ok := controlHost.contentSize()
			if !ok || cw <= 0 || ch <= 0 {
				return fmt.Errorf("Button control content size = %v %v %v", cw, ch, ok)
			}
			buttonControlReset()
			if got := controlHost.pressAt(cw/2, ch/2); got != 1 || buttonControlValue() != 1 || buttonControlInvocationCount() != 1 {
				return fmt.Errorf("Button callback control = %d, sentinel = %d, invocations = %d, want 1", got, buttonControlValue(), buttonControlInvocationCount())
			}

			var first, second int
			firstAction := func() { first++ }
			secondAction := func() { second++ }
			if os.Getenv("SWIFTUI_V2_BUTTON_SWAP") == "1" {
				firstAction, secondAction = secondAction, firstAction
			}
			one, err := a.Button("first", firstAction)
			if err != nil {
				return err
			}
			two, err := a.Button("second", secondAction)
			if err != nil {
				return err
			}
			root, err := a.VStack(one, two)
			if err != nil {
				return err
			}
			h, err := a.Host(root)
			if err != nil {
				return err
			}
			if !h.showForTest() {
				return errors.New("Button host did not become visible")
			}
			w, height, flipped, ok := h.contentSize()
			if !ok || w <= 0 || height <= 0 {
				return fmt.Errorf("Button content size = %v %v %v", w, height, ok)
			}
			if !buttonSweep(h, w, height, flipped, true, func() bool { return first != 0 || second != 0 }) {
				return errors.New("Button top press fired no action")
			}
			if first != 1 || second != 0 {
				return buttonFailure("top", first, second)
			}
			if !buttonSweep(h, w, height, flipped, false, func() bool { return second != 0 }) {
				return errors.New("Button bottom press fired no action")
			}
			if first != 1 || second != 1 {
				return buttonFailure("bottom", first, second)
			}
			return nil
		})
		if err != nil {
			if os.Getenv("SWIFTUI_V2_BUTTON_SWAP") == "1" {
				fmt.Fprintf(os.Stderr, "swiftgo v2 Button swapped-action mutation active: %v\n", err)
				t.Fatalf("Button child: %v", err)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 Button oracle active")
	})
}

func buttonSweep(h *Host, w, height float64, flipped, top bool, fired func() bool) bool {
	const step = 6.0
	for off := 6.0; off < height/2; off += step {
		y := off
		if top != flipped {
			y = height - off
		}
		if h.pressAt(w/2, y) != 1 {
			return false
		}
		if fired() {
			return true
		}
	}
	return false
}

func buttonFailure(where string, first, second int) error {
	return fmt.Errorf("Button %s action counts = %d, %d, want 1, 0 or 1, 1", where, first, second)
}

func TestButtonOracle(t *testing.T) {
	buttonChild(t, nil, "swiftgo v2 Button oracle active", false)
}

func TestButtonMutation(t *testing.T) {
	buttonChild(t, []string{"SWIFTUI_V2_BUTTON_SWAP=1"}, "swiftgo v2 Button swapped-action mutation active: Button top", true)
}

func buttonChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestButton$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_BUTTON_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("Button child: %v: %s", err, out)
	}
}

func TestHost(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_HOST_CHILD") != "1" {
		t.Skip("run by TestHostOracle and TestHostMutation")
	}
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			before, err := a.Text("host-before")
			if err != nil {
				return err
			}
			h, err := a.Host(before)
			if err != nil {
				return err
			}
			var first bytes.Buffer
			if err := h.Snapshot(&first); err != nil {
				return err
			}
			firstPNG := first.Bytes()
			if os.Getenv("SWIFTUI_V2_HOST_TRUNCATE") == "1" {
				firstPNG = firstPNG[:4]
			}
			if err := validPNG(firstPNG); err != nil {
				return err
			}
			afterText := "host-after"
			if os.Getenv("SWIFTUI_V2_HOST_KEEP_ROOT") == "1" {
				afterText = "host-before"
			}
			after, err := a.Text(afterText)
			if err != nil {
				return err
			}
			if err := h.Replace(after); err != nil {
				return err
			}
			var second bytes.Buffer
			if err := h.Snapshot(&second); err != nil {
				return err
			}
			if err := validPNG(second.Bytes()); err != nil {
				return err
			}
			if bytes.Equal(first.Bytes(), second.Bytes()) {
				return errors.New("persistent host snapshots did not change")
			}
			return nil
		})
		if err != nil {
			if os.Getenv("SWIFTUI_V2_HOST_KEEP_ROOT") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo v2 Host same-root mutation active")
				t.Fatalf("Host child: %v", err)
			}
			if os.Getenv("SWIFTUI_V2_HOST_TRUNCATE") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo v2 Host PNG mutation active")
				t.Fatalf("Host child: %v", err)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 Host oracle active")
	})
}

func validPNG(b []byte) error {
	const minPNG = 64
	if len(b) < minPNG || !bytes.Equal(b[:8], []byte{'\x89', 'P', 'N', 'G', '\r', '\n', '\x1a', '\n'}) {
		return errors.New("host snapshot is not a PNG")
	}
	return nil
}
func TestHostOracle(t *testing.T) { hostChild(t, nil, "swiftgo v2 Host oracle active") }
func TestHostMutation(t *testing.T) {
	hostChild(t, []string{"SWIFTUI_V2_HOST_KEEP_ROOT=1"}, "swiftgo v2 Host same-root mutation active")
}
func TestHostPNGMutation(t *testing.T) {
	hostChild(t, []string{"SWIFTUI_V2_HOST_TRUNCATE=1"}, "swiftgo v2 Host PNG mutation active")
}

// TestVisibleHost keeps a public Host on screen through a run-loop turn,
// verifies that Show does not make it key, and verifies that Close removes it
// from the App ownership set. The test runs in a child so its window cannot
// outlive the oracle process.
func TestVisibleHost(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_VISIBLE_HOST_CHILD") != "1" {
		t.Skip("run by TestVisibleHostOracle and TestVisibleHostMutation")
	}
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			baseline := len(a.hosts)
			root, err := a.Text("visible host")
			if err != nil {
				return err
			}
			h, err := a.Host(root)
			if err != nil {
				return err
			}
			if err := h.Show(); err != nil {
				return err
			}
			if h.isKeyForTest() {
				return errors.New("visible Host Show made its window key")
			}
			if len(a.hosts) != baseline+1 {
				return fmt.Errorf("visible host registration = %d, want %d", len(a.hosts), baseline+1)
			}
			if os.Getenv("SWIFTUI_V2_VISIBLE_HOST_SKIP_CLOSE") != "1" {
				if err := h.Close(); err != nil {
					return err
				}
				if err := h.Close(); err != nil {
					return err
				}
			}
			if len(a.hosts) != baseline {
				return fmt.Errorf("visible host remains registered after Close: got %d, want %d", len(a.hosts), baseline)
			}
			if err := h.Show(); err == nil {
				return errors.New("closed visible host accepted Show")
			}
			return nil
		})
		if err != nil {
			if os.Getenv("SWIFTUI_V2_VISIBLE_HOST_SKIP_CLOSE") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo v2 visible Host close mutation active")
				t.Fatalf("visible Host child: %v", err)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 visible Host oracle active")
	})
}

func TestVisibleHostOracle(t *testing.T) {
	visibleHostChild(t, nil, "swiftgo v2 visible Host oracle active", false)
}

func TestVisibleHostMutation(t *testing.T) {
	visibleHostChild(t, []string{"SWIFTUI_V2_VISIBLE_HOST_SKIP_CLOSE=1"}, "swiftgo v2 visible Host close mutation active", true)
}

func visibleHostChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestVisibleHost$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_VISIBLE_HOST_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("visible Host child: %v: %s", err, out)
	}
}

// TestBinding drives an App.Binding both ways through the exported
// wrappedValue accessors and checks that two bindings stay independent. The
// convention-level witnesses (indirect get through x8, indirect set through
// x0, @isolated(any) context layout) are T22's; this is the API-level round
// trip.
func TestBinding(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_BINDING_CHILD") != "1" {
		t.Skip("run by TestBindingOracle and TestBindingMutation")
	}
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			// This is a symbol-level door-stays-open witness. The C cell
			// makes value round trips insufficient to show that the public
			// Swift accessors remain available.
			for _, symbol := range []string{
				"$s7SwiftUI7BindingV12wrappedValuexvg",
				"$s7SwiftUI7BindingV12wrappedValuexvs",
			} {
				if _, err := a.rt.Symbol(symbol); err != nil {
					return fmt.Errorf("Binding wrappedValue accessor %s: %w", symbol, err)
				}
			}
			b, err := a.Binding(4242)
			if err != nil {
				return err
			}
			// Positive control: the initial value survives one trip
			// through the Swift getter before any setter is trusted.
			if got, err := b.Value(); err != nil || got != 4242 {
				return fmt.Errorf("binding initial value = %d, %v, want 4242", got, err)
			}
			second, err := a.Binding(1000)
			if err != nil {
				return err
			}
			set := int64(777)
			if os.Getenv("SWIFTUI_V2_BINDING_WRONG") == "1" {
				set = 999
			}
			if err := b.Set(set); err != nil {
				return err
			}
			if got, err := b.Value(); err != nil || got != 777 {
				return fmt.Errorf("binding value after set = %d, %v, want 777", got, err)
			}
			if got, err := second.Value(); err != nil || got != 1000 {
				return fmt.Errorf("second binding cross-talk: %d, %v, want 1000", got, err)
			}
			if err := b.Close(); err != nil {
				return err
			}
			if _, err := b.Value(); err == nil {
				return errors.New("closed binding still readable")
			}
			return second.Close()
		})
		if err != nil {
			if os.Getenv("SWIFTUI_V2_BINDING_WRONG") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo v2 Binding wrong-value mutation active")
				t.Fatalf("Binding child: %v", err)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 Binding oracle active")
	})
}

func TestBindingOracle(t *testing.T) { bindingChild(t, nil, "swiftgo v2 Binding oracle active") }
func TestBindingMutation(t *testing.T) {
	bindingChild(t, []string{"SWIFTUI_V2_BINDING_WRONG=1"}, "swiftgo v2 Binding wrong-value mutation active")
}
func bindingChild(t *testing.T, extra []string, marker string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestBinding$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_BINDING_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (len(extra) == 0 && err != nil) || (len(extra) > 0 && err == nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("Binding child: %v: %s", err, out)
	}
}

// TestBoolBinding verifies the one-byte indirect Binding<Bool> carrier through
// both Swift wrappedValue accessors and checks two cells do not cross-talk.
func TestBoolBinding(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_BOOL_BINDING_CHILD") != "1" {
		t.Skip("run by TestBoolBindingOracle and TestBoolBindingMutation")
	}
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			first, err := a.BoolBinding(false)
			if err != nil {
				return err
			}
			second, err := a.BoolBinding(true)
			if err != nil {
				return err
			}
			if got, err := first.Value(); err != nil || got {
				return fmt.Errorf("bool binding initial first = %v, %v, want false", got, err)
			}
			if got, err := second.Value(); err != nil || !got {
				return fmt.Errorf("bool binding initial second = %v, %v, want true", got, err)
			}
			target := first
			if os.Getenv("SWIFTUI_V2_BOOL_BINDING_SWAP") == "1" {
				target = second
			}
			if err := target.Set(true); err != nil {
				return err
			}
			if got := target.setInvocationCount(); got != 1 {
				return fmt.Errorf("bool binding setter invocations = %d, want 1", got)
			}
			if got, err := first.Value(); err != nil || !got {
				return fmt.Errorf("bool binding first after set = %v, %v, want true", got, err)
			}
			if got, err := second.Value(); err != nil || !got {
				return fmt.Errorf("bool binding second cross-talk = %v, %v, want true", got, err)
			}
			if err := first.Close(); err != nil {
				return err
			}
			if _, err := first.Value(); err == nil {
				return errors.New("closed bool binding still readable")
			}
			return second.Close()
		})
		if err != nil {
			if os.Getenv("SWIFTUI_V2_BOOL_BINDING_SWAP") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo v2 BoolBinding swapped-cell mutation active")
				t.Fatalf("BoolBinding child: %v", err)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 BoolBinding oracle active")
	})
}

func TestBoolBindingOracle(t *testing.T) {
	boolBindingChild(t, nil, "swiftgo v2 BoolBinding oracle active", false)
}

func TestBoolBindingMutation(t *testing.T) {
	boolBindingChild(t, []string{"SWIFTUI_V2_BOOL_BINDING_SWAP=1"}, "swiftgo v2 BoolBinding swapped-cell mutation active", true)
}

func boolBindingChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestBoolBinding$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_BOOL_BINDING_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("BoolBinding child: %v: %s", err, out)
	}
}

func hostChild(t *testing.T, extra []string, marker string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHost$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_HOST_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (len(extra) == 0 && err != nil) || (len(extra) > 0 && err == nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("Host child: %v: %s", err, out)
	}
}
