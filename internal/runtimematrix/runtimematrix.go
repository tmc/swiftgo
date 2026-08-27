// Package runtimematrix records and validates the macOS runtime rows the
// roadmap's K=2 release gate requires.
//
// The roadmap's first release names at least two arm64 macOS runtime rows by
// product version, build, hardware, SDK, Swift runtime, and Go version. A row
// is a [Record]: one runner's execution of the exact command set in
// docs/specs/s5-compatibility-handoff-2026-08-13.md, with its host identity,
// per-command status, the S3 execution artifact, and the physical counter
// observations as separately named fields. The artifact's size is
// len([swiftui.Supported]) and is derived, not pinned: it was written as a
// constant 23 while the inventory already held 48, which made every honest
// record unacceptable and the matrix unfinishable by anyone. See
// [expectedOperations].
//
// Two hosts are recorded, both as skeletons. [Validate] makes the remaining
// state loud in both directions: a record that fails its schema names what is
// missing, and a second distinct complete row turns the count honest
// immediately — neither requires anyone to remember to re-check.
//
// Of the four things a row needs, three are mechanizable and
// cmd/runtimematrixrun produces them. The physical observations are not: they
// are a person's attestation, and Validate says so rather than accepting a
// stand-in.
package runtimematrix

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/swiftui"
)

// OperationStatus is one operation's oracle and mutation outcome from the S3
// execution artifact.
type OperationStatus struct {
	Name         string `json:"name"`
	OraclePass   bool   `json:"oracle_pass"`
	MutationPass bool   `json:"mutation_pass"`
}

// PhysicalObservation carries the visible-checklist results that automated
// tests cannot substitute for: Add, Reset, Add-after-Reset, Quit, and final
// teardown, each observed by a person at the machine, plus that person's
// identity. Validate requires all six.
//
// Cmd/runtimematrixobserve collects them. Nothing in this schema can tell a
// sentence a person typed from a sentence a machine wrote, so the distinction
// is enforced where the text enters rather than here.
type PhysicalObservation struct {
	Add           string `json:"add"`
	Reset         string `json:"reset"`
	AddAfterReset string `json:"add_after_reset"`
	Quit          string `json:"quit"`
	FinalTeardown string `json:"final_teardown"`
	ObservedBy    string `json:"observed_by"`
}

// CommandResult is one recorded command from the handoff's runner gate.
type CommandResult struct {
	Command string `json:"command"`
	Exit    int    `json:"exit"`
	Output  string `json:"output,omitempty"`

	// Packages counts the package result lines a go test command printed.
	// A go test invocation that matches nothing exits 0 and prints none, so
	// exit status alone cannot distinguish a passing run from an empty one.
	// It is zero and omitted for commands that do not run tests.
	Packages int `json:"packages,omitempty"`
}

// RunsTests reports whether c is a command whose exit status is only
// meaningful alongside a nonzero Packages count.
func (c CommandResult) RunsTests() bool {
	return strings.Contains(c.Command, "go test")
}

// Status marks how far a record got. "skeleton" means only the host
// identity was captured mechanically; "complete" means a runner executed the
// full command set, produced the execution artifact, and attributed physical
// observations. Only complete rows count toward K.
const (
	StatusSkeleton = "skeleton"
	StatusComplete = "complete"
)

// Record is one runtime row: a single runner's complete result.
type Record struct {
	Status string `json:"status"`

	// Host identity. All six are required; a row that cannot name its host
	// cannot be told apart from another row of it.
	ProductVersion string `json:"product_version"`
	Build          string `json:"build"`
	Hardware       string `json:"hardware"`
	SDK            string `json:"sdk"`
	SwiftRuntime   string `json:"swift_runtime"`
	GoVersion      string `json:"go_version"`

	Commands []CommandResult   `json:"commands"`
	Artifact []OperationStatus `json:"artifact"`

	Physical PhysicalObservation `json:"physical"`

	// SourceFile is the path the record was loaded from. It is not part of
	// the on-disk schema; LoadDir fills it so errors can name their record.
	SourceFile string `json:"-"`
}

// requiredCommands is the handoff's runner gate verbatim.
var requiredCommands = []string{
	"sw_vers",
	"uname -m",
	"go build ./...",
	"CGO_ENABLED=0 go build ./...",
	"go test -count=1 ./...",
	"go test -count=1 -tags swiftuioracle ./swiftui/",
	"go test -count=1 -tags swiftuioracle ./example/swiftuicounter",
	"go vet ./swiftui/",
}

// RequiredCommands returns the handoff's runner gate, in order.
//
// Validate compares a recorded command against these strings exactly, so a
// runner must execute them verbatim. A runner that needs a longer test budget
// than the 10-minute default passes it in GOFLAGS rather than appending
// -timeout, which would make its own result unrecordable.
func RequiredCommands() []string {
	return append([]string(nil), requiredCommands...)
}

// expectedOperations is the S3 execution artifact's size, derived from the
// generated inventory rather than pinned.
//
// It was `const expectedOperations = 23` from 4547196 until 2026-08-27, and it
// was never true: `swiftui.Supported` already held 48 operations on the day the
// constant was written. Validate therefore refused every honest artifact this
// tree could produce -- an artifact covering today's inventory has 48 entries
// and the check demanded exactly 23 -- so clause 1 could not be completed by
// anybody, including the operator whose physical observations it was blamed on
// for weeks.
//
// completion-2026-08-13.md:309 asked to "keep the generated inventory at 23
// operations unless a separate API change intentionally changes the
// denominator". The denominator was intentionally changed. The gate's constant
// was not, and nothing failed, because the only thing that reads it is a record
// nobody could complete.
//
// Deriving it retires the maintenance instead of restoring it: a pinned count
// describes one tree, and this repository has now found that shape twelve
// times. The names are compared too, not just the size, so an artifact of the
// right length covering the wrong operations is still refused.
func expectedOperations() int { return len(swiftui.Supported) }

