package gateledger

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/runtimematrix"
)

func TestDeriveR1PlantedControls(t *testing.T) {
	good := completeRuntimeRecord("26.6.1", "25G90", "Mac15,3")
	second := completeRuntimeRecord("27.0", "26A100", "Mac17,2")
	null := R1Probe{
		RuntimeRecords: []*runtimematrix.Record{good, second},
		Section5:       Pass,
		RootParity:     Pass,
		F1:             Pass,
		F1Detail:       "all selected consumers passed",
		F2:             Pass,
	}
	report := DeriveR1("deadbeef", "decoy/darwin/arm64", "go1.test", "SDK.test", null)
	if got, err := report.Passed(), report.Complete(); got != 6 || err != nil {
		t.Fatalf("null control: %d clauses pass, want 6: %+v", got, report.Clauses)
	}
	if got := report.Clauses[4].Detail; got != "no staged change introduces a binary" {
		t.Fatalf("clause 5 detail = %q; want the staged-change claim", got)
	}

	// Enumeration control: the planted second row must be found and counted.
	if got := runtimematrix.DistinctRows(null.RuntimeRecords); got != 2 {
		t.Fatalf("planted runtime row was not enumerated: K=%d, want 2", got)
	}

	// Violation control: removing the planted row must turn clause 1 red in
	// this same run. A checker that only asserts today's K would be vacuous.
	violation := null
	violation.RuntimeRecords = violation.RuntimeRecords[:1]
	report = DeriveR1("deadbeef", "decoy/darwin/arm64", "go1.test", "SDK.test", violation)
	if report.Clauses[0].Pass {
		t.Fatal("clause 1 stayed green after the planted runtime row was omitted")
	}

	violation = null
	violation.BareGenerated = 1
	report = DeriveR1("deadbeef", "decoy/darwin/arm64", "go1.test", "SDK.test", violation)
	if report.Clauses[5].Pass {
		t.Fatal("clause 6 stayed green after a planted citation omitted its recipe")
	}
	if got, err := report.Passed(), report.Complete(); got != 5 || err == nil {
		t.Fatalf("composite reported completion with one missing input: passed=%d err=%v", got, err)
	}

	violation = null
	violation.RuntimeRecords = nil
	report = DeriveR1("deadbeef", "decoy/darwin/arm64", "go1.test", "SDK.test", violation)
	if report.Clauses[0].Pass || !strings.Contains(report.Clauses[0].Detail, "instrument broken, not a pass") {
		t.Fatalf("empty population did not refuse explicitly: %+v", report.Clauses[0])
	}
}

func TestR1CompleteThreeArms(t *testing.T) {
	if err := (R1Report{}).Complete(); err == nil || !strings.Contains(err.Error(), "derived 0 clauses, want 6: instrument broken, not a pass") {
		t.Fatalf("zero-clause audit: %v", err)
	}

	clauses := make([]R1Clause, R1ClauseCount)
	for i := range clauses {
		clauses[i] = R1Clause{Number: i + 1, Pass: true}
	}
	if err := (R1Report{Clauses: clauses}).Complete(); err != nil {
		t.Fatalf("six-clause null control: %v", err)
	}

	clauses[5].Pass = false
	if err := (R1Report{Clauses: clauses}).Complete(); err == nil || !strings.Contains(err.Error(), "5 of 6") {
		t.Fatalf("five-of-six audit: %v", err)
	}
}

func TestParseBareGeneratedBothPolarities(t *testing.T) {
	for _, tt := range []struct {
		name string
		out  string
		want int
	}{
		{"null", "# 64 citations name a generated artifact: 64 carry a recipe, 0 are frozen bare\n", 0},
		{"planted violation", "# 65 citations name a generated artifact: 64 carry a recipe, 1 are frozen bare\n", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseBareGenerated([]byte(tt.out))
			if err != nil || got != tt.want {
				t.Fatalf("ParseBareGenerated = %d, %v; want %d, nil", got, err, tt.want)
			}
		})
	}
	if _, err := ParseBareGenerated([]byte("no accounting\n")); err == nil {
		t.Fatal("missing enumerator output did not fail closed")
	}
}

func TestStagedBinaryBothPolarities(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "gateledger@example.invalid")
	runGit(t, dir, "config", "user.name", "gateledger test")
	text := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(text, []byte("text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "note.txt")
	if got, err := StagedBinary(dir); err != nil || got != "" {
		t.Fatalf("null control: StagedBinary = %q, %v", got, err)
	}
	binary := filepath.Join(dir, "planted.bin")
	if err := os.WriteFile(binary, []byte{'M', 0, 'O'}, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "planted.bin")
	if got, err := StagedBinary(dir); err != nil || got != "planted.bin" {
		t.Fatalf("planted violation: StagedBinary = %q, %v", got, err)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func completeRuntimeRecord(product, build, hardware string) *runtimematrix.Record {
	commands := []runtimematrix.CommandResult{
		{Command: "sw_vers"},
		{Command: "uname -m"},
		{Command: "go build ./..."},
		{Command: "CGO_ENABLED=0 go build ./..."},
		{Command: "go test -count=1 ./..."},
		{Command: "go test -count=1 -tags swiftuioracle ./swiftui/"},
		{Command: "go test -count=1 -tags swiftuioracle ./example/swiftuicounter"},
		{Command: "go vet ./swiftui/"},
	}
	artifact := make([]runtimematrix.OperationStatus, 23)
	for i := range artifact {
		artifact[i] = runtimematrix.OperationStatus{Name: "planted", OraclePass: true, MutationPass: true}
	}
	return &runtimematrix.Record{
		Status:         runtimematrix.StatusComplete,
		ProductVersion: product,
		Build:          build,
		Hardware:       hardware,
		SDK:            "SDK.test",
		SwiftRuntime:   "swift-test",
		GoVersion:      "go1.test",
		Commands:       commands,
		Artifact:       artifact,
		Physical: runtimematrix.PhysicalObservation{
			Add: "pass", Reset: "pass", AddAfterReset: "pass", Quit: "pass",
			FinalTeardown: "pass", ObservedBy: "test observer",
		},
	}
}
