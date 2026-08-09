//go:build darwin && arm64 && cgo && swiftuioracle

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
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

func init() { runtime.LockOSThread() }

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
	for {
		select {
		case f := <-swiftuiMain:
			f()
		case code := <-result:
			os.Exit(code)
		}
	}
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

type textOracle struct{ box, text, vstack, release, render uintptr }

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
	return textOracle{lookup("SUIBoxAnyView"), lookup("SUIText"), lookup("SUIVStack"), lookup("SUIRelease"), lookup("SUIRenderPNG")}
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
				os.Exit(1)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 Text oracle active")
		os.Exit(0)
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
				os.Exit(1)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 VStack oracle active")
		os.Exit(0)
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
				os.Exit(1)
			}
			if os.Getenv("SWIFTUI_V2_HOST_TRUNCATE") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo v2 Host PNG mutation active")
				os.Exit(1)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 Host oracle active")
		os.Exit(0)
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
