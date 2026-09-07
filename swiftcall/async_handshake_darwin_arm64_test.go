//go:build darwin && arm64

package swiftcall

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
)

// TestAsyncActorHandshake calls three free async entries from Go. The private
// actor serializes readiness and resumption; this is not a generated actor API.
func TestAsyncActorHandshake(t *testing.T) {
	dir, err := fixturebuild.BuildAs("asyncprobe", filepath.Join("testdata", "async_handshake.swift"))
	if err != nil {
		fixturebuild.SkipOrFail(t, "async fixture: %v", err)
		return
	}
	lib := filepath.Join(dir, "libasyncprobe.dylib")
	rt := asyncRuntime(t)
	start := func(t *testing.T, symbol string, args ...uintptr) *AsyncCall {
		t.Helper()
		fn, err := ReadAsyncFunction(getSymbol(t, lib, symbol+"Tu"))
		if err != nil {
			t.Fatal(err)
		}
		plan := AsyncPlan{Symbol: symbol, Args: len(args), Result: AsyncResultInt}
		call, err := plan.Start(rt, fn, args)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(call.Release)
		if err := call.Enqueue(); err != nil {
			t.Fatal(err)
		}
		return call
	}
	wait := func(t *testing.T, call *AsyncCall) uintptr {
		t.Helper()
		select {
		case <-call.Done():
			return call.Outcome().Value
		case <-time.After(10 * time.Second):
			t.Fatal("async completion deadline exceeded")
			return 0
		}
	}
	completed := func(t *testing.T, symbol string) uintptr {
		t.Helper()
		call := start(t, symbol)
		defer call.Release()
		return wait(t, call)
	}
	const (
		suspended = "$s10asyncprobe9suspendedyS2iYaF"
		ready     = "$s10asyncprobe5readySiyYaF"
		resume    = "$s10asyncprobe6resumeSiyYaF"
	)
	tests := []struct {
		name        string
		input, want uintptr
	}{
		{"first", 7, 73},
		{"reuse", 11, 113},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := AsyncCallsLive()
			doubles, orphans := AsyncDoubleCompletions(), AsyncOrphanCompletions()
			if got := completed(t, ready); got != 0 {
				t.Fatalf("initial ready = %d, want 0", got)
			}
			call := start(t, suspended, tt.input)
			deadline := time.Now().Add(10 * time.Second)
			for completed(t, ready) == 0 {
				if time.Now().After(deadline) {
					t.Fatal("actor did not install its continuation")
				}
				runtime.Gosched()
			}
			// ready ran on the same actor after wait installed the continuation.
			// The actor therefore yielded; no duration is used as that evidence.
			select {
			case <-call.Done():
				t.Fatal("suspended call completed before resume")
			default:
			}
			if got := completed(t, resume); got != 1 {
				t.Fatalf("resume = %d, want one consumed continuation", got)
			}
			if got := wait(t, call); got != tt.want {
				t.Errorf("resumed result = %d, want %d", got, tt.want)
			}
			call.Release()
			if got := completed(t, resume); got != 0 {
				t.Errorf("second resume = %d, want 0", got)
			}
			if got := completed(t, ready); got != 0 {
				t.Errorf("final ready = %d, want 0", got)
			}
			if got := AsyncCallsLive(); got != before {
				t.Errorf("live calls = %d, want %d", got, before)
			}
			if AsyncDoubleCompletions() != doubles || AsyncOrphanCompletions() != orphans {
				t.Error("handshake produced duplicate or orphan completions")
			}
		})
	}
}
