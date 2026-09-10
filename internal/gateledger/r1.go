package gateledger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/tmc/swiftgo/internal/runtimematrix"
)

// R1Clause is one clause of the generic release-candidate contract.
type R1Clause struct {
	Number int
	Name   string
	Pass   bool
	Detail string
	Commit string
	Tree   string
	Host   string
	Go     string
	SDK    string
}

// R1Report is a current-tree measurement of the six R1 clauses. A locally
// derived report has one report-level host stamp; a composed report retains
// the distinct deriving stamp on each clause.
type R1Report struct {
	Commit  string
	Tree    string
	Host    string
	Go      string
	SDK     string
	Clauses []R1Clause
}

// R1ClauseCount is the number of clauses in the roadmap's R1 contract.
const R1ClauseCount = 6

// Passed returns the number of clauses that hold.
func (r R1Report) Passed() int {
	n := 0
	for _, c := range r.Clauses {
		if c.Pass {
			n++
		}
	}
	return n
}

// Complete reports an error unless the instrument derived all six R1 clauses
// and every clause holds. A missing population is an instrument failure, not
// an empty success, and a partial tally is never a release-candidate pass.
func (r R1Report) Complete() error {
	if len(r.Clauses) != R1ClauseCount {
		return fmt.Errorf("derived %d clauses, want %d: instrument broken, not a pass", len(r.Clauses), R1ClauseCount)
	}
	if r.Tree != "clean" {
		return fmt.Errorf("report tree state %q, want %q: instrument broken, not a pass", r.Tree, "clean")
	}
	for _, clause := range r.Clauses {
		if err := clause.validStamp(r.Commit); err != nil {
			return fmt.Errorf("clause %d: %w", clause.Number, err)
		}
	}
	if n := r.Passed(); n != len(r.Clauses) {
		return fmt.Errorf("R1 is not complete: %d of %d clauses hold", n, len(r.Clauses))
	}
	return nil
}

// ComposeR1 combines clauses derived for one commit on different hosts. A
// clause holds only when at least one input derived it as holding; skips and
// failures are never converted into passes. Every selected clause retains the
// host and toolchain that derived it.
func ComposeR1(reports ...R1Report) (R1Report, error) {
	if len(reports) == 0 {
		return R1Report{}, fmt.Errorf("derived 0 reports: instrument broken, not a pass")
	}
	commit := reports[0].Commit
	if commit == "" {
		return R1Report{}, fmt.Errorf("report 1 has no commit: instrument broken, not a pass")
	}
	for i, report := range reports {
		if report.Commit != commit {
			return R1Report{}, fmt.Errorf("report %d commit %q, want %q", i+1, report.Commit, commit)
		}
		if len(report.Clauses) != R1ClauseCount {
			return R1Report{}, fmt.Errorf("report %d derived %d clauses, want %d: instrument broken, not a pass", i+1, len(report.Clauses), R1ClauseCount)
		}
		if report.Tree != "clean" {
			return R1Report{}, fmt.Errorf("report %d tree state %q, want %q: instrument broken, not a pass", i+1, report.Tree, "clean")
		}
		for _, clause := range report.Clauses {
			if err := clause.validStamp(commit); err != nil {
				return R1Report{}, fmt.Errorf("report %d clause %d: %w", i+1, clause.Number, err)
			}
		}
	}

	clauses := make([]R1Clause, R1ClauseCount)
	for number := 1; number <= R1ClauseCount; number++ {
		for i, report := range reports {
			clause := report.Clauses[number-1]
			if clause.Number != number {
				return R1Report{}, fmt.Errorf("report %d clause index %d has number %d: instrument broken, not a pass", i+1, number, clause.Number)
			}
			if want := reports[0].Clauses[number-1].Name; clause.Name != want {
				return R1Report{}, fmt.Errorf("report %d clause %d name %q, want %q", i+1, number, clause.Name, want)
			}
			if clauses[number-1].Number == 0 || clause.Pass {
				clauses[number-1] = clause
			}
			if clause.Pass {
				break
			}
		}
	}
	return R1Report{Commit: commit, Tree: "clean", Clauses: clauses}, nil
}

