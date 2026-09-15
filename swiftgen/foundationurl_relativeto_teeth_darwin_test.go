//go:build darwin && swiftgenmutation

package swiftgen

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// relativeToIdentity is the member this test measures, and it is a member that
// was refused before this slice: Foundation.URL.init(fileURLWithPath:
// relativeTo:) takes a Foundation.URL? and no parameter shape on the receiver
// path answered for a nominal type.
const relativeToIdentity = "Foundation.URL.init(fileURLWithPath: Swift.String, relativeTo: Foundation.URL?)"

// relativeToPlanHead is the generated call plan for the initializer under
// measurement, down to the base argument's ArgSpec.
//
// The displacement arm anchors on this rather than on the ArgSpec line alone.
// "{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1}," is a
// line ten other tagged tests also rewrite, and the mutation manifest requires
// an anchor to appear in exactly one case: an anchor shared by two cases
// identifies neither. Naming the symbol also says which call is being
// displaced, which the bare ArgSpec did not.
const relativeToPlanHead = `Symbol:         "$s10Foundation3URLV15fileURLWithPath10relativeToACSSh_ACSghtcfC",
	Self:           swiftcall.SelfMetatype,
	IndirectResult: true,
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 2},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, `

// TestV1FoundationURLRelativeTo measures an Optional of the receiver's own
// type passed AS AN ARGUMENT.
//
// The convention was measured with swiftc before any of this was emitted. SIL
// for a Swift caller of the same initializer:
//
//	(@guaranteed String, @in_guaranteed Optional<URL>, @thin URL.Type) -> @out URL
//
// and the assembly for that caller puts the ADDRESS of a stack buffer in x2,
// after the String's two words, loads no metatype register, fills the buffer
// with URL's own initializeWithCopy and URL's own storeEnumTagSinglePayload
// (whichCase 0 for .some, 1 for .none, emptyCases 1), and destroys the buffer
// after the call. The emitted Go call is that sequence: swiftruntime's
// NewOptionalSome / NewOptionalNone, one integer word holding the buffer's
// address, and a destroy after the call.
//
// The receiver admits ONLY this initializer, so the differential cannot pass
// by exercising the relativeTo-less shape that was already measured: there is
// no other constructor to build a URL with.
func TestV1FoundationURLRelativeTo(t *testing.T) {
	res, files := generateFoundationURLRelativeToPackage(t, relativeToIdentity, []string{"fileURLWithPath", "relativeTo"}, false)
	r := res.Receivers[0]

	// The symbol is the compiler's, byte for byte. The h after ACSg is the
	// __shared the interface prints on the parameter; the spelling without
	// it resolves to nothing in the Foundation image.
	const wantInit = "$s10Foundation3URLV15fileURLWithPath10relativeToACSSh_ACSghtcfC"
	if r.Initializer != wantInit {
		t.Fatalf("initializer symbol %s, want %s", r.Initializer, wantInit)
	}
	if len(r.InitParams) != 2 || r.InitParams[0] != "string" || r.InitParams[1] != "*URL" {
		t.Fatalf("initializer parameters %v, want [string *URL]", r.InitParams)
	}
	if len(r.Initializers) != 1 {
		t.Fatalf("receiver initializers %#v, want exactly one", r.Initializers)
	}
	if got := r.Initializers[0].Plan.Args[1].Reg; got != 2 {
		t.Fatalf("relativeTo placed in x%d, want x2 after the String's two words", got)
	}
	if got := r.Initializers[0].Plan.Args[1].Count; got != 0 && got != 1 {
		t.Fatalf("relativeTo occupies %d registers, want one", got)
	}

	// What the differential compares, before running it. A schedule that
	// never spells nil cannot catch a .none built as a .some, and a
	// schedule of absolute paths cannot catch the base not arriving at all:
	// measured with swiftc, URL(fileURLWithPath:relativeTo:) ignores the
	// base when the path is absolute, and every one of the eight bound
	// properties is then equal with and without it.
	gen := string(files["foundation.gen_test.go"])
	if gen == "" {
		t.Fatal("generated package has no differential file")
	}
	cases := len(differentialCaseName.FindAllString(gen, -1))
	if cases == 0 {
		t.Fatal("differential has no URL case, so it compares nothing about this receiver")
	}
	t.Logf("differential URL cases: %d", cases)
	// The Swift expressions sit inside Go string literals, so the quotes
	// are escaped; these patterns are what the file actually holds.
	for _, want := range []string{
		`relativeTo: URL(fileURLWithPath: \"/base/\", relativeTo: nil))`,
		`URL(fileURLWithPath: \"private/var/tmp/\", relativeTo: nil)`,
		`URL(fileURLWithPath: \"swiftgo-v1\"`,
		`sampleBaseURL()`,
	} {
		if !strings.Contains(gen, want) {
			t.Errorf("differential never writes %q, so the schedule does not exercise it", want)
		}
	}
	if strings.Contains(gen, `URL(fileURLWithPath: \"/tmp/`) {
		t.Error("differential carries an absolute path row; relativeTo: is ignored for an absolute path, so such a row agrees with Swift whether or not the base arrives")
	}

	// The null control. The unmutated package must agree with Swift first:
	// if it does not, a red calibration arm below is evidence of nothing,
	// because a package that never agreed cannot be made to disagree.
	dir := writeTempPackage(t, files)
	out, why := runRelativeToDifferential(t, dir)
	if why != "" {
		t.Fatalf("null control failed, so no arm below is evidence: %s\n%s", why, out)
	}
	t.Logf("null control passed; differential output:\n%s", out)

	// Calibration. Each arm rewrites one anchored span of the generated
	// package and requires the differential to fail; an arm whose anchor is
	// absent fails the test rather than passing silently.
	for _, arm := range []struct {
		name     string
		file     string
		old, new string
		why      string
	}{
		{
			// A .none where a .some belongs. Every non-nil row
			// loses its base, and a relative path then resolves
			// against the process's directory instead, so path and
			// absoluteString differ. Without this arm the green run
			// above is consistent with the base never being read.
			name: "tag_inversion",
			file: "foundation.gen.go",
			old:  "optArg1, err = lib.runtime.NewOptionalSome(a1.value)",
			new:  "optArg1, err = lib.runtime.NewOptionalNone(optType1) // the base is dropped, non-failable",
			why:  "building .none where the row carries .some did not fail the differential, so the base is not observed on the non-failable initializer",
		},
		{
			// The payload's first word instead of the buffer's
			// address: the mutation a size-based reading of
			// @in_guaranteed would produce.
			name: "payload_for_address",
			file: "foundation.gen.go",
			old:  "args = append(args, swiftcall.Int(uintptr(optArg1.Pointer())))",
			new:  "args = append(args, swiftcall.Int(*(*uintptr)(optArg1.Pointer())))",
			why:  "passing the word the buffer holds instead of its address did not fail the differential",
		},
		{
			// The argument one register early, over the String's
			// object word.
			name: "argument_displacement",
			file: "foundation.gen.go",
			old:  relativeToPlanHead + "Reg: 2, Stack: -1},",
			new:  relativeToPlanHead + "Reg: 1, Stack: -1}, // the base moved to x1",
			why:  "moving the base's register from x2 to x1 did not fail the differential",
		},
	} {
		t.Run(arm.name, func(t *testing.T) {
			mutated := clonePackageFiles(files)
			mutated[arm.file] = []byte(mutateFileOnce(t, string(mutated[arm.file]), arm.old, arm.new))
			mutDir := writeTempPackage(t, mutated)
			out, why := runRelativeToDifferential(t, mutDir)
			if why == "" {
				t.Fatalf("%s:\n%s", arm.why, out)
			}
			t.Logf("calibration %s failed as required: %s\n%s", arm.name, why, firstLines(out, 14))
		})
	}
}

