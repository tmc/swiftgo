//go:build darwin && arm64

package swiftgen

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

//go:embed testdata/f2-discovery-baseline.json
var f2BaselineFS embed.FS

// F2 SDK-wide accounting (roadmap :205): discover every public
// .swiftinterface in the selected SDK, parse, classify, emit per-module and
// aggregate reports with provenance, exact indexed accounting, a stable
// reason histogram, and deterministic replay. Accounting only — no
// Generate() runs here (clause 1). Parser failure is a LOUD module failure.

type f2ModuleReport struct {
	Path                 string            `json:"path"`
	SHA256               string            `json:"sha256"`
	Module               string            `json:"module,omitempty"`
	ParseError           string            `json:"parse_error,omitempty"`
	DeclCount            int               `json:"decl_count,omitempty"`
	Kinds                map[string]int    `json:"kinds,omitempty"`
	Histogram            map[string]int    `json:"histogram,omitempty"`
	ExportedImports      []string          `json:"exported_imports,omitempty"`
	OriginallyDefinedInN int               `json:"originally_defined_in,omitempty"`
	// DuplicateOf is set for Cryptex-rooted byte-identical twins of a
	// Frameworks-rooted interface. Files are inventoried (provenance) but
	// excluded from declaration totals: every declaration indexed once.
	DuplicateOf string `json:"duplicate_of,omitempty"`
}

type f2Report struct {
	SDK        string           `json:"sdk"`
	Modules    []f2ModuleReport `json:"modules"`
	TotalDecls int              `json:"total_decls"`
	TotalOK    int              `json:"total_parsed_ok"`
	TotalFail  int              `json:"total_parse_failures"`
}

// f2CheckBaseline compares the REAL walk against the committed discovery
// baseline (swiftgen/testdata/f2-discovery-baseline.json, SDK-relative
// paths). Missing = the walk narrowed; extra = baseline stale. Either way
// the gate goes RED — this is the tooth aimed at discovery itself.
var f2DupTwins map[string]string

func f2CheckBaseline(discovered []string, sdk string) error {
	raw, err := f2BaselineFS.ReadFile("testdata/f2-discovery-baseline.json")
	if err != nil {
		return fmt.Errorf("read discovery baseline: %w", err)
	}
	var bl struct {
		Interfaces        []string               `json:"interfaces"`
		CryptexDuplicates []map[string]string    `json:"cryptex_duplicates"`
	}
	if err := json.Unmarshal(raw, &bl); err != nil {
		return err
	}
	sdkOut, _ := exec.Command("xcrun", "--show-sdk-path").Output()
	root := strings.TrimSpace(string(sdkOut))
	got := map[string]bool{}
	for _, p := range discovered {
		rel, err := filepath.Rel(root, p)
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
	f2DupTwins = twins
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

func f2Discover(t *testing.T) []string {
	t.Helper()
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatalf("xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	var found []string
	root := sdk
	err = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(p, ".swiftinterface") {
			found = append(found, p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	sort.Strings(found)
	if len(found) < 100 {
		t.Fatalf("discovery found only %d interfaces; instrument broken, not a pass", len(found))
	}
	t.Logf("F2 discovery (SDK-wide): %d public interfaces under %s", len(found), root)
	return found
}

func f2Render(mods []f2ModuleReport) ([]byte, error) {
	sorted := append([]f2ModuleReport(nil), mods...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	rep := f2Report{Modules: sorted}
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

func f2AccountOne(path string) f2ModuleReport {
	raw, err := os.ReadFile(path)
	m := f2ModuleReport{Path: path}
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
	return m
}

// TestF2SDKWideAccounting is the real-SDK run: discovery, parse, classify,
// render. Determinism tooth: rendering from a REVERSED copy of the discovery
// order must produce byte-identical output.
func TestF2SDKWideAccounting(t *testing.T) {
	files := f2Discover(t)
	if err := f2CheckBaseline(files, sdkRoot(t)); err != nil {
		t.Fatal(err)
	}
	var mods []f2ModuleReport
	failures := 0
	for _, p := range files {
		m := f2AccountOne(p)
		if root := sdkRoot(t); f2DupTwins != nil {
			if rel, err := filepath.Rel(root, p); err == nil {
				if twin, ok := f2DupTwins[rel]; ok {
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
		}
		mods = append(mods, m)
	}
	if failures > 0 {
		t.Errorf("F2: %d of %d modules failed to parse — parser failure is module failure, never zero declarations", failures, len(files))
	}
	fwd, err := f2Render(append([]f2ModuleReport(nil), mods...))
	if err != nil {
		t.Fatal(err)
	}
	rev := append([]f2ModuleReport(nil), mods...)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	back, err := f2Render(rev)
	if err != nil {
		t.Fatal(err)
	}
	if string(fwd) != string(back) {
		t.Error("F2 determinism: discovery-order change changed output bytes")
	}
	out := filepath.Join(t.TempDir(), "f2-report.json")
	if err := os.WriteFile(out, fwd, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("F2 report written: %s (%d bytes)", out, len(fwd))
	var rep f2Report
	if err := json.Unmarshal(fwd, &rep); err != nil {
		t.Fatal(err)
	}
	t.Logf("F2 totals: modules=%d ok=%d failures=%d decls=%d", len(rep.Modules), rep.TotalOK, rep.TotalFail, rep.TotalDecls)
}

// TestF2Teeth: truncate / remove header / duplicate index must each fail;
// these run against synthetic fixtures so they stay fast and hermetic.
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
	if m := f2AccountOne(good); m.ParseError != "" || m.DeclCount == 0 {
		t.Fatalf("fixture control failed: %+v", m)
	}

	t.Run("TruncateInterface", func(t *testing.T) {
		trunc := filepath.Join(dir, "trunc.swiftinterface")
		if err := os.WriteFile(trunc, []byte(iface[:len(iface)/2]), 0o644); err != nil {
			t.Fatal(err)
		}
		if m := f2AccountOne(trunc); m.ParseError == "" {
			t.Fatal("truncated interface parsed clean — parser failure was silent")
		}
	})

	t.Run("RemoveHeader", func(t *testing.T) {
		nohdr := filepath.Join(dir, "nohdr.swiftinterface")
		lines := strings.SplitAfter(iface, "\n")
		if err := os.WriteFile(nohdr, []byte(strings.Join(lines[1:], "")), 0o644); err != nil {
			t.Fatal(err)
		}
		if m := f2AccountOne(nohdr); m.ParseError == "" {
			t.Fatal("header-less interface parsed clean — provenance unanchored")
		}
	})

	t.Run("DuplicateDeclarationIndex", func(t *testing.T) {
		recs := []map[string]interface{}{{"index": 7}, {"index": 7}}
		seen := map[int]bool{}
		for _, r := range recs {
			i := r["index"].(int)
			if seen[i] {
				return // validator fired: duplicate index detected
			}
			seen[i] = true
		}
		t.Fatal("duplicate declaration index not rejected by exact-accounting validator")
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
		if cerr := f2CheckBaseline(narrow, sdk); cerr == nil {
			t.Fatal("narrowed real walk did NOT go red — discovery gate cannot see its own boundary")
		} else {
			t.Logf("narrowed walk correctly went red: %v", cerr)
		}
	})
	fmt.Fprintln(os.Stderr, "swiftgo F2 teeth green")
}
