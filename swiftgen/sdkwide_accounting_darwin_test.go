//go:build darwin && arm64

package swiftgen

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

//go:embed testdata/f2-discovery-baseline.json
var accountingBaselineFS embed.FS

// F2 SDK-wide accounting (roadmap :205): discover every public
// .swiftinterface in the selected SDK, parse, classify, emit per-module and
// aggregate reports with provenance, exact indexed accounting, a stable
// reason histogram, and deterministic replay. Accounting only — no
// Generate() runs here (clause 1). Parser failure is a LOUD module failure.

type moduleReport struct {
	Path                 string         `json:"path"`
	SHA256               string         `json:"sha256"`
	Module               string         `json:"module,omitempty"`
	ParseError           string         `json:"parse_error,omitempty"`
	DeclCount            int            `json:"decl_count,omitempty"`
	Kinds                map[string]int `json:"kinds,omitempty"`
	Histogram            map[string]int `json:"histogram,omitempty"`
	ExportedImports      []string       `json:"exported_imports,omitempty"`
	OriginallyDefinedInN int            `json:"originally_defined_in,omitempty"`
	// IndexDigest is the sha256 of the module's declaration index
	// sequence, rendered one decimal index per line in parse order. It is
	// the report-visible witness that the indices really were 0..N-1 once
	// each: any duplicated, missing or reordered index changes it.
	IndexDigest string `json:"index_digest,omitempty"`
	// indices is the raw sequence validateIndexSeq checks. Not
	// serialized (284k entries SDK-wide); the digest is what travels.
	indices []int

	// DuplicateOf is set for Cryptex-rooted byte-identical twins of a
	// Frameworks-rooted interface. Files are inventoried (provenance) but
	// excluded from declaration totals: every declaration indexed once.
	DuplicateOf string `json:"duplicate_of,omitempty"`
}

type accountingReport struct {
	SDK        string         `json:"sdk"`
	Modules    []moduleReport `json:"modules"`
	TotalDecls int            `json:"total_decls"`
	TotalOK    int            `json:"total_parsed_ok"`
	TotalFail  int            `json:"total_parse_failures"`
}

// checkBaseline compares the REAL walk against the committed discovery
// baseline (swiftgen/testdata/f2-discovery-baseline.json, SDK-relative
// paths). Missing = the walk narrowed; extra = baseline stale. Either way
// the gate goes RED — this is the tooth aimed at discovery itself.
var dupTwins map[string]string

// errF2ForeignSDK reports that no discovery corpus names the measured SDK.
// It is a fact about the evidence set: the caller abstains rather than using
// some other SDK's corpus as a default and reporting a discovery regression
// that did not happen.
var errF2ForeignSDK = errors.New("F2 discovery baseline: no corpus for measured SDK")

// The SDK 27.0/26A5368f corpus was recovered from tm4sm's retained interface
// archive and verified byte-for-byte on both hosts before it was committed.
// The retained archive SHA-256 is
// 2befd3d88c8c04031f0a739188052cbf04b9fb926742b42f8277658ec3c7d3cf;
// its 1,064 interface files all match the retained hash manifest. The separate
// Swift 1.168.2 compiler-generated swiftfixture replacements were not archived
// and remain a provenance gap; they did not author this discovery population.
// In particular, m4max's SDK 27.0/26A5406c and Swift 1.168.6 are a different
// measured identity, not a substitute with the same marketing version.
type baselineSet struct {
	SchemaVersion int              `json:"schema_version"`
	Corpora       []baselineCorpus `json:"corpora"`
}

type baselineCorpus struct {
	Provenance        baselineProvenance  `json:"provenance"`
	Interfaces        []string            `json:"interfaces"`
	CryptexDuplicates []map[string]string `json:"cryptex_duplicates"`
}

type baselineProvenance struct {
	Kind       string `json:"kind"`
	Host       string `json:"host"`
	SDKRoot    string `json:"sdk_root"`
	SDKVersion string `json:"sdk_version"`
	SDKBuild   string `json:"sdk_build"`
}