// runRelativeToDifferential runs the generated package's own differential and
// reports why it is not a result, or "" when it passed. A -run that matched
// nothing exits 0 and prints PASS, and a skip is not a pass, so both are
// checked rather than the exit status alone.
func runRelativeToDifferential(t *testing.T, dir string) (string, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestDifferential$", "-timeout=600s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	text := string(out)
	switch {
	case !strings.Contains(text, "=== RUN   TestDifferential"):
		return text, "TestDifferential never ran, so nothing was compared"
	case strings.Contains(text, "--- SKIP: TestDifferential"):
		return text, "TestDifferential skipped, and a skip is not a pass"
	case err != nil:
		return text, "differential failed: " + err.Error()
	}
	return text, ""
}

// generateFoundationURLRelativeToPackage generates a Foundation.URL receiver
// whose ONLY initializer is init(fileURLWithPath:relativeTo:), over the SDK's
// own interface file.
func generateFoundationURLRelativeToPackage(t *testing.T, identity string, labels []string, failable bool) (*Result, map[string][]byte) {
	t.Helper()
	path := foundationInterfacePath(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no Foundation interface at %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	t.Logf("interface %s sha256=%s", path, hex.EncodeToString(sum[:]))

	parsed, err := swiftinterface.ParseModuleFile(path, "Foundation")
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	all := parsed.Decls
	for i := range all {
		all[i].Module = "Foundation"
		swiftinterface.Classify(&all[i], 0)
	}

	var decls []swiftinterface.Decl
	sawInit := false
	for i := range all {
		d := &all[i]
		if d.Name == "URL" && d.Kind == swiftinterface.KindStruct {
			decls = append(decls, *d)
			continue
		}
		if d.ParentType != "URL" {
			continue
		}
		switch {
		case d.Kind == swiftinterface.KindInit && declIdentity(d) == identity:
			// The ownership annotation is the whole contract on the
			// new parameter: __shared is +0 guaranteed, and the
			// emitted call destroys the buffer after the call on
			// exactly that basis.
			baseParam := d.Params[len(d.Params)-1]
			if baseParam.Label != "relativeTo" || baseParam.Ownership != "__shared" {
				t.Fatalf("relativeTo parameter ownership = %q, want __shared", baseParam.Ownership)
			}
			sawInit = true
			decls = append(decls, *d)
		case d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name]:
			decls = append(decls, *d)
		}
	}
	if !sawInit {
		t.Fatalf("Foundation interface declares no %s", identity)
	}

	g := &Generator{
		Module:               "Foundation",
		Header:               testHeader("Foundation"),
		MinimumMacOS:         "26.0",
		Library:              "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:                decls,
		Probe:                resolveAll,
		ConformingReceivers:  []string{"URL"},
		ReceiverInitializers: map[string][]string{"URL": labels},
	}
	if failable {
		// A failable initializer is admitted only by identity, which is
		// why the two that bind in a committed package are the two
		// non-failable ones.
		g.FailableInitializers = []string{identity}
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Receivers) != 1 || res.Receivers[0].TypeName != "URL" {
		t.Fatalf("generated %d receivers, want exactly URL", len(res.Receivers))
	}
	files := make(map[string][]byte, len(res.Files))
	for name, content := range res.Files {
		files[name] = content
	}
	return res, files
}

