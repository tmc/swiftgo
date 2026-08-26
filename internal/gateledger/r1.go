package gateledger

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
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
}

// R1Report is a current-tree, current-host measurement of the six R1 clauses.
type R1Report struct {
	Commit  string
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
	if n := r.Passed(); n != len(r.Clauses) {
		return fmt.Errorf("R1 is not complete: %d of %d clauses hold", n, len(r.Clauses))
	}
	return nil
}

// R1Probe supplies the observations used to derive an R1 report. Tests use a
// probe to exercise both polarities without changing the repository or host.
type R1Probe struct {
	RuntimeRecords []*runtimematrix.Record
	Section5       State
	RootParity     State
	F1             State
	F1Detail       string
	F2             State
	StagedBinary   string
	BareGenerated  int
}

// DeriveR1 derives all six clauses from observations made in one run.
func DeriveR1(commit, host, goVersion, sdk string, p R1Probe) R1Report {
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
		{Number: 2, Name: "M0 root parity is 100%", Pass: p.RootParity == Pass, Detail: string(p.RootParity)},
		{Number: 3, Name: "F1 is green", Pass: p.F1 == Pass, Detail: p.F1Detail},
		{Number: 4, Name: "F2 accounting is complete", Pass: p.F2 == Pass, Detail: string(p.F2)},
		{Number: 5, Name: "no binary is staged", Pass: p.StagedBinary == "", Detail: "no staged change introduces a binary"},
		{
			Number: 6,
			Name:   "all evidence paths and inputs are reproducible",
			Pass:   p.BareGenerated == 0,
			Detail: fmt.Sprintf("%d generated-artifact citations lack their author's recipe", p.BareGenerated),
		},
	}
	if p.StagedBinary != "" {
		clauses[4].Detail = "staged binary: " + p.StagedBinary
	}
	return R1Report{Commit: commit, Host: host, Go: goVersion, SDK: sdk, Clauses: clauses}
}

var frozenGeneratedRE = regexp.MustCompile(`(?m)^# [0-9]+ citations name a generated artifact: [0-9]+ carry a recipe, ([0-9]+) are frozen bare`)

// ParseBareGenerated returns the number measured by speclint. The count is
// parsed from the current run instead of being copied into this package.
func ParseBareGenerated(out []byte) (int, error) {
	m := frozenGeneratedRE.FindSubmatch(out)
	if m == nil {
		return 0, fmt.Errorf("speclint did not report generated-artifact recipe accounting")
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		return 0, fmt.Errorf("parse speclint frozen-bare count: %w", err)
	}
	return n, nil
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

// SDKIdentity returns the SDK path reported by the active developer tools.
func SDKIdentity() string {
	out, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		return "unavailable"
	}
	return filepath.Clean(strings.TrimSpace(string(out)))
}
