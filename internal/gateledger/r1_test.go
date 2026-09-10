package gateledger

import (
	"github.com/tmc/swiftgo/swiftui"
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
		S6RFreeze:      Pass,
		F1:             Pass,
		F1Detail:       "all selected consumers passed",
		F2:             Pass,
		Generated:      GeneratedCitationAccounting{Asserted: 1, Recipes: 1, Mentions: 1},
	}
	report := DeriveR1("deadbeef", "clean", "decoy/darwin/arm64", "go1.test", "SDK.test", null)
	if got, err := report.Passed(), report.Complete(); got != 6 || err != nil {
		t.Fatalf("null control: %d clauses pass, want 6: %+v", got, report.Clauses)
	}
	if got := report.Clauses[4].Detail; got != "no staged change introduces a binary" {
		t.Fatalf("clause 5 detail = %q; want the staged-change claim", got)
	}
	// Clause 4's detail used to be the fixed sentence `open provenance defect:
	// f2-discovery-baseline.json records sdk_root "$SDK", not the measured SDK
	// 26.5 identity`, and this assertion required it to stay. The prediction was
	// that the defect would persist; it was refuted at e6ed003, when the
	// baseline was given a real SDK identity.
	//
	// Keeping the assertion pointed at the sentence is what would have been
	// wrong: prose in a clause detail has no failure mode, so the clause would
	// have gone on reporting an open defect that had been closed, and this test
	// would have enforced the staleness. The detail is now read out of the
	// baseline file, so what is asserted is that it describes THIS tree.
	if got := report.Clauses[3].Detail; !strings.Contains(got, "SDK 26.5 (25F70)") || !strings.Contains(got, "884 interfaces") {
		t.Fatalf("clause 4 detail does not describe the baseline in this tree: %q", got)
	}
	if got := report.Clauses[3].Detail; strings.Contains(got, `"$SDK"`) {
		t.Fatalf("clause 4 reports the unexpanded sdk_root placeholder again: %q", got)
	}

	// Enumeration control: the planted second row must be found and counted.
	if got := runtimematrix.DistinctRows(null.RuntimeRecords); got != 2 {
		t.Fatalf("planted runtime row was not enumerated: K=%d, want 2", got)
	}

	// Violation control: removing the planted row must turn clause 1 red in
	// this same run. A checker that only asserts today's K would be vacuous.
	violation := null
	violation.RuntimeRecords = violation.RuntimeRecords[:1]
	report = DeriveR1("deadbeef", "clean", "decoy/darwin/arm64", "go1.test", "SDK.test", violation)
	if report.Clauses[0].Pass {
		t.Fatal("clause 1 stayed green after the planted runtime row was omitted")
	}

	violation = null
	violation.Generated = GeneratedCitationAccounting{Asserted: 1, Bare: 1, Mentions: 1}
	report = DeriveR1("deadbeef", "clean", "decoy/darwin/arm64", "go1.test", "SDK.test", violation)
	if report.Clauses[5].Pass {
		t.Fatal("clause 6 stayed green after a planted citation omitted its recipe")
	}
	if got, err := report.Passed(), report.Complete(); got != 5 || err == nil {
		t.Fatalf("composite reported completion with one missing input: passed=%d err=%v", got, err)
	}

	violation = null
	violation.RuntimeRecords = nil
	report = DeriveR1("deadbeef", "clean", "decoy/darwin/arm64", "go1.test", "SDK.test", violation)
	if report.Clauses[0].Pass || !strings.Contains(report.Clauses[0].Detail, "instrument broken, not a pass") {
		t.Fatalf("empty population did not refuse explicitly: %+v", report.Clauses[0])
	}
}

func TestF2BaselineProvenanceSchemaControls(t *testing.T) {
	good := `{"schema_version":2,"corpora":[{"provenance":{"kind":"verified reproduction","host":"host-a","sdk_root":"/SDK","sdk_version":"27.0","sdk_build":"27A1"},"interfaces":["A.swiftinterface"]}]}`
	if got := f2BaselineProvenanceData([]byte(good)); !strings.Contains(got, "SDK 27.0 (27A1)") || !strings.Contains(got, "1 interfaces") {
		t.Fatalf("schema null control = %q", got)
	}

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"zero corpora", `{"schema_version":2,"corpora":[]}`, "zero SDK corpora"},
		{"placeholder", `{"schema_version":2,"corpora":[{"provenance":{"kind":"recorded","host":"host-a","sdk_root":"$SDK","sdk_version":"27.0","sdk_build":"27A1"},"interfaces":["A"]}]}`, "unexpanded placeholder"},
		{"duplicate identity", `{"schema_version":2,"corpora":[{"provenance":{"kind":"recorded","host":"a","sdk_root":"/A","sdk_version":"27.0","sdk_build":"27A1"},"interfaces":["A"]},{"provenance":{"kind":"recorded","host":"b","sdk_root":"/B","sdk_version":"27.0","sdk_build":"27A1"},"interfaces":["B"]}]}`, "repeats SDK corpus"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := f2BaselineProvenanceData([]byte(tt.raw))
			if !strings.Contains(got, tt.want) {
				t.Fatalf("got %q, want diagnostic containing %q", got, tt.want)
			}
			t.Logf("planted provenance RED: %s", got)
		})
	}
}

