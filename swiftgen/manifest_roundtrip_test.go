package swiftgen

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCommittedManifestsRecordEveryInput is the deferred half of the schema 2
// change, left in the tree as a gate rather than as a comment.
//
// Schema 2 records every generator input. The two committed manifests were
// written at schema 1 and record none of the new fields, so this gate is RED
// the moment schema 2 lands, and it names each package and what it is missing.
// That red is the intended state: the mechanism landed first, on its own, and
// the recording follows as a separate change whose effect can be seen against
// this gate. A green arriving in the same commit as the mechanism that produces
// it would be evidence for neither.
//
// It is deliberately not a skip. A skip here would let the recording step be
// forgotten, and a both-rows requirement that nobody can see becomes a one-row
// requirement by default.
func TestCommittedManifestsRecordEveryInput(t *testing.T) {
	manifests := committedManifests(t, "..")
	t.Logf("committed manifests: %d", len(manifests))
	if len(manifests) == 0 {
		t.Fatal("VACUOUS: no committed manifest was found, so this gate checked nothing")
	}
	for _, path := range manifests {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		schema, absent, err := manifestInputGaps(data)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if schema == manifestSchema {
			continue
		}
		t.Errorf("%s is schema %d; schema %d records every generator input. "+
			"It does not name %s, and at schema %d an absent field is a gap rather than an "+
			"empty value, so nobody can tell from this document which of those it used. "+
			"Regenerate it, passing the inputs it was generated with; do not edit the "+
			"schema number, which would assert all four are empty.",
			path, schema, manifestSchema, strings.Join(absent, ", "), schema)
	}
}

// manifestInputGaps reports a manifest's schema and which of the schema 2 input
// fields it does not name.
//
// It decodes loosely on purpose: [ReadManifest] refuses a schema 1 document
// outright, and this has to be able to say WHICH version it found and what a
// document at that version leaves out. It is a function rather than a loop body
// so that it can be checked directly -- a gate whose own predicate cannot be
// tested can be inverted into permanent silence, which is the failure mode the
// gate exists to prevent.
func manifestInputGaps(data []byte) (schema int, absent []string, err error) {
	var raw struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return 0, nil, fmt.Errorf("decode: %w", err)
	}
	var keyed map[string]json.RawMessage
	if err := json.Unmarshal(data, &keyed); err != nil {
		return 0, nil, fmt.Errorf("decode: %w", err)
	}
	for _, field := range []string{"imports", "swiftimports", "select", "substitutions"} {
		if _, ok := keyed[field]; !ok {
			absent = append(absent, field)
		}
	}
	return raw.Schema, absent, nil
}