func (c R1Clause) validStamp(commit string) error {
	if commit == "" {
		return fmt.Errorf("report has no commit: instrument broken, not a pass")
	}
	if c.Commit != commit {
		return fmt.Errorf("commit %q, want %q", c.Commit, commit)
	}
	if c.Tree != "clean" {
		return fmt.Errorf("tree state %q, want %q: instrument broken, not a pass", c.Tree, "clean")
	}
	if c.Host == "" || c.Go == "" || c.SDK == "" || c.SDK == "unavailable" {
		return fmt.Errorf("missing host/Go/SDK stamp: instrument broken, not a pass")
	}
	return nil
}

// WriteR1Report writes a report for later composition.
func WriteR1Report(path string, report R1Report) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("encode R1 report: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write R1 report: %w", err)
	}
	return nil
}

// ReadR1Report reads a report written by WriteR1Report.
func ReadR1Report(path string) (R1Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return R1Report{}, fmt.Errorf("read R1 report: %w", err)
	}
	var report R1Report
	if err := json.Unmarshal(data, &report); err != nil {
		return R1Report{}, fmt.Errorf("decode R1 report: %w", err)
	}
	return report, nil
}

// R1Probe supplies the observations used to derive an R1 report. Tests use a
// probe to exercise both polarities without changing the repository or host.
type R1Probe struct {
	RuntimeRecords []*runtimematrix.Record
	Section5       State
	S6RFreeze      State
	F1             State
	F1Detail       string
	F2             State
	StagedBinary   string
	Generated      GeneratedCitationAccounting
}

// GeneratedCitationAccounting is the two-population summary emitted by
// speclint for R1 clause 6.
type GeneratedCitationAccounting struct {
	Asserted int
	Recipes  int
	// Withdrawn counts claims their own record has retracted. Clause 6 asks
	// whether evidence paths are reproducible, and a retracted claim makes
	// no assertion to reproduce, so it does not hold the clause open. A
	// BARE one does: it still asserts, and nothing produces it.
	Withdrawn int
	Bare      int
	Mentions  int
}

// DeriveR1 derives all six clauses from observations made in one run.
func DeriveR1(commit, tree, host, goVersion, sdk string, p R1Probe) R1Report {
	valid := true
	for _, record := range p.RuntimeRecords {
		if err := record.Validate(); err != nil {
			valid = false
			break
		}
	}
	k := runtimematrix.DistinctRows(p.RuntimeRecords)
	section5 := p.Section5 == Pass && valid && k >= 2
	section5Detail := fmt.Sprintf("section-5 controls=%s; runtime matrix K=%d/2", p.Section5, k)
	switch {
	case len(p.RuntimeRecords) == 0:
		section5Detail = "instrument broken, not a pass: runtime matrix enumerated zero records"
	case !valid:
		section5Detail += "; at least one runtime record is invalid"
	}
	clauses := []R1Clause{
		{Number: 1, Name: "Section 5 is green", Pass: section5, Detail: section5Detail},
		// The roadmap amendment withdrew "M0 root parity is 100%" and replaced it
		// with the S6-R freeze. Naming the withdrawn claim here would report a
		// parity this project does not measure. See
		// docs/specs/generic-interop-roadmap-2026-08-14.md:476.
		{Number: 2, Name: "S6-R freeze is green", Pass: p.S6RFreeze == Pass, Detail: string(p.S6RFreeze)},
		{Number: 3, Name: "F1 is green", Pass: p.F1 == Pass, Detail: p.F1Detail},
		{
			Number: 4,
			Name:   "F2 accounting is complete",
			Pass:   p.F2 == Pass,
			Detail: string(p.F2) + "; " + f2BaselineProvenance(),
		},
		{Number: 5, Name: "no binary is staged", Pass: p.StagedBinary == "", Detail: "no staged change introduces a binary"},
		{
			Number: 6,
			Name:   "all evidence paths and inputs are reproducible",
			Pass:   p.Generated.Asserted > 0 && p.Generated.Asserted == p.Generated.Recipes+p.Generated.Withdrawn+p.Generated.Bare && p.Generated.Bare == 0,
			Detail: fmt.Sprintf("%d of %d generated-content assertions lack a recipe; %d were withdrawn by their record as unrecoverable; %d artifact path mentions do not assert generated contents and are not owed a recipe", p.Generated.Bare, p.Generated.Asserted, p.Generated.Withdrawn, p.Generated.Mentions),
		},
	}
	if p.StagedBinary != "" {
		clauses[4].Detail = "staged binary: " + p.StagedBinary
	}
	for i := range clauses {
		clauses[i].Commit = commit
		clauses[i].Tree = tree
		clauses[i].Host = host
		clauses[i].Go = goVersion
		clauses[i].SDK = sdk
	}
	return R1Report{Commit: commit, Tree: tree, Host: host, Go: goVersion, SDK: sdk, Clauses: clauses}
}

