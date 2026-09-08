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
	if os.Getenv("SWIFTGO_MUTATION") != "1" {
		t.Skip("skipping swiftgen mutation suite: set SWIFTGO_MUTATION=1 to run")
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
	if strings.Contains(text, "no tests to run") || strings.Contains(text, "[no test files]") {
		t.Fatalf("tagged mutation suite matched no tests:\n%s", text)
	}
	const decoy = "--- PASS: TestSwiftgenMutationSuiteDecoy"
	if !strings.Contains(text, decoy) {
		t.Fatalf("tagged mutation suite did not run its decoy in the same child test: %v\n%s", err, text)
	}
	if err != nil {
		t.Fatalf("tagged mutation suite: %v\n%s", err, text)
	}
}

// TestSwiftgenMutationSuiteOptInTeeth proves that TestSwiftgenMutationSuite
// explicitly skips when SWIFTGO_MUTATION is unset or not "1", and that the skip
// is observable with the exact reason rather than silently passing.
func TestSwiftgenMutationSuiteOptInTeeth(t *testing.T) {
	cmd := exec.Command("go", "test", "-count=1", "-timeout=90m", "-v", "-run", "^TestSwiftgenMutationSuite$", ".")
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SWIFTGO_MUTATION=") && !strings.HasPrefix(kv, mutationSuiteChild+"=") {
			env = append(env, kv)
		}
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil {
		t.Fatalf("go test -run ^TestSwiftgenMutationSuite$ failed when SWIFTGO_MUTATION is unset: %v\n%s", err, text)
	}
	const wantSkip = "--- SKIP: TestSwiftgenMutationSuite"
	const wantReason = "skipping swiftgen mutation suite: set SWIFTGO_MUTATION=1 to run"
	if !strings.Contains(text, wantSkip) {
		t.Fatalf("TestSwiftgenMutationSuite did not skip when SWIFTGO_MUTATION is unset:\n%s", text)
	}
	if !strings.Contains(text, wantReason) {
		t.Fatalf("TestSwiftgenMutationSuite skip reason %q not found in output:\n%s", wantReason, text)
	}
	const passMarker = "--- PASS: TestSwiftgenMutationSuite"
	if strings.Contains(text, passMarker) {
		t.Fatalf("TestSwiftgenMutationSuite passed silently instead of skipping:\n%s", text)
	}
}
