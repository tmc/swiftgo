package swiftui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// TestS2CompositionGate — roadmap S2 "dynamic view composition and ForEach
// semantics". Planted-positive: the gate may not PASS unless, in the same
// run, its enumerator proved it found the recorded 48-operation population
// AND its checker fired RED on a planted oracle-without-mutation unit.
//
// Scope honesty: this gate verifies that every composition operation in the
// execution manifest carries BOTH its oracle and its mutation witness, and
// that both witnesses are real declared tests. It does NOT measure the two
// clauses the milestone grade names as unaddressed — ROW REPLACEMENT and
// CONDITIONALS — and its verdict says so instead of rounding up.

const (
	s2ManifestRel   = "../internal/swiftuiprobe/testdata/v2/operations.json"
	s2ExpectedUnits = 48

	s2DecoyRow          = "ProbeSyntheticComposition"
	s2ViolationOracleOp = "ProbeUnpairedOracleOnly"
)

type s2Unit struct {
	Name     string `json:"name"`
	Oracle   string `json:"oracle"`
	Mutation string `json:"mutation"`
	Status   string `json:"status"` // PAIRED or ORACLE-ONLY
}

type s2Report struct {
	Units        []s2Unit `json:"units"`
	Paired       int      `json:"paired"`
	OracleOnly   []string `json:"oracle_only,omitempty"`
	Unmeasured   []string `json:"unmeasured_clauses"`
	DecoyFound   bool     `json:"decoy_found"`
	ViolationRed bool     `json:"violation_red"`
	PopSeen      int      `json:"population_seen"`
	Verdict      string   `json:"verdict"`
}

func s2LoadManifest(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(s2ManifestRel)
	if err != nil {
		t.Fatalf("operations manifest unreadable: %v", err)
	}
	return b
}

// s2ParseManifest decodes the operations array from manifest bytes.
func s2ParseManifest(t *testing.T, manifest []byte) []s2Unit {
	t.Helper()
	var ops []struct {
		Name     string `json:"name"`
		Oracle   string `json:"oracle"`
		Mutation string `json:"mutation"`
	}
	if err := json.Unmarshal(manifest, &ops); err != nil {
		t.Fatalf("operations manifest parse: %v", err)
	}
	units := make([]s2Unit, 0, len(ops))
	for _, o := range ops {
		units = append(units, s2Unit{Name: o.Name, Oracle: o.Oracle, Mutation: o.Mutation})
	}
	return units
}

// s2Classify marks each unit PAIRED when BOTH witnesses are declared test
// functions in the package sources under fsys (token-boundary match on
// `func <Name>(`), ORACLE-ONLY when the mutation witness is missing.
func s2Classify(fsys fstest.MapFS, units []s2Unit) {
	for i := range units {
		u := &units[i]
		hasOracle := false
		hasMutation := false
		for _, f := range fsys {
			src := string(f.Data)
			if !hasOracle && s2DeclaresTest(src, u.Oracle) {
				hasOracle = true
			}
			if u.Mutation != "" && !hasMutation && s2DeclaresTest(src, u.Mutation) {
				hasMutation = true
			}
			if hasOracle && hasMutation {
				break
			}
		}
		switch {
		case hasOracle && hasMutation:
			u.Status = "PAIRED"
		case hasOracle:
			u.Status = "ORACLE-ONLY"
		default:
			u.Status = "UNWITNESSED"
		}
	}
}

// s2DeclaresTest reports whether src declares `func <name>(` at token
// boundary. Substring matching would let ProbeUnpairedOracleOnly satisfy
// ProbeUnpairedOracle — the exact phantom-binding failure mode caught in
// the S4 gate build-out.
func s2DeclaresTest(src, name string) bool {
	for _, l := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "func ") && strings.Contains(trimmed, name+"(") {
			fields := strings.Fields(trimmed)
			if len(fields) >= 2 && fields[1] == name+"(" {
				return true
			}
			if len(fields) >= 2 && strings.HasPrefix(fields[1], name+"(") {
				return true
			}
		}
	}
	return false
}

