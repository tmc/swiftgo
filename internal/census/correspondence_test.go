package census

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

type correspondenceInput struct {
	Module        string `json:"module"`
	InterfacePath string `json:"interface_path"`
	SHA256        string `json:"sha256"`
}

type correspondenceProvenance struct {
	ReproducedOnHost string `json:"reproduced_on_host"`
	// SDKRoot records where the SDK was mounted during reproduction. It is
	// provenance, not identity: the same SDK version and build can be mounted
	// under a different Xcode path without changing its corpus.
	SDKRoot     string                `json:"sdk_root"`
	SDKVersion  string                `json:"sdk_version"`
	SDKBuild    string                `json:"sdk_build"`
	HashCommand string                `json:"hash_command"`
	Inputs      []correspondenceInput `json:"inputs"`
}

type correspondenceEntry struct {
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

type correspondenceArtifact struct {
	SchemaVersion int                      `json:"schemaVersion"`
	Provenance    correspondenceProvenance `json:"provenance"`
	States        map[string]int           `json:"states_by_count"`
	ByDeclaredMod map[string]int           `json:"mapped_by_declared_module"`
	Rows          []correspondenceEntry    `json:"rows"`
}

func validateCorrespondenceArtifact(want, got correspondenceArtifact) (int, error) {
	p := want.Provenance
	if p.ReproducedOnHost == "" || p.SDKRoot == "" || p.SDKVersion == "" || p.SDKBuild == "" || p.HashCommand == "" {
		return 0, fmt.Errorf("correspondence provenance is incomplete: host, SDK root/version/build, and hash command are required")
	}
	if len(p.Inputs) != 2 {
		return 0, fmt.Errorf("correspondence provenance names %d interface inputs, want 2", len(p.Inputs))
	}
	for _, in := range p.Inputs {
		if in.Module == "" || in.InterfacePath == "" || in.SHA256 == "" {
			return 0, fmt.Errorf("correspondence provenance has an incomplete interface input: %+v", in)
		}
	}
	if len(want.Rows) == 0 {
		return 0, fmt.Errorf("correspondence has no rows: instrument broken, not a pass")
	}
	if !reflect.DeepEqual(want, got) {
		return 0, fmt.Errorf("correspondence output differs with the recorded SDK inputs; this is code or manifest drift")
	}
	return len(got.Rows), nil
}

// sdkVerdict is what a host is entitled to say about the frozen corpus.
type sdkVerdict int

const (
	// sdkEvaluable: same SDK identity, same interface bytes. Check the corpus.
	sdkEvaluable sdkVerdict = iota
	// sdkForeign: a different SDK entirely. The recorded hashes cannot match
	// and never will, so this host has no opinion about the corpus.
	sdkForeign
	// sdkDrifted: the recording host's own SDK, with different interface
	// bytes. This is the finding the corpus exists to catch.
	sdkDrifted
)

// correspondenceSDKVerdict separates "a different SDK" from "a changed SDK".
//
// These were one branch, and both failed. Because the corpus is frozen against
// one host's SDK, that made this test a guaranteed RED on every other machine
// and `go test ./...` unable to exit 0 there -- which is command 5 of the
// runtime-matrix runner gate. The K=2 release gate asks for two hosts with
// distinct identities and then asked one of them to reproduce the other's SDK
// hashes. Split so a foreign host abstains and only the recording host's own
// drift is fatal.
func correspondenceSDKVerdict(want, live correspondenceProvenance) sdkVerdict {
	if want.SDKVersion != live.SDKVersion || want.SDKBuild != live.SDKBuild {
		return sdkForeign
	}
	if !reflect.DeepEqual(want.Inputs, live.Inputs) {
		return sdkDrifted
	}
	return sdkEvaluable
}

func correspondenceSDKValue(sdk, arg string) (string, error) {
	cmd := exec.Command("xcrun", "--sdk", "macosx", arg)
	cmd.Env = append(os.Environ(), "SDKROOT="+sdk)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func correspondenceSHA256(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(b)), nil
}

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
	sdk, err := filepath.EvalSymlinks(sdk)
	if err != nil {
		t.Fatalf("resolve SDK path %s: %v", sdk, err)
	}
	fw := filepath.Join(sdk, "System", "Library", "Frameworks")

	type modRef struct {
		name     string
		iface    string
		parsed   *swiftinterface.File
		members  map[string][]swiftinterface.Decl // parent|name|kind -> decls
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
		m.iface = hits[0]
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

	wantRaw, err := os.ReadFile(filepath.Join("testdata", "swiftui-framework-correspondence.json"))
	if err != nil {
		t.Fatalf("read correspondence: %v", err)
	}
	var want correspondenceArtifact
	if err := json.Unmarshal(wantRaw, &want); err != nil {
		t.Fatalf("parse correspondence: %v", err)
	}

	sdkVersion, err := correspondenceSDKValue(sdk, "--show-sdk-version")
	if err != nil {
		t.Fatalf("resolve SDK version: %v", err)
	}
	sdkBuild, err := correspondenceSDKValue(sdk, "--show-sdk-build-version")
	if err != nil {
		t.Fatalf("resolve SDK build: %v", err)
	}
	live := correspondenceProvenance{SDKRoot: sdk, SDKVersion: sdkVersion, SDKBuild: sdkBuild}
	for _, m := range mods {
		hash, err := correspondenceSHA256(m.iface)
		if err != nil {
			t.Fatalf("hash %s: %v", m.iface, err)
		}
		live.Inputs = append(live.Inputs, correspondenceInput{
			Module: m.name, InterfacePath: strings.TrimPrefix(m.iface, sdk+string(filepath.Separator)), SHA256: hash,
		})
	}
	// A different SDK and a changed SDK are not the same finding, and this
	// check used to fail identically for both.
	//
	// The corpus is frozen against one SDK (26.5/25F70 on m4max). On a host
	// with a different SDK the recorded hashes cannot match and never will, so
	// this test was a guaranteed RED on any second machine. That is not a
	// statement about this repository's code, and the message even said so
	// while failing anyway. It made `go test ./...` unable to exit 0 on the
	// second host -- which is command 5 of the runtime-matrix runner gate, so
	// the K=2 release gate required two distinct hosts and then required one of
	// them to pass a test pinned to the other's SDK. Measured on tm4sm at
	// SDK 27.0/26A5368f, 2026-08-27.
	//
	// So: a host whose SDK identity differs from the recording host cannot
	// evaluate this corpus, and says so. A host whose SDK identity MATCHES and
	// whose interface hashes do not is real drift and stays fatal -- that is
	// the case this check exists for, and it is untouched.
	switch correspondenceSDKVerdict(want.Provenance, live) {
	case sdkForeign:
		fixture.Foreign(t, "correspondence corpus is frozen against SDK %s (%s) at %s; this host has SDK %s (%s) at %s. "+
			"The corpus cannot be evaluated here: re-derive it on this host to record a second SDK, or run this test on the recording host",
			want.Provenance.SDKVersion, want.Provenance.SDKBuild, want.Provenance.SDKRoot,
			live.SDKVersion, live.SDKBuild, live.SDKRoot)
		return
	case sdkDrifted:
		t.Fatalf("correspondence interface hashes differ on the SAME SDK (%s/%s); this is real drift:\nrecorded: %+v\nlive:     %+v",
			live.SDKVersion, live.SDKBuild, want.Provenance.Inputs, live.Inputs)
	}

	out := correspondenceArtifact{
		SchemaVersion: want.SchemaVersion,
		Provenance:    want.Provenance,
		States:        map[string]int{},
		ByDeclaredMod: map[string]int{},
	}

	for _, row := range manifest.Root.Decls {
		e := correspondenceEntry{Name: row.Name, Kind: row.Kind, File: row.File, State: "UNMAPPED"}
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
	var got correspondenceArtifact
	if err := json.Unmarshal(blob, &got); err != nil {
		t.Fatalf("parse generated correspondence: %v", err)
	}

	// Prove the checker in both directions in this run. The decoy proves the
	// row enumerator is live; missing provenance and a changed row must each go
	// RED; the tracked artifact is the null control.
	decoyWant, decoyGot := want, want
	decoyWant.Rows = append(append([]correspondenceEntry(nil), want.Rows...), correspondenceEntry{Name: "PlantedCorrespondenceDecoy", State: "UNMAPPED"})
	decoyGot.Rows = append(append([]correspondenceEntry(nil), want.Rows...), correspondenceEntry{Name: "PlantedCorrespondenceDecoy", State: "UNMAPPED"})
	checked, err := validateCorrespondenceArtifact(decoyWant, decoyGot)
	if err != nil || checked != len(want.Rows)+1 {
		t.Fatalf("planted enumerator decoy was not checked: rows=%d err=%v", checked, err)
	}
	t.Logf("PLANTED ENUMERATOR: checked decoy row among %d rows", checked)

	// The three SDK verdicts, planted in this run. The live pair reaching
	// sdkEvaluable is the null control: if the split were wrong in the
	// abstaining direction, this host would abstain from its own corpus and
	// the whole check above would be skipped rather than performed.
	if v := correspondenceSDKVerdict(want.Provenance, live); v != sdkEvaluable {
		t.Fatalf("null control: the recording host's own SDK gave verdict %d, want sdkEvaluable", v)
	}
	foreign := live
	foreign.SDKBuild += "-PLANTED-OTHER-HOST"
	if v := correspondenceSDKVerdict(want.Provenance, foreign); v != sdkForeign {
		t.Fatalf("PLANTED: a different SDK build gave verdict %d, want sdkForeign; a second host would go RED "+
			"on a corpus frozen against this one, and `go test ./...` could not exit 0 there", v)
	}
	moved := live
	moved.SDKRoot += "-PLANTED-MOVED-XCODE"
	if v := correspondenceSDKVerdict(want.Provenance, moved); v != sdkEvaluable {
		t.Fatalf("same SDK version+build at a different root gave verdict %d, want sdkEvaluable", v)
	}
	drifted := live
	drifted.Inputs = append([]correspondenceInput(nil), live.Inputs...)
	drifted.Inputs[0].SHA256 = strings.Repeat("0", 64)
	if v := correspondenceSDKVerdict(want.Provenance, drifted); v != sdkDrifted {
		t.Fatalf("PLANTED: changed interface bytes on the SAME SDK gave verdict %d, want sdkDrifted; "+
			"abstaining for a foreign SDK must not have swallowed the drift this corpus exists to catch", v)
	}
	t.Logf("PLANTED SDK VERDICTS: live=evaluable, moved-root=evaluable, other-build=foreign(abstain), same-build-changed-bytes=drifted(fatal)")

	missing := want
	missing.Provenance.SDKBuild = ""
	if _, err := validateCorrespondenceArtifact(missing, missing); err == nil {
		t.Fatal("PLANTED RED missing provenance passed")
	} else {
		t.Logf("PLANTED RED provenance: %v", err)
	}

	violated := got
	violated.Rows = append([]correspondenceEntry(nil), got.Rows...)
	violated.Rows[0].State = "PLANTED-VIOLATION"
	if _, err := validateCorrespondenceArtifact(want, violated); err == nil {
		t.Fatal("PLANTED RED changed row passed")
	} else {
		t.Logf("PLANTED RED violation: %v", err)
	}

	checked, err = validateCorrespondenceArtifact(want, got)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("NULL GREEN: checked %d tracked rows", checked)
	t.Logf("correspondence stable: states=%v mapped_by_declared_module=%v", out.States, out.ByDeclaredMod)
}

func runCmd(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return strings.TrimSpace(string(out)), err
}
