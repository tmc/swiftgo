//go:build darwin && arm64 && cgo && swiftuioracle

package swiftui

import (
	"bytes"
	"context"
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

func onMain(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	swiftuiMain <- func() { defer close(done); f() }
	<-done
}

type textOracle struct{ box, text, release, render uintptr }

func openTextOracle(t *testing.T) textOracle {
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
	return textOracle{lookup("SUIBoxAnyView"), lookup("SUIText"), lookup("SUIRelease"), lookup("SUIRenderPNG")}
}

func (o textOracle) call(t *testing.T, fn uintptr, args ...uintptr) uintptr {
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

func (o textOracle) releaseView(t *testing.T, view uintptr) {
	t.Helper()
	if _, err := swiftcall.Invoke(o.release, 0, 0, []swiftcall.Arg{swiftcall.Int(view)}); err != nil {
		t.Fatalf("SUIRelease: %v", err)
	}
}

func (o textOracle) png(t *testing.T, view uintptr, path string) []byte {
	t.Helper()
	input := append([]byte(path), 0)
	var p runtime.Pinner
	p.Pin(unsafe.SliceData(input))
	if _, err := swiftcall.Invoke(o.render, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view), swiftcall.Int(uintptr(unsafe.Pointer(unsafe.SliceData(input)))),
		swiftcall.Float(math.Float64bits(32)), swiftcall.Float(math.Float64bits(32)), swiftcall.Float(math.Float64bits(1)),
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

func oraclePath(t *testing.T) string {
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
	onMain(t, func() {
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
