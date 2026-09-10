//go:build darwin && arm64 && bindingbridgeexample

// Command bindingbridge opens an experimental Swift-owned Binding<String>
// TextField bridge.
//
// Build the helper and generated package with ./build.sh before running this
// command. The helper owns Binding's isolated closure adaptation; this command
// lends only generated direct String callbacks to that concrete Swift API.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/example/bindingbridge/bindingbridge"
)

var (
	pthreadMainNp func() int32
	startupErr    error
)

func init() {
	// SwiftUI must begin on the process's initial thread. Pin it before any
	// SwiftUI call, then check the native thread identity in run.
	runtime.LockOSThread()
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		startupErr = fmt.Errorf("open libSystem: %w", err)
		return
	}
	purego.RegisterLibFunc(&pthreadMainNp, lib, "pthread_main_np")
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "bindingbridge:", err)
		os.Exit(1)
	}
}

func run() error {
	if startupErr != nil {
		return startupErr
	}
	if pthreadMainNp == nil || pthreadMainNp() == 0 {
		return errors.New("must start on the process main thread")
	}
	lib, err := libraryPath()
	if err != nil {
		return err
	}
	h, err := bindingbridge.Open(lib)
	if err != nil {
		return err
	}
	defer h.Close()

	value := "Edit this text"
	get, err := h.NewCallbackString(func() string { return value })
	if err != nil {
		return err
	}
	defer get.Close()
	set, err := h.NewCallbackStringVoid(func(s string) { value = s })
	if err != nil {
		return err
	}
	defer set.Close()
	if err := h.InstallA(get, set); err != nil {
		return err
	}
	defer h.ClearA()
	if err := h.ShowTextField(); err != nil {
		return err
	}

	// runTextField returns after the user closes the window. Text typed into
	// the native TextField has already crossed the generated setter callback.
	if err := h.RunTextField(); err != nil {
		return err
	}
	got, err := h.ReadA()
	if err != nil {
		return err
	}
	fmt.Printf("Go state after native TextField close: %q\n", got)
	return nil
}

func libraryPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("executable path: %w", err)
	}
	contents := filepath.Dir(filepath.Dir(exe))
	if filepath.Base(filepath.Dir(exe)) == "MacOS" && filepath.Base(contents) == "Contents" {
		return filepath.Join(contents, "Resources", "libbindingbridge.dylib"), nil
	}
	return filepath.Join("build", "libbindingbridge.dylib"), nil
}
