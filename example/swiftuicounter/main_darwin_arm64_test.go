//go:build darwin && arm64 && swiftuioracle

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSwiftUICounterSmoke(t *testing.T) {
	smokeChild(t, nil, "swiftuicounter smoke oracle active", false)
}

func TestSwiftUICounterSmokeMutation(t *testing.T) {
	smokeChild(t, []string{"SWIFTUICOUNTER_BAD_ACTION=1"}, "swiftuicounter wrong-button mutation active: count = 0, want 1", true)
}

func TestSwiftUICounterResetMutation(t *testing.T) {
	smokeChild(t, []string{"SWIFTUICOUNTER_BAD_RESET=1"}, "swiftuicounter wrong-reset mutation active: count = 1, want 0", true)
}

func TestSwiftUICounterPump(t *testing.T) {
	smokeChild(t, []string{"SWIFTUICOUNTER_SMOKE_PUMP=1"}, "swiftuicounter smoke oracle active", false)
}

func TestSwiftUICounterNoStopMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "run", ".")
	cmd.Env = append(os.Environ(), "SWIFTUICOUNTER_SMOKE=1", "SWIFTUICOUNTER_SMOKE_PUMP=1", "SWIFTUICOUNTER_NO_STOP=1")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	log, err := os.CreateTemp(filepath.Join(home, "tmp"), "swiftuicounter-no-stop-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(log.Name())
	cmd.Stdout = log
	cmd.Stderr = log
	err = cmd.Run()
	if closeErr := log.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	out, readErr := os.ReadFile(log.Name())
	if readErr != nil {
		t.Fatal(readErr)
	}
	if err == nil || ctx.Err() == nil || !bytes.Contains(out, []byte("swiftuicounter no-stop mutation active")) {
		t.Fatalf("swiftuicounter no-stop mutation: %v: %s", err, out)
	}
}

func smokeChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "run", ".")
	cmd.Env = append(os.Environ(), "SWIFTUICOUNTER_SMOKE=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("swiftuicounter smoke child: %v: %s", err, out)
	}
}
