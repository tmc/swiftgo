//go:build darwin && arm64

package swiftui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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
		identity, err := oracleSiblingIdentity(swift)
		if err != nil {
			oracleBuildErr = err
			return
		}
		home, err := os.UserHomeDir()
		if err != nil {
			oracleBuildErr = err
			return
		}
		scratch := oracleScratchPath(home, identity)
		cmd := exec.Command("swift", "build", "-c", "release", "--quiet", "--product", "SwiftUIBridge", "--scratch-path", scratch, "-Xswiftc", "-D", "-Xswiftc", "SWIFTUI_ORACLE")
		cmd.Dir = swift
		if out, err := cmd.CombinedOutput(); err != nil {
			oracleBuildErr = fmt.Errorf("swift build: %w: %s", err, out)
			return
		}
		cmd = exec.Command("swift", "build", "-c", "release", "--show-bin-path", "--scratch-path", scratch, "-Xswiftc", "-D", "-Xswiftc", "SWIFTUI_ORACLE")
		cmd.Dir = swift
		out, err := cmd.CombinedOutput()
		if err != nil {
			oracleBuildErr = fmt.Errorf("swift build --show-bin-path: %w: %s", err, out)
			return
		}
		oracleBuildDylib, oracleBuildErr = oracleDylibPath(out, os.Stat)
		if oracleBuildErr != nil {
			return
		}
		oracleBuildErr = verifyOracleExports(oracleBuildDylib)
	})
	// A checkout that is present but does not build is a failure. Only its
	// absence, decided above, is a skip.
	if oracleBuildErr != nil {
		t.Fatal(oracleBuildErr)
	}
	return oracleBuildDylib
}

func oracleSiblingIdentity(dir string) (string, error) {
	cmd := exec.Command("git", "-C", dir, "rev-parse", "HEAD")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("identify swiftui oracle checkout: %w: %s", err, out)
	}
	commit := strings.TrimSpace(string(out))
	if commit == "" {
		return "", fmt.Errorf("identify swiftui oracle checkout: git returned an empty commit")
	}
	cmd = exec.Command("git", "-C", dir, "status", "--porcelain=v1", "--untracked-files=no")
	out, err = cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("inspect swiftui oracle tracked tree at %s: %w: %s", commit, err, out)
	}
	if dirty := strings.TrimSpace(string(out)); dirty != "" {
		return "", fmt.Errorf("swiftui oracle tracked tree at %s is dirty and cannot be attributed to that commit:\n%s", commit, dirty)
	}
	return commit, nil
}

func oracleScratchPath(home, identity string) string {
	return filepath.Join(home, "tmp", "claude-tmp", "swiftui-oracle-bridge", identity)
}

var oracleRequiredSymbols = []string{
	"SUIBoxAnyView", "SUIText", "SUIImage", "SUICircle", "SUIDivider",
	"SUIEmptyView", "SUIRectangle", "SUIVStack", "SUIVStackAligned",
	"SUIVStackAlignedSpaced", "SUIHStack", "SUIHStackAligned",
	"SUIHStackAlignedSpaced", "SUIOracleHostingView", "SUIRelease",
	"SUIRenderPNG", "SUIViewOpacity", "SUIViewOffset", "SUIViewBold",
	"SUIViewItalic", "SUIViewScaleEffect", "SUIViewRotationEffect",
	"SUIViewFrame", "SUIViewPaddingEdge", "SUIViewShadow",
	"SUIViewForegroundStyle", "SUIViewUnderline", "SUIZStack",
	"SUIViewBorder", "SUIGroup",
}

func verifyOracleExports(path string) error {
	cmd := exec.Command("nm", "-gU", path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("list SwiftUI oracle exports in %s: %w: %s", path, err, out)
	}
	return checkOracleExports(out)
}

func checkOracleExports(out []byte) error {
	present := make(map[string]bool)
	for _, field := range strings.Fields(string(out)) {
		if strings.HasPrefix(field, "_SUI") {
			present[strings.TrimPrefix(field, "_")] = true
		}
	}
	var missing []string
	for _, symbol := range oracleRequiredSymbols {
		if !present[symbol] {
			missing = append(missing, symbol)
		}
	}
	if len(missing) != 0 {
		return fmt.Errorf("SwiftUI oracle is missing required test exports before child launch: %s", strings.Join(missing, ", "))
	}
	return nil
}

