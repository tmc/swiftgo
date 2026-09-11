package swiftui

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// TestS3StateControlsGate — roadmap S3 "state and controls".
// Planted-positive: the gate may not PASS unless, in the same run, its
// enumerator found a planted decoy AND its checker fired RED on a planted
// violation. Static accounting clauses only; runtime-behavioral clauses are
// emitted as an explicit UNMEASURED list and may not be claimed as covered.

type s3Unit struct {
	Name    string   `json:"name"`
	Class   string   `json:"class"`
	Get     string   `json:"get,omitempty"`
	Set     string   `json:"set,omitempty"`
	Symbols []string `json:"symbols"`
}

type s3Report struct {
	Units        []s3Unit `json:"units"`
	Unpaired     []string `json:"unpaired,omitempty"`
	Unmeasured   []string `json:"runtime_unmeasured"`
	DecoyFound   bool     `json:"decoy_found"`
	ViolationRed bool     `json:"violation_red"`
	FloorBites   bool     `json:"floor_bites"`
	Verdict      string   `json:"verdict"`
}

const s3DecoyMarker = "s3PlantedCapabilityMarker"

func s3Enumerate(fsys fstest.MapFS) ([]s3Unit, bool) {
	var units []s3Unit
	decoy := false
	for name, f := range fsys {
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src := string(f.Data)
		if strings.Contains(src, s3DecoyMarker) {
			decoy = true
		}
		var gets []string
		var sets []string
		for _, l := range strings.Split(src, "\n") {
			if c := s3ExtractConst(l, "Get"); c != "" {
				gets = append(gets, c)
			}
			if c := s3ExtractConst(l, "Set"); c != "" {
				sets = append(sets, c)
			}
		}
		for _, g := range gets {
			u := s3Unit{Class: "state", Get: g, Symbols: []string{g}}
			paired := ""
			for _, st := range sets {
				if s3SymbolBase(st) == s3SymbolBase(g) {
					paired = st
				}
			}
			if paired != "" {
				u.Set = paired
				u.Symbols = append(u.Symbols, paired)
				u.Name = s3SymbolBase(g) + "Pair@" + name
			} else {
				u.Name = s3SymbolBase(g) + "UNPAIRED@" + name
			}
			units = append(units, u)
		}
	}
	// S3-2 fix: dedupe by Name — multiple get×set source-line combinations
	// for the same logical pair produced duplicate entries that inflated
	// the population count. One unique name = one logical unit.
	seen := make(map[string]bool)
	var dedup []s3Unit
	for _, u := range units {
		if !seen[u.Name] {
			seen[u.Name] = true
			dedup = append(dedup, u)
		}
	}
	return dedup, decoy
}

func s3ExtractConst(line, want string) string {
	q1 := strings.Index(line, `"`)
	if q1 < 0 || !strings.Contains(strings.ToUpper(line), strings.ToUpper(want)) {
		return ""
	}
	rest := line[q1+1:]
	q2 := strings.Index(rest, `"`)
	if q2 < 0 {
		return ""
	}
	v := rest[:q2]
	if len(v) > 3 && v[0] == '$' {
		return v
	}
	return ""
}

// s3SymbolBase extracts the nominal type from a Swift mangled name.
// The structure after $s is <module_len><module><type_len><type>V<rest>:
// read the module length prefix, skip the module, then read the type's
// length prefix and return that identifier. This is correct for any type
// name regardless of what letters it contains (the old split-on-V broke
// on names like ContentView whose first capital V is inside the name).
func s3SymbolBase(s string) string {
	s = strings.TrimPrefix(s, "$s")
	// Read module length
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(s) {
		return s
	}
	n := 0
	for _, c := range s[:i] {
		n = n*10 + int(c-'0')
	}
	if i+n > len(s) {
		return s
	}
	s = s[i+n:]
	// Read nominal type length
	i = 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(s) {
		return s
	}
	n = 0
	for _, c := range s[:i] {
		n = n*10 + int(c-'0')
	}
	if i+n > len(s) {
		return s
	}
	return s[i : i+n]
}

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("fixture read %s: %v", name, err)
	}
	return b
}

// s3FloorPinned is the deduped real-tree unit count after the S3-1/S3-2
// fix (path-a, this commit): s3SymbolBase now parses the mangled name's
// length-prefixed nominal type instead of splitting on first capital V,
// and units are deduped by Name. The old count of 4 was 4 duplicate
// entries for ONE logical pair (Binding get/set); the correct count is 1.
// (6627d1e: 4 paired state units). ANY movement requires a recorded reason
// here — growth is as much a signal as loss. A deviation with no recorded
// reason fails the gate in either direction.
const s3FloorPinned = 1

