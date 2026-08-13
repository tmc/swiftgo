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

func TestToggle(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_TOGGLE_CHILD") != "1" {
		t.Skip("run by TestToggleOracle and TestToggleMutation")
	}
	wrong := os.Getenv("SWIFTUI_V2_TOGGLE_WRONG") == "1"
	var childErr error
	onMain(t, func(t testT) {
		childErr = Run(func(a *App) error {
			binding, err := a.BoolBinding(false)
			if err != nil {
				return err
			}
			other, err := a.BoolBinding(false)
			if err != nil {
				return err
			}
			used := binding
			if wrong {
				used = other
			}
			view, err := a.Toggle("toggle-enabled", used)
			if err != nil {
				return err
			}
			h, err := a.Host(view)
			if err != nil {
				return err
			}
			defer h.Close()
			fmt.Println("TestToggle step 1: Show")
			if !h.showForTest() {
				return fmt.Errorf("Toggle host did not become visible")
			}
			fmt.Println("TestToggle step 2: Snapshot before")
			var before bytes.Buffer
			if err := h.Snapshot(&before); err != nil {
				return err
			}
			fmt.Println("TestToggle step 3: pressAt")
			w, height, _, ok := h.contentSize()
			if !ok || h.pressAt(w/2, height/2) != 1 {
				return fmt.Errorf("Toggle press failed")
			}
			fmt.Println("TestToggle step 4: Value")
			got, err := binding.Value()
			if err != nil {
				return err
			}
			if !got {
				return fmt.Errorf("Toggle binding = false, want true")
			}
			fmt.Println("TestToggle step 5: Replace")
			next, err := a.Text(fmt.Sprintf("toggle state: %t", got))
			if err != nil {
				return err
			}
			if err := h.Replace(next); err != nil {
				return err
			}
			fmt.Println("TestToggle step 6: Snapshot after")
			var after bytes.Buffer
			if err := h.Snapshot(&after); err != nil {
				return err
			}
			if bytes.Equal(before.Bytes(), after.Bytes()) {
				return fmt.Errorf("Toggle replacement did not change rendering")
			}
			fmt.Println("TestToggle step 7: done")
			return nil
		})
	})
	if childErr != nil {
		if wrong {
			fmt.Fprintln(os.Stderr, "swiftgo v2 Toggle swapped-binding mutation active")
			t.Fatalf("Toggle child: %v", childErr)
		}
		t.Fatal(childErr)
	}
	fmt.Fprintln(os.Stderr, "swiftgo v2 Toggle oracle active")
}

func TestToggleOracle(t *testing.T) { toggleChild(t, nil, "swiftgo v2 Toggle oracle active", false) }
func TestToggleMutation(t *testing.T) {
	toggleChild(t, []string{"SWIFTUI_V2_TOGGLE_WRONG=1"}, "swiftgo v2 Toggle swapped-binding mutation active", true)
}

func toggleChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestToggle$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_TOGGLE_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("Toggle child: err=%v out=%s", err, string(out))
	}
}
