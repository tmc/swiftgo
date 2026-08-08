//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os"
	"os/exec"
	"testing"
)

// TestE1GenericDispatchMutation proves the direct call needs the generic
// value slot before its trailing metadata and witness arguments. The invalid
// call faults in Swift, so it runs in a subprocess rather than taking down the
// oracle process.
func TestE1GenericDispatchMutation(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestE1GenericDispatch$")
	cmd.Env = append(os.Environ(), "SWIFTUI_E1_BAD_ARGUMENT_ORDER=1")
	if err := cmd.Run(); err == nil {
		t.Fatal("missing indirect EmptyView argument unexpectedly survived")
	}
}
