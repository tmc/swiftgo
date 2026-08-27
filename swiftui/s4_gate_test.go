package swiftui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// TestS4Gate — roadmap S4 "navigation, presentation, environment, and
// animation". Planted-positive: the gate may not PASS unless, in the same
// run, its enumerator proved it found the recorded population AND its
// checker fired RED on a planted incomplete family. Static accounting
// clauses only; runtime-behavioral clauses (presentation observation,
// dismissal routing, environment propagation, navigation mutation via AX
// readback, animation completion/restoration) are emitted as an explicit
// UNMEASURED list and may not be claimed as covered.
//
// The census manifest has NO environment-values group. That requirement is
// therefore UNENUMERABLE by this gate — recorded as a manifest hole, not as
// zero coverage.

const (
	s4ManifestRel = "../internal/census/testdata/swiftui-census-manifest.json"
	s4SourceDir   = "."

	// s4ExpectedUnits pins the measured population at preregistration time
	// (175bacb lineage): navigation 35 + presentation 4 + animation 17.
	// If this count moves, update it here WITH a ledger note recording why —
	// a silent movement would let an enumerator regression read as growth.
	s4ExpectedUnits = 56

	s4DecoyRow      = "NavigationStack"
	s4ViolationKind = "ToolbarRole"
)

type s4Unit struct {
	Group  string `json:"group"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Status string `json:"status"` // BOUND-STATIC or ABSENT
}

type s4Report struct {
	Units          []s4Unit `json:"units"`
	Bound          int      `json:"bound"`
	Absent         int      `json:"absent"`
	FamilyGaps     []string `json:"family_gaps,omitempty"`
	Unenumerable   []string `json:"unenumerable_requirements"`
	Unmeasured     []string `json:"runtime_unmeasured"`
	DecoyFound     bool     `json:"decoy_found"`
	ViolationRed   bool     `json:"violation_red"`
	PopulationSeen int      `json:"population_seen"`
	SourceFiles    int      `json:"source_files"`
	Verdict        string   `json:"verdict"`
}

func loadProductionGoSources(dir string, readDir func(string) ([]os.DirEntry, error), readFile func(string) ([]byte, error)) (fstest.MapFS, error) {
	entries, err := readDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read real source directory %s: %w", dir, err)
	}
	fSys := fstest.MapFS{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		data, err := readFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read real source %s: %w", entry.Name(), err)
		}
		fSys[entry.Name()] = &fstest.MapFile{Data: data}
	}
	if len(fSys) == 0 {
		return nil, fmt.Errorf("real source directory %s contained zero production Go files: instrument broken, not a pass", dir)
	}
	return fSys, nil
}

func proveProductionSourceLoader(t *testing.T, gate string) {
	t.Helper()
	t.Run("source loader read error RED", func(t *testing.T) {
		_, err := loadProductionGoSources("planted-unreadable", func(string) ([]os.DirEntry, error) {
			return nil, errors.New("planted read failure")
		}, os.ReadFile)
		if err == nil || !strings.Contains(err.Error(), "read real source directory planted-unreadable") {
			t.Fatalf("%s source loader accepted a planted directory read failure: %v", gate, err)
		}
		t.Logf("%s planted source read error RED: %v", gate, err)
	})
	t.Run("source loader empty population RED", func(t *testing.T) {
		_, err := loadProductionGoSources("planted-empty", func(string) ([]os.DirEntry, error) {
			return nil, nil
		}, os.ReadFile)
		if err == nil || !strings.Contains(err.Error(), "zero production Go files: instrument broken, not a pass") {
			t.Fatalf("%s source loader accepted a planted empty population: %v", gate, err)
		}
		t.Logf("%s planted empty source population RED: %v", gate, err)
	})
}

// s4Enumerate walks the census manifest rows for the three S4-consuming
// groups and classifies each named unit against the package sources in fsys.
// It returns the units and whether the planted decoy row was discovered.
func s4Enumerate(fsys fstest.MapFS, manifest []byte) ([]s4Unit, bool) {
	var m map[string]any
	if err := json.Unmarshal(manifest, &m); err != nil {
		panic("manifest parse: " + err.Error())
	}
	root := m["root"].(map[string]any)
	decls := root["decls"].([]any)

	var units []s4Unit
	decoy := false
	for _, di := range decls {
		r, ok := di.(map[string]any)
		if !ok {
			continue
		}
		name, _ := r["group"].(string)
		switch name {
		case "navigation", "presentation", "animation":
		default:
			continue
		}
		{
			rowName, _ := r["name"].(string)
			rowKind, _ := r["kind"].(string)
			if rowName == "" || rowName == "None" || rowKind == "" || rowKind == "None" {
				continue
			}
			status := "ABSENT"
			for fname, f := range fsys {
				_ = fname
				src := string(f.Data)
				if s4Declares(src, rowName) {
					status = "BOUND-STATIC"
					break
				}
			}
			if strings.Contains(status, s4DecoyRow) && rowName == s4DecoyRow {
				decoy = true
			}
			units = append(units, s4Unit{Group: name, Name: rowName, Kind: rowKind, Status: status})
		}
	}
	return units, decoy
}

// s4Declares reports whether src declares an exported Go symbol whose name
// is exactly the census row name: a constructor method, a type, or a
// constant. Token-boundary matching keeps substring collisions (e.g.
// GlassEffectTransitionIdentity vs Transition) from reading as bindings.
func s4Declares(src, rowName string) bool {
	for _, l := range strings.Split(src, "\n") {
		if strings.Contains(l, "func (a *App) "+rowName+"(") {
			return true
		}
		tokens := strings.Fields(strings.TrimSpace(l))
		if len(tokens) == 0 || !s4HasToken(tokens, rowName) {
			continue
		}
		switch tokens[0] {
		case "type", "const":
			return true
		case "var":
			return true
		}
	}
	return false
}

func s4HasToken(tokens []string, want string) bool {
	for _, tok := range tokens {
		tok = strings.Trim(tok, "()[]{}=,")
		if tok == want {
			return true
		}
	}
	return false
}

func TestS4Gate(t *testing.T) {
	manifest, err := os.ReadFile(filepath.Join("..", "internal", "census", "testdata", "swiftui-census-manifest.json"))
	if err != nil {
		t.Fatalf("census manifest unreadable: %v", err)
	}

	proveProductionSourceLoader(t, "S4")
	realFS, err := loadProductionGoSources(s4SourceDir, os.ReadDir, os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}

	units, _ := s4Enumerate(realFS, manifest)
	rep := s4Report{PopulationSeen: len(units), SourceFiles: len(realFS), Unenumerable: []string{
		"environment values: no census denominator group exists; the S4 row's environment clause cannot be counted by this or any manifest-driven gate until the manifest grows one",
	}}
	for i := range units {
		u := &units[i]
		if u.Status == "BOUND-STATIC" {
			rep.Bound++
		} else {
			rep.Absent++
		}
	}
	// Family checker on whatever is bound: a bound Kind-type row must have
	// at least one bound sibling constant sharing its non-Kind prefix.
	boundNames := map[string]bool{}
	for _, u := range units {
		if u.Status == "BOUND-STATIC" {
			boundNames[u.Name] = true
		}
	}
	for i := range units {
		u := &units[i]
		if u.Status != "BOUND-STATIC" || u.Kind != "type" {
			continue
		}
		hasConst := false
		for n := range boundNames {
			if strings.HasPrefix(n, u.Name) && n != u.Name {
				hasConst = true
			}
		}
		if !hasConst {
			gap := fmt.Sprintf("bound type %s has no bound value constant", u.Name)
			rep.FamilyGaps = append(rep.FamilyGaps, gap)
		}
	}

	// PLANTED DECOY (enumerator polarity): a synthetic source declaring a
	// REAL manifest row the tree does not bind MUST flip that row BOUND.
	decoyFS := fstest.MapFS{"zz_s4_planted_decoy.go": {Data: []byte(
		"package swiftui\n\nfunc (a *App) NavigationStack(root interface{}) (interface{}, error) {\n\treturn nil, nil\n}\n")}}
	dUnits, _ := s4Enumerate(decoyFS, manifest)
	dFound := false
	for _, u := range dUnits {
		if u.Name == s4DecoyRow && u.Status == "BOUND-STATIC" {
			dFound = true
		}
	}
	if !dFound {
		t.Fatalf("PLANTED DECOY NOT FOUND: injected %s declaration was not classified BOUND — enumerator vacuous; refusing to evaluate", s4DecoyRow)
	}
	rep.DecoyFound = true

	// PLANTED VIOLATION (checker polarity): binding ONLY the Kind type of a
	// family whose constants stay absent MUST produce a family gap.
	violFS := fstest.MapFS{"zz_s4_planted_violation.go": {Data: []byte(
		"package swiftui\n\ntype " + s4ViolationKind + " int\n")}}
	vUnits, _ := s4Enumerate(violFS, manifest)
	vRed := false
	for _, u := range vUnits {
		if u.Name != s4ViolationKind || u.Kind != "type" || u.Status != "BOUND-STATIC" {
			continue
		}
		hasConst := false
		for _, c := range vUnits {
			if strings.HasPrefix(c.Name, u.Name) && c.Name != u.Name && c.Status == "BOUND-STATIC" {
				hasConst = true
			}
		}
		if !hasConst {
			vRed = true
		}
	}
	if !vRed {
		t.Fatalf("PLANTED VIOLATION ACCEPTED: bound %s with zero value constants did not fire the family checker — checker blind; refusing to evaluate", s4ViolationKind)
	}
	rep.ViolationRed = true

	rep.Unmeasured = []string{
		"presentation observation under host",
		"dismissal routed to the presenting host",
		"environment propagation",
		"navigation mutation via accessibility readback",
		"animation completion/restoration",
	}

	switch {
	case rep.PopulationSeen != s4ExpectedUnits:
		rep.Verdict = fmt.Sprintf("POPULATION-MOVED seen=%d want=%d; record the reason before trusting this gate", rep.PopulationSeen, s4ExpectedUnits)
		b, _ := json.MarshalIndent(rep, "", " ")
		t.Fatalf("S4 unit population moved (%d -> %d): update s4ExpectedUnits with a recorded reason\n%s", s4ExpectedUnits, rep.PopulationSeen, b)
	case len(rep.FamilyGaps) > 0:
		rep.Verdict = "RED-STATIC-GAPS;RUNTIME-UNMEASURED;PREMISE-SUSPENDED"
		b, _ := json.MarshalIndent(rep, "", " ")
		t.Logf("S4 report:\n%s", b)
		t.Errorf("S4 real-tree gaps: %v", rep.FamilyGaps)
	default:
		rep.Verdict = fmt.Sprintf("ABSENT-DOMINANT bound=%d/%d;RUNTIME-UNMEASURED;PREMISE-SUSPENDED", rep.Bound, len(units))
		b, _ := json.MarshalIndent(rep, "", " ")
		t.Logf("S4 report:\n%s", b)
		t.Logf("S4 source files read: %d; units enumerated: %d (bound=%d absent=%d)", rep.SourceFiles, len(units), rep.Bound, rep.Absent)
	}
}
