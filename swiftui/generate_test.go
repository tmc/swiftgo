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

type supportedOperation struct {
	Name         string   `json:"name"`
	Oracle       string   `json:"oracle"`
	Mutation     string   `json:"mutation"`
	S1Identities []string `json:"s1_identities"`
}

func checkS1SupportedConservation(t *testing.T, operations []supportedOperation) {
	t.Helper()
	for _, err := range s1SupportedConservationErrors(operations) {
		t.Error(err)
	}
}

func s1SupportedConservationErrors(operations []supportedOperation) []string {
	var errors []string
	all := make(map[string]bool)
	for _, identity := range s1AcceptedIdentities {
		all[identity] = true
	}
	for _, identity := range s1LookupIdentities {
		all[identity] = true
	}
	used := make(map[string][]string)
	seenOperations := make(map[string]bool)
	for _, op := range operations {
		seenOperations[op.Name] = true
		if len(op.S1Identities) == 0 {
			if nonS1SupportedExemptions[op.Name] == "" {
				errors = append(errors, fmt.Sprintf("Supported operation %q has neither an S1 identity nor an exemption", op.Name))
			}
			continue
		}
		if reason := nonS1SupportedExemptions[op.Name]; reason != "" {
			errors = append(errors, fmt.Sprintf("Supported operation %q has S1 identities and a non-S1 exemption %q", op.Name, reason))
		}
		for _, identity := range op.S1Identities {
			if !all[identity] {
				errors = append(errors, fmt.Sprintf("Supported operation %q names absent S1 identity %q", op.Name, identity))
				continue
			}
			used[identity] = append(used[identity], op.Name)
		}
	}
	for identity, names := range used {
		if len(names) < 2 {
			continue
		}
		want := sharedS1IdentityOperations[identity]
		if !sameStrings(names, want) {
			errors = append(errors, fmt.Sprintf("S1 identity %q backs operations %q; declared sharing is %q", identity, names, want))
		}
	}
	for identity, names := range sharedS1IdentityOperations {
		if !sameStrings(used[identity], names) {
			errors = append(errors, fmt.Sprintf("shared S1 identity %q backs operations %q, want %q", identity, used[identity], names))
		}
	}
	for name, reason := range nonS1SupportedExemptions {
		if reason == "" {
			errors = append(errors, fmt.Sprintf("non-S1 Supported exemption %q has no reason", name))
		}
		if !seenOperations[name] {
			errors = append(errors, fmt.Sprintf("non-S1 Supported exemption %q is stale", name))
		}
	}
	for identity := range all {
		if len(used[identity]) != 0 {
			continue
		}
		if reason := s1IdentityExemptions[identity]; reason == "" {
			errors = append(errors, fmt.Sprintf("S1 identity %q has neither a Supported operation nor an exemption", identity))
		}
	}
	for identity, reason := range s1IdentityExemptions {
		if reason == "" {
			errors = append(errors, fmt.Sprintf("S1 identity exemption %q has no reason", identity))
		}
		if !all[identity] {
			errors = append(errors, fmt.Sprintf("S1 identity exemption %q is stale", identity))
		}
		if ops := used[identity]; len(ops) != 0 {
			errors = append(errors, fmt.Sprintf("S1 identity %q has both Supported operations %q and an exemption", identity, ops))
		}
	}
	return errors
}

