//go:build darwin && !swiftgenmutation

package swiftgen

import (
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const mutationSuiteChild = "SWIFTGO_MUTATION_SUITE_CHILD"

// TestSwiftgenMutationSuite runs the tagged mutation suite as part of the
// ordinary package test. Tagged mutation tests run child Go tests themselves;
// the environment marker keeps those children from launching the suite again.
// The suite needs the repository's 90-minute test budget; a default 10-minute
// parent fails here with the invocation to use instead of timing out mid-suite.
func TestSwiftgenMutationSuite(t *testing.T) {
	if os.Getenv(mutationSuiteChild) == "1" {
		return
	}
	timeoutFlag := flag.Lookup("test.timeout")
	if timeoutFlag == nil {
		t.Fatal("mutation suite cannot read the parent test timeout; run go test -count=1 -timeout=90m ./...")
	}
	parentTimeout, err := time.ParseDuration(timeoutFlag.Value.String())
	if err != nil {
		t.Fatalf("mutation suite cannot parse parent test timeout %q: %v", timeoutFlag.Value.String(), err)
	}
	if parentTimeout != 0 && parentTimeout < 90*time.Minute {
		t.Fatalf("mutation suite requires a 90-minute parent timeout; run go test -count=1 -timeout=90m ./...")
	}
	cmd := exec.Command("go", "test", "-count=1", "-tags=swiftgenmutation", "-timeout=90m", "-v", ".")
	cmd.Env = append(os.Environ(), mutationSuiteChild+"=1")
	out, err := cmd.CombinedOutput()
	text := string(out)
	const decoy = "--- PASS: TestSwiftgenMutationSuiteDecoy"
	if !strings.Contains(text, decoy) {
		t.Fatalf("tagged mutation suite did not run its decoy in the same child test: %v\n%s", err, text)
	}
	if err != nil {
		t.Fatalf("tagged mutation suite: %v\n%s", err, text)
	}
}