// TestManifestInputGapsReadsTheSchemaItIsGiven is the tooth for the predicate
// above. Without it, changing the comparison so that no document is ever
// flagged turns the deferred-half gate green and nothing says so.
func TestManifestInputGapsReadsTheSchemaItIsGiven(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantSchema int
		wantAbsent []string
	}{
		{
			name:       "the shape both committed manifests have",
			body:       `{"schema":1,"module":"X"}`,
			wantSchema: 1,
			wantAbsent: []string{"imports", "swiftimports", "select", "substitutions"},
		},
		{
			name:       "schema 1 that grew one field, which is why schema 1 is ambiguous",
			body:       `{"schema":1,"module":"X","valuechains":["SHA256"]}`,
			wantSchema: 1,
			wantAbsent: []string{"imports", "swiftimports", "select", "substitutions"},
		},
		{
			name:       "a document that records every input",
			body:       `{"schema":2,"imports":[],"swiftimports":[],"select":null,"substitutions":null}`,
			wantSchema: 2,
			wantAbsent: nil,
		},
		{
			name:       "recorded partially, which schema 2 must still show",
			body:       `{"schema":2,"imports":[]}`,
			wantSchema: 2,
			wantAbsent: []string{"swiftimports", "select", "substitutions"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schema, absent, err := manifestInputGaps([]byte(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			if schema != tt.wantSchema {
				t.Errorf("schema = %d, want %d", schema, tt.wantSchema)
			}
			if strings.Join(absent, ",") != strings.Join(tt.wantAbsent, ",") {
				t.Errorf("absent = %v, want %v", absent, tt.wantAbsent)
			}
		})
	}
	if _, _, err := manifestInputGaps([]byte("{not json")); err == nil {
		t.Error("manifestInputGaps accepted a document that is not JSON")
	}
}

// TestManifestRecordsTheInputsItWasGiven is the tooth for the writer.
//
// Schema 2's guarantee is a claim about the producer: a manifest that should
// have recorded an input and did not is indistinguishable, to any reader, from
// one that had none. So the check has to be that the writer carries each input
// it was handed into the document, by content and not only by location. Delete
// any assignment in [Generator.Manifest] and this goes RED.
func TestManifestRecordsTheInputsItWasGiven(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	iface := write("Other.swiftinterface", "// swift-interface-format-version: 1.0\n")
	selection := write("select.json", `{"receivers":[]}`)
	// Keep a managed-value substitution in the replay input. Its Values bit is
	// what changes the generated public call from scalar arguments to owned
	// metadata-sized buffers, so losing it would replay a different API.
	substitutions := write("subs.json", `[{"name":"g3xFirst","types":["Swift.Int"],"values":true}]`)
	verifySamples := write("verify-samples.json", `{"module":"Fixture","bindings":[]}`)

	g := &Generator{
		Module:       "Fixture",
		Library:      "libfixture.dylib",
		MinimumMacOS: "26.0",
		SwiftImports: []string{"CoreAI"},
		AsyncFuncs:   []string{"ready", "resume"},
		NonFinalThrowingMethods: []string{
			"Fixture.Service.configure:=Swift.Int#false->Swift.Int",
		},
		Imports:           []Import{{Module: "Other", Path: iface}},
		SelectionFile:     selection,
		SubstitutionsFile:  substitutions,
		VerifySamplesFile:  verifySamples,
		FailableInitializers: []string{
			"Fixture.URL.init:=Swift.String#false->Fixture.URL?",
		},
	}
	man, err := g.Manifest(&Result{})
	if err != nil {
		t.Fatal(err)
	}

	if man.Schema != manifestSchema {
		t.Errorf("Schema = %d, want %d", man.Schema, manifestSchema)
	}
	if got := man.SwiftImports; len(got) != 1 || got[0] != "CoreAI" {
		t.Errorf("SwiftImports = %v, want [CoreAI]; a -swiftimports the manifest does not name is a generation nobody can replay", got)
	}
	if got := man.AsyncFuncs; len(got) != 2 || got[0] != "ready" || got[1] != "resume" {
		t.Errorf("AsyncFuncs = %v, want [ready resume]", got)
	}
	if got := man.NonFinalThrowingMethods; len(got) != 1 || got[0] != "Fixture.Service.configure:=Swift.Int#false->Swift.Int" {
		t.Errorf("NonFinalThrowingMethods = %v, want configured method", got)
	}
	if got := man.FailableInitializers; len(got) != 1 || got[0] != "Fixture.URL.init:=Swift.String#false->Fixture.URL?" {
		t.Errorf("FailableInitializers = %v, want configured failable initializer", got)
	}
	if len(man.Imports) != 1 {
		t.Fatalf("Imports = %v, want one entry", man.Imports)
	}
	// The digest is the point of the entry. A path alone would let two
	// hosts with different bytes at the same location both satisfy this.
	imp := man.Imports[0]
	if imp.Module != "Other" || imp.Path != iface {
		t.Errorf("Imports[0] = %+v, want module Other at %s", imp, iface)
	}
	if imp.SHA256 != sha256OfFile(t, iface) {
		t.Errorf("Imports[0].SHA256 = %q, want the digest of %s; recording the location without the content is the defect this schema exists to close", imp.SHA256, iface)
	}
	for _, tt := range []struct {
		what string
		got  *FileRef
		path string
	}{
		{"-select", man.Selection, selection},
		{"-substitutions", man.Substitutions, substitutions},
		{"-verify-samples", man.VerifySamples, verifySamples},
	} {
		if tt.got == nil {
			t.Errorf("%s was given as %s and the manifest records nothing", tt.what, tt.path)
			continue
		}
		if tt.got.Path != tt.path {
			t.Errorf("%s Path = %q, want %q", tt.what, tt.got.Path, tt.path)
		}
		if tt.got.SHA256 != sha256OfFile(t, tt.path) {
			t.Errorf("%s SHA256 = %q, want the digest of %s", tt.what, tt.got.SHA256, tt.path)
		}
	}

	// Null control: a generation given none of the inputs records none of
	// them, so the assertions above failed on what they were handed rather
	// than on something the writer always emits.
	bare := &Generator{Module: "Fixture", Library: "libfixture.dylib", MinimumMacOS: "26.0"}
	empty, err := bare.Manifest(&Result{})
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Imports) != 0 || len(empty.SwiftImports) != 0 || len(empty.AsyncFuncs) != 0 || len(empty.NonFinalThrowingMethods) != 0 || empty.Selection != nil || empty.Substitutions != nil || empty.VerifySamples != nil || len(empty.FailableInitializers) != 0 {
		t.Errorf("a generation given no inputs recorded some: %+v", empty)
	}
}