// failableRelativeToIdentity is the third member this shape unlocks, and the
// one the mangler had to be fixed for.
const failableRelativeToIdentity = "Foundation.URL.init?(string: Swift.String, relativeTo: Foundation.URL?)"

// TestV1FoundationURLFailableRelativeTo measures the same Optional argument on
// a FAILABLE initializer, where the result is Optional<URL> and the parameter
// is that same Optional<URL>.
//
// It exists for the mangler. A failable initializer's result was written as
// the nominal's back-reference followed by a raw Sg, which left
// Optional<Nominal> out of the substitution table, so this parameter was
// spelled out again as ACSg where the compiler writes AF. The resulting name
// resolved to nothing in the Foundation image.
// TestFailableInitializerOptionalTakesAnEntityIndex pins that with dlsym; this
// test CALLS through the symbol and compares the answers against swiftc, which
// is the part dlsym cannot show.
//
// The sample rows are relative URL strings and the base is "/base/", so
// absoluteString is the base joined to the row and relativeString is the row
// alone. Measured with swiftc: all four rows parse, none is nil, and every one
// of them reads the base.
func TestV1FoundationURLFailableRelativeTo(t *testing.T) {
	res, files := generateFoundationURLRelativeToPackage(t, failableRelativeToIdentity, []string{"string", "relativeTo"}, true)
	r := res.Receivers[0]

	// AF, not ACSg: the Optional the result introduced, back-referenced.
	const wantInit = "$s10Foundation3URLV6string10relativeToACSgSSh_AFhtcfC"
	if r.Initializer != wantInit {
		t.Fatalf("initializer symbol %s, want %s", r.Initializer, wantInit)
	}
	if len(r.InitParams) != 2 || r.InitParams[0] != "string" || r.InitParams[1] != "*URL" {
		t.Fatalf("initializer parameters %v, want [string *URL]", r.InitParams)
	}
	if len(r.Initializers) != 1 || !r.Initializers[0].Failable {
		t.Fatalf("receiver initializers %#v, want exactly one failable", r.Initializers)
	}
	if got := r.Initializers[0].Plan.Args[1].Reg; got != 2 {
		t.Fatalf("relativeTo placed in x%d, want x2 after the String's two words", got)
	}

	gen := string(files["foundation.gen_test.go"])
	if cases := len(differentialCaseName.FindAllString(gen, -1)); cases == 0 {
		t.Fatal("differential has no URL case, so it compares nothing about this receiver")
	}
	for _, want := range []string{
		`relativeTo: URL(string: \"/base/\", relativeTo: nil))`,
		`relativeTo: nil)`,
		`sampleBaseURL()`,
	} {
		if !strings.Contains(gen, want) {
			t.Errorf("differential never writes %q, so the schedule does not exercise it", want)
		}
	}

	// The null control. The unmutated package must agree with Swift first:
	// if it does not, a red calibration arm below is evidence of nothing,
	// because a package that never agreed cannot be made to disagree.
	dir := writeTempPackage(t, files)
	out, why := runRelativeToDifferential(t, dir)
	if why != "" {
		t.Fatalf("null control failed, so no arm below is evidence: %s\n%s", why, out)
	}
	t.Logf("null control passed; differential output:\n%s", out)

	for _, arm := range []struct {
		name     string
		file     string
		old, new string
		why      string
	}{
		{
			// The mangler arm. This is the name the raw-Sg form
			// produced, and it names no entry point: the route
			// table cannot resolve it. Anchored on the route line
			// because the symbol itself appears twice in the file.
			name: "stale_failable_symbol_spelling",
			file: "foundation.gen.go",
			old:  `{"` + wantInit + `", &lib.sym`,
			new:  `{"$s10Foundation3URLV6string10relativeToACSgSSh_ACSghtcfC", &lib.sym`,
			why:  "the pre-fix symbol spelling did not fail the differential, so the mangler change is not what makes this member callable",
		},
		{
			// A .none where a .some belongs, on the failable path.
			name: "failable_tag_inversion",
			file: "foundation.gen.go",
			old:  "optArg1, err = lib.runtime.NewOptionalSome(a1.value)",
			new:  "optArg1, err = lib.runtime.NewOptionalNone(optType1) // the base is dropped, failable",
			why:  "building .none where the row carries .some did not fail the differential, so the base is not observed on the failable initializer",
		},
	} {
		t.Run(arm.name, func(t *testing.T) {
			mutated := clonePackageFiles(files)
			mutated[arm.file] = []byte(mutateFileOnce(t, string(mutated[arm.file]), arm.old, arm.new))
			mutDir := writeTempPackage(t, mutated)
			out, why := runRelativeToDifferential(t, mutDir)
			if why == "" {
				t.Fatalf("%s:\n%s", arm.why, out)
			}
			t.Logf("calibration %s failed as required: %s\n%s", arm.name, why, firstLines(out, 14))
		})
	}
}

