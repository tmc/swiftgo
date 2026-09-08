package asyncprobe

import (
	"context"
	"testing"
	"time"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestGeneratedActorHandshake checks composition through generated methods.
// No raw entry point, AsyncPlan or direct actor-member call is used here.
func TestGeneratedActorHandshake(t *testing.T) {
	lib, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := lib.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, tt := range []struct {
		name        string
		input, want int
	}{
		{"first", 7, 73}, {"reuse", 11, 113},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			before := swiftcall.AsyncCallsLive()
			doubles, orphans := swiftcall.AsyncDoubleCompletions(), swiftcall.AsyncOrphanCompletions()
			if got, err := lib.Ready(ctx); err != nil || got != 0 {
				t.Fatalf("initial ready = %d, %v; want 0", got, err)
			}
			type result struct {
				value int
				err   error
			}
			done := make(chan result, 1)
			go func() { v, err := lib.Suspended(ctx, tt.input); done <- result{v, err} }()
			joined := false
			// Cancellation alone cannot resume a checked continuation. On failure,
			// keep trying resume until the worker registers, and join it before Close.
			defer func() {
				deadline := time.Now().Add(10 * time.Second)
				for !joined && time.Now().Before(deadline) {
					if _, err := lib.Resume(context.Background()); err != nil {
						t.Errorf("cleanup resume: %v", err)
						break
					}
					select {
					case <-done:
						joined = true
					default:
						time.Sleep(time.Millisecond)
					}
				}
				if !joined {
					t.Error("cleanup did not join suspended worker")
				}
				if got := swiftcall.AsyncCallsLive(); got != before {
					t.Errorf("live calls = %d, want %d", got, before)
				}
				if swiftcall.AsyncDoubleCompletions() != doubles || swiftcall.AsyncOrphanCompletions() != orphans {
					t.Error("duplicate or orphan completion")
				}
			}()
			// Pace retries on busy hosts; the Ready observation proves ordering.
			for {
				ready, err := lib.Ready(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if ready == 1 {
					break
				}
				if ready != 0 {
					t.Fatalf("ready = %d, want 0 or 1", ready)
				}
				if ctx.Err() != nil {
					t.Fatal("actor did not install its continuation")
				}
				time.Sleep(time.Millisecond)
			}
			// Ready executes on the same actor after registration, proving that the
			// waiting operation yielded. A duration or a pre-suspension flag cannot.
			select {
			case r := <-done:
				joined = true
				t.Fatalf("completed before resume: %+v", r)
			default:
			}
			if got, err := lib.Resume(ctx); err != nil || got != 1 {
				t.Fatalf("resume = %d, %v; want 1", got, err)
			}
			select {
			case r := <-done:
				joined = true
				if r.err != nil {
					t.Fatal(r.err)
				}
				if r.value != tt.want {
					t.Errorf("resumed result = %d, want %d", r.value, tt.want)
				}
			case <-ctx.Done():
				t.Fatal("resumed worker did not complete")
			}
			if got, err := lib.Resume(ctx); err != nil || got != 0 {
				t.Errorf("second resume = %d, %v; want 0", got, err)
			}
			if got, err := lib.Ready(ctx); err != nil || got != 0 {
				t.Errorf("final ready = %d, %v; want 0", got, err)
			}
		})
	}
}
