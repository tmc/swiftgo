//go:build darwin && arm64 && swiftuioracle

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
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
	for _, arm := range []string{"control", "unhosted-view", "host", "host-latent", "cleanup"} {
		t.Run(arm, func(t *testing.T) {
			for run := 1; run <= 20; run++ {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProductionLifetimeArm$")
				cmd.Env = append(os.Environ(), "SWIFTGO_LIFETIME_ARM="+arm)
				out, err := cmd.CombinedOutput()
				timedOut := ctx.Err() != nil
				cancel()
				if err != nil || timedOut || !hasLifetimeMarkers(string(out), arm) {
					t.Fatalf("run %d: %v: %s", run, err, out)
				}
			}
		})
	}
}

func TestProductionLifetimeMarkerMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProductionLifetimeArm$")
	cmd.Env = append(os.Environ(), "SWIFTGO_LIFETIME_ARM=host", "SWIFTGO_LIFETIME_DROP_MARKER=second run-loop turn")
	out, err := cmd.CombinedOutput()
	if err != nil || ctx.Err() != nil {
		t.Fatalf("marker mutation child: %v: %s", err, out)
	}
	if hasLifetimeMarkers(string(out), "host") {
		t.Fatalf("marker mutation was not detected: %s", out)
	}
}

func TestProductionLifetimeOuterPumpMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProductionLifetimeArm$")
	cmd.Env = append(os.Environ(), "SWIFTGO_LIFETIME_ARM=host", "SWIFTGO_LIFETIME_OUTER_PUMP=1")
	out, err := cmd.CombinedOutput()
	if err != nil || ctx.Err() != nil || !bytes.Contains(out, []byte("Run returned")) {
		t.Fatalf("outer-pump mutation failed: %v: %s", err, out)
	}
	t.Log("survivor: a production Run nested in an outer AppKit pump returned cleanly; the historical TestMain os.Exit shutdown mutation remains a separate harness-only failure")
}

func hasLifetimeMarkers(output, arm string) bool {
	var want []string
	switch arm {
	case "host-latent":
		want = []string{"callback entered", "Close returned", "second run-loop turn", "latent turn 200", "loop stopped", "Run returned"}
	case "control", "cleanup":
		want = []string{"callback entered", "Close skipped", "second run-loop turn", "loop stopped", "Run returned"}
	default:
		want = []string{"callback entered", "Close returned", "second run-loop turn", "loop stopped", "Run returned"}
	}
	known := make(map[string]bool, len(want))
	for _, marker := range want {
		known[marker] = true
	}
	var got []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if known[line] {
			got = append(got, line)
		}
	}
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func runProductionLifetimeArm(arm string) error {
	if os.Getenv("SWIFTGO_LIFETIME_OUTER_PUMP") == "1" {
		return runNestedProductionLifetimeArm(arm)
	}
	err := swiftui.Run(func(app *swiftui.App) error {
		view, err := app.Text("lifetime probe")
		if err != nil {
			return err
		}
		var host *swiftui.Host
		if arm != "unhosted-view" {
			host, err = app.Host(view)
			if err != nil {
				return err
			}
			if err := host.Show(); err != nil {
				return err
			}
		} else {
			// Keep AppKit's application lifecycle alive with a separate visible
			// host. The target view remains genuinely unhosted.
			sentinel, err := app.Text("lifetime sentinel")
			if err != nil {
				return err
			}
			sentinelHost, err := app.Host(sentinel)
			if err != nil {
				return err
			}
			if err := sentinelHost.Show(); err != nil {
				return err
			}
		}

		var pump uintptr
		turns := 0
		stopped := false
		pump, _ = newLifetimePump(func() {
			lifetimeMarker("callback entered")
			switch arm {
			case "unhosted-view":
				if err := view.Close(); err != nil {
					panic(err)
				}
				lifetimeMarker("Close returned")
			case "host":
				if err := host.Close(); err != nil {
					panic(err)
				}
				lifetimeMarker("Close returned")
			case "host-latent":
				if err := host.Close(); err != nil {
					panic(err)
				}
				lifetimeMarker("Close returned")
			default:
				lifetimeMarker("Close skipped")
			}
			msgSend(pump, sel("performSelector:withObject:afterDelay:"), sel("swiftgoLifetimeProbe:"), uintptr(0), 0.001)
		}, func() {
			if stopped {
				return
			}
			turns++
			if turns == 1 {
				lifetimeMarker("second run-loop turn")
			}
			if arm == "host-latent" && turns < 200 {
				msgSend(pump, sel("performSelector:withObject:afterDelay:"), sel("swiftgoLifetimeProbe:"), uintptr(0), 0.001)
				return
			}
			if arm == "host-latent" {
				lifetimeMarker("latent turn 200")
			}
			lifetimeMarker("loop stopped")
			stopped = true
			stopLoop()
		})
		msgSend(pump, sel("performSelector:withObject:afterDelay:"), sel("swiftgoLifetimeProbe:"), uintptr(0), 0)
		prepareApplication()
		runLoop()
		return nil
	})
	if err == nil {
		lifetimeMarker("Run returned")
	}
	return err
}

func runNestedProductionLifetimeArm(arm string) error {
	var innerErr error
	var pump uintptr
	pump, _ = newLifetimePump(func() {
		os.Unsetenv("SWIFTGO_LIFETIME_OUTER_PUMP")
		innerErr = runProductionLifetimeArm(arm)
		os.Setenv("SWIFTGO_LIFETIME_OUTER_PUMP", "1")
		stopLoop()
	}, func() {
		stopLoop()
	})
	msgSend(pump, sel("performSelector:withObject:afterDelay:"), sel("swiftgoLifetimeProbe:"), uintptr(0), 0)
	prepareApplication()
	runLoop()
	return innerErr
}

func prepareApplication() {
	app := msgSend(getClass("NSApplication"), sel("sharedApplication"))
	msgSend(app, sel("setActivationPolicy:"), uintptr(0))
	msgSend(app, sel("finishLaunching"))
}

func lifetimeMarker(marker string) {
	if os.Getenv("SWIFTGO_LIFETIME_DROP_MARKER") == marker {
		return
	}
	fmt.Fprintln(os.Stderr, marker)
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
	// Passing a Go []byte as the class name is safe: objc_allocateClassPair
	// copies it. That was measured, not assumed -- it was a candidate mechanism
	// for the SIGSEGV this file's outer-pump mutation hits on macOS 27, on the
	// theory that the name dangled once the slice went unreachable and faulted
	// on a later read. A probe that allocates a class, overwrites the caller's
	// buffer in place and reads class_getName back returns the original name on
	// macOS 26.6, so the theory is refuted and the crash remains unexplained.
	// Recorded here rather than in a scratch file so the next reader of this
	// line does not re-derive it.
	name := []byte(fmt.Sprintf("SwiftgoLifetimeProbe%d\x00", time.Now().UnixNano()))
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
