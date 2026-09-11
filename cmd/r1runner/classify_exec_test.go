package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The tests below exercise countTests against output produced by an actual
// `go test` run, not against a hand-written string. TestCountTests in
// main_test.go feeds it "--- PASS: X (0s)" directly, which is -v output; the
// runner did not pass -v, so that test stayed green while every passing gate
// in a real run was classified ABSENT ("no tests compiled"). A classifier
// verified only against synthetic input says nothing about its call site.

// fixture writes a one-test module that passes, or fails when fail is set, and
// returns its directory.
func fixture(t *testing.T, fail bool) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module r1fixture\n\ngo 1.21\n")
	body := "package r1fixture\n\nimport \"testing\"\n\nfunc TestFixture(t *testing.T) {\n"
	if fail {
		body += "\tt.Fatal(\"deliberate failure\")\n"
	}
	body += "}\n"
	write("fixture_test.go", body)
	return dir
}

// goTest runs go test in dir the way main() does, with extra env, and returns
// the combined output.
func goTest(t *testing.T, dir string, extra []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"test", "-count=1", "-timeout", "60s"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "GOWORK=off"), extra...)
	b, _ := cmd.CombinedOutput()
	return string(b)
}

// TestCountTestsNeedsDashV is the control for the classifier bug. Without -v a
// passing package emits no per-test lines at all, so countTests returns zero
// and main()'s Tests==0 branch labels a healthy gate ABSENT. With -v it counts.
// If someone drops -v from the runner's invocation again, this fails.
func TestCountTestsNeedsDashV(t *testing.T) {
	dir := fixture(t, false)

	quiet := goTest(t, dir, nil, ".")
	if !strings.Contains(quiet, "ok") {
		t.Fatalf("fixture did not pass, so the rest proves nothing:\n%s", quiet)
	}
	if got := countTests(quiet); got != 0 {
		t.Fatalf("countTests(no -v) = %d, want 0; the premise of this test no longer holds", got)
	}

	verbose := goTest(t, dir, nil, "-v", ".")
	got := countTests(verbose)
	if got < 1 {
		t.Fatalf("countTests(-v) = %d, want >=1; a passing gate would still be misread as ABSENT:\n%s", got, verbose)
	}
}

// TestPassingGateIsGreenNotAbsent runs the classifier main() uses over real
// output and asserts the verdict, closing the loop the unit test left open.
func TestPassingGateIsGreenNotAbsent(t *testing.T) {
	out := goTest(t, fixture(t, false), nil, "-v", ".")
	if status := classify(countTests(out), out); status != "GREEN" {
		t.Fatalf("a passing package classified %q, want GREEN:\n%s", status, out)
	}
}

// TestFailingGateIsRed is the deliberate-mutation control: a gate that should
// fail must not come back GREEN or ABSENT. Without it, "everything is ABSENT"
// and "everything is fine" are indistinguishable.
func TestFailingGateIsRed(t *testing.T) {
	out := goTest(t, fixture(t, true), nil, "-v", ".")
	if status := classify(countTests(out), out); status != "RED" {
		t.Fatalf("a failing package classified %q, want RED:\n%s", status, out)
	}
}

// TestRunEnvReachesTheChild is the null control for arming the mutation
// launcher. main() now sets SWIFTGO_MUTATION=1 on the default-suite run so
// TestSwiftgenMutationSuite stops skipping; that is only true if runEnv's
// extra environment actually reaches the spawned process.
func TestRunEnvReachesTheChild(t *testing.T) {
	dir := t.TempDir()
	src := "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\n" +
		"func main() { fmt.Println(\"SWIFTGO_MUTATION=\" + os.Getenv(\"SWIFTGO_MUTATION\")) }\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module r1env\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	if out := runEnv(dir, nil, "go", "run", "."); !strings.Contains(out, "SWIFTGO_MUTATION=\n") {
		t.Fatalf("null control: unset variable came through as %q, so a positive result below would prove nothing", out)
	}
	if out := runEnv(dir, []string{"SWIFTGO_MUTATION=1"}, "go", "run", "."); !strings.Contains(out, "SWIFTGO_MUTATION=1") {
		t.Fatalf("runEnv did not deliver SWIFTGO_MUTATION to the child: %q", out)
	}
}

// TestRunnerInvocationsPassDashV binds the -v requirement to what main()
// actually runs. TestCountTestsNeedsDashV proves -v is necessary; this proves
// the runner supplies it. Without this pair, deleting -v from main() would
// leave every test in this package green.
func TestRunnerInvocationsPassDashV(t *testing.T) {
	has := func(args []string) bool {
		for _, a := range args {
			if a == "-v" {
				return true
			}
		}
		return false
	}
	if !has(defaultSuiteArgs()) {
		t.Errorf("defaultSuiteArgs() = %v, missing -v: every passing gate would report ABSENT", defaultSuiteArgs())
	}
	if args := taggedGateArgs("swiftgenmutation", "./..."); !has(args) {
		t.Errorf("taggedGateArgs() = %v, missing -v", args)
	}
}

// TestDefaultSuiteArmsMutationLauncher pins the environment the default suite
// runs under. Dropping it silently restores the skip.
func TestDefaultSuiteArmsMutationLauncher(t *testing.T) {
	for _, kv := range defaultSuiteEnv {
		if kv == "SWIFTGO_MUTATION=1" {
			return
		}
	}
	t.Fatalf("defaultSuiteEnv = %v, missing SWIFTGO_MUTATION=1: the launcher would skip", defaultSuiteEnv)
}