func TestV1FoundationURLDirectoryRelativeTo(t *testing.T) {
	const identity = "Foundation.URL.init(fileURLWithPath: Swift.String, isDirectory: Swift.Bool, relativeTo: Foundation.URL?)"
	res, files := generateFoundationURLRelativeToPackage(t, identity, []string{"fileURLWithPath", "isDirectory", "relativeTo"}, false)
	in := res.Receivers[0].Initializers[0]
	if len(in.Plan.Args) != 3 || in.Plan.Args[1].Reg != 2 || in.Plan.Args[2].Reg != 3 {
		t.Fatalf("directory/base placements: %+v", in.Plan.Args)
	}
	files["zz_directory_relative_test.go"] = []byte(urlDirectoryRelativeGate)
	dir := writeTempPackage(t, files)
	run := func() (bool, string) {
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestURLDirectoryRelativeTo$", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return err == nil, string(out)
	}
	if ok, out := run(); !ok || !strings.Contains(out, "--- PASS: TestURLDirectoryRelativeTo") || !strings.Contains(out, "directory comparisons=12 guards=3") {
		t.Fatalf("directory/base control: %s", out)
	} else {
		t.Log(out)
	}
	orig := string(files["foundation.gen.go"])
	const header = "func (lib *Handle) NewURL(a0 string, a1 bool, a2 *URL) (*URL, error) {"
	for _, tt := range []struct{ name, old, new string }{
		{"directory inverted", "\tif a1 {", "\tif !a1 {"},
		{"base discarded", "\tif a2 == nil {", "\tif true {"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mutant := mutateGenFunc(t, orig, header, tt.old, tt.new)
			if err := os.WriteFile(filepath.Join(dir, "foundation.gen.go"), []byte(mutant), 0600); err != nil {
				t.Fatal(err)
			}
			ok, out := run()
			if ok || !strings.Contains(out, "directory mismatch") || !strings.Contains(out, "directory comparisons=12 guards=3") || !strings.Contains(out, "--- FAIL: TestURLDirectoryRelativeTo") {
				t.Fatalf("mutation did not complete with a semantic mismatch: %s", out)
			}
		})
	}
}

