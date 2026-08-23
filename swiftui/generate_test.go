package swiftui

import (
	"bytes"
	"encoding/json"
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
	var operations []struct {
		Name         string   `json:"name"`
		Oracle       string   `json:"oracle"`
		Mutation     string   `json:"mutation"`
		S1Identities []string `json:"s1_identities"`
	}
	if err := json.Unmarshal(manifest, &operations); err != nil {
		t.Fatal(err)
	}
	checkS1SupportedConservation(t, operations)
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

func checkS1SupportedConservation(t *testing.T, operations []struct {
	Name         string   `json:"name"`
	Oracle       string   `json:"oracle"`
	Mutation     string   `json:"mutation"`
	S1Identities []string `json:"s1_identities"`
}) {
	t.Helper()
	all := make(map[string]bool)
	for _, identity := range s1AcceptedIdentities {
		all[identity] = true
	}
	for _, identity := range s1LookupIdentities {
		all[identity] = true
	}
	used := make(map[string]string)
	seenOperations := make(map[string]bool)
	for _, op := range operations {
		seenOperations[op.Name] = true
		if len(op.S1Identities) == 0 {
			if nonS1SupportedExemptions[op.Name] == "" {
				t.Errorf("Supported operation %q has neither an S1 identity nor an exemption", op.Name)
			}
			continue
		}
		if reason := nonS1SupportedExemptions[op.Name]; reason != "" {
			t.Errorf("Supported operation %q has S1 identities and a non-S1 exemption %q", op.Name, reason)
		}
		for _, identity := range op.S1Identities {
			if !all[identity] {
				t.Errorf("Supported operation %q names absent S1 identity %q", op.Name, identity)
				continue
			}
			if other := used[identity]; other != "" {
				t.Errorf("S1 identity %q backs both %q and %q", identity, other, op.Name)
			}
			used[identity] = op.Name
		}
	}
	for name, reason := range nonS1SupportedExemptions {
		if reason == "" {
			t.Errorf("non-S1 Supported exemption %q has no reason", name)
		}
		if !seenOperations[name] {
			t.Errorf("non-S1 Supported exemption %q is stale", name)
		}
	}
	for identity := range all {
		if used[identity] != "" {
			continue
		}
		if reason := s1IdentityExemptions[identity]; reason == "" {
			t.Errorf("S1 identity %q has neither a Supported operation nor an exemption", identity)
		}
	}
	for identity, reason := range s1IdentityExemptions {
		if reason == "" {
			t.Errorf("S1 identity exemption %q has no reason", identity)
		}
		if !all[identity] {
			t.Errorf("S1 identity exemption %q is stale", identity)
		}
		if op := used[identity]; op != "" {
			t.Errorf("S1 identity %q has both Supported operation %q and an exemption", identity, op)
		}
	}
}

var nonS1SupportedExemptions = map[string]string{
	"Binding":       "runtime binding primitive, not an S1 generated leaf",
	"BoolBinding":   "runtime binding primitive, not an S1 generated leaf",
	"ForEach":       "generic collection composition predates S1",
	"HStack":        "stack-fold implementation predates S1",
	"HStackAligned": "parameterized extension of the measured stack-fold implementation",
	"Host":          "AppKit host operation, not a SwiftUI leaf",
	"Host.Replace":  "AppKit host operation, not a SwiftUI leaf",
	"Host.Show":     "AppKit host operation, not a SwiftUI leaf",
	"Host.Snapshot": "AppKit host operation, not a SwiftUI leaf",
	"VStack":        "stack-fold implementation predates S1",
	"VStackAligned": "parameterized extension of the measured stack-fold implementation",
}

var s1IdentityExemptions = map[string]string{
	"SwiftUI.AnyView.init<A where A: SwiftUI.View>(A)": "shared erasure helper",
	"SwiftUI.AnyView": "shared erasure metadata",
	"SwiftUI.Color.init(_: SwiftUI.Color.RGBColorSpace, red: Swift.Double, green: Swift.Double, blue: Swift.Double, opacity: Swift.Double)": "shared modifier value construction",
	"SwiftUI.Color":               "shared modifier value metadata",
	"SwiftUI.Color.RGBColorSpace": "shared modifier value metadata",
	"SwiftUI.LocalizedStringKey.init(stringLiteral: Swift.String)": "shared control-label helper",
	"SwiftUI.ShapeStyle":                     "shared modifier protocol lookup",
	"SwiftUI.View":                           "shared leaf protocol lookup",
	"static SwiftUI.UnitPoint.center.getter": "shared modifier default argument",
}

func TestGeneratedS1CallPlans(t *testing.T) {
	tmp := t.TempDir()
	out := filepath.Join(tmp, "s1_callplans.gen.go")
	cmd := exec.Command("go", "run", "../internal/swiftuiprobe/s1gen", "-manifest", "../internal/swiftuiprobe/testdata/s1/callplans.json", "-out", out)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate S1 call plans: %v: %s", err, b)
	}
	want, err := os.ReadFile("s1_callplans.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("s1_callplans.gen.go is stale; run go generate ./swiftui")
	}
	if len(s1CallPlans) != len(s1AcceptedIdentities) {
		t.Fatalf("S1 call plans = %d, identities = %d", len(s1CallPlans), len(s1AcceptedIdentities))
	}
	// ToolbarRole and the three Optional families each add a static getter and
	// consuming modifier to the pathfinder's 24-call S1 baseline.
	if got, want := len(s1CallPlans), 32; got != want {
		t.Fatalf("S1 call plans = %d, want %d", got, want)
	}
	seen := make(map[string]bool)
	for _, spec := range s1CallPlans {
		if err := spec.Plan.Validate(); err != nil {
			t.Fatalf("%s: %v", spec.Identity, err)
		}
		if spec.MinimumMacOS == "" {
			t.Fatalf("%s: no minimum macOS", spec.Identity)
		}
		if seen[spec.Identity] {
			t.Fatalf("duplicate S1 identity %q", spec.Identity)
		}
		seen[spec.Identity] = true
	}
	for _, identity := range s1AcceptedIdentities {
		if !seen[identity] {
			t.Fatalf("accepted S1 identity %q has no call plan", identity)
		}
	}
	// The four value families each add one metadata lookup to the
	// pathfinder's 14 lookups.
	if got, want := len(s1LookupIdentities), 18; got != want {
		t.Fatalf("S1 lookup identities = %d, want %d", got, want)
	}
	for _, identity := range s1LookupIdentities {
		if identity == "" || seen[identity] {
			t.Fatalf("duplicate or empty S1 identity %q", identity)
		}
		seen[identity] = true
	}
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
	pattern := "^(" + strings.Join(names, "|") + ")$"
	cmd := exec.Command("go", "test", "-json", "-tags", "swiftuioracle", "-run", pattern, ".")
	cmd.Env = os.Environ()
	cmd.Env = append(cmd.Env, "SWIFTUI_EXECUTION_MANIFEST=0")
	cmd.Dir = "."
	out, err := cmd.Output()
	passed := make(map[string]bool)
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var event executionTestEvent
		if decodeErr := dec.Decode(&event); decodeErr == io.EOF {
			break
		} else if decodeErr != nil {
			break
		}
		if event.Action == "pass" && event.Test != "" {
			passed[event.Test] = true
		}
	}
	report := executionManifest{Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH}
	for _, op := range manifest {
		op.OraclePass = passed[op.Oracle]
		op.MutationPass = passed[op.Mutation]
		report.Operations = append(report.Operations, op)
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

func readSupportedManifest(t *testing.T) []executionOperation {
	t.Helper()
	data, err := os.ReadFile("../internal/swiftuiprobe/testdata/v2/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var operations []executionOperation
	if err := json.Unmarshal(data, &operations); err != nil {
		t.Fatal(err)
	}
	for _, op := range operations {
		if op.Name == "" || op.Oracle == "" || op.Mutation == "" {
			t.Fatalf("incomplete operation: %+v", op)
		}
		if regexp.MustCompile(`[^A-Za-z0-9_]`).MatchString(op.Oracle) || regexp.MustCompile(`[^A-Za-z0-9_]`).MatchString(op.Mutation) {
			t.Fatalf("unsafe test name: %+v", op)
		}
	}
	return operations
}

// To verify the named-test check itself, replace an oracle name in the
// manifest, run go generate ./swiftui, then run this test. The generation step
// is required: without it, the stale-output assertion correctly fires first.
