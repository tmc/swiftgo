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
	return units, decoy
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

func s3SymbolBase(s string) string {
	s = strings.TrimPrefix(s, "$")
	s = strings.SplitN(s, "V", 2)[0]
	return s
}

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("fixture read %s: %v", name, err)
	}
	return b
}

func TestS3StateControlsGate(t *testing.T) {
	realFS := fstest.MapFS{}
	realEntries, _ := os.ReadDir(".")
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
		if strings.Contains(u.Name, "Fake") && u.Set != "" && u.Get != "" {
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
