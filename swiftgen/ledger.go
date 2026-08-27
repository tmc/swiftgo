// Package swiftgen: frozen fixture-conformance ledger.
//
// The ledger is the checked-in expectation of the accounting a generated
// conformance.json carries for the fixture module: the exact total, the
// per-declaration verdict and identity in index order, and the refusal-reason
// histogram. B0 freezes that expectation before eligibility widens, so that a
// declaration change shows up as a ledger divergence rather than an adjusted
// number.
package swiftgen

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Verdict is the expected outcome for one declaration.
type Verdict string

const (
	// VerdictAccepted is the verdict for a declaration the generator binds.
	VerdictAccepted Verdict = "accepted"
	// VerdictRefused is the verdict for a declaration the generator declines.
	VerdictRefused Verdict = "refused"
)

// Conformance is the accounting a generated conformance.json carries.
type Conformance struct {
	Module   string                `json:"module"`
	Total    int                   `json:"total"`
	Accepted []AcceptedDeclaration `json:"accepted"`
	Refused  []Refusal             `json:"refused"`
}

// LedgerEntry is one frozen declaration expectation.
type LedgerEntry struct {
	Index    int     `json:"index"`
	Identity string  `json:"identity"`
	Verdict  Verdict `json:"verdict"`
	// Reason is the refusal reason, empty for an accepted declaration.
	Reason string `json:"reason,omitempty"`
}

// Ledger is the frozen expectation of a [Conformance].
type Ledger struct {
	SchemaVersion int              `json:"schema_version"`
	Provenance    LedgerProvenance `json:"provenance"`
	Module        string           `json:"module"`
	Total         int              `json:"total"`
	// Declarations holds one entry per declaration, in index order, with
	// every index in [0, Total) appearing exactly once.
	Declarations []LedgerEntry `json:"declarations"`
	// ReasonHistogram maps each refusal reason to its expected count.
	ReasonHistogram map[string]int `json:"reason_histogram"`
}

// LedgerProvenance identifies the inputs and toolchain that reproduced a
// frozen ledger. A ledger mismatch without these fields cannot distinguish
// compiler-output drift from parser or generator drift.
type LedgerProvenance struct {
	Kind             string `json:"kind"`
	VerifiedAtCommit string `json:"verified_at_commit"`
	Host             string `json:"host"`
	SwiftCompiler    string `json:"swift_compiler"`
	Target           string `json:"target"`
	SDKRoot          string `json:"sdk_root"`
	SDKVersion       string `json:"sdk_version"`
	SDKBuild         string `json:"sdk_build"`
	SourcePath       string `json:"source_path"`
	SourceSHA256     string `json:"source_sha256"`
	InterfaceSHA256  string `json:"interface_sha256"`
	HashRecipe       string `json:"hash_recipe"`
	Recipe           string `json:"recipe"`
}

