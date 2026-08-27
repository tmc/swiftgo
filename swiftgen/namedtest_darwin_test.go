//go:build darwin

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func runNamedGoTest(cmd *exec.Cmd, name string) ([]byte, error) {
	filter := "^" + regexp.QuoteMeta(name) + "$"
	wantArgs := []string{"-count=1", "-timeout=90m", "-v", "-run", filter}
	for _, want := range wantArgs {
		found := false
		for _, arg := range cmd.Args[1:] {
			if arg == want {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("go test for %s is missing required argument %q", name, want)
		}
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("go test -run %q failed: %w\n%s", filter, err, out)
	}
	text := string(out)
	if strings.Contains(text, "no tests to run") || strings.Contains(text, "[no tests to run]") {
		return out, fmt.Errorf("go test -run %q matched no tests; go test exits 0 for this outcome:\n%s", filter, out)
	}
	run := regexp.MustCompile(`(?m)^=== RUN   ` + regexp.QuoteMeta(name) + `$`)
	pass := regexp.MustCompile(`(?m)^--- PASS: ` + regexp.QuoteMeta(name) + `(?: \(|$)`)
	if !run.Match(out) {
		return out, fmt.Errorf("go test -run %q exited 0 but the specific test %s did not run:\n%s", filter, name, out)
	}
	if !pass.Match(out) {
		return out, fmt.Errorf("go test -run %q exited 0 but the specific test %s did not pass:\n%s", filter, name, out)
	}
	return out, nil
}

func namedGoTestCommand(dir, name string, extra ...string) *exec.Cmd {
	args := []string{"test"}
	args = append(args, extra...)
	args = append(args, "-count=1", "-timeout=90m", "-v", "-run", "^"+regexp.QuoteMeta(name)+"$", ".")
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	return cmd
}

func TestNamedGoTestRefusesTypo(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module namedtestdecoy\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const decoy = "TestNamedGateDecoy"
	src := "package namedtestdecoy\n\nimport \"testing\"\n\nfunc " + decoy + "(t *testing.T) {}\n"
	if err := os.WriteFile(filepath.Join(dir, "decoy_test.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runNamedGoTest(namedGoTestCommand(dir, decoy), decoy)
	if err != nil {
		t.Fatalf("NULL control did not run the planted decoy: %v", err)
	}
	t.Logf("PLANTED ENUMERATOR and NULL GREEN: required %s ran and passed:\n%s", decoy, out)

	const typo = "TestNamedGateDecy"
	out, err = runNamedGoTest(namedGoTestCommand(dir, typo), typo)
	if err == nil {
		t.Fatalf("PLANTED typo %s passed despite matching no test:\n%s", typo, out)
	}
	if !strings.Contains(err.Error(), `matched no tests`) || !strings.Contains(err.Error(), `^TestNamedGateDecy$`) {
		t.Fatalf("typo refusal did not name the exact filter and no-test outcome: %v", err)
	}
	t.Logf("PLANTED RED plausible typo:\n%v", err)
}
