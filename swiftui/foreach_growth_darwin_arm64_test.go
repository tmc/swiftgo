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

// TestForEachGrowth runs in a child process so an unexpected SwiftUI abort
// cannot leave the tagged suite's AppKit pump alive. It extends the
// shrink-only residual coverage: a live ForEach under a persistent host must
// render every added element when the collection grows 2 -> 3 -> 5.
func TestForEachGrowth(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_FOREACH_GROWTH_CHILD") != "1" {
		t.Skip("run by TestForEachGrowthOracle and TestForEachGrowthMutation")
	}
	drop := os.Getenv("SWIFTUI_V2_FOREACH_GROWTH_DROP") == "1"
	var childErr error
	onMain(t, func(t testT) {
		childErr = Run(func(a *App) error {
			build := func(total int) (*View, error) {
				count := int64(total)
				if drop && total == 5 {
					// CONTENT mutation: silently drop one growth element
					// from the final collection.
					count = 4
				}
				forEach, err := a.ForEach(count, func(index int64) *View {
					v, err := a.Text(fmt.Sprintf("foreach-growth-%d", index))
					if err != nil {
						return nil
					}
					return v
				})
				if err != nil {
					return nil, err
				}
				return a.VStack(forEach)
			}
			var window uintptr
			expectVisible := func(ids ...string) error {
				for _, id := range ids {
					if !forEachWindowHasText(window, id) {
						return fmt.Errorf("growth did not render added child %q", id)
					}
				}
				return nil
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
				return fmt.Errorf("ForEach growth host did not become visible")
			}
			window = h.window
			mark := func(s string) { t.Logf("GROWTH %s", s) }
			mark("host visible")
			// NOTE: no AX query before the first Replace — querying a
			// freshly-shown window deadlocks the AX handshake (found by
			// probe; the shrink test likewise queries only after Replace).
			// Initial-child retention is asserted as part of step 1 instead.

			mark("building step1")
			step1, err := build(3)
			if err != nil {
				return err
			}
			mark("replacing step1")
			if err := h.Replace(step1); err != nil {
				return err
			}
			mark("replaced step1")
			if err := expectVisible("foreach-growth-0", "foreach-growth-1", "foreach-growth-2"); err != nil {
				return err
			}
			mark("step1 children present")

			step2, err := build(5)
			if err != nil {
				return err
			}
			if err := h.Replace(step2); err != nil {
				return err
			}
			return expectVisible(
				"foreach-growth-0", "foreach-growth-1", "foreach-growth-2",
				"foreach-growth-3", "foreach-growth-4",
			)
		})
	})
	if childErr != nil {
		if drop {
			t.Fatalf("swiftgo v2 ForEach growth mutation active: %v", childErr)
		}
		t.Fatal(childErr)
	}
	fmt.Fprintln(os.Stderr, "swiftgo v2 ForEach growth oracle active")
}

func TestForEachGrowthOracle(t *testing.T) {
	forEachGrowthChild(t, nil, "swiftgo v2 ForEach growth oracle active", false)
}

func TestForEachGrowthMutation(t *testing.T) {
	forEachGrowthChild(t, []string{"SWIFTUI_V2_FOREACH_GROWTH_DROP=1"}, "swiftgo v2 ForEach growth mutation active", true)
}

func forEachGrowthChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	oracleBridge(t)
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestForEachGrowth$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_FOREACH_GROWTH_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("ForEach growth child: %v: %s", err, out)
	}
}
