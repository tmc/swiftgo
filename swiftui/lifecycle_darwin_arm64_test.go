//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRunRejectsWrongThread(t *testing.T) {
	errch := make(chan error, 1)
	go func() {
		errch <- Run(func(*App) error { return nil })
	}()
	if err := <-errch; err == nil || !strings.Contains(err.Error(), "must be called on the process main thread") {
		t.Fatalf("Run from a worker goroutine returned %v, want the main-thread error", err)
	}
}

// TestLifecycle runs the public misuse matrix in a child process. This keeps
// an unexpected ownership abort from taking down the AppKit test pump.
func TestLifecycle(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_LIFECYCLE_CHILD") != "1" {
		t.Skip("run by TestLifecycleOracle and TestLifecycleMutation")
	}
	wrong := os.Getenv("SWIFTUI_V2_LIFECYCLE_WRONG") == "1"
	var app *App
	var binding *BoolBinding
	var root *View
	var childErr error
	onMain(t, func(t testT) {
		childErr = Run(func(a *App) error {
			app = a
			if err := Run(func(*App) error { return nil }); err == nil {
				return fmt.Errorf("recursive Run was accepted")
			}

			closed, err := a.Text("closed view")
			if err != nil {
				return err
			}
			if err := closed.Close(); err != nil {
				return fmt.Errorf("first View.Close: %w", err)
			}
			if err := closed.Close(); err != nil {
				return fmt.Errorf("second View.Close: %w", err)
			}
			if _, err := a.Host(closed); err == nil {
				return fmt.Errorf("Host accepted a closed View")
			}

			root, err = a.Text("host root")
			if err != nil {
				return err
			}
			other := &App{
				rt: a.rt, views: make(map[*View]bool), hosts: make(map[*Host]bool),
				bindings: make(map[*Binding]bool), boolBindings: make(map[*BoolBinding]bool),
				actions: make(map[uintptr]func()), actionContexts: make(map[uintptr]bool),
			}
			if _, err := other.Host(root); err == nil {
				return fmt.Errorf("Host accepted a View owned by another App")
			}
			h, err := a.Host(root)
			if err != nil {
				return err
			}
			if !wrong {
				if err := h.Close(); err != nil {
					return fmt.Errorf("first Host.Close: %w", err)
				}
				if err := h.Close(); err != nil {
					return fmt.Errorf("second Host.Close: %w", err)
				}
			}
			if err := h.Show(); err == nil {
				return fmt.Errorf("Show accepted a closed Host")
			}
			next, err := a.Text("replacement root")
			if err != nil {
				return err
			}
			if err := h.Replace(next); err == nil {
				return fmt.Errorf("Replace accepted a closed Host")
			}
			_ = next.Close()

			zero, err := a.ForEach(0, func(int64) *View { return nil })
			if err != nil {
				return fmt.Errorf("ForEach(0): %w", err)
			}
			if err := zero.Close(); err != nil {
				return fmt.Errorf("ForEach(0).Close: %w", err)
			}
			if _, err := a.ForEach(-1, func(int64) *View { return nil }); err == nil {
				return fmt.Errorf("ForEach accepted a negative count")
			}
			empty, err := a.Button("", func() {})
			if err != nil {
				return fmt.Errorf("Button with empty label: %w", err)
			}
			if err := empty.Close(); err != nil {
				return fmt.Errorf("empty Button.Close: %w", err)
			}
			binding, err = a.BoolBinding(false)
			return err
		})
	})
	if childErr != nil {
		if wrong {
			t.Fatalf("swiftgo v2 lifecycle closed-host mutation active: %v", childErr)
		}
		t.Fatal(childErr)
	}
	if _, err := app.Host(root); err == nil {
		t.Fatal("Host accepted a root retained after Run")
	}
	if _, err := app.Text("after Run"); err == nil {
		t.Fatal("Text accepted an App retained after Run")
	}
	if _, err := binding.Value(); err == nil {
		t.Fatal("BoolBinding.Value accepted a binding retained after Run")
	}
	if err := binding.Set(true); err == nil {
		t.Fatal("BoolBinding.Set accepted a binding retained after Run")
	}
	fmt.Fprintln(os.Stderr, "swiftgo v2 lifecycle oracle active")
}

func TestLifecycleOracle(t *testing.T) {
	lifecycleChild(t, nil, "swiftgo v2 lifecycle oracle active", false)
}

func TestLifecycleMutation(t *testing.T) {
	lifecycleChild(t, []string{"SWIFTUI_V2_LIFECYCLE_WRONG=1"}, "swiftgo v2 lifecycle closed-host mutation active", true)
}

func lifecycleChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	oracleBridge(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLifecycle$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_LIFECYCLE_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("lifecycle child: %v: %s", err, out)
	}
}