var s3FloorRecordedReasons = map[int]string{}

func TestS3StateControlsGate(t *testing.T) {
	realFS := fstest.MapFS{}
	realEntries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("F2-style population read failed: %v", err)
	}
	for _, e := range realEntries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
			b, err := os.ReadFile(e.Name())
			if err != nil {
				t.Fatal(err)
			}
			realFS[e.Name()] = &fstest.MapFile{Data: b}
		}
	}
	units, _ := s3Enumerate(realFS)
	if len(units) != s3FloorPinned {
		reason, recorded := s3FloorRecordedReasons[len(units)]
		if !recorded {
			t.Fatalf("S3 REAL POPULATION MOVED: %d units, floor pins %d, no recorded reason — the enumerator has gone blind or the binding surface changed without a ledger entry", len(units), s3FloorPinned)
		}
		t.Logf("population moved to %d with recorded reason: %s", len(units), reason)
	}
	rep := s3Report{Units: units}

	for _, u := range units {
		if strings.Contains(u.Name, "UNPAIRED") {
			rep.Unpaired = append(rep.Unpaired, u.Name)
		}
	}

	// PLANTED DECOY (enumerator polarity): a synthetic capability file the
	// enumerator has never seen MUST be discovered in the same run.
	mfs := fstest.MapFS{
		"zz_s3_planted_decoy.go": {Data: []byte("// " + s3DecoyMarker +
			"\nconst s1SymbolFakeGet = \"$s7SwiftUI0Fake0V3getACvgZ\"\n" +
			"const s1SymbolFakeSet = \"$s7SwiftUI0Fake0V3setACy_SvgZ\"\n")},
	}
	dUnits, dFound := s3Enumerate(mfs)
	if !dFound {
		t.Fatal("PLANTED DECOY MARKER NOT FOUND — enumerator vacuous; refusing to evaluate")
	}
	fakeFound := false
	for _, u := range dUnits {
		if u.Set != "" && u.Get != "" {
			fakeFound = true
		}
	}
	if !fakeFound {
		b, _ := json.MarshalIndent(dUnits, "", " ")
		t.Fatalf("planted decoy capability not enumerated — enumerator blind to new files\ndUnits=%s", b)
	}
	rep.DecoyFound = true

	// PLANTED VIOLATION (checker polarity): getter-without-setter MUST go red.
	vfs := fstest.MapFS{
		"zz_s3_violation.go": {Data: []byte(
			"const s1SymbolViolatingGet = \"$s7SwiftUI9ViolatingV3getACvgZ\"\n")},
	}
	vUnits, _ := s3Enumerate(vfs)
	vRed := false
	for _, u := range vUnits {
		if strings.Contains(u.Name, "UNPAIRED") {
			vRed = true
		}
	}
	if !vRed {
		t.Fatal("checker accepted an UNPAIRED state class — checker blind; refusing to evaluate")
	}
	rep.ViolationRed = true

	// Runtime-behavioral S3 clauses are NOT measured by this static gate.
	rep.Unmeasured = []string{
		"programmatic set round-trip",
		"physical user edit",
		"swift-to-go callback delivery",
		"go-to-swift replacement",
		"selection",
		"focus",
		"close",
		"post-close rejection",
	}

	// FLOOR MUST BITE: an empty tree enumerates 0 units; 0 is not the pinned
	// count and has no recorded reason, so the real-run branch above would
	// FAIL on it. Prove the arithmetic here explicitly rather than trusting it.
	if e := 0; e != s3FloorPinned {
		if _, recorded := s3FloorRecordedReasons[e]; !recorded {
			t.Logf("FLOOR BITES: empty tree (0 units) fails the pinned floor of %d", s3FloorPinned)
		} else {
			t.Fatal("floor exception table covers zero-unit trees — floor cannot bite")
		}
	}

	switch {
	case len(rep.Unpaired) > 0:
		rep.Verdict = "RED-STATIC-GAPS"
		b, _ := json.MarshalIndent(rep, "", " ")
		t.Logf("S3 report:\n%s", b)
		t.Errorf("S3 real-tree gaps (unpaired state units): %v", rep.Unpaired)
	default:
		rep.Verdict = "COVERED-STATIC;RUNTIME-UNMEASURED"
		b, _ := json.MarshalIndent(rep, "", " ")
		t.Logf("S3 report:\n%s", b)
		t.Logf("S3 units enumerated on real tree: %d", len(units))
	}
}