// TestSchemaOneIsRefusedWithInstructions pins the refusal itself. The message
// is load-bearing: the repair it names has to be regeneration, because editing
// the number by hand is both easier and wrong.
func TestSchemaOneIsRefusedWithInstructions(t *testing.T) {
	dir := t.TempDir()
	body := `{"schema":1,"module":"Fixture","interface":"x.swiftinterface","library":"libfixture.dylib","minimum_macos":"26.0","compatibility":{},"files":[],"routes":[]}`
	if err := os.WriteFile(filepath.Join(dir, ManifestName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := ReadManifest(dir)
	if err == nil {
		t.Fatal("ReadManifest accepted a schema 1 manifest")
	}
	for _, want := range []string{"schema 1", "regenerate", "do not edit the schema number"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("ReadManifest: %v\nwant it to mention %q", err, want)
		}
	}
}

func TestLibraryIdentityVerdicts(t *testing.T) {
	want := LibraryIdentity{MacOSProductBuild: "26A5421a", SDKProductBuild: "26A5419a"}
	tests := []struct {
		name    string
		current LibraryIdentity
		wantErr string
	}{
		{name: "null control", current: want},
		{name: "wrong macOS build", current: LibraryIdentity{MacOSProductBuild: "26A9999z", SDKProductBuild: want.SDKProductBuild}, wantErr: "different dyld-cache library identity"},
		{name: "wrong SDK build", current: LibraryIdentity{MacOSProductBuild: want.MacOSProductBuild, SDKProductBuild: "26A9999z"}, wantErr: "different SDK identity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := verifyLibraryIdentity(want, tt.current)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("matching library identity: %v", err)
				}
				t.Logf("NULL GREEN library identity: macOS=%s SDK=%s", want.MacOSProductBuild, want.SDKProductBuild)
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("PLANTED RED identity = %v, want %q", err, tt.wantErr)
			}
			t.Logf("PLANTED RED library identity: %v", err)
		})
	}

	if systemLibrary("/Users/example/libFixture.dylib") {
		t.Fatal("local dylib was classified as a system library")
	}
	t.Log("NULL GREEN local dylib: no host library identity required")
}