func readF2BaselineSet(raw []byte) (baselineSet, error) {
	var set baselineSet
	if err := json.Unmarshal(raw, &set); err != nil {
		return baselineSet{}, fmt.Errorf("parse F2 discovery baselines: %w", err)
	}
	if set.SchemaVersion != 2 {
		return baselineSet{}, fmt.Errorf("F2 discovery baseline schema version %d, want 2", set.SchemaVersion)
	}
	if len(set.Corpora) == 0 {
		return baselineSet{}, fmt.Errorf("F2 discovery baseline has no corpora: instrument broken, not a pass")
	}
	seen := make(map[string]bool)
	for i, corpus := range set.Corpora {
		p := corpus.Provenance
		if p.Kind == "" || p.Host == "" || p.SDKRoot == "" || p.SDKVersion == "" || p.SDKBuild == "" {
			return baselineSet{}, fmt.Errorf("F2 discovery corpus %d has incomplete provenance", i)
		}
		if len(corpus.Interfaces) == 0 {
			return baselineSet{}, fmt.Errorf("F2 discovery corpus %s/%s has zero interfaces: instrument broken, not a pass", p.SDKVersion, p.SDKBuild)
		}
		key := p.SDKVersion + "/" + p.SDKBuild
		if seen[key] {
			return baselineSet{}, fmt.Errorf("F2 discovery baseline has duplicate corpus identity %s", key)
		}
		seen[key] = true
	}
	return set, nil
}

func selectF2Baseline(set baselineSet, version, build string) (baselineCorpus, error) {
	var available []string
	for _, corpus := range set.Corpora {
		p := corpus.Provenance
		key := p.SDKVersion + "/" + p.SDKBuild
		available = append(available, key)
		if p.SDKVersion == version && p.SDKBuild == build {
			return corpus, nil
		}
	}
	sort.Strings(available)
	return baselineCorpus{}, fmt.Errorf("%w: measured SDK %s/%s; available corpora: %s; no default is permitted",
		errF2ForeignSDK, version, build, strings.Join(available, ", "))
}

