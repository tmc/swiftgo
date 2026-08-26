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

// TestTextDynamic runs in a child process because it creates visible hosts.
func TestTextDynamic(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_TEXT_DYNAMIC_CHILD") != "1" {
		t.Skip("run by TestTextDynamicOracle and TestTextDynamicMutation")
	}
	wrong := os.Getenv("SWIFTUI_V2_TEXT_DYNAMIC_WRONG") == "1"
	var childErr error
	onMain(t, func(t testT) {
		childErr = Run(func(a *App) error {
			for _, test := range []struct {
				name  string
				build func(string) (*View, error)
			}{
				{
					name: "VStack",
					build: func(text string) (*View, error) {
						v, err := a.Text(text)
						if err != nil {
							return nil, err
						}
						return a.VStack(v)
					},
				},
				{
					name: "HStack",
					build: func(text string) (*View, error) {
						v, err := a.Text(text)
						if err != nil {
							return nil, err
						}
						return a.HStack(v)
					},
				},
				{
					name: "ForEach",
					build: func(text string) (*View, error) {
						var buildErr error
						v, err := a.ForEach(1, func(int64) *View {
							child, err := a.Text(text)
							if err != nil {
								buildErr = err
							}
							return child
						})
						if buildErr != nil {
							return nil, buildErr
						}
						return v, err
					},
				},
			} {
				before := "text-dynamic-" + test.name + "-before"
				after := "text-dynamic-" + test.name + "-after"
				root, err := test.build(before)
				if err != nil {
					return fmt.Errorf("%s initial root: %w", test.name, err)
				}
				h, err := a.Host(root)
				if err != nil {
					return fmt.Errorf("%s host: %w", test.name, err)
				}
				if !h.showForTest() {
					_ = h.Close()
					return fmt.Errorf("%s host did not become visible", test.name)
				}
				nextText := after
				if wrong {
					nextText = before
				}
				next, err := test.build(nextText)
				if err == nil {
					err = h.Replace(next)
				}
				if err != nil {
					_ = h.Close()
					return fmt.Errorf("%s replacement: %w", test.name, err)
				}
				if !forEachWindowHasText(h.window, after) {
					_ = h.Close()
					return fmt.Errorf("%s replacement missing text %q", test.name, after)
				}
				if err := h.Close(); err != nil {
					return fmt.Errorf("%s close: %w", test.name, err)
				}
			}
			return nil
		})
	})
	if childErr != nil {
		if wrong {
			t.Fatalf("swiftgo v2 Text dynamicity stale-text mutation active: %v", childErr)
		}
		t.Fatal(childErr)
	}
	fmt.Fprintln(os.Stderr, "swiftgo v2 Text dynamicity oracle active")
}

func TestTextDynamicOracle(t *testing.T) {
	textDynamicChild(t, nil, "swiftgo v2 Text dynamicity oracle active", false)
}

func TestTextDynamicMutation(t *testing.T) {
	textDynamicChild(t, []string{"SWIFTUI_V2_TEXT_DYNAMIC_WRONG=1"}, "swiftgo v2 Text dynamicity stale-text mutation active", true)
}

func textDynamicChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	oracleBridge(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestTextDynamic$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_TEXT_DYNAMIC_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("Text dynamicity child: %v: %s", err, out)
	}
}