func oracleDylibPath(binPath []byte, stat func(string) (os.FileInfo, error)) (string, error) {
	dir := strings.TrimSpace(string(binPath))
	if dir == "" {
		return "", fmt.Errorf("swift build --show-bin-path returned an empty path")
	}
	if strings.Contains(dir, "\n") {
		return "", fmt.Errorf("swift build --show-bin-path returned more than one line: %q", dir)
	}
	path := filepath.Join(dir, "libSwiftUIBridge.dylib")
	info, err := stat(path)
	if err != nil {
		return "", fmt.Errorf("SwiftUIBridge product missing at SwiftPM bin path %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("SwiftUIBridge product at SwiftPM bin path %s is not a regular file", path)
	}
	return path, nil
}

const defaultOracleChildTimeout = 120 * time.Second

func oracleChildTimeout() (time.Duration, error) {
	text := os.Getenv("SWIFTUI_ORACLE_CHILD_TIMEOUT")
	if text == "" {
		return defaultOracleChildTimeout, nil
	}
	d, err := time.ParseDuration(text)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("SWIFTUI_ORACLE_CHILD_TIMEOUT=%q is not a positive duration", text)
	}
	return d, nil
}

func oracleChildCommand(t testT, pattern string) (*exec.Cmd, context.Context, context.CancelFunc) {
	t.Helper()
	timeout, err := oracleChildTimeout()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout+15*time.Second)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run="+pattern, "-test.timeout="+timeout.String())
	return cmd, ctx, cancel
}