func sameStrings(x, y []string) bool {
	if len(x) != len(y) {
		return false
	}
	seen := make(map[string]int, len(x))
	for _, s := range x {
		seen[s]++
	}
	for _, s := range y {
		seen[s]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

var sharedS1IdentityOperations = map[string][]string{
	"static SwiftUI.HorizontalAlignment.leading.getter": {
		"VStackAligned", "VStackAlignedSpaced",
	},
	"SwiftUI.VStack.init<Content where Content: SwiftUI.View>(alignment: SwiftUI.HorizontalAlignment, spacing: CoreGraphics.CGFloat?, content: () -> Content)": {
		"VStackAligned", "VStackAlignedSpaced",
	},
	"static SwiftUI.VerticalAlignment.top.getter": {
		"HStackAligned", "HStackAlignedSpaced",
	},
	"SwiftUI.HStack.init<Content where Content: SwiftUI.View>(alignment: SwiftUI.VerticalAlignment, spacing: CoreGraphics.CGFloat?, content: () -> Content)": {
		"HStackAligned", "HStackAlignedSpaced",
	},
	"static SwiftUI.Alignment.center.getter": {
		"View.Frame", "ZStack",
	},
}

func TestS1SupportedSharingIsExact(t *testing.T) {
	b, err := os.ReadFile("../internal/swiftuiprobe/testdata/v2/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var baseline []supportedOperation
	if err := json.Unmarshal(b, &baseline); err != nil {
		t.Fatal(err)
	}
	if errors := s1SupportedConservationErrors(baseline); len(errors) != 0 {
		t.Fatalf("null control: %v", errors)
	}

	identity := "static SwiftUI.HorizontalAlignment.leading.getter"
	unrelated := append([]supportedOperation(nil), baseline...)
	unrelated[0].S1Identities = append(unrelated[0].S1Identities, identity)
	if errors := s1SupportedConservationErrors(unrelated); !containsError(errors, "declared sharing") {
		t.Fatalf("arbitrary sharing errors = %v, want declared-sharing failure", errors)
	}

	absent := append([]supportedOperation(nil), baseline...)
	absent[0].S1Identities = []string{"SwiftUI.Fabricated.identity"}
	if errors := s1SupportedConservationErrors(absent); !containsError(errors, "names absent S1 identity") {
		t.Fatalf("absent identity errors = %v, want absent-identity failure", errors)
	}

	unbacked := append([]supportedOperation(nil), baseline...)
	unbacked[0].S1Identities = nil
	if errors := s1SupportedConservationErrors(unbacked); !containsError(errors, "S1 identity \"SwiftUI.Text.init(verbatim: Swift.String)\" has neither a Supported operation nor an exemption") {
		t.Fatalf("unbacked identity errors = %v, want unbacked-identity failure", errors)
	}
}

func containsError(errors []string, text string) bool {
	for _, err := range errors {
		if strings.Contains(err, text) {
			return true
		}
	}
	return false
}

var nonS1SupportedExemptions = map[string]string{
	"Binding":          "runtime binding primitive, not an S1 generated leaf",
	"BoolBinding":      "runtime binding primitive, not an S1 generated leaf",
	"ForEach":          "generic collection composition predates S1",
	"ForEach.KeyedIDs": "composition over the same pre-S1 ForEach; caller-supplied ids are Go-side data, not a new Swift ABI",
	"HStack":           "stack-fold implementation predates S1",
	"Host":             "AppKit host operation, not a SwiftUI leaf",
	"Host.Replace":     "AppKit host operation, not a SwiftUI leaf",
	"Host.Show":        "AppKit host operation, not a SwiftUI leaf",
	"Host.Snapshot":    "AppKit host operation, not a SwiftUI leaf",
	"VStack":           "stack-fold implementation predates S1",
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
	// consuming modifier to the pathfinder's 24-call S1 baseline. The alignment
	// migration adds two static getters and two generic stack initializers.
	// SubmitLabel.done and GlassEffectTransition.identity add a getter and a
	// consumer each, on the measured ToolbarRole footprint.
	// ScrollBounceBehavior adds an sret getter and a two-argument consumer;
	// Axis.Set adds two direct-i8 member getters and no metadata lookup.
	// Glass adds an sret getter, an sret initializer for the default shape,
	// and the generic glassEffect consumer, whose four hidden arguments are
	// carried by the existing ordered Hidden field and need no schema change.
	// Two families landed in parallel from separate worktrees. Family A adds
	// direct zero-argument initializers for Circle and EmptyView on the
	// measured Rectangle.init() footprint; each backs its existing Supported
	// operation, so no lookups change. Family B adds four modifiers: disabled
	// (bold-shape Bool), blur(radius:opaque:) (CGFloat + defaulted Bool), and
		// underline's Pattern.solid getter pair (ToolbarRole-shaped getter plus a
	// padding-shaped three-int consumer), then two new-shape modifiers:
	// border (foregroundStyle-style generic consumer carrying a trailing
	// CGFloat) and aspectRatio (Optional-CGFloat payload + nil tag + raw
	// ContentMode enum byte, all integer-class). No schema change was needed.
	// 47 + 2 + 4 + 2 = 55, plus the S2 U1 ZStack initializer = 56. Merge of
	// path-b (55) and path-a (+1) per preregistered deltas.
	if got, want := len(s1CallPlans), 56; got != want {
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
	// The value families each add one metadata lookup to the pathfinder's 14
	// lookups; SubmitLabel and GlassEffectTransition add one each. Neither needs a
	// protocol witness lookup beyond its type metadata.
	// ScrollBounceBehavior adds one; Axis.Set adds none, because a direct i8
	// is never materialised through a ManagedValue.
	// Glass adds three: metadata for Glass and for DefaultGlassEffectShape,
	// and the SwiftUI.Shape protocol descriptor. The Shape witness comes from
	// that protocol plus the shape's metadata, not from a conformance
	// descriptor symbol, which would have cost new runtime API instead.
	// Underline adds one: Text.LineStyle.Pattern metadata for the solid
	// getter result; the optional Color is a nil reference word, not a value.
	// Border and aspectRatio add none: Color and ShapeStyle metadata are
	// already landed, ContentMode rides as a raw byte.
	if got, want := len(s1LookupIdentities), 25; got != want {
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