// Validate rejects an incomplete or internally inconsistent record. The rules
// mirror the handoff document field for field: every host-identity field must
// name its host, every required command must have run and exited zero, the
// execution artifact must cover every supported operation, each passing both
// halves, and all six physical observations must be present and attributed.
//
// A go test command is held to more than its exit status: one that matches no
// packages exits 0 having run nothing, so Validate refuses a recorded test
// command whose package count is zero.
func (r *Record) Validate() error {
	switch r.Status {
	case StatusSkeleton:
		for _, f := range []struct {
			name, value string
		}{
			{"product_version", r.ProductVersion},
			{"build", r.Build},
			{"hardware", r.Hardware},
		} {
			if strings.TrimSpace(f.value) == "" {
				return fmt.Errorf("runtime-matrix record: empty %s", f.name)
			}
		}
		if len(r.Commands) != 0 || len(r.Artifact) != 0 {
			return fmt.Errorf("runtime-matrix record: a skeleton carries identity only")
		}
		return nil
	case StatusComplete:
		return r.validateComplete()
	default:
		return fmt.Errorf("runtime-matrix record: status %q; want \"%s\" or \"%s\"", r.Status, StatusSkeleton, StatusComplete)
	}
}

// validateComplete enforces the full runner gate on a complete record: every
// host-identity field present, every required command run and exited zero,
// the artifact covering every supported operation and passing both halves,
// and all six physical observations attributed.
func (r *Record) validateComplete() error {
	for _, f := range []struct {
		name, value string
	}{
		{"product_version", r.ProductVersion},
		{"build", r.Build},
		{"hardware", r.Hardware},
		{"sdk", r.SDK},
		{"swift_runtime", r.SwiftRuntime},
		{"go_version", r.GoVersion},
	} {
		if strings.TrimSpace(f.value) == "" {
			return fmt.Errorf("runtime-matrix record: empty %s", f.name)
		}
	}
	run := make(map[string]bool, len(r.Commands))
	for _, c := range r.Commands {
		if c.Exit != 0 {
			return fmt.Errorf("runtime-matrix record: command %q exited %d", c.Command, c.Exit)
		}
		if c.RunsTests() && c.Packages == 0 {
			return fmt.Errorf("runtime-matrix record: command %q exited 0 but reported on no packages; "+
				"a go test run that matches nothing is not a passing run", c.Command)
		}
		run[c.Command] = true
	}
	for _, want := range requiredCommands {
		if !run[want] {
			return fmt.Errorf("runtime-matrix record: required command %q has no recorded result", want)
		}
	}
	if len(r.Artifact) != expectedOperations() {
		return fmt.Errorf("runtime-matrix record: execution artifact has %d operations, want %d (len(swiftui.Supported))", len(r.Artifact), expectedOperations())
	}
	covered := make(map[string]bool, len(r.Artifact))
	for _, op := range r.Artifact {
		switch {
		case !op.OraclePass:
			return fmt.Errorf("runtime-matrix record: operation %q oracle_pass=false", op.Name)
		case !op.MutationPass:
			return fmt.Errorf("runtime-matrix record: operation %q mutation_pass=false", op.Name)
		}
		covered[op.Name] = true
	}
	for _, want := range swiftui.Supported {
		if !covered[want.Name] {
			return fmt.Errorf("runtime-matrix record: execution artifact does not cover supported operation %q", want.Name)
		}
	}
	for _, p := range []struct{ name, value string }{
		{"physical.add", r.Physical.Add},
		{"physical.reset", r.Physical.Reset},
		{"physical.add_after_reset", r.Physical.AddAfterReset},
		{"physical.quit", r.Physical.Quit},
		{"physical.final_teardown", r.Physical.FinalTeardown},
		{"physical.observed_by", r.Physical.ObservedBy},
	} {
		if strings.TrimSpace(p.value) == "" {
			return fmt.Errorf("runtime-matrix record: empty %s; automated tests cannot replace a physical observation", p.name)
		}
	}
	return nil
}

// RowKey identifies a runtime row: product version, build, and hardware. Two
// records sharing it are the same row measured twice and do not raise K.
func (r *Record) RowKey() string {
	return strings.Join([]string{r.ProductVersion, r.Build, r.Hardware}, "\x00")
}

// MarshalRecord renders a record deterministically for on-disk storage.
func MarshalRecord(r *Record) ([]byte, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// LoadDir reads every *.json file in dir as a record. A parse or schema error
// names its file; the caller decides whether an invalid record blocks.
func LoadDir(dir string) ([]*Record, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []*Record
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		var r Record
		dec := json.NewDecoder(strings.NewReader(string(data)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&r); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		r.SourceFile = name
		out = append(out, &r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SourceFile < out[j].SourceFile })
	return out, nil
}

// DistinctRows returns the number of distinct runtime rows among complete
// records. Duplicate measurements of one row do not multiply it: K counts
// hosts, not files. Skeleton rows never count — a captured identity is not a
// measured row.
func DistinctRows(records []*Record) int {
	seen := make(map[string]bool, len(records))
	for _, r := range records {
		if r.Status == StatusComplete {
			seen[r.RowKey()] = true
		}
	}
	return len(seen)
}
