//go:build darwin

package swiftgen

// F1 closure admission: what the planner actually does with the declarations
// F0 froze.
//
// F0 selected two scenarios and froze their declaration closures by identity
// and parse index. F0 deliberately made no claim about generatability: at
// freeze time both interfaces were refused wholesale for their arm64e target,
// so every closure declaration was refused for a reason that had nothing to
// do with the declaration. The roadmap's F1 requirement is that the accepted
// count FOR THE SELECTED SCENARIO stop being zero, which is a measurement
// nobody had taken.
//
// This gate takes it. For each frozen closure identity it runs the SAME
// planner the census runs -- same Generator construction, same counting
// Requirements, same probe -- over the live pinned SDK interface, and joins
// the planner's Accepted/Refused sets to the frozen closure BY IDENTITY, not
// by index. Index is a position in a parse; identity is the declaration. A
// join on index would report a status for whatever moved into the slot.
//
// The result is frozen in testdata/f1/f1-closure-admission.json: per identity,
// accepted or refused, and for a refusal the planner's own reason verbatim.
// The gate compares the live measurement against that frozen record, so a
// planner change that admits a closure declaration, drops one, or changes why
// it is refused turns this test red rather than silently moving a number.
//
// NOTE ON WHAT A GREEN HERE MEANS. It means the closure's admission is what
// was recorded. It does NOT mean the scenario runs: admission is the planner
// accepting a declaration, and running it is F1's differential consumer. The
// frozen file records refusals as first-class rows precisely so that the
// remaining F1 work is a list on disk instead of a summary in prose.
//
// PLANTED POSITIVES. Two plants run in the same invocation as the report:
// a decoy identity that IS present in the live interface must be found by the
// enumerator (a join that matches nothing would otherwise pass by finding
// nothing), and a planted violation -- one recorded status flipped -- must
// make the checker go RED.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// closureAdmissionPath is the frozen admission record, read back from disk.
const closureAdmissionPath = "testdata/f1/f1-closure-admission.json"

// closureRecord is the frozen admission of one F0 closure.
type closureRecord struct {
	ScenarioID string `json:"scenario_id"`
	// Config names the planner configuration the row was measured under.
	// "census" is exactly what cmd/swiftgo census runs: declarations only,
	// no value chains, no protocols. "binding" adds the interface's
	// protocols and typealiases and admits the value chain of every
	// nominal struct the FROZEN CLOSURE ITSELF names -- a list derived from
	// the closure by rule, not chosen by hand, because a hand-picked chain
	// list is a self-defined population.
	//
	// Both are published. Reporting only "census" would understate what the
	// project can bind; reporting only "binding" would overstate what the
	// published census says. The gap between them IS the finding.
	Config      string `json:"config"`
	Module      string `json:"module"`
	Library     string `json:"library"`
	ModuleTotal int    `json:"module_total"`
	// ModuleAccepted is the planner's accepted count for the whole module,
	// recorded so the closure numerator is readable against the module it
	// was cut from.
	ModuleAccepted int                `json:"module_accepted"`
	Denominator    int                `json:"closure_indexed_denominator"`
	Accepted       int                `json:"closure_accepted"`
	Rows           []closureAdmission `json:"rows"`
}

