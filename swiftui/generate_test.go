package swiftui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestGeneratedSupported(t *testing.T) {
	tmp := t.TempDir()
	out := filepath.Join(tmp, "supported.gen.go")
	cmd := exec.Command("go", "run", "../internal/swiftuiprobe/v2gen", "-manifest", "../internal/swiftuiprobe/testdata/v2/operations.json", "-out", out)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate supported list: %v: %s", err, b)
	}
	want, err := os.ReadFile("supported.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("supported.gen.go is stale; run go generate ./swiftui")
	}
	manifest, err := os.ReadFile("../internal/swiftuiprobe/testdata/v2/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var operations []supportedOperation
	if err := json.Unmarshal(manifest, &operations); err != nil {
		t.Fatal(err)
	}
	if err := validateSupportedOperations(operations); err != nil {
		t.Fatal(err)
	}
	t.Logf("supported operation population: %d", len(operations))
	if s1ConservationCheck != nil {
		s1ConservationCheck(t, operations)
	}
	testPaths, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var testSource []byte
	for _, path := range testPaths {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		testSource = append(testSource, b...)
	}
	for _, op := range operations {
		for _, name := range []string{op.Oracle, op.Mutation} {
			if !bytes.Contains(testSource, []byte("func "+name+"(")) {
				t.Fatalf("%s names missing test %s", op.Name, name)
			}
		}
	}

	// Source presence is not enough: a build tag or malformed test can keep a
	// named function out of the compiled test binary. Ask the tagged binary
	// for its test list so the manifest names the tests the runner can actually
	// select. Listing does not execute AppKit or any test body.
	cmd = exec.Command("go", "test", "-tags", "swiftuioracle", "-list", "^Test", ".")
	cmd.Dir = "."
	listed, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("list tagged tests: %v: %s", err, listed)
	}
	for _, op := range operations {
		for _, name := range []string{op.Oracle, op.Mutation} {
			if !bytes.Contains(listed, []byte("\n"+name+"\n")) && !bytes.HasPrefix(listed, []byte(name+"\n")) {
				t.Fatalf("%s names test %s absent from tagged test list", op.Name, name)
			}
		}
	}
}

// s1ConservationCheck, when non-nil, additionally validates the Supported
// manifest against the target's S1 identity ledgers. It is set by the
// darwin/arm64 test build, which has the generated identity lists; other
// targets link without those teeth rather than skip them.
var s1ConservationCheck func(t *testing.T, operations []supportedOperation)

type supportedOperation struct {
	Name         string   `json:"name"`
	Oracle       string   `json:"oracle"`
	Mutation     string   `json:"mutation"`
	S1Identities []string `json:"s1_identities"`
}

func validateSupportedOperations(operations []supportedOperation) error {
	if len(operations) == 0 {
		return fmt.Errorf("supported operation manifest is empty: instrument broken, not a pass")
	}
	validName := regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	for _, op := range operations {
		if op.Name == "" || op.Oracle == "" || op.Mutation == "" {
			return fmt.Errorf("incomplete operation: %+v", op)
		}
		if !validName.MatchString(op.Oracle) || !validName.MatchString(op.Mutation) {
			return fmt.Errorf("unsafe test name: %+v", op)
		}
	}
	return nil
}

func supportedTestPattern(names []string) (string, error) {
	if len(names) == 0 {
		return "", fmt.Errorf("refusing to construct go test -run filter from zero names: ^()$ matches nothing and is not a pass")
	}
	quoted := make([]string, len(names))
	for i, name := range names {
		if !regexp.MustCompile(`^[A-Za-z0-9_]+$`).MatchString(name) {
			return "", fmt.Errorf("unsafe test name %q", name)
		}
		quoted[i] = regexp.QuoteMeta(name)
	}
	return "^(" + strings.Join(quoted, "|") + ")$", nil
}

type executionTestEvent struct {
	Test   string `json:"Test"`
	Action string `json:"Action"`
}

type executionOperation struct {
	Name         string `json:"name"`
	Oracle       string `json:"oracle"`
	Mutation     string `json:"mutation"`
	OraclePass   bool   `json:"oracle_pass"`
	MutationPass bool   `json:"mutation_pass"`
}

type executionManifest struct {
	Go         string               `json:"go"`
	OS         string               `json:"os"`
	Arch       string               `json:"arch"`
	Operations []executionOperation `json:"operations"`
}