// TreeState reports whether root's tracked index and working tree are clean.
// Untracked files cannot change a tracked byte described by HEAD and are not
// part of this stamp. A composed report is portable evidence, so a staged or
// modified tracked path must never inherit HEAD's commit identity.
func TreeState(root string) (string, error) {
	cmd := exec.Command("git", "-C", root, "status", "--porcelain=v1", "--untracked-files=no")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("read tree state: %w", err)
	}
	if dirty := strings.TrimSpace(string(out)); dirty != "" {
		return "dirty: " + strings.ReplaceAll(dirty, "\n", "; "), nil
	}
	return "clean", nil
}

var generatedAccountingRE = regexp.MustCompile(`(?m)^# ([0-9]+) citations assert a generated artifact's contents: ([0-9]+) carry a recipe, ([0-9]+) are withdrawn by their record \(provenance unrecoverable\), ([0-9]+) are frozen bare \(clause 6 residue; see clause6-disposition-2026-08-26\.md amendments 10 and 11\)$`)
var generatedMentionsRE = regexp.MustCompile(`(?m)^# ([0-9]+) citations name a generated artifact without asserting its contents \(not owed a recipe; amendment 14\)$`)

// ParseGeneratedCitationAccounting returns both populations measured by
// speclint. Both exact summary lines are required so a narrowed criterion
// cannot look like progress merely by making citations disappear.
func ParseGeneratedCitationAccounting(out []byte) (GeneratedCitationAccounting, error) {
	asserted := generatedAccountingRE.FindSubmatch(out)
	mentions := generatedMentionsRE.FindSubmatch(out)
	if asserted == nil || mentions == nil {
		return GeneratedCitationAccounting{}, fmt.Errorf("speclint did not report both generated-artifact citation populations")
	}
	values := make([]int, 0, 5)
	for _, raw := range [][]byte{asserted[1], asserted[2], asserted[3], asserted[4], mentions[1]} {
		n, err := strconv.Atoi(string(raw))
		if err != nil {
			return GeneratedCitationAccounting{}, fmt.Errorf("parse speclint generated-artifact accounting: %w", err)
		}
		values = append(values, n)
	}
	a := GeneratedCitationAccounting{Asserted: values[0], Recipes: values[1], Withdrawn: values[2], Bare: values[3], Mentions: values[4]}
	if a.Asserted == 0 && a.Mentions == 0 {
		return GeneratedCitationAccounting{}, fmt.Errorf("speclint enumerated zero generated-artifact citations: instrument broken, not a pass")
	}
	// Withdrawn is its own term rather than a silent deduction from Asserted:
	// a withdrawal that vanished from the accounting would let a record
	// dispose of a claim without anybody being able to count how many it
	// disposed of.
	if a.Asserted != a.Recipes+a.Withdrawn+a.Bare {
		return GeneratedCitationAccounting{}, fmt.Errorf("speclint generated-content accounting does not balance: %d asserted, %d recipes, %d withdrawn, %d bare", a.Asserted, a.Recipes, a.Withdrawn, a.Bare)
	}
	return a, nil
}

// StagedBinary returns the first binary path introduced by a staged change, or
// an empty string when every staged regular-file change is text. It reads the
// changed index blobs, not working-tree files or unchanged tracked files, so
// neither an unstaged executable nor a committed binary fixture changes
// clause 5.
func StagedBinary(root string) (string, error) {
	out, err := exec.Command("git", "-C", root, "diff", "--cached", "--name-only", "--diff-filter=ACMR").Output()
	if err != nil {
		return "", fmt.Errorf("list staged files: %w", err)
	}
	for _, name := range strings.Fields(string(out)) {
		blob, err := exec.Command("git", "-C", root, "show", ":"+name).Output()
		if err != nil {
			return "", fmt.Errorf("read staged %s: %w", name, err)
		}
		if bytes.IndexByte(blob, 0) >= 0 {
			return name, nil
		}
	}
	return "", nil
}

