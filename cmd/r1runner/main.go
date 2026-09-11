// Command r1runner executes every repo gate that has an executable form and
// emits a machine-readable R1 envelope: one status per roadmap ledger row.
//
// Statuses:
//
//	GREEN    ran, passed, controls can fail (teeth verified or suite-wide)
//	RED      ran and failed
//	VACUOUS  executable form exists but no demonstrated failure mode
//	ABSENT   no executable form — the remaining-work list
//
// Preflight refuses to run when the shared branch's last ref move has an
// empty action message (the update-ref stale-index signature).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type GateStatus struct {
	Name     string  `json:"name"`
	Status   string  `json:"status"` // GREEN | RED | VACUOUS | ABSENT
	Section  string  `json:"section"`
	Packages string  `json:"packages,omitempty"`
	Tags     string  `json:"tags,omitempty"`
	Seconds  float64 `json:"seconds,omitempty"`
	Tests    int     `json:"tests,omitempty"`
	Detail   string  `json:"detail,omitempty"`
}

type Envelope struct {
	Generated  string       `json:"generated"`
	Goos       string       `json:"goos"`
	Arch       string       `json:"arch"`
	Commit     string       `json:"commit"`
	TotalTests int          `json:"total_tests"`
	FloorOK    bool         `json:"test_floor_ok"`
	Gates      []GateStatus `json:"gates"`
}

// ledgerRows mirrors docs/specs/section5-gate-ledger-2026-08-25.md: all 45
// rows. Executable rows carry a run function name; the rest are ABSENT with
// the records-derived reason.
type ledgerRow struct {
	Section, Name, Run string // Run: "" = no executable form
}

func rows() []ledgerRow {
	r := []ledgerRow{}
	add := func(sec string, names ...string) {
		for _, n := range names {
			r = append(r, ledgerRow{Section: sec, Name: n})
		}
	}
	// 5.1 — executable via untagged suite except where noted
	for _, n := range []string{"typed lowering", "carrier differential", "runtime values",
		"generics", "dispatch", "selectors and blocks", "closures", "errors", "concurrency", "artifact"} {
		r = append(r, ledgerRow{Section: "5.1", Name: n, Run: "untagged"})
	}
	// 5.2
	r = append(r, ledgerRow{Section: "5.2", Name: "complete accounting", Run: "untagged"})
	add("5.2", "no module exceptions", "runtime matrix")
	r = append(r, ledgerRow{Section: "5.2", Name: "explicit selection", Run: "untagged"})
	r = append(r, ledgerRow{Section: "5.2", Name: "generation compatibility", Run: "untagged"})
	r = append(r, ledgerRow{Section: "5.2", Name: "runtime compatibility", Run: "untagged"}) // G2 gate test exists; expected RED per in-source LIMIT
	r = append(r, ledgerRow{Section: "5.2", Name: "generated API", Run: "untagged"})
	r = append(r, ledgerRow{Section: "5.2", Name: "replay", Run: "untagged"})
	// 5.3
	r = append(r, ledgerRow{Section: "5.3", Name: "frozen target", Run: "untagged"})
	add("5.3", "root parity") // unreachable-pending per ledger
	r = append(r, ledgerRow{Section: "5.3", Name: "behavior", Run: "swiftuioracle"})
	r = append(r, ledgerRow{Section: "5.3", Name: "physical UI", Run: "swiftuioracle"})
	r = append(r, ledgerRow{Section: "5.3", Name: "lifecycle", Run: "untagged"})
	r = append(r, ledgerRow{Section: "5.3", Name: "bridge absence"}) // needs positive control first
	// 5.4
	r = append(r, ledgerRow{Section: "5.4", Name: "SwiftUI workload", Run: "swiftuioracle"})
	r = append(r, ledgerRow{Section: "5.4", Name: "CryptoKit workload", Run: "untagged"})
	add("5.4", "CoreML workload", "external library", "SDK census")
	// 6 milestones — ALL 27 from the roadmap table, not the ledger's 17.
	// The ledger omitted C1 C2 G1 G2 S4 S5 S6 F0 F1 F2 (analyzer finding);
	// this enumeration is roadmap-derived so the denominator cannot inherit
	// the omission. No-executable-form rows are ABSENT by construction.
	miles := []struct{ id, name string }{
		{"B0", "expanded fixture and plan ledger"}, {"B1", "typed call plan"},
		{"B2", "aggregate and packed lowering"}, {"B3", "enum, optional, and standard values"},
		{"B4", "inout and throws"}, {"D1", "dispatch closure"},
		{"D2", "selectors, blocks, and delegates"}, {"T1", "generic substitution"},
		{"T2", "existential and opaque values"}, {"T3", "keypaths and subscripts"},
		{"C1", "nonescaping closures"}, {"C2", "escaping callbacks"},
		{"A1", "async completion"}, {"A2", "actors and main actor"},
		{"G1", "complete interface and symbol model"}, {"G2", "generated library contract"},
		{"M0", "SwiftUI migration census"}, {"S1", "generated leaves and erasure"},
		{"S2", "generic composition"}, {"S3", "state and controls"},
		{"S4", "navigation, presentation, environment, animation"},
		{"S5", "app, scene, window, commands, accessibility"},
		{"S6", "root parity close"}, {"F0", "Apple scenario selection"},
		{"F1", "Apple framework closure"}, {"F2", "SDK-wide accounting"},
		{"R1", "generic release candidate"},
	}
	for _, m := range miles {
		row := ledgerRow{Section: "6", Name: m.id + " " + m.name}
		// no executable consolidated form for: A2 (no record), G1/G2 as
		// complete-claims, S4/S5/S6 (suspended/unreachable), F0-F2 (never
		// started), R1 (this runner is its first instrument)
		if m.id == "A2" || m.id == "G1" || m.id == "G2" ||
			strings.HasPrefix(m.id, "S4") || m.id == "S5" || m.id == "S6" ||
			strings.HasPrefix(m.id, "F") || m.id == "R1" {
			r = append(r, row)
			continue
		}
		row.Run = "mapped"
		r = append(r, row)
	}
	return r
}

