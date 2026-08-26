//go:build darwin && arm64 && !swiftuioracle

package swiftui

import (
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// swiftuioracleChild marks the tagged child so it does not launch the suite
// again when the parent re-execs the package binary.
const swiftuioracleChild = "SWIFTGO_SWIFTUIORACLE_CHILD"

// TestSwiftuiOracleSuite launches the full -tags swiftuioracle suite from the
// ordinary untagged path, so `go test ./...` cannot read green while the
// oracle population is red. TestLifecycleOracle sat red through a whole audit
// cycle because nothing ran these 85 files by default; this launcher closes
// that door.
//
// Parent budget: read from the parent's own -test.timeout and fail fast with
// the exact invocation required if it is too small — never panic mid-run.
//
// Recursion guard: excluded from tagged builds by the build line, plus the
// inherited swiftuioracleChild marker.
//
// Failure preservation: if the child fails, the launcher re-runs it verbose
// once, saves both outputs to swiftuioracle-suite-failure.log, and surfaces
// the path with a tail — an undiagnosable red gets treated as environmental
// and re-run until green, so this launcher must name what failed.
func TestSwiftuiOracleSuite(t *testing.T) {
	if os.Getenv(swiftuioracleChild) == "1" {
		return
	}
	timeoutFlag := flag.Lookup("test.timeout")
	if timeoutFlag == nil {
		t.Fatal("swiftuioracle suite cannot read the parent test timeout; run go test -count=1 -timeout=90m ./swiftui/")
	}
	parentTimeout, err := time.ParseDuration(timeoutFlag.Value.String())
	if err != nil {
		t.Fatalf("swiftuioracle suite cannot parse parent test timeout %q: %v", timeoutFlag.Value.String(), err)
	}
	if parentTimeout != 0 && parentTimeout < 90*time.Minute {
		t.Fatalf("swiftuioracle suite requires a 90-minute parent timeout; "+
			"run go test -count=1 -timeout=90m ./swiftui/ (parent had %s)", parentTimeout)
	}

	runChild := func(verbose bool) ([]byte, error) {
		// -v is mandatory: pass/skip/decoy detection parses --- PASS / --- SKIP
		// markers that plain output does not print.
		args := []string{"test", "-count=1", "-tags=swiftuioracle", "-timeout=85m", "-v"}
		if verbose {
			args = append(args, "-v")
		}
		args = append(args, ".")
		c := exec.Command("go", args...)
		c.Env = append(os.Environ(), swiftuioracleChild+"=1")
		return c.CombinedOutput()
	}

	out, err := runChild(false)
	text := string(out)
	if err != nil {
		vout, verr := runChild(true)
		var buf strings.Builder
		buf.WriteString("--- non-verbose run ---\n")
		buf.WriteString(text)
		buf.WriteString("\n--- verbose re-run ---\n")
		buf.Write(vout)
		diagPath := "swiftuioracle-suite-failure.log"
		if werr := os.WriteFile(diagPath, []byte(buf.String()), 0o644); werr != nil {
			diagPath = "(unwritable: " + werr.Error() + ")"
		}
		t.Fatalf("swiftuioracle suite failed: %v\nverbose re-run: %v\n"+
			"both outputs preserved at %s\n--- verbose tail (last 60 lines) ---\n%s",
			err, verr, diagPath, tailLines(string(vout), 60))
	}

	const decoy = "--- PASS: TestSwiftuiOracleSuiteDecoy"
	if !strings.Contains(text, decoy) {
		t.Fatalf("swiftuioracle suite did not run its decoy in the same child run — "+
			"the tagged build may not have compiled or executed: %v\n%s", err, text)
	}

	passes := strings.Count(text, "--- PASS")
	skips := strings.Count(text, "--- SKIP")
	fails := strings.Count(text, "--- FAIL")

	if fails > 0 {
		t.Fatalf("swiftuioracle suite: %d FAIL(s), %d pass(es), %d skip(s): %v\n%s",
			fails, passes, skips, err, text)
	}
	if skips > 0 && passes <= skips {
		t.Fatalf("swiftuioracle suite: %d skip(s) vs %d pass(es) — a fully-skipped "+
			"suite is not coverage; this host declined the oracle surface", skips, passes)
	}
	t.Logf("swiftuioracle suite: %d pass(es), %d skip(s)", passes, skips)
}

// tailLines returns the last n lines of s.
func tailLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
