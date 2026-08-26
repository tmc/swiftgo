//go:build darwin && arm64

package swiftui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

// The render oracle is not part of this repository. It is the SwiftUIBridge
// product of the github.com/tmc/swiftui checkout, built from that repo's
// internal/swift package with -D SWIFTUI_ORACLE. Every differential test in
// this package renders the same view twice — once through swiftgo, once
// through that bridge — so without the checkout there is nothing to compare
// against.
//
// The checkout is located as follows:
//
//   - $SWIFTUI_SIBLING_REPO, when set, is the checkout root.
//   - otherwise, the swiftui directory beside this module's directory.
//
// Either way the oracle source is <root>/internal/swift, and it must contain
// Package.swift. A tree without it makes the oracle tests SKIP, naming the
// path that was missing; it never makes them pass. Set
// SWIFTUI_ORACLE_REQUIRED=1 to turn that skip into a failure, which is what a
// CI job that is supposed to have the checkout should do.

// oracleSourceDir returns the sibling checkout's internal/swift directory, or
// an error describing what is absent and how to supply it. The error is a
// statement about the environment only: a present but broken checkout
// resolves here and fails later, in the build.
func oracleSourceDir() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("locate swiftui oracle source: runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "swiftui")
	origin := "the default location beside this module"
	if sibling := os.Getenv("SWIFTUI_SIBLING_REPO"); sibling != "" {
		root, origin = sibling, "$SWIFTUI_SIBLING_REPO"
	}
	swift := filepath.Join(root, "internal", "swift")
	if _, err := os.Stat(filepath.Join(swift, "Package.swift")); err != nil {
		return "", fmt.Errorf("swiftui render oracle unavailable: no Package.swift under %s (from %s): %v; "+
			"the oracle is the SwiftUIBridge product of github.com/tmc/swiftui, which is a separate repository: "+
			"clone it and run with SWIFTUI_SIBLING_REPO=<checkout>, where <checkout>/internal/swift/Package.swift exists",
			swift, origin, err)
	}
	return swift, nil
}

// oracleSkips counts the tests this process skipped for a missing oracle
// checkout. TestMain reports it, so a run in which every differential test
// skipped cannot be read as a run in which every differential test passed.
var oracleSkips atomic.Int64

// requireOracleSource skips the calling test when the sibling checkout is
// absent, and does nothing at all otherwise. It is the ONLY skip in the
// oracle path: a checkout that is present but whose bridge fails to build, or
// whose rendering disagrees with swiftgo, is a failure and stays one.
//
// Tests that drive the oracle in a child process must call this in the
// PARENT. A child that skips exits 0 without its marker, which the parent
// reads as a failure — correctly, but with a misleading message.
func requireOracleSource(t testT) string {
	t.Helper()
	swift, err := oracleSourceDir()
	if err == nil {
		return swift
	}
	if os.Getenv("SWIFTUI_ORACLE_REQUIRED") == "1" {
		t.Fatalf("SWIFTUI_ORACLE_REQUIRED=1: %v", err)
	}
	oracleSkips.Add(1)
	t.Skipf("%v", err)
	return ""
}

var (
	oracleBuildOnce  sync.Once
	oracleBuildDylib string
	oracleBuildErr   error
)

// oracleBridge builds the SwiftUIBridge oracle from the sibling checkout and
// returns the dylib. The build runs once per process, in whichever test needs
// it first.
//
// Tests that drive the oracle in a child process build it here, in the
// parent, before spawning: the children run under short -test.timeout
// budgets, and a cold build takes longer than any of them. A tree that only
// looked slow on the first run after a checkout is the same class of
// environment gap as a tree that failed to find the source at all.
func oracleBridge(t testT) string {
	t.Helper()
	swift := requireOracleSource(t)
	oracleBuildOnce.Do(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			oracleBuildErr = err
			return
		}
		scratch := filepath.Join(home, "tmp", "claude-tmp", "swiftui-oracle-bridge")
		cmd := exec.Command("swift", "build", "-c", "release", "--quiet", "--product", "SwiftUIBridge", "--scratch-path", scratch, "-Xswiftc", "-D", "-Xswiftc", "SWIFTUI_ORACLE")
		cmd.Dir = swift
		if out, err := cmd.CombinedOutput(); err != nil {
			oracleBuildErr = fmt.Errorf("swift build: %w: %s", err, out)
			return
		}
		oracleBuildDylib = filepath.Join(scratch, "arm64-apple-macosx", "release", "libSwiftUIBridge.dylib")
	})
	// A checkout that is present but does not build is a failure. Only its
	// absence, decided above, is a skip.
	if oracleBuildErr != nil {
		t.Fatal(oracleBuildErr)
	}
	return oracleBuildDylib
}

// reportOracleSkips writes the skip tally to stderr, where it is visible
// without -v. Nothing is written when nothing skipped.
func reportOracleSkips() {
	n := oracleSkips.Load()
	if n == 0 {
		return
	}
	swift := filepath.Join("<SWIFTUI_SIBLING_REPO>", "internal", "swift")
	if sibling := os.Getenv("SWIFTUI_SIBLING_REPO"); sibling != "" {
		swift = filepath.Join(sibling, "internal", "swift")
	}
	fmt.Fprintf(os.Stderr,
		"swiftui: SKIPPED %d test(s): the render oracle checkout is absent (%s). "+
			"These tests compared nothing. Clone github.com/tmc/swiftui and set SWIFTUI_SIBLING_REPO to make them run; "+
			"set SWIFTUI_ORACLE_REQUIRED=1 to make their absence a failure.\n",
		n, swift)
}

// TestOracleSourceGate states the oracle precondition as a test, so the
// package's dependency on a repository it does not contain is visible in the
// test list rather than only in a chdir error.
func TestOracleSourceGate(t *testing.T) {
	swift, err := oracleSourceDir()
	if err != nil {
		if os.Getenv("SWIFTUI_ORACLE_REQUIRED") == "1" {
			t.Fatalf("SWIFTUI_ORACLE_REQUIRED=1: %v", err)
		}
		oracleSkips.Add(1)
		t.Skipf("%v", err)
	}
	t.Logf("swiftui render oracle source: %s", swift)
}
