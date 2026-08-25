package swiftui

import (
	"runtime"
	"testing"
)

// TestDirectResolutionLedgerScope is the SCOPE GUARD for the second ledger
// (direct_resolution_ledger_darwin_arm64_test.go). That file carries a
// darwin/arm64 filename constraint, so on any other target it is not
// compiled and its checks do not exist — including its own in-gate scope
// check, which was vacuous for exactly that reason (caught by session-
// analyzer 8A8CFC97). This file has NO target suffix: it compiles
// everywhere, so this check exists everywhere.
//
// The second-ledger sweep is scoped to darwin/arm64 BY DESIGN — go list's
// .GoFiles is target-specific and a non-compiling file makes no runtime
// resolution. A second build target must add its own ledger deliberately;
// if one appears without this test being updated, fail loudly here.
func TestDirectResolutionLedgerScope(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Fatalf("second-ledger sweep is scoped to darwin/arm64; running on %s/%s means no ledger sweep covers this target — add one deliberately", runtime.GOOS, runtime.GOARCH)
	}
}
