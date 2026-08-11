//go:build darwin && arm64 && cgo && swiftuioracle

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestSwiftUICounterSmoke(t *testing.T) {
	smokeChild(t, nil, "swiftuicounter smoke oracle active", false)
}

func TestSwiftUICounterSmokeMutation(t *testing.T) {
	smokeChild(t, []string{"SWIFTUICOUNTER_BAD_ACTION=1"}, "swiftuicounter wrong-button mutation active: count = 0, want 1", true)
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
