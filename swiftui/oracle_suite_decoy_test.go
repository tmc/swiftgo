//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"os"
	"testing"
)

// TestSwiftuiOracleSuiteDecoy is the planted positive for
// TestSwiftuiOracleSuite (the untagged launcher): the launcher refuses to
// report success unless this test's PASS marker appears in the same child run,
// so a tagged build that compiled but executed nothing cannot read green.
func TestSwiftuiOracleSuiteDecoy(t *testing.T) {
	if os.Getenv("SWIFTGO_SWIFTUIORACLE_CHILD") != "1" {
		t.Skip("planted decoy: runs only under the launcher's child")
	}
	// Reached only if the tagged build compiled, the launcher ran it, and the
	// child marker propagated. Nothing further to assert — presence IS the
	// signal.
}
