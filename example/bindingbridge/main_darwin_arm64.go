//go:build darwin && arm64 && bindingbridgeexample

// Command bindingbridge opens an experimental Swift-owned Binding<String>
// TextField bridge.
//
// Build the helper and generated package with ./build.sh before running this
// command. The helper owns Binding's isolated closure adaptation; this command
// lends only generated direct String callbacks to that concrete Swift API.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tmc/swiftgo/example/bindingbridge/bindingbridge"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "bindingbridge:", err)
		os.Exit(1)
	}
}

func run() error {
	lib := filepath.Join("build", "libbindingbridge.dylib")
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