func TestOracleDylibPathUsesSwiftPMBinPath(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "arm64-apple-macosx", "release", "libSwiftUIBridge.dylib")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("wrong-layout decoy"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "out", "Products", "Release")
	if _, err := oracleDylibPath([]byte(bin+"\n"), os.Stat); err == nil {
		t.Fatal("old-layout decoy was accepted when the SwiftPM bin path had no dylib")
	} else {
		t.Logf("wrong-layout decoy RED: %v", err)
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(bin, "libSwiftUIBridge.dylib")
	if err := os.WriteFile(want, []byte("dylib"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := oracleDylibPath([]byte(bin+"\n"), os.Stat)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("oracleDylibPath = %q, want %q", got, want)
	}
	t.Logf("SwiftPM bin-path product GREEN: %s", got)
}

func TestOracleSiblingIdentityThreeArms(t *testing.T) {
	dir := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		// Ignore the developer's own git config: it can set commit.gpgsign,
		// which makes this hermetic repo depend on an unlocked signing key.
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-q")
	path := filepath.Join(dir, "Package.swift")
	if err := os.WriteFile(path, []byte("// clean\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "Package.swift")
	runGit("-c", "user.name=swiftgo test", "-c", "user.email=swiftgo@example.invalid", "commit", "-qm", "first")
	first, err := oracleSiblingIdentity(dir)
	if err != nil {
		t.Fatalf("clean tree refused: %v", err)
	}
	firstScratch := oracleScratchPath("/home", first)

	if err := os.WriteFile(path, []byte("// dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := oracleSiblingIdentity(dir); err == nil || !strings.Contains(err.Error(), "Package.swift") {
		t.Fatalf("tracked modification was not refused with its path: %v", err)
	} else {
		t.Logf("dirty sibling attribution RED: %v", err)
	}

	runGit("add", "Package.swift")
	runGit("-c", "user.name=swiftgo test", "-c", "user.email=swiftgo@example.invalid", "commit", "-qm", "second")
	second, err := oracleSiblingIdentity(dir)
	if err != nil {
		t.Fatalf("second clean tree refused: %v", err)
	}
	secondScratch := oracleScratchPath("/home", second)
	if first == second || firstScratch == secondScratch {
		t.Fatalf("distinct clean commits share oracle scratch identity: %s and %s", firstScratch, secondScratch)
	}
	if !strings.HasSuffix(secondScratch, second) {
		t.Fatalf("scratch path %q does not carry tracked-tree identity %s", secondScratch, second)
	}
	t.Logf("clean commit namespaces GREEN: %s != %s", first, second)
}

func TestOracleRequiredExportsThreeArms(t *testing.T) {
	var full strings.Builder
	for _, symbol := range oracleRequiredSymbols {
		fmt.Fprintf(&full, "0000000000000000 T _%s\n", symbol)
	}
	missing := strings.Replace(full.String(), "0000000000000000 T _SUIGroup\n", "", 1)
	if err := checkOracleExports([]byte(missing)); err == nil || !strings.Contains(err.Error(), "SUIGroup") {
		t.Fatalf("missing SUIGroup export was not refused by name: %v", err)
	} else {
		t.Logf("missing pre-child export RED: %v", err)
	}
	if err := checkOracleExports([]byte(full.String())); err != nil {
		t.Fatalf("complete export set refused: %v", err)
	}
	t.Logf("complete pre-child export set GREEN: %d symbols", len(oracleRequiredSymbols))

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	source, err := os.ReadFile(filepath.Join(filepath.Dir(file), "swiftui_darwin_arm64_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`lookup\("([^"]+)"\)`)
	var lookups []string
	for _, match := range re.FindAllSubmatch(source, -1) {
		lookups = append(lookups, string(match[1]))
	}
	want := append([]string(nil), oracleRequiredSymbols...)
	sort.Strings(lookups)
	sort.Strings(want)
	if strings.Join(lookups, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("pre-child export inventory does not match test-side lookup table:\nlookup=%v\nrequired=%v", lookups, want)
	}
	t.Logf("lookup-table inventory GREEN: all %d test-side symbols covered", len(want))
}

func TestOracleChildTimeout(t *testing.T) {
	t.Setenv("SWIFTUI_ORACLE_CHILD_TIMEOUT", "")
	got, err := oracleChildTimeout()
	if err != nil || got != 120*time.Second {
		t.Fatalf("default timeout = %v, %v; want 120s", got, err)
	}
	t.Setenv("SWIFTUI_ORACLE_CHILD_TIMEOUT", "3m")
	got, err = oracleChildTimeout()
	if err != nil || got != 3*time.Minute {
		t.Fatalf("configured timeout = %v, %v; want 3m", got, err)
	}
	cmd, ctx, cancel := oracleChildCommand(t, "^TestDecoy$")
	defer cancel()
	wantArgs := []string{os.Args[0], "-test.run=^TestDecoy$", "-test.timeout=3m0s"}
	if strings.Join(cmd.Args, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("oracle child args = %q, want %q", cmd.Args, wantArgs)
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("oracle child context has no deadline")
	}
	remaining := time.Until(deadline)
	if remaining < 3*time.Minute || remaining > 3*time.Minute+15*time.Second {
		t.Fatalf("oracle child context budget = %v, want child timeout plus at most 15s", remaining)
	}
	t.Logf("anchored child filter and configured budget GREEN: %q", cmd.Args[1:])
	t.Setenv("SWIFTUI_ORACLE_CHILD_TIMEOUT", "not-a-duration")
	if _, err := oracleChildTimeout(); err == nil {
		t.Fatal("invalid oracle child timeout accepted")
	} else {
		t.Logf("invalid timeout RED: %v", err)
	}
}

func literal25SecondOracleChildren(files map[string]string) []string {
	needle := "-test.timeout=" + "25s"
	var names []string
	for name, text := range files {
		if strings.Contains(text, needle) {
			names = append(names, name)
		}
	}
	return names
}

func TestOracleChildrenDoNotRestoreTheTm4smBudget(t *testing.T) {
	decoy := map[string]string{"decoy.go": `exec.Command(os.Args[0], "-test.timeout=` + `25s")`}
	if got := literal25SecondOracleChildren(decoy); len(got) != 1 || got[0] != "decoy.go" {
		t.Fatalf("planted literal timeout was not found: %v", got)
	}
	t.Log("planted 25-second child budget RED")

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Dir(file)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".go" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = string(data)
	}
	if got := literal25SecondOracleChildren(files); len(got) != 0 {
		t.Fatalf("tm4sm-unsafe 25-second oracle child budgets remain: %v", got)
	}
	t.Logf("shared oracle child budget GREEN across %d Go files", len(files))
}

// reportOracleSkips writes the skip tally to stderr, where it is visible
// without -v. Nothing is written when nothing skipped.
func reportOracleSkips() {
	n := oracleSkips.Load()
	if n == 0 {
		return
	}
	_, err := oracleSourceDir()
	fmt.Fprintf(os.Stderr,
		"swiftui: SKIPPED %d test(s): %v. "+
			"These tests compared nothing; "+
			"set SWIFTUI_ORACLE_REQUIRED=1 to make their absence a failure.\n",
		n, err)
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