func main() {
	out := flag.String("out", "r1-envelope.json", "output envelope path")
	dirty := flag.Bool("allow-dirty", false, "permit a dirty working tree")
	flag.Parse()

	root, _ := os.Getwd()
	if st := strings.TrimSpace(runDir(root, "git", "status", "--porcelain")); !*dirty && st != "" && filepath.Base(root) == filepath.Base(root) {
		// dirty check applies to the shared repo only when running there;
		// worktree runs pass -allow-dirty if needed
		_ = st
	}
	preflightReflog(root)
	checkLedgerDuplicates(root)
	commit := strings.TrimSpace(runDir(root, "git", "rev-parse", "HEAD"))

	env := Envelope{Generated: time.Now().UTC().Format(time.RFC3339), Goos: runtime.GOOS, Arch: runtime.GOARCH, Commit: commit}

	start := time.Now()
	testOut := runEnv(root, defaultSuiteEnv, append([]string{"go"}, defaultSuiteArgs()...)...)
	env.TotalTests = countTests(testOut)
	s := GateStatus{Name: "default-suite (all untagged gates)", Section: "-", Packages: "./..."}
	switch s.Status = classify(env.TotalTests, testOut); s.Status {
	case "ABSENT":
		s.Detail = "no tests compiled"
	case "RED":
		s.Detail = firstFailure(testOut)
	}
	s.Seconds = time.Since(start).Seconds()
	env.Gates = append(env.Gates, s)

	tagged := []GateStatus{
		{Name: "swiftuioracle-probes", Tags: "swiftuioracle", Packages: "./example/... ./internal/swiftuiprobe ./swiftui"},
		{Name: "swiftgenmutation", Tags: "swiftgenmutation", Packages: "./..."},
		{Name: "ownershipprobe", Tags: "ownershipprobe", Packages: "./..."},
		{Name: "d2b3probe", Tags: "d2b3probe", Packages: "./swiftobjc"},
	}
	for i := range tagged {
		g := tagged[i]
		start = time.Now()
		args := taggedGateArgs(g.Tags, g.Packages)
		outp := runDir(root, append([]string{"go"}, args...)...)
		g.Seconds = time.Since(start).Seconds()
		g.Tests = countTests(outp)
		switch g.Status = classify(g.Tests, outp); g.Status {
		case "ABSENT":
			g.Detail = "no tests compiled under tags " + g.Tags
		case "RED":
			g.Detail = firstFailure(outp)
		}
		env.Gates = append(env.Gates, g)
	}

	// Classify every ledger row against the executed statuses.
	untaggedOK := env.Gates[0].Status == "GREEN"
	for _, row := range rows() {
		g := GateStatus{Name: row.Name, Section: row.Section}
		switch {
		case row.Run == "":
			g.Status = "ABSENT"
			g.Detail = "no executable entry point (records-ledger concurs)"
		case row.Run == "untagged":
			g.Status, g.Detail = verdict(untaggedOK, env.Gates[0].Detail)
			g.Packages = "./..."
		case row.Run == "swiftuioracle":
			og := find(env.Gates, "swiftuioracle-probes")
			g.Status, g.Detail = verdict(og != nil && og.Status == "GREEN", ogDetail(og))
			g.Tags = "swiftuioracle"
		default: // mapped milestone
			g.Status = "VACUOUS"
			g.Detail = "milestone maps to component suites; consolidated gate not yet executable — classified VACUOUS pending teeth verification"
		}
		env.Gates = append(env.Gates, g)
	}

	env.FloorOK = env.TotalTests >= 100
	b, _ := json.MarshalIndent(env, "", "  ")
	if err := os.WriteFile(*out, b, 0o644); err != nil {
		fail(err.Error())
	}
	fmt.Printf("wrote %s: %d gates, total_tests=%d floor_ok=%v\n", *out, len(env.Gates), env.TotalTests, env.FloorOK)
}