// TestGeneratedSupportedExecution runs every named oracle and mutation once
// and records the test runner's pass events. It is opt-in because executing
// the full tagged inventory is intentionally much slower than the source and
// compiled-name checks in TestGeneratedSupported.
func TestGeneratedSupportedExecution(t *testing.T) {
	if os.Getenv("SWIFTUI_EXECUTION_MANIFEST") != "1" {
		t.Skip("set SWIFTUI_EXECUTION_MANIFEST=1 to run the execution gate")
	}
	outPath := os.Getenv("SWIFTUI_EXECUTION_MANIFEST_OUT")
	if outPath == "" {
		t.Fatal("SWIFTUI_EXECUTION_MANIFEST_OUT is required")
	}
	manifest := readSupportedManifest(t)
	var names []string
	for _, op := range manifest {
		names = append(names, op.Oracle, op.Mutation)
	}
	pattern, err := supportedTestPattern(names)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-json", "-tags", "swiftuioracle", "-count=1", "-timeout=90m", "-run", pattern, ".")
	cmd.Env = os.Environ()
	// The named oracles need the github.com/tmc/swiftui checkout (see
	// oracle_sibling_darwin_arm64_test.go). Require it: this gate was asked
	// for explicitly, so a missing checkout must be a loud failure naming the
	// path, not a quiet run of skips.
	cmd.Env = append(cmd.Env, "SWIFTUI_EXECUTION_MANIFEST=0", "SWIFTUI_ORACLE_REQUIRED=1")
	cmd.Dir = "."
	out, err := cmd.Output()
	passed, rows, parseErr := executionPasses(out)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	t.Logf("execution report rows: %d for %d exact test names", rows, len(names))
	report := executionManifest{Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH}
	for _, op := range manifest {
		report.Operations = append(report.Operations, executionOperation{
			Name:         op.Name,
			Oracle:       op.Oracle,
			OraclePass:   passed[op.Oracle],
			Mutation:     op.Mutation,
			MutationPass: passed[op.Mutation],
		})
	}
	data, marshalErr := json.MarshalIndent(report, "", "  ")
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if writeErr := os.WriteFile(outPath, append(data, '\n'), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	if err != nil {
		t.Fatalf("execution gate: %v", err)
	}
	for _, op := range report.Operations {
		if !op.OraclePass || !op.MutationPass {
			t.Fatalf("execution gate missing pass: %+v", op)
		}
	}
}

func readSupportedManifest(t *testing.T) []supportedOperation {
	t.Helper()
	data, err := os.ReadFile("../internal/swiftuiprobe/testdata/v2/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var operations []supportedOperation
	if err := json.Unmarshal(data, &operations); err != nil {
		t.Fatal(err)
	}
	if err := validateSupportedOperations(operations); err != nil {
		t.Fatal(err)
	}
	return operations
}

func executionPasses(out []byte) (map[string]bool, int, error) {
	passed := make(map[string]bool)
	rows := 0
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var event executionTestEvent
		if err := dec.Decode(&event); err == io.EOF {
			break
		} else if err != nil {
			return nil, rows, fmt.Errorf("decode go test -json output: %w", err)
		}
		if event.Test == "" {
			continue
		}
		rows++
		if event.Action == "pass" {
			passed[event.Test] = true
		}
	}
	if rows == 0 {
		return nil, 0, fmt.Errorf("go test -json produced zero named test rows: instrument broken, not a pass")
	}
	return passed, rows, nil
}

func TestGeneratedSupportedPopulationTeeth(t *testing.T) {
	const decoy = "TestSupportedOperationDecoy"
	planted := []supportedOperation{{Name: "planted", Oracle: decoy, Mutation: decoy + "Mutation"}}
	if err := validateSupportedOperations(planted); err != nil {
		t.Fatalf("PLANTED enumerator decoy rejected: %v", err)
	}
	pattern, err := supportedTestPattern([]string{planted[0].Oracle, planted[0].Mutation})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("PLANTED ENUMERATOR: 1 operation produced exact filter %s", pattern)

	if err := validateSupportedOperations(nil); err == nil {
		t.Fatal("PLANTED empty manifest passed")
	} else {
		t.Logf("PLANTED RED empty manifest: %v", err)
	}
	if _, err := supportedTestPattern(nil); err == nil {
		t.Fatal("PLANTED empty name list constructed a filter")
	} else {
		t.Logf("PLANTED RED empty filter construction: %v", err)
	}
	if err := validateSupportedOperations([]supportedOperation{{Name: "incomplete", Oracle: decoy}}); err == nil {
		t.Fatal("PLANTED incomplete operation passed")
	} else {
		t.Logf("PLANTED RED incomplete operation: %v", err)
	}
	if _, _, err := executionPasses(nil); err == nil {
		t.Fatal("PLANTED zero report rows passed")
	} else {
		t.Logf("PLANTED RED zero report rows: %v", err)
	}

	events := fmt.Sprintf("{\"Action\":\"run\",\"Test\":%q}\n{\"Action\":\"pass\",\"Test\":%q}\n", decoy, decoy)
	passed, rows, err := executionPasses([]byte(events))
	if err != nil || rows != 2 || !passed[decoy] {
		t.Fatalf("NULL GREEN decoy execution rows=%d passed=%v err=%v", rows, passed, err)
	}

	data, err := os.ReadFile("../internal/swiftuiprobe/testdata/v2/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var tracked []supportedOperation
	if err := json.Unmarshal(data, &tracked); err != nil {
		t.Fatal(err)
	}
	if err := validateSupportedOperations(tracked); err != nil {
		t.Fatalf("tracked manifest RED: %v", err)
	}
	t.Logf("NULL GREEN: tracked supported operation population is %d", len(tracked))
}

// To verify the named-test check itself, replace an oracle name in the
// manifest, run go generate ./swiftui, then run this test. The generation step
// is required: without it, the stale-output assertion correctly fires first.