// HostIdentity returns enough identity to scope a report to one host.
func HostIdentity() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown-host"
	}
	return host + "/" + runtime.GOOS + "/" + runtime.GOARCH
}

// SDKIdentity returns the version, build, and path reported by the active
// developer tools. The path alone does not distinguish two hosts whose
// MacOSX.sdk symlinks select different SDK releases.
func SDKIdentity() string {
	path, pathErr := exec.Command("xcrun", "--show-sdk-path").Output()
	version, versionErr := exec.Command("xcrun", "--show-sdk-version").Output()
	build, buildErr := exec.Command("xcrun", "--show-sdk-build-version").Output()
	if pathErr != nil || versionErr != nil || buildErr != nil {
		return "unavailable"
	}
	return fmt.Sprintf("version=%s build=%s path=%s",
		strings.TrimSpace(string(version)),
		strings.TrimSpace(string(build)),
		filepath.Clean(strings.TrimSpace(string(path))),
	)
}

// f2BaselineProvenance describes whether the F2 discovery baseline can name the
// SDK it was frozen against.
//
// This clause's detail used to be a sentence: `open provenance defect:
// f2-discovery-baseline.json records sdk_root "$SDK", not the measured SDK 26.5
// identity`. That was true when written and false the moment the baseline was
// given a real identity at e6ed003, and nothing would have said so -- prose in a
// clause detail has no failure mode. Read the file instead, so the clause
// reports the tree it is run against.
func f2BaselineProvenance() string {
	path := filepath.Join(ModuleRoot(), "swiftgen", "testdata", "f2-discovery-baseline.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return "open provenance defect: cannot read f2-discovery-baseline.json: " + err.Error()
	}
	return f2BaselineProvenanceData(raw)
}

func f2BaselineProvenanceData(raw []byte) string {
	var bl struct {
		SchemaVersion int `json:"schema_version"`
		Corpora       []struct {
			Provenance struct {
				Kind       string `json:"kind"`
				Host       string `json:"host"`
				SDKRoot    string `json:"sdk_root"`
				SDKVersion string `json:"sdk_version"`
				SDKBuild   string `json:"sdk_build"`
			} `json:"provenance"`
			Interfaces []string `json:"interfaces"`
		} `json:"corpora"`
	}
	if err := json.Unmarshal(raw, &bl); err != nil {
		return "open provenance defect: f2-discovery-baseline.json does not parse: " + err.Error()
	}
	if bl.SchemaVersion != 2 {
		return fmt.Sprintf("open provenance defect: f2-discovery-baseline.json schema version %d, want 2", bl.SchemaVersion)
	}
	if len(bl.Corpora) == 0 {
		return "open provenance defect: f2-discovery-baseline.json names zero SDK corpora; instrument broken, not a pass"
	}
	seen := make(map[string]bool)
	var details []string
	for i, corpus := range bl.Corpora {
		p := corpus.Provenance
		switch {
		case p.Kind == "" || p.Host == "" || p.SDKRoot == "" || p.SDKVersion == "" || p.SDKBuild == "":
			return fmt.Sprintf("open provenance defect: F2 corpus %d has incomplete SDK identity", i)
		case strings.Contains(p.SDKRoot, "$"):
			return fmt.Sprintf("open provenance defect: F2 corpus %s/%s records sdk_root %q, an unexpanded placeholder", p.SDKVersion, p.SDKBuild, p.SDKRoot)
		case len(corpus.Interfaces) == 0:
			return fmt.Sprintf("open provenance defect: F2 corpus %s/%s names zero interfaces; instrument broken, not a pass", p.SDKVersion, p.SDKBuild)
		}
		key := p.SDKVersion + "/" + p.SDKBuild
		if seen[key] {
			return "open provenance defect: f2-discovery-baseline.json repeats SDK corpus " + key
		}
		seen[key] = true
		details = append(details, fmt.Sprintf("SDK %s (%s) on %s, kind %q, %d interfaces",
			p.SDKVersion, p.SDKBuild, p.Host, p.Kind, len(corpus.Interfaces)))
	}
	sort.Strings(details)
	return "baseline corpora: " + strings.Join(details, "; ")
}
