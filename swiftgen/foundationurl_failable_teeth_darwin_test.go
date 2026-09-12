//go:build darwin && swiftgenmutation

package swiftgen

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// differentialCaseName matches one generated differential case naming a URL
// member. The field's alignment is gofmt's and varies with the literal around
// it, so the pattern does not depend on it.
var differentialCaseName = regexp.MustCompile(`Name:\s+"URL\.`)

// TestV1FoundationURLFailableTwoParameters measures a failable initializer
// carrying more than one parameter.
//
// The shape is the intersection of two that were each already measured alone.
// Foundation prints
//
//	public init?(string: __shared Swift.String, encodingInvalidCharacters: Swift.Bool)
//	public init(fileURLWithPath path: __shared Swift.String, isDirectory: Swift.Bool)
//
// and the second is bound and differentially verified, so (String, Bool)
// placement is measured; init?(string:) measured the Optional return. That the
// intersection holds is still an argument rather than an observation, which is
// what this test replaces: it generates the two-parameter initializer and runs
// the generated package's own differential, which constructs the receiver on
// both sides over a schedule that varies the Bool and compares every bound
// property against the Swift compiler's answer. A Bool landing in the wrong
// register, or an Optional tag read against the wrong argument count, gives a
// different URL and the comparison says so.
func TestV1FoundationURLFailableTwoParameters(t *testing.T) {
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

	// Only the two-parameter initializer is admitted, so the receiver has
	// no one-parameter initializer to fall back on and the differential
	// cannot pass by exercising the shape that was already measured.
	const identity = "Foundation.URL.init?(string: Swift.String, encodingInvalidCharacters: Swift.Bool)"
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
		ReceiverInitializers: map[string][]string{"URL": {"string", "encodingInvalidCharacters"}},
		FailableInitializers: []string{identity},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Receivers) != 1 || res.Receivers[0].TypeName != "URL" {
		t.Fatalf("generated %d receivers, want exactly URL", len(res.Receivers))
	}
	r := res.Receivers[0]

	// The symbol names both labels and both parameter types. A generator
	// that had admitted the one-parameter initializer instead would mangle
	// a different name, so this is the admission stated as a symbol.
	const wantInit = "$s10Foundation3URLV6string25encodingInvalidCharactersACSgSSh_SbtcfC"
	if r.Initializer != wantInit {
		t.Fatalf("initializer symbol %s, want %s", r.Initializer, wantInit)
	}
	if len(r.InitParams) != 2 || r.InitParams[0] != "string" || r.InitParams[1] != "bool" {
		t.Fatalf("initializer parameters %v, want [string bool]", r.InitParams)
	}
	if len(r.Initializers) != 1 || !r.Initializers[0].Failable {
		t.Fatalf("receiver initializers %#v, want exactly one failable initializer", r.Initializers)
	}

	files := make(map[string][]byte, len(res.Files))
	for name, content := range res.Files {
		files[name] = content
	}

	// What the differential compares, before running it. swiftgen.Verify
	// fatals on an empty case list, but a case list that constructed the
	// receiver with one argument, or with a constant Bool, would pass while
	// measuring less than this test claims. So require the Swift side to
	// spell both labels and to take both Bool values: the second argument
	// is the new thing here, and a schedule that never varies it cannot
	// catch a Bool read from the wrong register.
	gen := string(files["foundation.gen_test.go"])
	if gen == "" {
		t.Fatal("generated package has no differential file")
	}
	cases := len(differentialCaseName.FindAllString(gen, -1))
	if cases == 0 {
		t.Fatal("differential has no URL case, so it compares nothing about this receiver")
	}
	t.Logf("differential URL cases: %d", cases)
	for _, want := range []string{
		`URL(string: `,
		`encodingInvalidCharacters: true`,
		`encodingInvalidCharacters: false`,
	} {
		if !strings.Contains(gen, want) {
			t.Errorf("differential never writes %q, so the schedule does not exercise it", want)
		}
	}

	dir := writeTempPackage(t, files)

	// The generated differential is the oracle: it builds the receiver in
	// Swift and in Go over the same argument schedule and compares.
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestDifferential$", "-timeout=600s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	text := string(out)
	t.Logf("differential output:\n%s", text)
	if !strings.Contains(text, "=== RUN   TestDifferential") {
		t.Fatalf("TestDifferential never ran, so nothing was compared:\n%s", text)
	}
	if strings.Contains(text, "--- SKIP: TestDifferential") {
		t.Fatalf("TestDifferential skipped, and a skip is not a pass:\n%s", text)
	}
	if err != nil {
		t.Fatalf("differential failed: %v\n%s", err, text)
	}

	// Calibration: invert the Bool on the Go side and require the
	// differential to say so. Without this the passing run above is
	// consistent with the argument never being read.
	mutated := clonePackageFiles(files)
	mutated["foundation.gen.go"] = []byte(mutateFileOnce(t,
		string(mutated["foundation.gen.go"]), "\tif a1 {\n", "\tif !a1 {\n"))
	mutDir := writeTempPackage(t, mutated)
	cmd = exec.Command("go", "test", "-count=1", "-run", "^TestDifferential$", "-timeout=600s", ".")
	cmd.Dir = mutDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	mutOut, mutErr := cmd.CombinedOutput()
	if mutErr == nil {
		t.Fatalf("inverting encodingInvalidCharacters did not fail the differential, so the schedule does not observe that argument:\n%s", mutOut)
	}
	t.Logf("inverted-Bool calibration failed as required:\n%s", firstLines(string(mutOut), 12))
}

// firstLines trims long child output to its first n lines.
func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[:n], "\n") + "\n..."
}