// CheckProvenance verifies that the ledger names a complete reproduction and
// that its content-bearing inputs match the current run.
func (l *Ledger) CheckProvenance(got LedgerProvenance) error {
	if l.SchemaVersion != 2 {
		return fmt.Errorf("ledger schema version %d, want 2: provenance missing, not a pass", l.SchemaVersion)
	}
	want := l.Provenance
	required := []struct {
		name  string
		value string
	}{
		{"kind", want.Kind},
		{"verified_at_commit", want.VerifiedAtCommit},
		{"host", want.Host},
		{"swift_compiler", want.SwiftCompiler},
		{"target", want.Target},
		{"sdk_root", want.SDKRoot},
		{"sdk_version", want.SDKVersion},
		{"sdk_build", want.SDKBuild},
		{"source_path", want.SourcePath},
		{"source_sha256", want.SourceSHA256},
		{"interface_sha256", want.InterfaceSHA256},
		{"hash_recipe", want.HashRecipe},
		{"recipe", want.Recipe},
	}
	for _, field := range required {
		if field.value == "" {
			return fmt.Errorf("ledger provenance %s is empty: provenance missing, not a pass", field.name)
		}
	}
	// Three kinds of field, and they are not equally meaningful on an
	// arbitrary host.
	//
	// The toolchain identity says WHICH compiler and SDK produced the ledger.
	// On a host with a different one, every SDK-derived value below is
	// guaranteed to differ and always will; that is a fact about the host, not
	// about this repository. Reported as ErrForeignToolchain so a caller can
	// abstain instead of failing. Conflating it with real drift made
	// TestB0LedgerGate a guaranteed RED on any host but m4max, and so made
	// `go test ./...` -- command 5 of the runtime-matrix runner gate -- unable
	// to exit 0 on the second host the K=2 release gate requires.
	//
	// The repository inputs (source_path, source_sha256) hash a checked-in
	// file. They do not depend on the host at all, so a difference there is
	// drift anywhere and stays fatal even on a foreign toolchain.
	//
	// The SDK-derived bytes (interface_sha256) are the drift this ledger
	// exists to catch, and are only meaningful once the identity matches.
	identity := []struct{ name, want, got string }{
		{"swift_compiler", want.SwiftCompiler, got.SwiftCompiler},
		{"target", want.Target, got.Target},
		{"sdk_version", want.SDKVersion, got.SDKVersion},
		{"sdk_build", want.SDKBuild, got.SDKBuild},
	}
	repoInputs := []struct{ name, want, got string }{
		{"source_path", want.SourcePath, got.SourcePath},
		{"source_sha256", want.SourceSHA256, got.SourceSHA256},
	}
	sdkInputs := []struct{ name, want, got string }{
		{"interface_sha256", want.InterfaceSHA256, got.InterfaceSHA256},
	}
	// Repository inputs first: they are host-independent, so this stays fatal
	// even when the toolchain below turns out to be foreign.
	for _, f := range repoInputs {
		if f.want != f.got {
			return fmt.Errorf("ledger provenance %s: current %q, recorded %q", f.name, f.got, f.want)
		}
	}
	for _, f := range identity {
		if f.want != f.got {
			return fmt.Errorf("%w: %s: current %q, recorded %q (the ledger was frozen on %s)",
				ErrForeignToolchain, f.name, f.got, f.want, want.Host)
		}
	}
	for _, f := range sdkInputs {
		if f.want != f.got {
			return fmt.Errorf("ledger provenance %s: current %q, recorded %q", f.name, f.got, f.want)
		}
	}
	return nil
}

// ErrForeignToolchain reports that a ledger was frozen against a different
// compiler or SDK than the one running now.
//
// It is not a statement about this repository. A caller on a host that cannot
// reproduce the frozen toolchain should abstain, naming both; a caller that is
// supposed to BE that host should treat it as fatal.
var ErrForeignToolchain = errors.New("ledger provenance: frozen against a different toolchain")

// Check verifies a conformance against the ledger and reports the first
// divergence. The comparison is total: a missing index, a duplicate index, a
// changed identity, a changed verdict, and a changed histogram bucket each
// fail, on both the conformance and the ledger side.
func (l *Ledger) Check(c Conformance) error {
	if c.Total != l.Total {
		return fmt.Errorf("total: conformance %d, ledger %d", c.Total, l.Total)
	}
	if err := checkEntries(l, c); err != nil {
		return err
	}
	got := make(map[string]int)
	for _, r := range c.Refused {
		got[r.Reason]++
	}
	for reason, want := range l.ReasonHistogram {
		if got[reason] != want {
			return fmt.Errorf("histogram %q: conformance %d, ledger %d", reason, got[reason], want)
		}
	}
	for reason, n := range got {
		if l.ReasonHistogram[reason] != n {
			return fmt.Errorf("histogram %q: conformance %d, ledger %d", reason, n, l.ReasonHistogram[reason])
		}
	}
	return nil
}

func checkEntries(l *Ledger, c Conformance) error {
	ledger, err := ledgerEntries(l.Declarations, l.Total)
	if err != nil {
		return err
	}
	conformance, err := conformanceEntries(c)
	if err != nil {
		return err
	}
	for i := 0; i < l.Total; i++ {
		le, ok := ledger[i]
		if !ok {
			return fmt.Errorf("ledger index %d: missing", i)
		}
		ce, ok := conformance[i]
		if !ok {
			return fmt.Errorf("conformance index %d: missing", i)
		}
		if ce.identity != le.Identity {
			return fmt.Errorf("index %d: identity %q != ledger %q", i, ce.identity, le.Identity)
		}
		if ce.verdict != le.Verdict {
			return fmt.Errorf("index %d %q: verdict %q != ledger %q", i, ce.identity, ce.verdict, le.Verdict)
		}
		if ce.verdict == VerdictRefused && ce.reason != le.Reason {
			return fmt.Errorf("index %d %q: reason %q != ledger %q", i, ce.identity, ce.reason, le.Reason)
		}
	}
	return nil
}

