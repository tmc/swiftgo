// Package gateledger derives machine-verifiable state for rows of the
// section-5/6 gate ledger (docs/specs/section5-gate-ledger-2026-08-25.md).
//
// The ledger's STATUS column is hand-written. This package computes a
// DERIVED column beside it for the small set of rows whose gate is an
// executable test runnable without a lane, a second host, or a judged
// criterion. Most rows are NOT derivable — that is by design: runtime-matrix
// is blocked on a machine that does not exist, CoreML was ruled unsound
// because "a useful scenario" is judged not measured, and several gates shell
// out to compilers or live processes. A deriver that guessed would flatten a
// vacuous green and a real pass into the same word.
//
// The consumer (cmd/gateledger) runs each derivable row's command, compares
// derived against hand-written status, and treats DISAGREEMENT as an error:
// either the evidence rotted or the ledger misdescribes it. Both matter.
package gateledger

import (
	"fmt"
	"path/filepath"
	"os/exec"
	"strings"
)

// RowID identifies a ledger row (section + slug, matching the ledger table).
type RowID string

// State is the machine-derived outcome for one row.
type State string

const (
	// Pass means the row's executable control ran and passed in this run.
	Pass State = "DERIVED-PASS"
	// Fail means the row's executable control ran and FAILED — disagreement
	// with a hand-written EVIDENCE/PARTIAL status, or confirmation of an
	// UNMET/NO-EVIDENCE one.
	Fail State = "DERIVED-FAIL"
	// Skipped means the control ran but declined — a missing sibling oracle,
	// absent hardware, an SDK guard. A skip is "never ran", which is neither
	// Pass nor Fail: scoring it as Pass would certify gates that did not
	// execute (this project's signature failure mode), and scoring it as Fail
	// would erase the difference between "ran and lost" and "never ran".
	Skipped State = "SKIPPED"
	// NotDerivable means no executable control is wired for this row. It is a
	// first-class output, never a guess.
	NotDerivable State = "NOT-DERIVABLE"
)

// Row binds a ledger row to its executable control, if it has one.
type Row struct {
	ID   RowID
	Note string // what the command is, for the report line
	Cmd  *exec.Cmd

	// ExpectPass marks rows whose control must print at least one --- PASS on
	// success. Guards against pass-by-finding-nothing: exit 0 from -run with
	// no matching tests exits clean without running anything.
	ExpectPass bool

	// NoControl records why a row is not wired: judged criterion, blocked on
	// absent hardware, shells out beyond budget, or simply not wired yet.
	NoControl string
}

// Table returns the derivation table. Rows absent from it are NOT-DERIVABLE.
//
// Wired today (all untagged, all -count=1, budgets bounded):
//   - 5.2 runtime compatibility: the named-exemption gate plus its mutation
//     tooth must BOTH pass; exemption staleness is part of the contract.
//   - 5.2 complete accounting: B0 ledger gate over the fixture library.
//   - 5.3 frozen target: M0 census byte-compare gate.
//   - second-ledger hygiene: the direct-resolution pins (not a roadmap row,
//     but load-bearing for several ledger citations).
func Table() []Row {
	goTest := func(pkg, pattern string) *exec.Cmd {
		c := exec.Command("go", "test", "./"+pkg, "-run", pattern, "-count=1", "-v")
		c.Dir = ModuleRoot()
		return c
	}
	return []Row{
		{
			ID:         "5.2 runtime compatibility",
			Note:       "TestG2RuntimeCompatibilityGate + Mutation (swiftgen)",
			Cmd:        goTest("./swiftgen", "TestG2RuntimeCompatibility"),
			ExpectPass: true,
		},
		{
			ID:         "5.2 complete accounting",
			Note:       "TestB0LedgerGate (fixture library build)",
			Cmd:        goTest("./swiftgen", "TestB0LedgerGate$"),
			ExpectPass: true,
		},
		{
			ID:         "5.3 frozen target",
			Note:       "TestM0CensusGate (census byte-compare)",
			Cmd:        goTest("./internal/census", "TestM0CensusGate"),
			ExpectPass: true,
		},
		{
			ID:        "5.1 typed lowering",
			NoControl: "B0 teeth exist but share the B0 fixture-library build; covered transitively via complete-accounting wiring decision pending",
		},
		{
			ID:        "5.3 root parity",
			NoControl: "suspended premise-unverified (amendment 6 lineage); nothing to derive",
		},
		{
			ID:        "5.2 runtime matrix",
			NoControl: "blocked on a second arm64 macOS host that does not exist; self-announcing resolution landed instead",
		},
		{
			ID:        "5.4 CoreML",
			NoControl: "ruled unsound: 'a useful scenario' is judged, not measured",
		},
	}
}

// ModuleRoot returns the directory of this module (best effort), so wired
// package paths resolve regardless of the caller's working directory.
func ModuleRoot() string {
	out, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return "."
	}
	return filepath.Dir(strings.TrimSpace(string(out)))
}

// Derive runs one row's control and reports the state.
//
// Skip detection is by output marker ("--- SKIP"), not by demanding
// SWIFTUI_ORACLE_REQUIRED=1: demanding would convert precondition skips into
// failures and destroy the ran-and-lost versus never-ran distinction the
// three-state model exists to keep. The environment variable stays in the
// caller's hands; this package observes what actually executed.
func Derive(r Row) (State, error) {
	if r.Cmd == nil {
		return NotDerivable, nil
	}
	out, err := r.Cmd.CombinedOutput()
	output := string(out)
	if strings.Contains(output, "--- SKIP") {
		return Skipped, fmt.Errorf("control skipped; output tail: %s", skipTail(output))
	}
	if err != nil {
		return Fail, fmt.Errorf("%v: %s", err, strings.TrimSpace(output))
	}
	if !strings.Contains(output, "--- PASS") && r.ExpectPass {
		return Fail, fmt.Errorf("exit 0 with no --- PASS in output (pass-by-finding-nothing): %s", strings.TrimSpace(output))
	}
	return Pass, nil
}

// skipTail extracts the last skip line for the error message so a skipped row
// names WHY it never ran.
func skipTail(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], "--- SKIP") || strings.Contains(lines[i], "SKIP:") {
			return strings.TrimSpace(lines[i])
		}
	}
	return "skip marker seen, reason line not captured"
}
