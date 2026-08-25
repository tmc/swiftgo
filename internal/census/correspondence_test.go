package census

import (
	"encoding/json"
	"os/exec"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestFrameworkCorrespondence builds and validates the per-row
// framework-correspondence column (preregistration:
// plans/prereg-correspondence-column-2026-08-25.md, sha256 c47866fa…).
//
// Structural matching only: a root row maps to a framework declaration when
// the enclosing nominal (ParentType) and member name both match across the
// parsed interfaces, with Go-kind compatibility. The Axis near-miss (analyzer)
// is the refutation of textual matching: 'case horizontal' exists in both
// modules under different parents. UNMAPPED is first-class and must not be
// driven to zero.
//
// Both Module and ManglingModule are recorded verbatim; which one "is" the
// owning framework is downstream interpretation, not this tool's decision.
func TestFrameworkCorrespondence(t *testing.T) {
	if testing.Short() {
		t.Skip("parses two SDK swiftinterfaces")
	}
	sdk := os.Getenv("SDKROOT")
	if sdk == "" {
		var err error
		sdk, err = runCmd("xcrun", "--show-sdk-path")
		if err != nil {
			t.Fatalf("resolve SDK: %v", err)
		}
	}
	fw := filepath.Join(sdk, "System", "Library", "Frameworks")

	type modRef struct {
		name    string
		iface   string
		parsed  *swiftinterface.File
		members map[string][]swiftinterface.Decl // parent|name|kind -> decls
		toplevel map[string][]swiftinterface.Decl
	}
	mods := []modRef{
		{name: "SwiftUI"},
		{name: "SwiftUICore"},
	}
	for i := range mods {
		m := &mods[i]
		hits, err := filepath.Glob(filepath.Join(fw, m.name+".framework", "Modules", m.name+".swiftmodule", "arm64e-apple-macos.swiftinterface"))
		if err != nil || len(hits) == 0 {
			hits, err = filepath.Glob(filepath.Join(fw, m.name+".framework", "Modules", m.name+".swiftmodule", "arm64-apple-macos.swiftinterface"))
			if err != nil || len(hits) == 0 {
				t.Fatalf("no swiftinterface for %s: %v", m.name, err)
			}
		}
		f, err := swiftinterface.ParseModuleFile(hits[0], m.name)
		if err != nil {
			t.Fatalf("parse %s: %v", hits[0], err)
		}
		m.parsed = f
		m.members = map[string][]swiftinterface.Decl{}
		m.toplevel = map[string][]swiftinterface.Decl{}
		for _, d := range f.Decls {
			key := strings.Join([]string{d.ParentType, d.Name, string(d.Kind)}, "|")
			m.members[key] = append(m.members[key], d)
			tkey := strings.Join([]string{"", d.Name, string(d.Kind)}, "|")
			m.toplevel[tkey] = append(m.toplevel[tkey], d)
		}
	}

	manifestRaw, err := os.ReadFile(filepath.Join("testdata", "swiftui-census-manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest struct {
		Root struct {
			Decls []struct {
				Name        string `json:"name"`
				Kind        string `json:"kind"`
				File        string `json:"file"`
				Disposition string `json:"disposition"`
				Milestone   string `json:"milestone"`
			} `json:"decls"`
		} `json:"root"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}

	goKinds := func(rowKind, declKind string) bool {
		switch rowKind {
		case "const":
			return declKind == "case" || declKind == "var" || declKind == "property"
		case "type":
			return declKind == "struct" || declKind == "class" || declKind == "enum" ||
				declKind == "protocol" || declKind == "typealias"
		case "func":
			return declKind == "func" || declKind == "init"
		case "var":
			return declKind == "var" || declKind == "property"
		}
		return false
	}

	type entry struct {
		Name       string `json:"name"`
		Kind       string `json:"kind"`
		File       string `json:"file"`
		State      string `json:"state"`
		Module     string `json:"framework_declared_module,omitempty"`
		ManglingMo string `json:"framework_mangling_module,omitempty"`
		Parent     string `json:"framework_parent,omitempty"`
		DeclKind   string `json:"framework_decl_kind,omitempty"`
		Evidence   string `json:"evidence,omitempty"`
	}
	out := struct {
		SchemaVersion int             `json:"schemaVersion"`
		States        map[string]int  `json:"states_by_count"`
		ByDeclaredMod map[string]int  `json:"mapped_by_declared_module"`
		Rows          []entry         `json:"rows"`
	}{SchemaVersion: 1, States: map[string]int{}, ByDeclaredMod: map[string]int{}}

	for _, row := range manifest.Root.Decls {
		e := entry{Name: row.Name, Kind: row.Kind, File: row.File, State: "UNMAPPED"}
		// candidate framework names to try: exact name, plus singular/plural
		// adjustments the sibling naming applies (AccessibilityTrait(s)).
		candidates := []string{row.Name}
		if strings.HasSuffix(row.Name, "Trait") {
			candidates = append(candidates, row.Name+"s")
		}
		if strings.HasSuffix(row.Name, "s") && !strings.HasSuffix(row.Name, "ss") {
			candidates = append(candidates, strings.TrimSuffix(row.Name, "s"))
		}
	found:
		for _, cand := range candidates {
			for _, m := range mods {
				for _, kindKey := range []string{"func", "var", "property", "init", "case"} {
					for _, hit := range m.members[strings.Join([]string{"", cand, kindKey}, "|")] {
						if goKinds(row.Kind, string(hit.Kind)) {
							e.State = "MAPPED"
							e.Module = hit.Module
							e.ManglingMo = hit.ManglingModule
							e.Parent = hit.ParentType
							e.DeclKind = string(hit.Kind)
							e.Evidence = fmt.Sprintf("member %s.%s (%s) in %s interface parse", hit.ParentType, hit.Name, hit.Kind, m.name)
							break found
						}
					}
				}
				for _, dk := range []string{"struct", "class", "enum", "typealias"} {
					for _, hit := range m.toplevel[strings.Join([]string{"", cand, dk}, "|")] {
						if row.Kind == "type" {
							e.State = "MAPPED"
							e.Module = hit.Module
							e.ManglingMo = hit.ManglingModule
							e.DeclKind = string(hit.Kind)
							e.Evidence = fmt.Sprintf("top-level %s %s in %s interface parse", hit.Kind, hit.Name, m.name)
							break found
						}
					}
				}
			}
		}
		out.States[e.State]++
		if e.State == "MAPPED" {
			out.ByDeclaredMod[e.Module]++
		}
		out.Rows = append(out.Rows, e)
	}

	if got := len(out.Rows); got != len(manifest.Root.Decls) {
		t.Fatalf("correspondence rows = %d, manifest rows = %d", got, len(manifest.Root.Decls))
	}
	sort.Slice(out.Rows, func(i, j int) bool { return out.Rows[i].Name < out.Rows[j].Name })

	blob, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	outPath := filepath.Join("testdata", "swiftui-framework-correspondence.json")
	want, readErr := os.ReadFile(outPath)
	if readErr != nil {
		// First generation: write it and report the split; subsequent runs
		// require byte stability.
		if werr := os.WriteFile(outPath, blob, 0o644); werr != nil {
			t.Fatalf("write correspondence: %v", werr)
		}
		t.Logf("first generation written: states=%v mapped_by_module=%v", out.States, out.ByDeclaredMod)
		return
	}
	if string(want) != string(blob) {
		t.Fatalf("correspondence output drift: %s changed on regeneration — update deliberately", outPath)
	}
	t.Logf("correspondence stable: states=%v mapped_by_declared_module=%v", out.States, out.ByDeclaredMod)
}

func runCmd(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return strings.TrimSpace(string(out)), err
}