func sdkArgValue(arg string) (string, error) {
	out, err := exec.Command("xcrun", "--sdk", "macosx", arg).Output()
	if err != nil {
		return "", fmt.Errorf("xcrun %s: %w", arg, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func checkBaseline(discovered []string, sdk string) error {
	raw, err := accountingBaselineFS.ReadFile("testdata/f2-discovery-baseline.json")
	if err != nil {
		return fmt.Errorf("read discovery baseline: %w", err)
	}
	liveVersion, err := sdkArgValue("--show-sdk-version")
	if err != nil {
		return err
	}
	liveBuild, err := sdkArgValue("--show-sdk-build-version")
	if err != nil {
		return err
	}
	return checkBaselineData(discovered, sdk, raw, liveVersion, liveBuild)
}

func checkBaselineData(discovered []string, sdk string, raw []byte, version, build string) error {
	set, err := readF2BaselineSet(raw)
	if err != nil {
		return err
	}
	bl, err := selectF2Baseline(set, version, build)
	if err != nil {
		return err
	}
	got := map[string]bool{}
	for _, p := range discovered {
		rel, err := filepath.Rel(sdk, p)
		if err != nil {
			return fmt.Errorf("rel %s: %w", p, err)
		}
		got[rel] = true
	}
	want := map[string]bool{}
	for _, rel := range bl.Interfaces {
		want[rel] = true
	}
	var missing, extra []string
	for rel := range want {
		if !got[rel] {
			missing = append(missing, rel)
		}
	}
	for rel := range got {
		if !want[rel] {
			extra = append(extra, rel)
		}
	}
	twins := map[string]string{}
	for _, d := range bl.CryptexDuplicates {
		if t := d["twin"]; t != "" && !strings.HasPrefix(t, "(") {
			twins[d["interface"]] = t
			if !want[t] {
				return fmt.Errorf("F2 baseline integrity: twin %q of %q not itself in baseline", t, d["interface"])
			}
		}
	}
	dupTwins = twins
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 || len(extra) > 0 {
		return fmt.Errorf("F2 DISCOVERY GATE RED: %d baseline interfaces missing from walk (first 3: %v), %d unexpected extras (first 3: %v) — population narrowed or baseline stale",
			len(missing), head(missing), len(extra), head(extra))
	}
	return nil
}

func head(s []string) []string {
	if len(s) > 3 {
		return s[:3]
	}
	return s
}

func sdkRoot(t *testing.T) string {
	out, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// walkSDKRoot is THE enumerator. Both the real SDK discovery and the
// planted-decoy check call it, so a decoy the enumerator cannot see is a
// decoy the SDK walk cannot see either.
func walkSDKRoot(root string) ([]string, error) {
	var found []string
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(p, ".swiftinterface") {
			found = append(found, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(found)
	return found, nil
}

func discoverModules(t *testing.T) []string {
	t.Helper()
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatalf("xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	root := sdk
	found, err := walkSDKRoot(root)
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	if len(found) < 100 {
		t.Fatalf("discovery found only %d interfaces; instrument broken, not a pass", len(found))
	}
	t.Logf("F2 discovery (SDK-wide): %d public interfaces under %s", len(found), root)
	return found
}

func renderAccountingReport(mods []moduleReport) ([]byte, error) {
	sorted := append([]moduleReport(nil), mods...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	rep := accountingReport{Modules: sorted}
	for _, m := range mods {
		if m.ParseError == "" {
			rep.TotalOK++
			rep.TotalDecls += m.DeclCount
		} else {
			rep.TotalFail++
		}
	}
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		return nil, err
	}
	rep.SDK = strings.TrimSpace(string(sdkOut))
	b, err := json.MarshalIndent(rep, "", " ")
	if err != nil {
		return nil, err
	}
	return b, nil
}

// validateIndexSeq is the exact-accounting validator: a module's
// declaration indices must be exactly 0..len-1, each appearing once. A
// duplicated index, a gap, or an out-of-range index is an accounting
// failure, not a rounding error. This is the REAL validator — the
// duplicate-index tooth feeds it a REAL module's index sequence with one
// entry duplicated, so the tooth exercises this function and not a
// closure written beside its own assertion.
func validateIndexSeq(indices []int) error {
	seen := make([]bool, len(indices))
	for _, i := range indices {
		if i < 0 || i >= len(indices) {
			return fmt.Errorf("declaration index %d out of range [0,%d)", i, len(indices))
		}
		if seen[i] {
			return fmt.Errorf("duplicate declaration index %d — exact accounting violated", i)
		}
		seen[i] = true
	}
	for i, ok := range seen {
		if !ok {
			return fmt.Errorf("declaration index %d missing — exact accounting violated", i)
		}
	}
	return nil
}

func indexDigest(indices []int) string {
	h := sha256.New()
	for _, i := range indices {
		fmt.Fprintf(h, "%d\n", i)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func accountOneModule(path string) moduleReport {
	raw, err := os.ReadFile(path)
	m := moduleReport{Path: path}
	if err != nil {
		m.ParseError = err.Error()
		return m
	}
	var bal int
	for _, ch := range string(raw) {
		switch ch {
		case '{':
			bal++
		case '}':
			bal--
		}
	}
	if bal != 0 {
		m.ParseError = fmt.Sprintf("delimiter imbalance %d — interface is truncated or corrupt", bal)
		return m
	}
	sum := sha256.Sum256(raw)
	m.SHA256 = hex.EncodeToString(sum[:])
	dir := filepath.Base(filepath.Dir(filepath.Dir(path)))
	mod := strings.TrimSuffix(filepath.Base(path), ".swiftinterface")
	if i := strings.Index(mod, "-apple-"); i > 0 {
		mod = mod[:i]
	}
	parsed, perr := swiftinterface.ParseModuleFile(path, dir)
	if perr != nil {
		m.ParseError = perr.Error()
		return m
	}
	m.Module = parsed.Header.Module
	if m.Module == "" {
		m.Module = mod
	}
	if parsed.Grammar.Fallback != "" {
		m.ParseError = "provenance unanchored: no swift-compiler-version line (" + parsed.Grammar.Fallback + ")"
		return m
	}
	h := parsed.Header
	if h.FormatVersion == "" || h.CompilerVersion == "" || h.Module == "" || h.Target == "" {
		m.ParseError = fmt.Sprintf("provenance unanchored: incomplete header stanza (fmt=%q cc=%q module=%q target=%q)",
			h.FormatVersion, h.CompilerVersion, h.Module, h.Target)
		return m
	}
	m.DeclCount = len(parsed.Decls)
	m.Kinds = map[string]int{}
	m.Histogram = map[string]int{}
	for i := range parsed.Decls {
		d := &parsed.Decls[i]
		m.indices = append(m.indices, i)
		swiftinterface.Classify(d, 0)
		m.Kinds[string(d.Kind)]++
		reason := d.Reason
		if reason == "" {
			reason = "unreasoned"
		} else if c := strings.SplitN(reason, ":", 2)[0]; len(c) <= 40 {
			reason = c
		} else {
			reason = strings.Fields(reason)[0]
		}
		m.Histogram[reason]++
	}
	body := string(raw)
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "@_exported import ") {
			m.ExportedImports = append(m.ExportedImports, strings.TrimSpace(strings.TrimPrefix(line, "@_exported import ")))
		}
		m.OriginallyDefinedInN += strings.Count(line, "@_originallyDefinedIn")
	}
	sort.Strings(m.ExportedImports)
	m.IndexDigest = indexDigest(m.indices)
	return m
}

// TestF2SDKWideAccounting is the real-SDK run: discovery, parse, classify,
// render. Determinism tooth: rendering from a REVERSED copy of the discovery
// order must produce byte-identical output.
func TestF2SDKWideAccounting(t *testing.T) {
	files := discoverModules(t)
	if err := checkBaseline(files, sdkRoot(t)); err != nil {
		if errors.Is(err, errF2ForeignSDK) {
			fixture.Foreign(t, "%v; re-derive the baseline on this host to record a second SDK", err)
			return
		}
		t.Fatal(err)
	}
	var mods []moduleReport
	failures := 0
	indexValidated, indexedDecls := 0, 0
	for _, p := range files {
		m := accountOneModule(p)
		if root := sdkRoot(t); dupTwins != nil {
			if rel, err := filepath.Rel(root, p); err == nil {
				if twin, ok := dupTwins[rel]; ok {
					m.DuplicateOf = twin
					m.DeclCount = 0 // counted once via its Frameworks twin
					m.Kinds = nil
					m.Histogram = nil
				}
			}
		}
		if m.ParseError != "" {
			failures++
			t.Logf("MODULE FAILURE: %s: %s", m.Path, m.ParseError)
		} else {
			if err := validateIndexSeq(m.indices); err != nil {
				t.Errorf("F2 exact accounting: %s: %v", m.Path, err)
			}
			indexValidated++
			indexedDecls += len(m.indices)
		}
		mods = append(mods, m)
	}
	// Nonzero-population guard: a validator that ran over nothing has not
	// validated anything. Exiting 0 on an empty population is a failure.
	if indexValidated == 0 || indexedDecls == 0 {
		t.Fatalf("F2 exact accounting validated %d modules / %d declarations — zero population is not a pass", indexValidated, indexedDecls)
	}
	t.Logf("F2 exact accounting: %d modules, %d declarations, each index 0..N-1 exactly once", indexValidated, indexedDecls)
	if failures > 0 {
		t.Errorf("F2: %d of %d modules failed to parse — parser failure is module failure, never zero declarations", failures, len(files))
	}
	fwd, err := renderAccountingReport(append([]moduleReport(nil), mods...))
	if err != nil {
		t.Fatal(err)
	}
	rev := append([]moduleReport(nil), mods...)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	back, err := renderAccountingReport(rev)
	if err != nil {
		t.Fatal(err)
	}
	if string(fwd) != string(back) {
		t.Error("F2 determinism: reversed discovery order changed output bytes")
	}
	// The prereg says SHUFFLE, and a reversal is one specific permutation.
	// Three seeded shuffles, each of which must preserve output bytes.
	for seed := int64(1); seed <= 3; seed++ {
		shuf := append([]moduleReport(nil), mods...)
		r := rand.New(rand.NewSource(seed))
		r.Shuffle(len(shuf), func(i, j int) { shuf[i], shuf[j] = shuf[j], shuf[i] })
		got, err := renderAccountingReport(shuf)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(fwd) {
			t.Errorf("F2 determinism: shuffled discovery order (seed %d) changed output bytes", seed)
		}
	}
	out := filepath.Join(t.TempDir(), "f2-report.json")
	if p := os.Getenv("F2_REPORT_OUT"); p != "" {
		out = p
	}
	if err := os.WriteFile(out, fwd, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("F2 report written: %s (%d bytes)", out, len(fwd))
	plantedPositives(t, files, mods)

	var rep accountingReport
	if err := json.Unmarshal(fwd, &rep); err != nil {
		t.Fatal(err)
	}
	t.Logf("F2 totals: modules=%d ok=%d failures=%d decls=%d", len(rep.Modules), rep.TotalOK, rep.TotalFail, rep.TotalDecls)
}

// TestF2Teeth: truncate / remove header / duplicate index must each fail;
// these run against synthetic fixtures so they stay fast and hermetic.
// TestF2BaselineSDKVerdict plants the boundary the abstention introduced.
//
// checkBaseline used to answer "this host has a different SDK" and "discovery
// narrowed on this host" with the same RED, so the gate could not be green on a
// second machine and `go test ./...` could not exit 0 there. It now abstains for
// the first. The risk that creates is the opposite one: an abstention wide
// enough to swallow the regression the gate exists to catch.
//
// Both directions are asserted here against the live SDK, so a change to either
// branch fails immediately rather than at the next host.
func TestF2BaselineSDKVerdict(t *testing.T) {
	files := discoverModules(t)
	root := sdkRoot(t)

	// Null control: this host's own SDK must NOT abstain, or the gate above
	// would be skipped rather than performed everywhere.
	if err := checkBaseline(files, root); err != nil {
		if errors.Is(err, errF2ForeignSDK) {
			t.Fatalf("the recording host abstained from its own baseline: %v", err)
		}
		fixture.SkipOrFail(t, "baseline not evaluable here: %v", err)
		return
	}

	// A narrowed walk must still be RED on this SDK. Dropping one discovered
	// interface is exactly the regression the baseline was frozen to catch.
	if len(files) < 2 {
		t.Fatalf("discovery found %d interfaces: too few to narrow, instrument broken", len(files))
	}
	narrowed := files[1:]
	err := checkBaseline(narrowed, root)
	switch {
	case err == nil:
		t.Fatalf("dropping %q from discovery left the baseline gate green; abstaining for a foreign SDK "+
			"has swallowed the narrowing this gate exists to catch", files[0])
	case errors.Is(err, errF2ForeignSDK):
		t.Fatalf("a narrowed walk was reported as a foreign SDK: %v", err)
	}
	t.Logf("planted narrowed walk stayed RED: %v", err)

	// Restore the real twin map: checkBaseline sets package state, and the
	// narrowed call above recomputed it from a short population.
	if err := checkBaseline(files, root); err != nil {
		t.Fatalf("restoring baseline state failed: %v", err)
	}
}

func TestF2BaselineSelectorControls(t *testing.T) {
	raw, err := accountingBaselineFS.ReadFile("testdata/f2-discovery-baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	set, err := readF2BaselineSet(raw)
	if err != nil {
		t.Fatal(err)
	}
	recorded := set.Corpora[0]
	p := recorded.Provenance

	t.Run("exact measured identity selects", func(t *testing.T) {
		for _, want := range set.Corpora {
			p := want.Provenance
			got, err := selectF2Baseline(set, p.SDKVersion, p.SDKBuild)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Interfaces) != len(want.Interfaces) {
				t.Fatalf("SDK %s/%s selected %d interfaces, want %d", p.SDKVersion, p.SDKBuild, len(got.Interfaces), len(want.Interfaces))
			}
			t.Logf("selected exact SDK corpus %s/%s: %d interfaces", p.SDKVersion, p.SDKBuild, len(got.Interfaces))
		}
	})

	t.Run("retained SDK 27 corpus is present", func(t *testing.T) {
		got, err := selectF2Baseline(set, "27.0", "26A5368f")
		if err != nil {
			t.Fatalf("retained tm4sm corpus is absent: %v", err)
		}
		t.Logf("retained tm4sm SDK 27.0/26A5368f corpus: %d interfaces", len(got.Interfaces))
	})

	t.Run("same version different build has no default", func(t *testing.T) {
		const plantedBuild = "PLANTED-DIFFERENT-BUILD"
		_, err := selectF2Baseline(set, p.SDKVersion, plantedBuild)
		if !errors.Is(err, errF2ForeignSDK) {
			t.Fatalf("missing exact build error = %v, want %v", err, errF2ForeignSDK)
		}
		for _, want := range []string{p.SDKVersion + "/" + plantedBuild, p.SDKVersion + "/" + p.SDKBuild, "no default is permitted"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("missing-build diagnostic %q does not name %q", err, want)
			}
		}
		t.Logf("planted missing exact-build corpus RED: %v", err)
	})

	t.Run("selected content mismatch stays red", func(t *testing.T) {
		for _, corpus := range set.Corpora {
			p := corpus.Provenance
			root := t.TempDir()
			discovered := make([]string, len(corpus.Interfaces))
			for i, rel := range corpus.Interfaces {
				discovered[i] = filepath.Join(root, rel)
			}
			if err := checkBaselineData(discovered, root, raw, p.SDKVersion, p.SDKBuild); err != nil {
				t.Fatalf("SDK %s/%s planted null control red: %v", p.SDKVersion, p.SDKBuild, err)
			}
			missing := corpus.Interfaces[0]
			err := checkBaselineData(discovered[1:], root, raw, p.SDKVersion, p.SDKBuild)
			if err == nil || errors.Is(err, errF2ForeignSDK) || !strings.Contains(err.Error(), missing) {
				t.Fatalf("SDK %s/%s selected content mismatch = %v; want RED naming %q, never foreign-SDK abstention",
					p.SDKVersion, p.SDKBuild, err, missing)
			}
			t.Logf("SDK %s/%s planted selected-content mismatch RED: %v", p.SDKVersion, p.SDKBuild, err)
		}
	})

	t.Run("duplicate identity is invalid", func(t *testing.T) {
		mutated := set
		mutated.Corpora = append(mutated.Corpora, recorded)
		data, err := json.Marshal(mutated)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := readF2BaselineSet(data); err == nil || !strings.Contains(err.Error(), "duplicate corpus identity") {
			t.Fatalf("duplicate exact identity accepted: %v", err)
		} else {
			t.Logf("planted duplicate identity RED: %v", err)
		}
	})
}

func TestF2Teeth(t *testing.T) {
	const iface = `// swift-interface-format-version: 1.0
// swift-compiler-version: Apple Swift version 6.3.2 (swiftlang-6.3.2.1.2 clang-2100.0.123.2)
// swift-module-flags: -target arm64e-apple-macos26.0 -module-name F2Fixture
import Foundation

public struct F2Fixture {
	public var v: Swift.Int
	public func f() -> Swift.Int { v }
}
`
	dir := t.TempDir()
	good := filepath.Join(dir, "arm64e-apple-macos.swiftinterface")
	if err := os.WriteFile(good, []byte(iface), 0o644); err != nil {
		t.Fatal(err)
	}
	if m := accountOneModule(good); m.ParseError != "" || m.DeclCount == 0 {
		t.Fatalf("fixture control failed: %+v", m)
	}

	t.Run("TruncateInterface", func(t *testing.T) {
		trunc := filepath.Join(dir, "trunc.swiftinterface")
		if err := os.WriteFile(trunc, []byte(iface[:len(iface)/2]), 0o644); err != nil {
			t.Fatal(err)
		}
		if m := accountOneModule(trunc); m.ParseError == "" {
			t.Fatal("truncated interface parsed clean — parser failure was silent")
		}
	})

	t.Run("RemoveHeader", func(t *testing.T) {
		nohdr := filepath.Join(dir, "nohdr.swiftinterface")
		lines := strings.SplitAfter(iface, "\n")
		if err := os.WriteFile(nohdr, []byte(strings.Join(lines[1:], "")), 0o644); err != nil {
			t.Fatal(err)
		}
		if m := accountOneModule(nohdr); m.ParseError == "" {
			t.Fatal("header-less interface parsed clean — provenance unanchored")
		}
	})

	t.Run("DuplicateDeclarationIndex", func(t *testing.T) {
		// Exercises the REAL validator the accounting run uses, on the
		// REAL index sequence of the fixture above. The earlier version of
		// this subtest defined its own map-based checker beside its own
		// assertion and so could never fail.
		m := accountOneModule(good)
		if m.ParseError != "" || len(m.indices) == 0 {
			t.Fatalf("control: fixture did not yield an index sequence: %+v", m)
		}
		if err := validateIndexSeq(m.indices); err != nil {
			t.Fatalf("control red: clean index sequence rejected: %v", err)
		}
		dup := append([]int(nil), m.indices...)
		dup[len(dup)-1] = dup[0]
		if err := validateIndexSeq(dup); err == nil {
			t.Fatal("duplicate declaration index not rejected by exact-accounting validator")
		}
		gap := append([]int(nil), m.indices...)
		gap[0] = len(gap) // out of range, leaving index 0 missing
		if err := validateIndexSeq(gap); err == nil {
			t.Fatal("out-of-range declaration index not rejected by exact-accounting validator")
		}
	})
	t.Run("BaselineValidatorMapSemantics", func(t *testing.T) {
		// A discovery gate needs a tooth aimed at discovery: if one
		// interface moves OUT of the discovery root, the run must go RED
		// against its recorded baseline rather than quietly reporting a
		// smaller total.
		tree := t.TempDir()
		sub := filepath.Join(tree, "Modules")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		f1 := filepath.Join(sub, "a.swiftinterface")
		if err := os.WriteFile(f1, []byte(iface), 0o644); err != nil {
			t.Fatal(err)
		}
		baseline := map[string]bool{f1: true}
		discovered := []string{f1}
		check := func(disc []string) error {
			for want := range baseline {
				found := false
				for _, d := range disc {
					if d == want {
						found = true
					}
				}
				if !found {
					return fmt.Errorf("discovery incomplete: baseline interface %q absent from walk", want)
				}
			}
			return nil
		}
		if err := check(discovered); err != nil {
			t.Fatalf("control red: %v", err)
		}
		outside := filepath.Join(tree, "..", "moved-out.swiftinterface")
		if err := os.Rename(f1, outside); err != nil {
			t.Fatal(err)
		}
		discovered = nil // re-walk finds nothing under Modules now
		err := filepath.Walk(tree, func(p string, info os.FileInfo, err error) error {
			if err == nil && strings.HasSuffix(p, ".swiftinterface") {
				discovered = append(discovered, p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := check(discovered); err == nil {
			t.Fatal("moved interface went unnoticed — discovery silently narrowed")
		}
	})
	t.Run("RealWalkNarrowedMustGoRed", func(t *testing.T) {
		// The REAL committed baseline vs a REAL but NARROWER walk (the
		// Frameworks subtree): the genuine comparison path must return an
		// error, proving the gate sees the population boundary on real data.
		sdk := sdkRoot(t)
		var narrow []string
		root := filepath.Join(sdk, "System/Library/Frameworks")
		err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err == nil && strings.HasSuffix(p, ".swiftinterface") {
				narrow = append(narrow, p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if cerr := checkBaseline(narrow, sdk); cerr == nil {
			t.Fatal("narrowed real walk did NOT go red — discovery gate cannot see its own boundary")
		} else {
			t.Logf("narrowed walk correctly went red: %v", cerr)
		}
	})
	fmt.Fprintln(os.Stderr, "swiftgo F2 teeth green")
}

// plantedPositives runs INSIDE TestF2SDKWideAccounting so the gate cannot
// report PASS without, in the same run, (a) its enumerator finding a planted
// decoy and (b) its checkers firing RED on planted violations. Every plant is
// built from a REAL discovered interface and fed to the REAL functions the
// gate uses; none of them is a closure written next to its own assertion.
func plantedPositives(t *testing.T, files []string, mods []moduleReport) {
	t.Helper()
	// Pick a real, substantial, successfully-parsed interface.
	var src string
	var srcMod moduleReport
	for _, m := range mods {
		if m.ParseError == "" && m.DuplicateOf == "" && m.DeclCount > 100 {
			src, srcMod = m.Path, m
			break
		}
	}
	if src == "" {
		t.Fatal("planted-positive setup: no real parsed interface with >100 decls to plant from")
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("planted-positive source: %s (%d decls)", src, srcMod.DeclCount)

	// PLANT 1 (decoy) — the enumerator must FIND it. A copy of a real
	// interface placed under a fresh root: walkSDKRoot must return it, and
	// accountOneModule must parse it clean with the same declaration count and
	// the same index digest as the original.
	root := t.TempDir()
	deep := filepath.Join(root, "System", "Library", "Frameworks", "Decoy.framework", "Modules", "Decoy.swiftmodule")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	decoy := filepath.Join(deep, "arm64e-apple-macos.swiftinterface")
	if err := os.WriteFile(decoy, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	seen, err := walkSDKRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0] != decoy {
		t.Fatalf("PLANTED DECOY NOT FOUND: enumerator returned %v, want [%s]", seen, decoy)
	}
	dm := accountOneModule(decoy)
	if dm.ParseError != "" {
		t.Fatalf("PLANTED DECOY NOT PARSED: %s", dm.ParseError)
	}
	if dm.DeclCount != srcMod.DeclCount || dm.IndexDigest != srcMod.IndexDigest {
		t.Fatalf("PLANTED DECOY MISACCOUNTED: decls %d want %d, digest %s want %s",
			dm.DeclCount, srcMod.DeclCount, dm.IndexDigest, srcMod.IndexDigest)
	}
	t.Logf("planted decoy FOUND by the real enumerator and accounted identically (%d decls)", dm.DeclCount)

	// PLANT 2 (violation) — truncating a REAL interface must be reported as
	// MODULE FAILURE, never as a module with zero declarations. This is the
	// silent-zero bug the roadmap gate names.
	bad := filepath.Join(deep, "truncated.swiftinterface")
	if err := os.WriteFile(bad, raw[:len(raw)*2/3], 0o644); err != nil {
		t.Fatal(err)
	}
	bm := accountOneModule(bad)
	if bm.ParseError == "" {
		t.Fatal("PLANTED VIOLATION NOT CAUGHT: truncated real interface parsed clean")
	}
	if bm.DeclCount != 0 {
		t.Fatalf("PLANTED VIOLATION MISREPORTED: failed module carries DeclCount=%d", bm.DeclCount)
	}
	// ...and the renderer must count it as a failure, not as a silent zero.
	probe, err := renderAccountingReport([]moduleReport{bm})
	if err != nil {
		t.Fatal(err)
	}
	var pr accountingReport
	if err := json.Unmarshal(probe, &pr); err != nil {
		t.Fatal(err)
	}
	if pr.TotalFail != 1 || pr.TotalOK != 0 {
		t.Fatalf("PLANTED VIOLATION SWALLOWED BY RENDERER: ok=%d fail=%d, want 0/1", pr.TotalOK, pr.TotalFail)
	}
	t.Logf("planted truncation RED as MODULE FAILURE: %s", bm.ParseError)

	// PLANT 3 (violation) — a duplicated declaration index in a REAL
	// module's REAL index sequence must be rejected by the REAL validator,
	// and the unmodified sequence must validate clean (control).
	if err := validateIndexSeq(srcMod.indices); err != nil {
		t.Fatalf("control red: real index sequence rejected: %v", err)
	}
	dup := append([]int(nil), srcMod.indices...)
	dup[len(dup)-1] = dup[0]
	if err := validateIndexSeq(dup); err == nil {
		t.Fatal("PLANTED VIOLATION NOT CAUGHT: duplicated declaration index accepted by exact-accounting validator")
	} else {
		t.Logf("planted duplicate index RED: %v", err)
	}
	if indexDigest(dup) == srcMod.IndexDigest {
		t.Fatal("PLANTED VIOLATION INVISIBLE: duplicated index left the report digest unchanged")
	}
}
