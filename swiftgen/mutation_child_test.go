package swiftgen

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// mutationChildOutcome classifies go test -json output. Only an ordinary
// assertion failure after the named test completes its work is semantic
// evidence. Build failures, crashes, skips and incomplete work are unscreened.
// This describes the observation, not the mutation's ABI or ownership validity.
// A caller must qualify the mutation separately: aliasing can cause a value
// mismatch or preserve every compared value, without establishing ownership.
func mutationChildOutcome(out []byte, err error, test, work string) string {
	dec := json.NewDecoder(bytes.NewReader(out))
	runs, finishes := 0, 0
	result, packageResult := "", ""
	completed, mismatch := false, false
	for {
		var event struct {
			Action, Test, Output string
		}
		if err := dec.Decode(&event); err != nil {
			if err != io.EOF {
				return "UNSCREENED"
			}
			break
		}
		for _, marker := range []string{"panic:", "fatal error:", "SIGSEGV", "SIGBUS", "SIGABRT", "test timed out", "[build failed]", "[setup failed]"} {
			if strings.Contains(event.Output, marker) {
				return "UNSCREENED"
			}
		}
		if event.Test == "" && (event.Action == "pass" || event.Action == "fail") {
			packageResult = event.Action
		}
		if event.Test != test {
			continue
		}
		switch event.Action {
		case "run":
			runs++
		case "pass", "fail", "skip":
			finishes++
			result = event.Action
		case "output":
			completed = completed || strings.HasSuffix(strings.TrimSpace(event.Output), work)
			mismatch = mismatch || strings.Contains(event.Output, "semantic mismatch:")
		}
	}
	if runs != 1 || finishes != 1 || !completed {
		return "UNSCREENED"
	}
	if err == nil && result == "pass" && packageResult == "pass" && !mismatch {
		return "PASS"
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 && result == "fail" && packageResult == "fail" && mismatch {
		return "SEMANTIC-FAIL"
	}
	return "UNSCREENED"
}

// mutationChildTimedOut reports whether a child run was killed by go test's
// own timeout rather than reaching a verdict.
//
// mutationChildOutcome folds this into UNSCREENED, which is the right score: a
// run that never finished screened nothing, and a hang is not evidence that a
// mutant was caught. But UNSCREENED alone does not tell a reader which of the
// unscreened reasons happened, and the two call for opposite responses. A
// build failure or a crash is about the change under test; a timeout is
// usually about the host, and these budgets are wall clock on a machine whose
// load is not controlled. Callers report the distinction so the reader is not
// left to find "test timed out" in the child's embedded output.
func mutationChildTimedOut(out []byte) bool {
	return bytes.Contains(out, []byte("test timed out"))
}

func TestMutationChildExit(t *testing.T) {
	if os.Getenv("SWIFTGO_MUTATION_CHILD_EXIT") == "1" {
		os.Exit(1)
	}
}

func TestMutationChildOutcome(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestMutationChildExit$")
	cmd.Env = append(os.Environ(), "SWIFTGO_MUTATION_CHILD_EXIT=1")
	exit := cmd.Run()
	var ee *exec.ExitError
	if !errors.As(exit, &ee) || ee.ExitCode() != 1 {
		t.Fatalf("exit control: %v", exit)
	}
	const test = "TestValues"
	const work = "work: comparisons=7 cleanup=7"
	event := func(action, name, output string) string {
		b, err := json.Marshal(map[string]string{"Action": action, "Test": name, "Output": output})
		if err != nil {
			t.Fatal(err)
		}
		return string(b) + "\n"
	}
	run := event("run", test, "")
	complete := event("output", test, "    values_test.go:10: "+work+"\n")
	mismatch := event("output", test, "    values_test.go:9: semantic mismatch: got a, want b\n")
	pass := event("pass", test, "") + event("pass", "", "")
	fail := event("fail", test, "") + event("fail", "", "")
	for _, tt := range []struct {
		name, out string
		err       error
		want      string
	}{
		{"fixed", run + complete + pass, nil, "PASS"},
		{"semantic", run + mismatch + complete + fail, exit, "SEMANTIC-FAIL"},
		{"no tests", event("pass", "", ""), nil, "UNSCREENED"},
		{"skipped", run + event("skip", test, "") + event("pass", "", ""), nil, "UNSCREENED"},
		{"build failure", "# example\nundefined: broken\nFAIL example [build failed]\n", exit, "UNSCREENED"},
		{"crash after mismatch", run + mismatch + complete + event("output", test, "SIGSEGV: segmentation violation\n") + fail, exit, "UNSCREENED"},
		{"panic after work", run + complete + event("output", test, "panic: broken\n") + fail, exit, "UNSCREENED"},
		{"timeout after work", run + complete + event("output", test, "panic: test timed out after 45s\n") + fail, exit, "UNSCREENED"},
		{"incomplete cleanup", run + mismatch + fail, exit, "UNSCREENED"},
		{"wrong work count", run + mismatch + event("output", test, "work: comparisons=7 cleanup=6\n") + fail, exit, "UNSCREENED"},
		{"unrelated failure", run + complete + fail, exit, "UNSCREENED"},
		{"other test marker", run + event("output", "TestOther", "semantic mismatch:\n"+work+"\n") + fail, exit, "UNSCREENED"},
		{"missing test completion", run + mismatch + complete + event("fail", "", ""), exit, "UNSCREENED"},
		{"missing package completion", run + mismatch + complete + event("fail", test, ""), exit, "UNSCREENED"},
		{"zero exit on mismatch", run + mismatch + complete + fail, nil, "UNSCREENED"},
		{"start error", run + mismatch + complete + fail, errors.New("could not start"), "UNSCREENED"},
		{"duplicate test", run + run + mismatch + complete + fail, exit, "UNSCREENED"},
		{"malformed output", run + mismatch + complete + fail + "{", exit, "UNSCREENED"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := mutationChildOutcome([]byte(tt.out), tt.err, test, work); got != tt.want {
				t.Fatalf("outcome = %s, want %s", got, tt.want)
			}
		})
	}
}
