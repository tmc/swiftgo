//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestForEachShrink runs in a child process so an unexpected SwiftUI abort
// cannot leave the tagged suite's AppKit pump alive.
func TestForEachShrink(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_FOREACH_SHRINK_CHILD") != "1" {
		t.Skip("run by TestForEachShrinkOracle and TestForEachShrinkMutation")
	}
	wrong := os.Getenv("SWIFTUI_V2_FOREACH_SHRINK_WRONG") == "1"
	var childErr error
	onMain(t, func(t testT) {
		childErr = Run(func(a *App) error {
			buildStatic := func(count int) (*View, error) {
				children := make([]*View, count)
				for i := range children {
					v, err := a.Text(fmt.Sprintf("static-shrink-%d", i))
					if err != nil {
						return nil, err
					}
					children[i] = v
				}
				return a.VStack(children...)
			}
			static, err := buildStatic(2)
			if err != nil {
				return err
			}
			staticHost, err := a.Host(static)
			if err != nil {
				return err
			}
			defer staticHost.Close()
			if !staticHost.showForTest() {
				return fmt.Errorf("static shrink control host did not become visible")
			}
			staticNext, err := buildStatic(1)
			if err != nil {
				return err
			}
			if err := staticHost.Replace(staticNext); err != nil {
				return err
			}
			if forEachWindowHasText(staticHost.window, "static-shrink-1") {
				return fmt.Errorf("static shrink control retained child %q", "static-shrink-1")
			}
			if err := staticHost.Close(); err != nil {
				return err
			}

			build := func(count int) (*View, error) {
				var buildErr error
				forEach, err := a.ForEach(int64(count), func(index int64) *View {
					v, err := a.Text(fmt.Sprintf("foreach-shrink-%d", index))
					if err != nil {
						buildErr = err
					}
					return v
				})
				if buildErr != nil {
					return nil, buildErr
				}
				if err != nil {
					return nil, err
				}
				return a.VStack(forEach)
			}
			initial, err := build(2)
			if err != nil {
				return err
			}
			h, err := a.Host(initial)
			if err != nil {
				return err
			}
			defer h.Close()
			if !h.showForTest() {
				return fmt.Errorf("ForEach shrink host did not become visible")
			}
			firstCount := 1
			if wrong {
				firstCount = 2
			}
			next, err := build(firstCount)
			if err != nil {
				return err
			}
			if err := h.Replace(next); err != nil {
				return err
			}
			if !forEachWindowHasText(h.window, "foreach-shrink-0") {
				return fmt.Errorf("ForEach shrink lost retained child %q", "foreach-shrink-0")
			}
			if forEachWindowHasText(h.window, "foreach-shrink-1") {
				return fmt.Errorf("ForEach shrink retained removed child %q", "foreach-shrink-1")
			}
			empty, err := build(0)
			if err != nil {
				return err
			}
			if err := h.Replace(empty); err != nil {
				return err
			}
			if forEachWindowHasText(h.window, "foreach-shrink-0") {
				return fmt.Errorf("ForEach shrink retained final child %q", "foreach-shrink-0")
			}
			return nil
		})
	})
	if childErr != nil {
		if wrong {
			t.Fatalf("swiftgo v2 ForEach shrink mutation active: %v", childErr)
		}
		t.Fatal(childErr)
	}
	fmt.Fprintln(os.Stderr, "swiftgo v2 ForEach shrink oracle active")
}

func TestForEachShrinkOracle(t *testing.T) {
	forEachShrinkChild(t, nil, "swiftgo v2 ForEach shrink oracle active", false)
}

func TestForEachShrinkMutation(t *testing.T) {
	forEachShrinkChild(t, []string{"SWIFTUI_V2_FOREACH_SHRINK_WRONG=1"}, "swiftgo v2 ForEach shrink mutation active", true)
}

func forEachShrinkChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	oracleBridge(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestForEachShrink$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_FOREACH_SHRINK_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("ForEach shrink child: %v: %s", err, out)
	}
}