type entry struct {
	index    int
	identity string
	verdict  Verdict
	reason   string
}

func ledgerEntries(decls []LedgerEntry, total int) (map[int]LedgerEntry, error) {
	seen := make(map[int]bool, total)
	for _, d := range decls {
		if d.Index < 0 || d.Index >= total {
			return nil, fmt.Errorf("ledger index %d: out of range [0, %d)", d.Index, total)
		}
		if seen[d.Index] {
			return nil, fmt.Errorf("ledger index %d: duplicate", d.Index)
		}
		seen[d.Index] = true
	}
	if len(seen) != total {
		return nil, fmt.Errorf("ledger: %d indexes, want %d", len(seen), total)
	}
	out := make(map[int]LedgerEntry, len(decls))
	for _, d := range decls {
		out[d.Index] = d
	}
	return out, nil
}

func conformanceEntries(c Conformance) (map[int]entry, error) {
	if c.Accepted == nil {
		c.Accepted = []AcceptedDeclaration{}
	}
	if c.Refused == nil {
		c.Refused = []Refusal{}
	}
	if len(c.Accepted)+len(c.Refused) != c.Total {
		return nil, fmt.Errorf("conformance: %d accepted + %d refused != %d total", len(c.Accepted), len(c.Refused), c.Total)
	}
	seen := make(map[int]bool, c.Total)
	out := make(map[int]entry, c.Total)
	for _, a := range c.Accepted {
		if a.Index < 0 || a.Index >= c.Total {
			return nil, fmt.Errorf("accepted index %d: out of range [0, %d)", a.Index, c.Total)
		}
		if seen[a.Index] {
			return nil, fmt.Errorf("accepted index %d: duplicate", a.Index)
		}
		seen[a.Index] = true
		out[a.Index] = entry{index: a.Index, identity: a.Identity, verdict: VerdictAccepted}
	}
	for _, r := range c.Refused {
		if r.Index < 0 || r.Index >= c.Total {
			return nil, fmt.Errorf("refused index %d: out of range [0, %d)", r.Index, c.Total)
		}
		if seen[r.Index] {
			return nil, fmt.Errorf("refused index %d: duplicate", r.Index)
		}
		seen[r.Index] = true
		out[r.Index] = entry{index: r.Index, identity: r.Identity, verdict: VerdictRefused, reason: r.Reason}
	}
	for i := 0; i < c.Total; i++ {
		if !seen[i] {
			return nil, fmt.Errorf("conformance index %d: missing", i)
		}
	}
	return out, nil
}

// LedgerFromConformance freezes a conformance into a ledger.
func LedgerFromConformance(c Conformance) (*Ledger, error) {
	entries, err := conformanceEntries(c)
	if err != nil {
		return nil, err
	}
	l := &Ledger{
		SchemaVersion:   2,
		Module:          c.Module,
		Total:           c.Total,
		Declarations:    make([]LedgerEntry, 0, c.Total),
		ReasonHistogram: make(map[string]int),
	}
	for i := 0; i < c.Total; i++ {
		e := entries[i]
		le := LedgerEntry{Index: i, Identity: e.identity, Verdict: e.verdict, Reason: e.reason}
		l.Declarations = append(l.Declarations, le)
		if e.verdict == VerdictRefused {
			l.ReasonHistogram[e.reason]++
		}
	}
	return l, nil
}

// LedgerJSON marshals a ledger with stable key order.
func LedgerJSON(l *Ledger, indent string) ([]byte, error) {
	if indent == "" {
		indent = "  "
	}
	return json.MarshalIndent(l, "", indent)
}

// LedgerUnmarshal parses a ledger JSON document.
func LedgerUnmarshal(data []byte) (*Ledger, error) {
	var l Ledger
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, fmt.Errorf("unmarshal ledger: %w", err)
	}
	return &l, nil
}
