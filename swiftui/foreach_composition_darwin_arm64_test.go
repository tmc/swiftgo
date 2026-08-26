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

// TestForEachFullComposition runs only in its child process. It has the same
// folded VStack shape as the counter example: ordinary children precede an
// erased ForEach before the root is hosted.
func TestForEachFullComposition(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_FOREACH_COMPOSITION_CHILD") != "1" {
		t.Skip("run by TestForEachFullCompositionRefusal")
	}
	wrong := os.Getenv("SWIFTUI_V2_FOREACH_COMPOSITION_WRONG") == "1"
	var childErr error
	onMain(t, func(t testT) {
		childErr = Run(func(a *App) error {
			buildStatic := func(count int) (*View, error) {
				children := make([]*View, 4+count)
				for i, text := range []string{"static-title", "static-add", "static-reset", "static-quit"} {
					v, err := a.Text(text)
					if err != nil {
						return nil, err
					}
					children[i] = v
				}
				for i := 0; i < count; i++ {
					v, err := a.Text(fmt.Sprintf("static-child-%d", i))
					if err != nil {
						return nil, err
					}
					children[4+i] = v
				}
				root, err := a.VStack(children...)
				if err != nil {
					return nil, err
				}
				return root.Frame(400, 420)
			}
			staticInitial, err := buildStatic(1)
			if err != nil {
				return err
			}
			staticHost, err := a.Host(staticInitial)
			if err != nil {
				return err
			}
			defer staticHost.Close()
			if !staticHost.showForTest() {
				return fmt.Errorf("static replacement control host did not become visible")
			}
			staticNext, err := buildStatic(2)
			if err != nil {
				return err
			}
			if err := staticHost.Replace(staticNext); err != nil {
				return err
			}
			if !forEachWindowHasText(staticHost.window, "static-child-1") {
				return fmt.Errorf("static replacement control missing child %q", "static-child-1")
			}
			if err := staticHost.Close(); err != nil {
				return err
			}

			build := func(count int) (*View, error) {
				var buildErr error
				forEach, err := a.ForEach(int64(count), func(index int64) *View {
					text := fmt.Sprintf("foreach-child-%d", index)
					if wrong && index == 1 {
						text = "wrong-child"
					}
					v, err := a.Text(text)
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
				children := make([]*View, 4)
				for i, text := range []string{"foreach-title", "foreach-add", "foreach-reset", "foreach-quit"} {
					children[i], err = a.Text(text)
					if err != nil {
						return nil, err
					}
				}
				children = append(children, forEach)
				root, err := a.VStack(children...)
				if err != nil {
					return nil, err
				}
				return root.Frame(400, 420)
			}
			initial, err := build(1)
			if err != nil {
				return err
			}
			h, err := a.Host(initial)
			if err != nil {
				return err
			}
			defer h.Close()
			if !h.showForTest() {
				return fmt.Errorf("ForEach composition host did not become visible")
			}
			next, err := build(2)
			if err != nil {
				return err
			}
			if err := h.Replace(next); err != nil {
				return err
			}
			for _, text := range []string{"foreach-child-0", "foreach-child-1"} {
				if !forEachWindowHasText(h.window, text) {
					return fmt.Errorf("ForEach full composition missing child %q", text)
				}
			}
			return nil
		})
	})
	if childErr != nil {
		if wrong {
			t.Fatalf("swiftgo v2 ForEach full-composition wrong-child mutation active: %v", childErr)
		}
		t.Fatal(childErr)
	}
	fmt.Fprintln(os.Stderr, "swiftgo v2 ForEach full-composition oracle active")
}

func TestForEachFullCompositionOracle(t *testing.T) {
	forEachFullCompositionChild(t, nil, "swiftgo v2 ForEach full-composition oracle active", false)
}

func TestForEachFullCompositionMutation(t *testing.T) {
	forEachFullCompositionChild(t, []string{"SWIFTUI_V2_FOREACH_COMPOSITION_WRONG=1"}, "swiftgo v2 ForEach full-composition wrong-child mutation active", true)
}

func forEachFullCompositionChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	oracleBridge(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestForEachFullComposition$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_FOREACH_COMPOSITION_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("ForEach full-composition child: %v: %s", err, out)
	}
}