func TestR1CompleteThreeArms(t *testing.T) {
	if err := (R1Report{}).Complete(); err == nil || !strings.Contains(err.Error(), "derived 0 clauses, want 6: instrument broken, not a pass") {
		t.Fatalf("zero-clause audit: %v", err)
	}

	clauses := make([]R1Clause, R1ClauseCount)
	for i := range clauses {
		clauses[i] = R1Clause{Number: i + 1, Pass: true, Commit: "deadbeef", Tree: "clean", Host: "host", Go: "go1.test", SDK: "SDK.test"}
	}
	if err := (R1Report{Commit: "deadbeef", Tree: "clean", Clauses: clauses}).Complete(); err != nil {
		t.Fatalf("six-clause null control: %v", err)
	}

	clauses[5].Pass = false
	if err := (R1Report{Commit: "deadbeef", Tree: "clean", Clauses: clauses}).Complete(); err == nil || !strings.Contains(err.Error(), "5 of 6") {
		t.Fatalf("five-of-six audit: %v", err)
	}
}

func TestComposeR1PlantedControls(t *testing.T) {
	a := plantedR1Report("host-a", "SDK27")
	b := plantedR1Report("host-b", "SDK26.5")
	a.Clauses[3].Pass = false
	a.Clauses[3].Detail = "SKIPPED: no SDK 26.5"
	b.Clauses[2].Pass = false
	b.Clauses[2].Detail = "SKIPPED: no CoreAI"

	composed, err := ComposeR1(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if !composed.Clauses[2].Pass || composed.Clauses[2].Host != "host-a" || composed.Clauses[2].SDK != "SDK27" {
		t.Fatalf("clause 3 did not retain its deriving stamp: %+v", composed.Clauses[2])
	}
	if !composed.Clauses[3].Pass || composed.Clauses[3].Host != "host-b" || composed.Clauses[3].SDK != "SDK26.5" {
		t.Fatalf("clause 4 did not retain its deriving stamp: %+v", composed.Clauses[3])
	}
	if err := composed.Complete(); err != nil {
		t.Fatalf("composed null control: %v", err)
	}

	// Violation control: a clause skipped everywhere stays red. Composition
	// means derived somewhere, not excused everywhere.
	a.Clauses[2].Pass = false
	a.Clauses[2].Detail = "SKIPPED: planted missing input"
	composed, err = ComposeR1(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if composed.Clauses[2].Pass {
		t.Fatal("clause skipped on both hosts became a pass")
	}
	if got, err := composed.Passed(), composed.Complete(); got != 5 || err == nil {
		t.Fatalf("five-of-six composition reported completion: passed=%d err=%v", got, err)
	}

	broken := plantedR1Report("host-c", "SDK.test")
	broken.Clauses[0].Host = ""
	if _, err := ComposeR1(broken); err == nil || !strings.Contains(err.Error(), "missing host/Go/SDK stamp") {
		t.Fatalf("unstamped clause did not fail closed: %v", err)
	}
	broken = plantedR1Report("host-c", "unavailable")
	if _, err := ComposeR1(broken); err == nil || !strings.Contains(err.Error(), "missing host/Go/SDK stamp") {
		t.Fatalf("unavailable SDK did not fail closed: %v", err)
	}
	dirty := plantedR1Report("host-c", "SDK.test")
	dirty.Tree = "dirty: M tracked.go"
	for i := range dirty.Clauses {
		dirty.Clauses[i].Tree = dirty.Tree
	}
	if _, err := ComposeR1(dirty); err == nil || !strings.Contains(err.Error(), "tracked.go") {
		t.Fatalf("dirty report did not fail closed: %v", err)
	}
	wrongCommit := plantedR1Report("host-c", "SDK.test")
	wrongCommit.Commit = "cafebabe"
	if _, err := ComposeR1(a, wrongCommit); err == nil || !strings.Contains(err.Error(), "report 2 commit") {
		t.Fatalf("cross-commit composition did not fail closed: %v", err)
	}
	if _, err := ComposeR1(); err == nil || !strings.Contains(err.Error(), "instrument broken, not a pass") {
		t.Fatalf("empty composition did not fail closed: %v", err)
	}
}

func TestTreeStateTrackedBothPolarities(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "gateledger@example.invalid")
	runGit(t, dir, "config", "user.name", "gateledger test")
	tracked := filepath.Join(dir, "tracked.txt")
	if err := os.WriteFile(tracked, []byte("committed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-qm", "initial")

	clean, err := TreeState(dir)
	if err != nil || clean != "clean" {
		t.Fatalf("clean control: TreeState = %q, %v", clean, err)
	}
	report := plantedR1Report("scratch-host", "SDK.test")
	report.Tree = clean
	for i := range report.Clauses {
		report.Clauses[i].Tree = clean
	}
	if composed, err := ComposeR1(report); err != nil || composed.Passed() != R1ClauseCount {
		t.Fatalf("clean tree did not compose: passed=%d err=%v", composed.Passed(), err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scratch.log"), []byte("untracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := TreeState(dir); err != nil || got != "clean" {
		t.Fatalf("untracked control: TreeState = %q, %v", got, err)
	}
	if err := os.WriteFile(tracked, []byte("modified\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirty, err := TreeState(dir)
	if err != nil || !strings.HasPrefix(dirty, "dirty:") || !strings.Contains(dirty, "tracked.txt") {
		t.Fatalf("tracked violation: TreeState = %q, %v", dirty, err)
	}
	report.Tree = dirty
	for i := range report.Clauses {
		report.Clauses[i].Tree = dirty
	}
	if _, err := ComposeR1(report); err == nil || !strings.Contains(err.Error(), "tracked.txt") {
		t.Fatalf("tracked edit composed or failed without naming its path: %v", err)
	}
}

func plantedR1Report(host, sdk string) R1Report {
	clauses := make([]R1Clause, R1ClauseCount)
	for i := range clauses {
		clauses[i] = R1Clause{
			Number: i + 1,
			Name:   "planted",
			Pass:   true,
			Detail: "DERIVED-PASS",
			Commit: "deadbeef",
			Tree:   "clean",
			Host:   host,
			Go:     "go1.test",
			SDK:    sdk,
		}
	}
	return R1Report{Commit: "deadbeef", Tree: "clean", Host: host, Go: "go1.test", SDK: sdk, Clauses: clauses}
}

func TestParseGeneratedCitationAccountingBothPopulations(t *testing.T) {
	for _, tt := range []struct {
		name string
		out  string
		want GeneratedCitationAccounting
	}{
		{
			"null",
			"# 24 citations assert a generated artifact's contents: 24 carry a recipe, 0 are withdrawn by their record (provenance unrecoverable), 0 are frozen bare (clause 6 residue; see clause6-disposition-2026-08-26.md amendments 10 and 11)\n# 40 citations name a generated artifact without asserting its contents (not owed a recipe; amendment 14)\n",
			GeneratedCitationAccounting{Asserted: 24, Recipes: 24, Mentions: 40},
		},
		{
			"planted violation",
			"# 24 citations assert a generated artifact's contents: 17 carry a recipe, 0 are withdrawn by their record (provenance unrecoverable), 7 are frozen bare (clause 6 residue; see clause6-disposition-2026-08-26.md amendments 10 and 11)\n# 40 citations name a generated artifact without asserting its contents (not owed a recipe; amendment 14)\n",
			GeneratedCitationAccounting{Asserted: 24, Recipes: 17, Bare: 7, Mentions: 40},
		},
		{
			// A withdrawal is counted, not deducted. If Withdrawn were
			// folded into Recipes the clause would still pass, and nobody
			// reading the number could tell how many claims a record had
			// retracted from how many it had actually evidenced.
			"withdrawals are their own term",
			"# 28 citations assert a generated artifact's contents: 22 carry a recipe, 6 are withdrawn by their record (provenance unrecoverable), 0 are frozen bare (clause 6 residue; see clause6-disposition-2026-08-26.md amendments 10 and 11)\n# 42 citations name a generated artifact without asserting its contents (not owed a recipe; amendment 14)\n",
			GeneratedCitationAccounting{Asserted: 28, Recipes: 22, Withdrawn: 6, Mentions: 42},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseGeneratedCitationAccounting([]byte(tt.out))
			if err != nil || got != tt.want {
				t.Fatalf("ParseGeneratedCitationAccounting = %+v, %v; want %+v, nil", got, err, tt.want)
			}
		})
	}
	for _, out := range []string{
		"no accounting\n",
		"# 24 citations assert a generated artifact's contents: 17 carry a recipe, 0 are withdrawn by their record (provenance unrecoverable), 7 are frozen bare (clause 6 residue; see clause6-disposition-2026-08-26.md amendments 10 and 11)\n",
		"# 24 citations assert a generated artifact's contents: 17 carry a recipe, 0 are withdrawn by their record (provenance unrecoverable), 7 are frozen bare (renamed)\n# 40 citations name a generated artifact without asserting its contents (not owed a recipe; amendment 14)\n",
		"# 24 citations assert a generated artifact's contents: 16 carry a recipe, 0 are withdrawn by their record (provenance unrecoverable), 7 are frozen bare (clause 6 residue; see clause6-disposition-2026-08-26.md amendments 10 and 11)\n# 40 citations name a generated artifact without asserting its contents (not owed a recipe; amendment 14)\n",
		// Withdrawn omitted from the sum: 22+0 != 28. A withdrawal that
		// vanished from the balance would let a record dispose of claims
		// without the accounting noticing they had gone anywhere.
		"# 28 citations assert a generated artifact's contents: 22 carry a recipe, 0 are withdrawn by their record (provenance unrecoverable), 0 are frozen bare (clause 6 residue; see clause6-disposition-2026-08-26.md amendments 10 and 11)\n# 42 citations name a generated artifact without asserting its contents (not owed a recipe; amendment 14)\n",
	} {
		if _, err := ParseGeneratedCitationAccounting([]byte(out)); err == nil {
			t.Fatalf("malformed or partial accounting did not fail closed: %q", out)
		}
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
	// Derived from the gate, not transcribed from it, for the same reason the
	// artifact below is: a copied list is a second place to update, and this
	// one silently went stale the moment Validate began requiring a package
	// count from test commands.
	var commands []runtimematrix.CommandResult
	for _, c := range runtimematrix.RequiredCommands() {
		cr := runtimematrix.CommandResult{Command: c}
		if cr.RunsTests() {
			cr.Packages = 1
		}
		commands = append(commands, cr)
	}
	// Built from the generated inventory, not a pinned length. The previous
	// fixture was 23 rows all named "planted", which satisfied a count while
	// covering no operation at all -- so the null control asserting 6 of 6
	// was planting a record no real host could produce. Deriving it means the
	// control now plants something an operator could actually supply.
	artifact := make([]runtimematrix.OperationStatus, 0, len(swiftui.Supported))
	for _, op := range swiftui.Supported {
		artifact = append(artifact, runtimematrix.OperationStatus{Name: op.Name, OraclePass: true, MutationPass: true})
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

// TestR1Clause2NamesTheReplacementContract pins clause 2's report name. The
// clause is derived by running TestS6RFreeze (cmd/gateledger/r1.go), but it
// used to print "M0 root parity is 100%". That name asserts the very claim the
// roadmap amendment withdrew: the 390 generic census rows are not adjudicated,
// so no root-parity figure exists to be 100%. A green clause 2 means the S6-R
// freeze holds, and the report has to say so.
func TestR1Clause2NamesTheReplacementContract(t *testing.T) {
	probe := R1Probe{
		RuntimeRecords: []*runtimematrix.Record{
			completeRuntimeRecord("26.6.1", "25G90", "Mac15,3"),
			completeRuntimeRecord("27.0", "26A100", "Mac17,2"),
		},
		Section5:  Pass,
		S6RFreeze: Pass,
		F1:        Pass,
		F2:        Pass,
		Generated: GeneratedCitationAccounting{Asserted: 1, Recipes: 1, Mentions: 1},
	}
	name := DeriveR1("deadbeef", "clean", "decoy/darwin/arm64", "go1.test", "SDK.test", probe).Clauses[1].Name
	if name != "S6-R freeze is green" {
		t.Errorf("clause 2 name = %q; want the S6-R replacement contract", name)
	}
	if strings.Contains(name, "root parity") {
		t.Errorf("clause 2 name %q reports a root parity the project does not measure; "+
			"the amendment replaced it with the S6-R freeze "+
			"(docs/specs/generic-interop-roadmap-2026-08-14.md:476)", name)
	}
}
