//go:build darwin && arm64 && swiftuioracle

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftui"
)

func TestProductionLifetimeArm(t *testing.T) {
	arm := os.Getenv("SWIFTGO_LIFETIME_ARM")
	if arm == "" {
		t.Skip("run by TestProductionLifetimeOracle")
	}
	if err := runProductionLifetimeArm(arm); err != nil {
		t.Fatal(err)
	}
}

func TestProductionLifetimeOracle(t *testing.T) {
	for _, arm := range []string{"control", "view", "host", "cleanup"} {
		t.Run(arm, func(t *testing.T) {
			for run := 1; run <= 20; run++ {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProductionLifetimeArm$")
				cmd.Env = append(os.Environ(), "SWIFTGO_LIFETIME_ARM="+arm)
				out, err := cmd.CombinedOutput()
				timedOut := ctx.Err() != nil
				cancel()
				if err != nil || timedOut || !bytes.Contains(out, []byte("Run returned")) {
					t.Fatalf("run %d: %v: %s", run, err, out)
				}
			}
		})
	}
}

func runProductionLifetimeArm(arm string) error {
	err := swiftui.Run(func(app *swiftui.App) error {
		view, err := app.Text("lifetime probe")
		if err != nil {
			return err
		}
		host, err := app.Host(view)
		if err != nil {
			return err
		}
		if err := host.Show(); err != nil {
			return err
		}

		var pump uintptr
		pump, _ = newLifetimePump(func() {
			fmt.Fprintln(os.Stderr, "callback entered")
			switch arm {
			case "view":
				if err := view.Close(); err != nil {
					panic(err)
				}
				fmt.Fprintln(os.Stderr, "Close returned")
			case "host":
				if err := host.Close(); err != nil {
					panic(err)
				}
				fmt.Fprintln(os.Stderr, "Close returned")
			default:
				fmt.Fprintln(os.Stderr, "Close skipped")
			}
			msgSend(pump, sel("performSelector:withObject:afterDelay:"), sel("swiftgoLifetimeProbe:"), uintptr(0), 0.001)
		}, func() {
			fmt.Fprintln(os.Stderr, "second run-loop turn")
			stopLoop()
		})
		msgSend(pump, sel("performSelector:withObject:afterDelay:"), sel("swiftgoLifetimeProbe:"), uintptr(0), 0)
		activate()
		runLoop()
		fmt.Fprintln(os.Stderr, "loop stopped")
		return nil
	})
	if err == nil {
		fmt.Fprintln(os.Stderr, "Run returned")
	}
	return err
}

func newLifetimePump(first, second func()) (uintptr, uintptr) {
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	var allocateClassPair func(super, name uintptr, extra uintptr) uintptr
	var addMethod func(cls, selector, imp uintptr, types *byte) bool
	var registerClassPair func(cls uintptr)
	purego.RegisterLibFunc(&allocateClassPair, lib, "objc_allocateClassPair")
	purego.RegisterLibFunc(&addMethod, lib, "class_addMethod")
	purego.RegisterLibFunc(&registerClassPair, lib, "objc_registerClassPair")
	name := []byte("SwiftgoLifetimeProbe\x00")
	cls := allocateClassPair(getClass("NSObject"), uintptr(unsafe.Pointer(&name[0])), 0)
	selector := sel("swiftgoLifetimeProbe:")
	types := []byte("v@:@\x00")
	var pump uintptr
	firstTurn := true
	callback := purego.NewCallback(func(uintptr, uintptr, uintptr) {
		if firstTurn {
			first()
			firstTurn = false
			return
		}
		second()
	})
	if !addMethod(cls, selector, callback, &types[0]) {
		panic("class_addMethod")
	}
	registerClassPair(cls)
	pump = msgSend(msgSend(cls, sel("alloc")), sel("init"))
	return pump, callback
}