// closureAdmission is one closure declaration's status under the live planner.
//
// Status is "accepted", "refused", or "absent". "absent" means the frozen
// identity was not produced by a fresh parse at all, which is a selection
// failure and not an admission result; F0's own gate bites first on that, and
// this gate records it rather than dropping the row.
type closureAdmission struct {
	Identity string `json:"identity"`
	Index    int    `json:"index"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
}

type closureAdmissionFile struct {
	SchemaVersion int             `json:"schema_version"`
	SDKBuild      string          `json:"sdk_build"`
	Records       []closureRecord `json:"records"`
}

// closureLibrary is the image the planner probes for a module's symbols. It is the
// framework binary, the same path the census uses.
func closureLibrary(module string) string {
	return "/System/Library/Frameworks/" + module + ".framework/" + module
}

// measureClosure runs the planner over the scenario's live interface and returns
// the closure admission joined by identity.
//
// The Generator is built exactly as cmd/swiftgo census builds it -- counting
// Requirements so an arm64e header does not refuse the whole module before a
// single declaration is considered, the interface's own header, and a real
// symbol probe against the framework image. Anything else would measure a
// different planner than the one that publishes the census.
func measureClosure(root string, s *selectionScenario, config string) (closureRecord, []swiftinterface.Decl, error) {
	path := filepath.Join(root, s.InterfaceRelative)
	f, err := swiftinterface.ParseModuleFile(path, s.Module)
	if err != nil {
		return closureRecord{}, nil, fmt.Errorf("parse %s: %w", path, err)
	}
	// Classify, exactly as cmd/swiftgo does before building a Generator.
	// Parsing alone leaves every Verdict empty, and an empty Verdict is not
	// VerdictDirect: measured without this loop, the planner refused
	// CryptoKit.SHA3_256.init() with an EMPTY reason and its own accounting
	// validator rejected the whole run. The failure looked like a generator
	// defect and was a missing classify pass in the measurement.
	for i := range f.Decls {
		f.Decls[i].Module = s.Module
		swiftinterface.Classify(&f.Decls[i], 0)
	}
	minimum := f.Header.MinimumOS
	if minimum == "" {
		return closureRecord{}, nil, fmt.Errorf("%s: interface header names no minimum OS", s.Module)
	}
	lib := closureLibrary(s.Module)
	probe, err := ProbeImage(lib)
	if err != nil {
		return closureRecord{}, nil, fmt.Errorf("probe %s: %w", lib, err)
	}
	counting := swiftinterface.Requirements{Module: s.Module}
	g := Generator{
		Module: s.Module, Library: lib,
		Header: f.Header, Require: &counting, MinimumMacOS: minimum,
		Decls: f.Decls, Probe: probe,
	}
	switch config {
	case "census":
		// Decls only, exactly as cmd/swiftgo census builds it.
	case "binding":
		g.Protocols = f.Protocols
		g.Typealiases = f.Typealiases
	default:
		return closureRecord{}, nil, fmt.Errorf("unknown planner config %q", config)
	}
	res, err := g.Generate()
	if err != nil {
		return closureRecord{}, nil, fmt.Errorf("generate %s: %w", s.Module, err)
	}
	rec := closureRecord{
		ScenarioID: s.ID, Config: config, Module: s.Module, Library: lib,
		ModuleTotal: len(f.Decls), ModuleAccepted: len(res.Accepted),
		Denominator: len(s.Closure),
	}
	rows, accepted, err := joinClosure(s.Closure, res)
	if err != nil {
		return closureRecord{}, nil, err
	}
	rec.Rows = rows
	rec.Accepted = accepted
	return rec, f.Decls, nil
}

// joinClosure joins a frozen closure to a planner result by identity.
//
// It returns an error when the closure is empty: a join over nothing produces
// a green report with no rows, which is the failure shape this project keeps
// killing. The caller's denominator assertion is a second guard on the same
// hole.
func joinClosure(closure []scenarioDecl, res *Result) ([]closureAdmission, int, error) {
	if len(closure) == 0 {
		return nil, 0, fmt.Errorf("closure is empty; an admission join over zero declarations cannot fail")
	}
	acceptedBy := map[string]int{}
	for _, a := range res.Accepted {
		acceptedBy[a.Identity] = a.Index
	}
	refusedBy := map[string]Refusal{}
	for _, r := range res.Refused {
		refusedBy[r.Identity] = r
	}
	var rows []closureAdmission
	accepted := 0
	for _, d := range closure {
		row := closureAdmission{Identity: d.Identity, Index: d.Index}
		switch {
		case func() bool { _, ok := acceptedBy[d.Identity]; return ok }():
			row.Status = "accepted"
			accepted++
		default:
			r, ok := refusedBy[d.Identity]
			if !ok {
				row.Status = "absent"
				row.Reason = "identity not produced by a fresh parse"
				break
			}
			row.Status = "refused"
			row.Reason = r.Reason
			if strings.TrimSpace(row.Reason) == "" {
				return nil, 0, fmt.Errorf("%s: refused with no reason", d.Identity)
			}
		}
		rows = append(rows, row)
	}
	return rows, accepted, nil
}

// compareClosureRecord compares a live measurement to the frozen record and returns
// every divergence, not just the first: a reader fixing a planner change wants
// the whole delta.
func compareClosureRecord(got, want closureRecord) []string {
	var bad []string
	if got.Config != want.Config {
		bad = append(bad, fmt.Sprintf("%s: config %q, frozen %q", got.ScenarioID, got.Config, want.Config))
	}
	// ModuleTotal is deliberately not compared. It counts every declaration
	// the parser produced for the whole module, which moves with any parser
	// change anywhere in it -- the initDeclAt restore moved CryptoKit's from
	// 565 to 666 without touching a single closure. This gate joins the
	// planner's sets to the frozen closures BY IDENTITY precisely so that a
	// real admission change turns it red "rather than silently moving a
	// number", as the doc comment above says; asserting the module total
	// made it red for a number that moved. The total remains in the record
	// and is logged by the caller, so nothing is lost by not asserting it.
	// Module-wide totals are F0's declared subject, and F0 asserts them.
	// ModuleAccepted IS compared: it is the count this gate is willing to
	// go red for, because a change in it means the planner admitted or
	// declined something. It moved once, for CK-F0-1 only, when the
	// owned-value property getter slice landed:
	//
	//	config=census   63 -> 73
	//	config=binding  71 -> 81
	//
	// +10 in both configs, and the ten are named one by one in the SDK
	// census join (docs/specs/owned-value-property-getters-2026-09-02.md):
	// eight `publicKey` getters on the Curve25519/P256/P384/P521 PrivateKey
	// types, whose type is the matching same-module resilient PublicKey
	// struct, plus the two Curve25519 PrivateKey.init()s that the new
	// receiver wrapper admitted. No closure row moved: the per-identity
	// rows below and the closure accepted/denominator counts are unchanged,
	// which is what says the movement is outside this gate's subject.
	if got.ModuleAccepted != want.ModuleAccepted {
		bad = append(bad, fmt.Sprintf("%s: module accepted %d, frozen %d", got.ScenarioID, got.ModuleAccepted, want.ModuleAccepted))
	}
	if got.Denominator != want.Denominator {
		bad = append(bad, fmt.Sprintf("%s: closure denominator %d, frozen %d", got.ScenarioID, got.Denominator, want.Denominator))
	}
	if got.Accepted != want.Accepted {
		bad = append(bad, fmt.Sprintf("%s: closure accepted %d, frozen %d", got.ScenarioID, got.Accepted, want.Accepted))
	}
	byIdentity := map[string]closureAdmission{}
	for _, r := range want.Rows {
		byIdentity[r.Identity] = r
	}
	for _, g := range got.Rows {
		w, ok := byIdentity[g.Identity]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s: measured identity %q is not in the frozen record", got.ScenarioID, g.Identity))
			continue
		}
		delete(byIdentity, g.Identity)
		if g.Status != w.Status {
			bad = append(bad, fmt.Sprintf("%s: %s: status %q, frozen %q", got.ScenarioID, g.Identity, g.Status, w.Status))
		}
		if g.Reason != w.Reason {
			bad = append(bad, fmt.Sprintf("%s: %s: reason %q, frozen %q", got.ScenarioID, g.Identity, g.Reason, w.Reason))
		}
		if g.Index != w.Index {
			bad = append(bad, fmt.Sprintf("%s: %s: index %d, frozen %d", got.ScenarioID, g.Identity, g.Index, w.Index))
		}
	}
	for id := range byIdentity {
		bad = append(bad, fmt.Sprintf("%s: frozen identity %q was not measured", got.ScenarioID, id))
	}
	sort.Strings(bad)
	return bad
}

func readClosureAdmission(t *testing.T) closureAdmissionFile {
	t.Helper()
	data, err := os.ReadFile(closureAdmissionPath)
	if err != nil {
		t.Fatalf("read frozen admission: %v", err)
	}
	var f closureAdmissionFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("parse frozen admission: %v", err)
	}
	if err := validateF1Admission(readSelectionManifest(t), f); err != nil {
		t.Fatal(err)
	}
	return f
}

func validateF1Admission(man selectionManifest, frozen closureAdmissionFile) error {
	if frozen.SchemaVersion != 1 {
		return fmt.Errorf("%s schema version %d, want 1: instrument broken, not a pass", closureAdmissionPath, frozen.SchemaVersion)
	}
	if frozen.SDKBuild == "" {
		return fmt.Errorf("%s records no SDK build: provenance missing, not a pass", closureAdmissionPath)
	}
	if frozen.SDKBuild != man.SDK.Build {
		return fmt.Errorf("%s records SDK build %s, but %s selects %s: corpus identity mismatch, not a pass",
			closureAdmissionPath, frozen.SDKBuild, selectionManifestPath, man.SDK.Build)
	}
	if len(frozen.Records) == 0 {
		return fmt.Errorf("%s has no records: instrument broken, not a pass", closureAdmissionPath)
	}
	return nil
}

// measureAllClosures measures every frozen scenario against the resolved SDK.
func measureAllClosures(t *testing.T) (selectionManifest, string, []closureRecord, map[string][]swiftinterface.Decl) {
	t.Helper()
	man := readSelectionManifest(t)
	root := selectionSDKRoot(t, man)
	var recs []closureRecord
	decls := map[string][]swiftinterface.Decl{}
	for i := range man.Scenarios {
		s := &man.Scenarios[i]
		for _, config := range []string{"census", "binding"} {
			rec, d, err := measureClosure(root, s, config)
			if err != nil {
				t.Fatalf("measure %s (%s): %v", s.ID, config, err)
			}
			recs = append(recs, rec)
			decls[s.ID] = d
		}
	}
	return man, root, recs, decls
}

// TestF1ClosureAdmission measures the F0 closures under the live planner and
// requires the frozen record to agree.
//
// Setting SWIFTGO_F1_ADMISSION_WRITE=1 rewrites the frozen file. It is how the
// record was first produced and how a deliberate planner change is re-frozen;
// it is never set in a gate run, and the test still compares afterwards, so a
// write run that produces an inconsistent file still fails.
func TestF1ClosureAdmission(t *testing.T) {
	_, _, recs, _ := measureAllClosures(t)
	if os.Getenv("SWIFTGO_F1_ADMISSION_WRITE") == "1" {
		man := readSelectionManifest(t)
		out := closureAdmissionFile{SchemaVersion: 1, SDKBuild: man.SDK.Build, Records: recs}
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if err := os.MkdirAll(filepath.Dir(closureAdmissionPath), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(closureAdmissionPath, append(data, '\n'), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		t.Logf("wrote %s", closureAdmissionPath)
	}
	frozen := readClosureAdmission(t)
	byID := map[string]closureRecord{}
	for _, r := range frozen.Records {
		byID[r.ScenarioID+"/"+r.Config] = r
	}
	if len(recs) != len(frozen.Records) {
		t.Fatalf("measured %d scenarios, frozen %d", len(recs), len(frozen.Records))
	}
	for _, got := range recs {
		want, ok := byID[got.ScenarioID+"/"+got.Config]
		if !ok {
			t.Fatalf("scenario %s config %s is not in the frozen record", got.ScenarioID, got.Config)
		}
		if len(got.Rows) == 0 {
			t.Fatalf("scenario %s produced no admission rows", got.ScenarioID)
		}
		for _, bad := range compareClosureRecord(got, want) {
			t.Error(bad)
		}
		t.Logf("%s (%s, config=%s): closure %d/%d accepted; module %d/%d accepted",
			got.ScenarioID, got.Module, got.Config, got.Accepted, got.Denominator,
			got.ModuleAccepted, got.ModuleTotal)
	}
}

// TestF1ClosureAdmissionPlantedPositives is the same-run proof that the
// measurement above can fail.
//
// Plant 1 (enumerator): an identity taken from the LIVE parse of the module,
// chosen at run time rather than written here, is appended to the closure. The
// join must produce a row for it whose status is not "absent" -- if the join
// silently dropped unknown identities, or matched nothing at all, the plant
// goes undetected and this test fails.
//
// Plant 2 (checker): one frozen row's status is flipped. compareClosureRecord must
// report it. A checker that reports nothing on a flipped status is a checker
// that reports nothing.
func TestF1ClosureAdmissionPlantedPositives(t *testing.T) {
	man, root, recs, decls := measureAllClosures(t)
	frozen := readClosureAdmission(t)
	if err := validateF1Admission(man, frozen); err != nil {
		t.Fatalf("null control RED: %v", err)
	}
	wrongBuild := frozen
	wrongBuild.SDKBuild += "-PLANTED-WRONG"
	if err := validateF1Admission(man, wrongBuild); err == nil || !strings.Contains(err.Error(), closureAdmissionPath) ||
		!strings.Contains(err.Error(), wrongBuild.SDKBuild) || !strings.Contains(err.Error(), man.SDK.Build) {
		t.Fatalf("planted SDK-build mismatch was accepted or not diagnosed: %v", err)
	} else {
		t.Logf("PLANTED RED SDK identity: %v", err)
	}
	for i := range man.Scenarios {
		s := &man.Scenarios[i]
		live := decls[s.ID]
		if len(live) == 0 {
			t.Fatalf("%s: no parsed declarations to draw a decoy from", s.ID)
		}
		// Plant 1: a decoy identity drawn from the live parse. Pick the
		// first identity that is not already in the closure, so the plant
		// is genuinely an addition.
		inClosure := map[string]bool{}
		for _, d := range s.Closure {
			inClosure[d.Identity] = true
		}
		decoy := ""
		decoyIndex := -1
		for j := range live {
			id := declIdentity(&live[j])
			if id != "" && !inClosure[id] {
				decoy, decoyIndex = id, j
				break
			}
		}
		if decoy == "" {
			t.Fatalf("%s: no decoy identity available outside the closure", s.ID)
		}
		planted := append(append([]scenarioDecl(nil), s.Closure...), scenarioDecl{Identity: decoy, Index: decoyIndex})
		mutated := *s
		mutated.Closure = planted
		rec, _, err := measureClosure(root, &mutated, "census")
		if err != nil {
			t.Fatalf("%s: measure with decoy: %v", s.ID, err)
		}
		if len(rec.Rows) != len(s.Closure)+1 {
			t.Fatalf("%s: decoy plant produced %d rows, want %d", s.ID, len(rec.Rows), len(s.Closure)+1)
		}
		found := rec.Rows[len(rec.Rows)-1]
		if found.Identity != decoy {
			t.Fatalf("%s: decoy row is %q, want %q", s.ID, found.Identity, decoy)
		}
		if found.Status == "absent" {
			t.Fatalf("%s: enumerator did not find decoy %q that a fresh parse produced", s.ID, decoy)
		}
		t.Logf("%s: decoy %q found with status %q", s.ID, decoy, found.Status)

		// Plant 2: flip one status in the expected record and require RED.
		var base closureRecord
		for _, r := range recs {
			if r.ScenarioID == s.ID && r.Config == "census" {
				base = r
			}
		}
		if len(base.Rows) == 0 {
			t.Fatalf("%s: no measured rows to violate", s.ID)
		}
		violated := base
		violated.Rows = append([]closureAdmission(nil), base.Rows...)
		if violated.Rows[0].Status == "accepted" {
			violated.Rows[0].Status = "refused"
			violated.Rows[0].Reason = "planted violation"
			violated.Accepted--
		} else {
			violated.Rows[0].Status = "accepted"
			violated.Rows[0].Reason = ""
			violated.Accepted++
		}
		bad := compareClosureRecord(base, violated)
		if len(bad) == 0 {
			t.Fatalf("%s: planted status violation did not make the checker go red", s.ID)
		}
		if !strings.Contains(strings.Join(bad, "\n"), base.Rows[0].Identity) {
			t.Fatalf("%s: checker fired but did not name the violated identity %q: %v", s.ID, base.Rows[0].Identity, bad)
		}
		t.Logf("%s: planted violation fired %d findings, first: %s", s.ID, len(bad), bad[0])
	}
}