const urlDirectoryRelativeGate = `package foundation

import (
    "errors"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "testing"

    "github.com/tmc/swiftgo/swiftcall"
)

func TestURLDirectoryRelativeTo(t *testing.T) {
    requireImage(t)
    dir := t.TempDir()
    source, binary := filepath.Join(dir, "main.swift"), filepath.Join(dir, "oracle")
    swift := "import Foundation\nlet base = URL(fileURLWithPath: \"/base/\", isDirectory: true, relativeTo: nil)\nfor path in [\"leaf\", \"nested/leaf.txt\", \"/absolute leaf\"] { for directory in [false, true] { for useBase in [false, true] { let u = URL(fileURLWithPath: path, isDirectory: directory, relativeTo: useBase ? base : nil); print(u.absoluteString + \"|\" + u.path + \"|\" + String(u.hasDirectoryPath)) } } }\n"
    if err := os.WriteFile(source, []byte(swift), 0600); err != nil { t.Fatal(err) }
    if out, err := exec.Command("swiftc", source, "-o", binary).CombinedOutput(); err != nil { t.Fatalf("swiftc: %v\n%s", err, out) }
    out, err := exec.Command(binary).CombinedOutput()
    if err != nil { t.Fatalf("oracle: %v\n%s", err, out) }
    want := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
    if len(want) != 12 { t.Fatalf("oracle rows=%d, want 12: %s", len(want), out) }
    base, err := lib.NewURL("/base/", true, nil)
    if err != nil { t.Fatal(err) }
    defer base.Close()
    count := 0
    for _, path := range []string{"leaf", "nested/leaf.txt", "/absolute leaf"} {
        for _, directory := range []bool{false, true} {
            for _, useBase := range []bool{false, true} {
                var b *URL
                if useBase { b = base }
                u, err := lib.NewURL(path, directory, b)
                if err != nil { t.Fatal(err) }
                absolute, err := u.AbsoluteString(); if err != nil { t.Fatal(err) }
                gotPath, err := u.Path(); if err != nil { t.Fatal(err) }
                gotDirectory, err := u.HasDirectoryPath(); if err != nil { t.Fatal(err) }
                got := fmt.Sprintf("%s|%s|%t", absolute, gotPath, gotDirectory)
                if got != want[count] { t.Errorf("directory mismatch row %d: Go %q, Swift %q", count, got, want[count]) }
                if err := u.Close(); err != nil { t.Fatal(err) }
                count++
            }
        }
    }
    other, err := Open(libraryPath); if err != nil { t.Fatal(err) }; defer other.Close()
    foreign, err := other.NewURL("/other/", true, nil); if err != nil { t.Fatal(err) }; defer foreign.Close()
    if u, err := lib.NewURL("leaf", false, foreign); !errors.Is(err, swiftcall.ErrForeignHandle) { if u != nil { u.Close() }; t.Errorf("foreign base: %v", err) }
    if err := base.Close(); err != nil { t.Fatal(err) }
    if u, err := lib.NewURL("leaf", false, base); !errors.Is(err, swiftcall.ErrClosed) { if u != nil { u.Close() }; t.Errorf("closed base: %v", err) }
    if u, err := lib.NewURL("leaf", false, &URL{}); !errors.Is(err, swiftcall.ErrClosed) { if u != nil { u.Close() }; t.Errorf("zero base: %v", err) }
    t.Logf("directory comparisons=%d guards=3", count)
}
`
