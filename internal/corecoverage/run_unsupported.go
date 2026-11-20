//go:build !(darwin && arm64)

package corecoverage

import (
	"fmt"
	"os"
	"testing"
)

// Run runs m normally unless SWIFTGO_CORE_LIBRARY is set, in which case it
// fails closed because instrumented core-runtime coverage requires darwin/arm64.
func Run(m *testing.M, fixture string) int {
	if os.Getenv("SWIFTGO_CORE_LIBRARY") != "" {
		fmt.Fprintln(os.Stderr, "core coverage: requires darwin/arm64")
		return 1
	}
	return m.Run()
}
