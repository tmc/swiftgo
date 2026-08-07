//go:build darwin

package swiftruntime_test

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tmc/swiftgo/swiftruntime"
)

// pinChildEnv names the environment variable that puts TestManagedValuePin into
// its child mode, and selects which half of the contract the child exercises.
const pinChildEnv = "SWIFTGO_MANAGED_VALUE_PIN_CHILD"

// TestManagedValuePin asserts the ownership rule documented on ManagedValue:
// Destroy releases the pin, and dropping a ManagedValue without destroying it
// leaves the buffer pinned, which the collector reports by panicking.
//
// Both halves run in a child process. The panic comes from the finalizer
// goroutine inside the runtime and cannot be recovered, so it would take the
// test binary with it.
func TestManagedValuePin(t *testing.T) {
	if mode := os.Getenv(pinChildEnv); mode != "" {
		pinChild(t, mode)
		return
	}
	tests := []struct {
		mode      string
		wantPanic bool
	}{
		{"destroy", false},
		{"drop", true},
	}
	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestManagedValuePin$", "-test.v")
			cmd.Env = append(os.Environ(), pinChildEnv+"="+tt.mode)
			out, err := cmd.CombinedOutput()
			const want = "found leaking pinned pointer"
			gotPanic := strings.Contains(string(out), want)
			if gotPanic != tt.wantPanic {
				t.Errorf("child %q: pin leak panic = %v, want %v\nerr: %v\noutput:\n%s",
					tt.mode, gotPanic, tt.wantPanic, err, out)
			}
			if !tt.wantPanic && err != nil {
				t.Errorf("child %q: %v\noutput:\n%s", tt.mode, err, out)
			}
		})
	}
}

// pinChild runs inside the child process. It allocates a ManagedValue in a
// scope it does not outlive, destroying it first only in "destroy" mode, then
// collects. In "drop" mode the collector finds the pin still held and panics.
func pinChild(t *testing.T, mode string) {
	rt := open(t)
	typ, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatalf("TypeByMangledName(Si): %v", err)
	}

	// In its own function so that mv is dead on return, with no stack slot
	// keeping it reachable.
	func() {
		mv, err := swiftruntime.NewManagedValue(typ)
		if err != nil {
			t.Fatalf("NewManagedValue: %v", err)
		}
		if mode == "destroy" {
			if err := mv.Destroy(); err != nil {
				t.Fatalf("Destroy: %v", err)
			}
		}
	}()

	// The first cycle queues the pinner's finalizer, the second lets it be
	// reached; the finalizer itself runs on its own goroutine.
	runtime.GC()
	runtime.GC()
	time.Sleep(100 * time.Millisecond)
}