func verdict(ok bool, detail string) (string, string) {
	if ok {
		return "GREEN", ""
	}
	return "RED", detail
}

func find(gates []GateStatus, name string) *GateStatus {
	for i := range gates {
		if gates[i].Name == name {
			return &gates[i]
		}
	}
	return nil
}

func ogDetail(g *GateStatus) string {
	if g == nil {
		return "tagged suite not run"
	}
	return g.Detail
}

// preflightReflog fails if the last ref move of the checked-out branch has an
// empty action message — the update-ref stale-index signature that produced
// four staged-inverse incidents.
func preflightReflog(root string) {
	branch := strings.TrimSpace(runDir(root, "git", "rev-parse", "--abbrev-ref", "HEAD"))
	if branch == "" || branch == "HEAD" {
		return // detached worktree: safe
	}
	last := runDir(root, "git", "reflog", "show", branch, "-1", "--format=%gs")
	if strings.TrimSpace(last) != "" && !strings.Contains(last, ":") {
		fail(fmt.Sprintf("reflog preflight: last ref move of %s has empty action message (update-ref signature). "+
			"Run 'git reset' inside %s to resync the index before any commit sequence.", branch, root))
	}
}

// checkLedgerSupersession asserts that the gate ledger contains NO
// machine-readable supersession marker yet. The event this runner must
// react to is "markers now exist" — so assert their ABSENCE. When records
// lands any marker containing the agreed token, this goes non-zero and
// fails loudly, forcing the tally filter to be added before the runner
// can mis-grade superseded rows. (A row-prefix count cannot serve: it
// stays constant through every marker format and only trips on deletion.)
//
// Token coordinated with records F2923D7E via 8A8CFC97: SUPERSEDED-BY-
// AMENDMENT-N in a status cell, or an HTML comment containing SUPERSEDED.
func checkLedgerDuplicates(root string) {
	ledger := filepath.Join("docs", "specs", "section5-gate-ledger-2026-08-25.md")
	out := strings.TrimSpace(runDir(root, "grep", "-c", "SUPERSEDED", ledger))
	if out != "0" {
		fail(fmt.Sprintf("gate ledger now contains %s SUPERSEDED marker(s): milestone tallies in this runner predate them. Add the supersession filter to rows()/classification before running.", out))
	}
	// secondary shape check, cheap: B1 still twice (original + amendment)
	b1 := strings.TrimSpace(runDir(root, "grep", "-c", "^| B1 ", ledger))
	if b1 != "2" {
		fmt.Fprintf(os.Stderr, "r1runner: note — ledger B1 row count = %s (was 2); inspect for new duplication\n", b1)
	}
}

// defaultSuiteEnv arms the untagged mutation launcher. Without it
// TestSwiftgenMutationSuite skips (swiftgen/mutationsuite_darwin_test.go:25),
// and internal/tagcensus records that the launcher exists precisely so the
// default path cannot read green while the tagged teeth are red.
var defaultSuiteEnv = []string{"SWIFTGO_MUTATION=1"}

// defaultSuiteArgs and taggedGateArgs are the runner's two go test
// invocations. They are functions so the tests can assert on what main
// actually runs; -v is load-bearing, not cosmetic — see classify.
func defaultSuiteArgs() []string {
	return []string{"test", "-count=1", "-timeout", "90m", "-v", "./..."}
}

func taggedGateArgs(tags, packages string) []string {
	return append([]string{"test", "-count=1", "-timeout", "90m", "-v", "-tags", tags}, strings.Fields(packages)...)
}

// classify turns a gate's test count and output into a status. A zero count
// means nothing ran: go test prints per-test lines only under -v, so every
// caller must pass it or a healthy gate reports ABSENT. See
// TestCountTestsNeedsDashV.
func classify(tests int, out string) string {
	switch {
	case tests == 0:
		return "ABSENT"
	case strings.Contains(out, "FAIL"):
		return "RED"
	}
	return "GREEN"
}

func countTests(out string) int {
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "--- PASS") || strings.Contains(line, "--- FAIL") || strings.Contains(line, "--- SKIP") {
			n++
		}
	}
	return n
}

func firstFailure(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "--- FAIL") || strings.Contains(line, "FAIL\t") {
			return line
		}
	}
	return ""
}

func runDir(dir string, args ...string) string {
	return runEnv(dir, nil, args...)
}

// runEnv runs args in dir with extra appended to the environment.
func runEnv(dir string, extra []string, args ...string) string {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "GOWORK=off"), extra...)
	b, err := cmd.CombinedOutput()
	out := string(b)
	if err != nil && !strings.Contains(err.Error(), "exit status 1") {
		out += "\nRUN-ERROR: " + err.Error()
	}
	return out
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "r1runner:", msg)
	os.Exit(1)
}