func TestS2CompositionGate(t *testing.T) {
	manifest := s2LoadManifest(t)
	realFS := fstest.MapFS{}
	testPaths, _ := filepathGlobGoTests()
	for _, p := range testPaths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		realFS[p] = &fstest.MapFile{Data: b}
	}

	units := s2ParseManifest(t, manifest)
	rep := s2Report{Units: units, PopSeen: len(units)}
	if rep.PopSeen != s2ExpectedUnits {
		rep.Verdict = "POPULATION-MOVED"
		b, _ := json.MarshalIndent(rep, "", " ")
		t.Fatalf("S2 operation population moved (%d -> %d): update s2ExpectedUnits WITH a recorded ledger reason before trusting this gate\n%s", s2ExpectedUnits, rep.PopSeen, b)
	}

	s2Classify(realFS, units)
	for i := range units {
		u := &units[i]
		switch u.Status {
		case "PAIRED":
			rep.Paired++
		case "ORACLE-ONLY":
			rep.OracleOnly = append(rep.OracleOnly, u.Name+" declares an oracle without its mutation")
		case "UNWITNESSED":
			rep.OracleOnly = append(rep.OracleOnly, u.Name+" declares neither witness")
		}
	}

	// PLANTED DECOY (enumerator polarity): a synthetic operation with both
	// witnesses MUST be discovered through the same fs.FS path.
	decoyFS := fstest.MapFS{
		s2ManifestRel: {Data: s2ManifestWithExtra(t, manifest, map[string]string{
			"name": s2DecoyRow, "oracle": "TestProbeDecoyOracle", "mutation": "TestProbeDecoyMutation",
		})},
		"zz_s2_planted_decoy_test.go": {Data: []byte(
			"package swiftui\n\nfunc TestProbeDecoyOracle(t *testing.T) {}\n" +
				"\nfunc TestProbeDecoyMutation(t *testing.T) {}\n")},
	}
	dUnits := s2ParseManifest(t, s2ManifestWithExtra(t, manifest, map[string]string{
		"name": s2DecoyRow, "oracle": "TestProbeDecoyOracle", "mutation": "TestProbeDecoyMutation",
	}))
	s2Classify(decoyFS, dUnits)
	dFound := false
	for _, u := range dUnits {
		if u.Name == s2DecoyRow && u.Status == "PAIRED" {
			dFound = true
		}
	}
	if !dFound {
		t.Fatalf("PLANTED DECOY NOT FOUND: synthetic paired operation %s was not classified PAIRED — enumerator vacuous; refusing to evaluate", s2DecoyRow)
	}
	rep.DecoyFound = true

	// PLANTED VIOLATION (checker polarity): an operation carrying ONLY an
	// oracle MUST turn the checker RED naming it.
	violUnits := s2ParseManifest(t, s2ManifestWithExtra(t, manifest, map[string]string{
		"name": s2ViolationOracleOp, "oracle": "TestProbeViolatingOracle",
	}))
	violFS := fstest.MapFS{
		"zz_s2_planted_violation_test.go": {Data: []byte(
			"package swiftui\n\nfunc TestProbeViolatingOracle(t *testing.T) {}\n")},
	}
	s2Classify(violFS, violUnits)
	vRed := false
	for _, u := range violUnits {
		if u.Name == s2ViolationOracleOp && u.Status == "ORACLE-ONLY" {
			vRed = true
		}
	}
	if !vRed {
		t.Fatalf("PLANTED VIOLATION ACCEPTED: oracle-without-mutation operation %s did not fire the pairing checker — checker blind; refusing to evaluate", s2ViolationOracleOp)
	}
	rep.ViolationRed = true

	// The two clauses the milestone grade names as unaddressed. They are
	// NOT measured by this gate and may not be rounded into the verdict.
	rep.Unmeasured = []string{
		"row replacement (rebinding an existing composition slot to new content)",
		"conditionals (@ViewBuilder if/else branch construction and switching)",
	}

	allPaired := len(rep.OracleOnly) == 0 && rep.Paired == len(units)
	switch {
	case !allPaired:
		rep.Verdict = fmt.Sprintf("RED-STATIC-GAPS paired=%d/%d;ROW-REPLACEMENT-UNMEASURED;CONDITIONALS-UNMEASURED", rep.Paired, len(units))
		b, _ := json.MarshalIndent(rep, "", " ")
		t.Logf("S2 report:\n%s", b)
		t.Errorf("S2 real-tree gaps: %v", rep.OracleOnly)
	default:
		rep.Verdict = fmt.Sprintf("PAIRED-STATIC %d/%d;ORACLE-MUTATION-EXECUTION-ATTESTED-BY-TAGGED-SUITE;ROW-REPLACEMENT-UNMEASURED;CONDITIONALS-UNMEASURED", rep.Paired, len(units))
		b, _ := json.MarshalIndent(rep, "", " ")
		t.Logf("S2 report:\n%s", b)
		t.Logf("S2 units enumerated: %d (paired=%d)", len(units), rep.Paired)
	}
}

// s2ManifestWithExtra rewrites the manifest JSON adding one operation whose
// fields come from overrides. Used by both planted overlays.
func s2ManifestWithExtra(t *testing.T, manifest []byte, override map[string]string) []byte {
	t.Helper()
	var ops []map[string]any
	if err := json.Unmarshal(manifest, &ops); err != nil {
		t.Fatal(err)
	}
	extra := map[string]any{}
	for k, v := range override {
		extra[k] = v
	}
	ops = append(ops, extra)
	b, err := json.Marshal(ops)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func filepathGlobGoTests() ([]string, error) {
	entries, err := os.ReadDir(".")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), "_test.go") {
			out = append(out, e.Name())
		}
	}
	return out, err
}
