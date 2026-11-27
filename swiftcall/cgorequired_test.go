//go:build darwin && arm64

package swiftcall

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func TestCgoFreeSwiftCall(t *testing.T) {
	out, err := runCgoFreeNamedTest("TestCall")
	if err != nil {
		t.Fatalf("swiftcall under CGO_ENABLED=0 failed: %v\nOutput:\n%s", err, out)
	}
	t.Logf("PLANTED ENUMERATOR and NULL GREEN: required TestCall ran and passed with CGO disabled:\n%s", out)

	out, err = runCgoFreeNamedTest("TestCal")
	if err == nil {
		t.Fatalf("PLANTED plausible typo TestCal passed despite matching no test:\n%s", out)
	}
	if !strings.Contains(err.Error(), "matched no tests") || !strings.Contains(err.Error(), "^TestCal$") {
		t.Fatalf("typo refusal did not name the filter and no-test outcome: %v", err)
	}
	t.Logf("PLANTED RED plausible typo:\n%v", err)
}

func runCgoFreeNamedTest(name string) ([]byte, error) {
	filter := "^" + regexp.QuoteMeta(name) + "$"
	cmd := exec.Command("go", "test", "-count=1", "-timeout=90m", "-v", "-run", filter, ".")
	cmd.Env = append(withoutEnv(os.Environ(), "CGO_ENABLED"), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("go test -run %q with CGO_ENABLED=0: %w", filter, err)
	}
	if strings.Contains(string(out), "no tests to run") || strings.Contains(string(out), "[no tests to run]") {
		return out, fmt.Errorf("go test -run %q matched no tests; the old check accepted this exact ok line as success:\n%s", filter, out)
	}
	run := regexp.MustCompile(`(?m)^=== RUN   ` + regexp.QuoteMeta(name) + `$`)
	pass := regexp.MustCompile(`(?m)^--- PASS: ` + regexp.QuoteMeta(name) + `(?: \(|$)`)
	if !run.Match(out) || !pass.Match(out) {
		return out, fmt.Errorf("go test -run %q exited 0 without exact RUN and PASS markers for %s:\n%s", filter, name, out)
	}
	return out, nil
}

func withoutEnv(env []string, name string) []string {
	prefix := name + "="
	var out []string
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return out
}