func TestSystemLibraryManifestRequiresIdentity(t *testing.T) {
	base := Manifest{
		Schema:       manifestSchema,
		Module:       "Fixture",
		Interface:    "Fixture.swiftinterface",
		Library:      "/System/Library/Frameworks/Fixture.framework/Fixture",
		MinimumMacOS: "27.0",
		Files:        []OwnedFile{{Name: "fixture.gen.go", SHA256: "unused"}},
		Routes:       []Route{{Capability: "direct"}},
	}
	tests := []struct {
		name    string
		change  func(*Manifest)
		wantErr string
	}{
		{name: "missing identity", wantErr: "has no library_identity: instrument broken, not a pass"},
		{name: "incomplete identity", change: func(m *Manifest) {
			m.LibraryIdentity = &LibraryIdentity{MacOSProductBuild: "26A5421a"}
		}, wantErr: "library_identity is incomplete: instrument broken, not a pass"},
		{name: "system library null control", change: func(m *Manifest) {
			m.LibraryIdentity = &LibraryIdentity{MacOSProductBuild: "26A5421a", SDKProductBuild: "26A5419a"}
		}},
		{name: "local library null control", change: func(m *Manifest) {
			m.Library = "/Users/example/libFixture.dylib"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			man := base
			if tt.change != nil {
				tt.change(&man)
			}
			err := man.validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("NULL GREEN manifest: %v", err)
				}
				t.Logf("NULL GREEN manifest: library=%s", man.Library)
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("PLANTED RED manifest = %v, want %q", err, tt.wantErr)
			}
			t.Logf("PLANTED RED manifest: %v", err)
		})
	}
}

func TestManifestRecordsVoidFuncs(t *testing.T) {
	iface := filepath.Join(t.TempDir(), "Fixture.swiftinterface")
	if err := os.WriteFile(iface, []byte("// fixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g := Generator{
		Module:       "Fixture",
		Interface:    iface,
		Library:      "/Users/example/libFixture.dylib",
		MinimumMacOS: "27.0",
		VoidFuncs:    []string{"install", "clear"},
	}
	man, err := g.Manifest(&Result{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(man.VoidFuncs, ","), "install,clear"; got != want {
		t.Fatalf("manifest voidfuncs = %q, want %q", got, want)
	}
}

func TestManifestDerivesSystemLibraryIdentity(t *testing.T) {
	sdk := filepath.Join(t.TempDir(), "MacOSX.sdk")
	iface := filepath.Join(sdk, "System", "Library", "Frameworks", "Fixture.framework", "Modules", "Fixture.swiftmodule", "arm64-apple-macos.swiftinterface")
	if err := os.MkdirAll(filepath.Dir(iface), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(iface, []byte("// fixture interface\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plist := filepath.Join(sdk, "System", "Library", "CoreServices", "SystemVersion.plist")
	if err := os.MkdirAll(filepath.Dir(plist), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plist, []byte("<plist><dict><key>ProductBuildVersion</key><string>26A-test</string></dict></plist>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g := Generator{
		Module:       "Fixture",
		Interface:    iface,
		Library:      "/System/Library/Frameworks/Fixture.framework/Fixture",
		MinimumMacOS: "27.0",
	}
	man, err := g.Manifest(&Result{})
	if err != nil {
		t.Fatal(err)
	}
	if man.LibraryIdentity == nil {
		t.Fatal("system library manifest has no derived library_identity")
	}
	if got := man.LibraryIdentity.SDKProductBuild; got != "26A-test" {
		t.Fatalf("derived SDK product build = %q, want 26A-test", got)
	}
	if man.LibraryIdentity.MacOSProductBuild == "" {
		t.Fatal("derived macOS product build is empty")
	}
	t.Logf("DERIVED library identity: macOS=%s SDK=%s", man.LibraryIdentity.MacOSProductBuild, man.LibraryIdentity.SDKProductBuild)
}

// committedManifests finds every manifest beside committed output. It skips the
// same directories the drift gate skips and for the same reasons: testdata
// holds fixtures the tests write, and .claude and scratch are excluded from the
// repository, so nothing under any of them is committed output.
func committedManifests(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "testdata", "node_modules", ".claude", "scratch":
				return fs.SkipDir
			}
			return nil
		}
		if d.Name() == ManifestName {
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return out
}

func sha256OfFile(t *testing.T, path string) string {
	t.Helper()
	sum, err := fileSHA256(path)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}
