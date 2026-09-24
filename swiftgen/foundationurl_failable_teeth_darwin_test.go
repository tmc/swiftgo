//go:build darwin && swiftgenmutation

package swiftgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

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

// TestV1FoundationURLFailableFromGo builds a Foundation.URL failable receiver
// from Go, reads properties back, verifies .some and .none against the Swift
// compiler oracle, verifies distinct live instances, destroys them, and
// requires ownership to balance both ways.
func TestV1FoundationURLFailableFromGo(t *testing.T) {
	res, dir, files := generateFoundationURLFailablePackage(t)
	r := res.Receivers[0]
	t.Logf("URL metadata accessor %s", r.Metadata)
	t.Logf("URL initializer       %s", r.Initializer)
	const wantInit = "$s10Foundation3URLV6stringACSgSSh_tcfC"
	if r.Initializer != wantInit {
		t.Fatalf("initializer symbol %s, want %s", r.Initializer, wantInit)
	}
	if len(r.InitParams) != 1 || r.InitParams[0] != "string" {
		t.Fatalf("initializer parameters %v, want one string", r.InitParams)
	}
	if len(r.Initializers) != 1 || !r.Initializers[0].Failable {
		t.Fatalf("receiver initializers %#v, want exactly one failable initializer", r.Initializers)
	}

	const (
		someWork    = "URL failable some work: comparisons=40 cleanup=8"
		balanceWork = "URL failable ownership work: balanced=2304 leaked=256 recovered=2304 none=2304"
	)

	runFailable := func(pkgDir, test string) ([]byte, error) {
		cmd := exec.Command("go", "test", "-json", "-count=1", "-run", "^"+test+"$", "-timeout=30s", ".")
		cmd.Dir = pkgDir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		return cmd.CombinedOutput()
	}

	// 1. Positive run: fixed arm qualifies PASS on both value and ownership gates
	out, err := runFailable(dir, "TestURLFailableSome")
	if got := mutationChildOutcome(out, err, "TestURLFailableSome", someWork); got != "PASS" {
		t.Fatalf("fixed TestURLFailableSome: %s: %v\n%s", got, err, out)
	}
	out, err = runFailable(dir, "TestURLFailableOwnershipBalances")
	if got := mutationChildOutcome(out, err, "TestURLFailableOwnershipBalances", balanceWork); got != "PASS" {
		t.Fatalf("fixed TestURLFailableOwnershipBalances: %s: %v\n%s", got, err, out)
	}

	// Also verify full generated package suite (TestDifferential against Swift oracle, etc.)
	ok, text := runFoundationURLFailablePackage(t, dir)
	t.Logf("positive child run output:\n%s", text)
	if why := foundationURLRunNotAResult(text); why != "" {
		t.Fatalf("the generated package did not run its tests: %s", why)
	}
	for _, gate := range foundationURLFailableGates {
		if !strings.Contains(text, "=== RUN   "+gate) {
			t.Errorf("%s never ran", gate)
		}
		if strings.Contains(text, "--- SKIP: "+gate) {
			t.Errorf("%s skipped, and a skip is not a pass", gate)
		}
	}
	if !ok {
		t.Fatal("the generated package's own tests failed")
	}

	// 2. Full-work native control: unmutated files run through exact same harness
	nullFiles := clonePackageFiles(files)
	nullDir := writeTempPackage(t, nullFiles)
	out, err = runFailable(nullDir, "TestURLFailableSome")
	if got := mutationChildOutcome(out, err, "TestURLFailableSome", someWork); got != "PASS" {
		t.Fatalf("null TestURLFailableSome: %s: %v\n%s", got, err, out)
	}
	out, err = runFailable(nullDir, "TestURLFailableOwnershipBalances")
	if got := mutationChildOutcome(out, err, "TestURLFailableOwnershipBalances", balanceWork); got != "PASS" {
		t.Fatalf("null TestURLFailableOwnershipBalances: %s: %v\n%s", got, err, out)
	}

	// 3. ABI-valid semantic alternate:
	// Mutates the argument in foundation.gen.go so Foundation.URL(string:) receives
	// an alternate valid string. The call succeeds and all cleanup runs, but property
	// comparisons against the expected oracle observe a semantic mismatch.
	semFiles := clonePackageFiles(files)
	semFiles["foundation.gen.go"] = []byte(mutateFileOnce(t,
		string(semFiles["foundation.gen.go"]),
		"swiftString0, err := swiftstring.FromUTF8(a0)",
		"swiftString0, err := swiftstring.FromUTF8(a0 + \"/alternate\")"))
	semDir := writeTempPackage(t, semFiles)
	out, err = runFailable(semDir, "TestURLFailableSome")
	if got := mutationChildOutcome(out, err, "TestURLFailableSome", someWork); got != "SEMANTIC-FAIL" {
		t.Fatalf("semantic alternate outcome = %s, want SEMANTIC-FAIL: %v\n%s", got, err, out)
	}

	// 4. Calibrated omitted optional-temporary destroy:
	// Mutates foundation.gen.go to omit optVal.Destroy().
	// TestURLFailableOwnershipBalances detects leaked live blocks, logs a semantic mismatch,
	// executes repair, logs work, and fails.
	omitOptFiles := clonePackageFiles(files)
	omitOptFiles["foundation.gen.go"] = []byte(mutateFileOnce(t,
		string(omitOptFiles["foundation.gen.go"]),
		"\tif err := optVal.Destroy(); err != nil {\n\t\tif dErr := value.Destroy(); dErr != nil {\n\t\t\terr = errors.Join(err, dErr)\n\t\t}\n\t\treturn nil, err\n\t}",
		"\tretainedOptValValues = append(retainedOptValValues, optVal)"))
	omitOptDir := writeTempPackage(t, omitOptFiles)
	out, err = runFailable(omitOptDir, "TestURLFailableOwnershipBalances")
	if got := mutationChildOutcome(out, err, "TestURLFailableOwnershipBalances", balanceWork); got != "SEMANTIC-FAIL" {
		t.Fatalf("omitted optional temporary destroy outcome = %s, want SEMANTIC-FAIL: %v\n%s", got, err, out)
	}

	// 5. Calibrated omitted returned-wrapper destroy with retention, observed survival, and verified repair:
	// Mutates zz_v1url_failable_test.go to omit u.Close() in the balanced loop.
	// TestURLFailableOwnershipBalances detects a footprint floor, logs a semantic mismatch,
	// repairs every retained value, verifies baseline recovery, logs work, and fails.
	omitRetFiles := clonePackageFiles(files)
	omitRetFiles["zz_v1url_failable_test.go"] = []byte(mutateFileOnce(t,
		string(omitRetFiles["zz_v1url_failable_test.go"]),
		"// balanced-close-point\n\t\t\tif err := u.Close(); err != nil {\n\t\t\t\tt.Fatal(err)\n\t\t\t}\n\t\t\tbalancedRetained[len(balancedRetained)-1] = nil",
		"// balanced-close-point: u.Close() deliberately omitted; retained in balancedRetained"))
	omitRetDir := writeTempPackage(t, omitRetFiles)
	out, err = runFailable(omitRetDir, "TestURLFailableOwnershipBalances")
	if got := mutationChildOutcome(out, err, "TestURLFailableOwnershipBalances", balanceWork); got != "SEMANTIC-FAIL" {
		t.Fatalf("omitted returned-wrapper destroy outcome = %s, want SEMANTIC-FAIL: %v\n%s", got, err, out)
	}

	// 6. Build failure harness control: invalid Go syntax must yield UNSCREENED
	buildFailFiles := clonePackageFiles(files)
	buildFailFiles["foundation.gen.go"] = append(buildFailFiles["foundation.gen.go"], "\ninvalid Go syntax\n"...)
	buildFailDir := writeTempPackage(t, buildFailFiles)
	out, err = runFailable(buildFailDir, "TestURLFailableSome")
	if got := mutationChildOutcome(out, err, "TestURLFailableSome", someWork); got != "UNSCREENED" {
		t.Fatalf("build failure outcome = %s, want UNSCREENED: %v\n%s", got, err, out)
	}

	// 7. Panic harness control: panic during test execution must yield UNSCREENED
	panicFiles := clonePackageFiles(files)
	panicFiles["foundation.gen.go"] = append(panicFiles["foundation.gen.go"], "\nfunc init() { panic(\"control panic\") }\n"...)
	panicDir := writeTempPackage(t, panicFiles)
	out, err = runFailable(panicDir, "TestURLFailableSome")
	if got := mutationChildOutcome(out, err, "TestURLFailableSome", someWork); got != "UNSCREENED" {
		t.Fatalf("panic control outcome = %s, want UNSCREENED: %v\n%s", got, err, out)
	}
}

// TestV1FoundationURLFailableManifestReplay executes the generated consumer from
// actual manifest replay via cmd/swiftgo gen CLI. It proves that:
// 1. FailableInitializers is persisted in swiftgen.json by Manifest/Write.
// 2. genArgs reconstructs -failableinits along with other recorded inputs.
// 3. Replay produces byte-for-byte identical generated source and manifest.
// 4. The replayed package passes all failable consumer gates (some, none, ownership balances).
// 5. Removing the recorded admission strictly refuses the constructor rather than silently emitting it.
func TestV1FoundationURLFailableManifestReplay(t *testing.T) {
	path := foundationInterfacePath(t)
	if _, err := os.Stat(path); err != nil {
		t.Skipf("no Foundation interface at %s: %v", path, err)
	}

	configDir := writeTempDir(t, "v1urlfailableconfig")
	selectionPath := filepath.Join(configDir, "selection.json")
	sel := Selection{
		Module: "Foundation",
		Receivers: []ReceiverSelection{
			{
				Kind: swiftinterface.KindStruct,
				Name: "URL",
				Initializers: []Signature{
					{Labels: []string{"string"}, Params: []string{"Swift.String"}},
				},
				Members: []MemberSelection{
					{Kind: swiftinterface.KindVar, Name: "absoluteString"},
					{Kind: swiftinterface.KindVar, Name: "hasDirectoryPath"},
					{Kind: swiftinterface.KindVar, Name: "isFileURL"},
					{Kind: swiftinterface.KindVar, Name: "lastPathComponent"},
					{Kind: swiftinterface.KindVar, Name: "path"},
					{Kind: swiftinterface.KindVar, Name: "pathExtension"},
					{Kind: swiftinterface.KindVar, Name: "relativePath"},
					{Kind: swiftinterface.KindVar, Name: "relativeString"},
				},
			},
		},
	}
	selBytes, err := json.MarshalIndent(sel, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(selectionPath, selBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	samplesPath := filepath.Join(configDir, "verify-samples.json")
	samples := VerifySamples{
		Module: "Foundation",
		Bindings: []BindingSample{
			{
				Identity: "Foundation.URL.init?(string: Swift.String)",
				Source:   "Foundation.URL(string:) verification samples including some and none",
				StringRows: [][]string{
					{"https://example.com"},
					{"sub/dir/file.txt"},
					{"https://example.com/café"},
					{"http://["},
				},
			},
		},
	}
	samplesBytes, err := json.MarshalIndent(samples, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(samplesPath, samplesBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Initial generation into origDir via cmd/swiftgo gen CLI
	origDir := writeTempDir(t, "v1urlfailableorig")
	genInitialArgs := []string{
		"run", "../cmd/swiftgo", "gen",
		"-macos", "26.0",
		"-arch", "arm64e",
		"-select", selectionPath,
		"-verify-samples", samplesPath,
		"-failableinits", "Foundation.URL.init?(string: Swift.String)",
		path, "Foundation", "/System/Library/Frameworks/Foundation.framework/Foundation",
		"-o", origDir,
	}
	t0 := time.Now()
	cmdGen := exec.Command("go", genInitialArgs...)
	cmdGen.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmdGen.CombinedOutput(); err != nil {
		t.Fatalf("initial cmd/swiftgo gen: %v\n%s", err, out)
	}
	t.Logf("cmdGen took %v", time.Since(t0))

	// 2. Read manifest from origDir and verify persistence of admission
	man, err := ReadManifest(origDir)
	if err != nil {
		t.Fatalf("ReadManifest(origDir): %v", err)
	}
	if len(man.FailableInitializers) != 1 || man.FailableInitializers[0] != "Foundation.URL.init?(string: Swift.String)" {
		t.Fatalf("man.FailableInitializers = %v, want [Foundation.URL.init?(string: Swift.String)]", man.FailableInitializers)
	}
	if man.Selection == nil || man.Selection.Path != selectionPath {
		t.Fatalf("man.Selection = %#v, want path %s", man.Selection, selectionPath)
	}
	if man.VerifySamples == nil || man.VerifySamples.Path != samplesPath {
		t.Fatalf("man.VerifySamples = %#v, want path %s", man.VerifySamples, samplesPath)
	}

	// 3. Replay generation into replayDir using genArgs(man, man.Interface, replayDir)
	replayDir := writeTempDir(t, "v1urlfailablereplay")
	replayArgs := append([]string{"run", "../cmd/swiftgo"}, genArgs(man, man.Interface, replayDir)...)
	t1 := time.Now()
	cmdReplay := exec.Command("go", replayArgs...)
	cmdReplay.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmdReplay.CombinedOutput(); err != nil {
		t.Fatalf("replay cmd/swiftgo gen: %v\n%s", err, out)
	}
	t.Logf("cmdReplay took %v", time.Since(t1))

	// 4. Verify replayed manifest has identical admission and inputs
	replayedMan, err := ReadManifest(replayDir)
	if err != nil {
		t.Fatalf("ReadManifest(replayDir): %v", err)
	}
	if strings.Join(replayedMan.FailableInitializers, ",") != strings.Join(man.FailableInitializers, ",") {
		t.Fatalf("replayed failableinits = %v, want %v", replayedMan.FailableInitializers, man.FailableInitializers)
	}

	// 5. Verify byte-for-byte generated source identity between origDir and replayDir
	for _, name := range []string{"foundation.gen.go", "foundation.gen_test.go", "conformance.json", "swiftgen.json"} {
		origBytes, err := os.ReadFile(filepath.Join(origDir, name))
		if err != nil {
			t.Fatalf("read %s in origDir: %v", name, err)
		}
		replayBytes, err := os.ReadFile(filepath.Join(replayDir, name))
		if err != nil {
			t.Fatalf("read %s in replayDir: %v", name, err)
		}
		if !bytes.Equal(origBytes, replayBytes) {
			t.Fatalf("generated file %s differs between initial generation and manifest replay", name)
		}
	}

	// 6. Execute generated consumer from actual manifest replay
	if err := os.WriteFile(filepath.Join(replayDir, "zz_v1url_failable_test.go"), foundationURLFailableGate, 0o644); err != nil {
		t.Fatal(err)
	}
	const (
		someWork    = "URL failable some work: comparisons=40 cleanup=8"
		balanceWork = "URL failable ownership work: balanced=2304 leaked=256 recovered=2304 none=2304"
	)
	runFailable := func(dir, test string) ([]byte, error) {
		cmd := exec.Command("go", "test", "-json", "-count=1", "-run", "^"+test+"$", "-timeout=30s", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		return cmd.CombinedOutput()
	}

	t2 := time.Now()
	out, err := runFailable(replayDir, "TestURLFailableSome")
	if got := mutationChildOutcome(out, err, "TestURLFailableSome", someWork); got != "PASS" {
		t.Fatalf("replayed TestURLFailableSome: %s: %v\n%s", got, err, out)
	}
	out, err = runFailable(replayDir, "TestURLFailableNone")
	if err != nil {
		t.Fatalf("replayed TestURLFailableNone: %v\n%s", err, out)
	}
	out, err = runFailable(replayDir, "TestURLFailableOwnershipBalances")
	if got := mutationChildOutcome(out, err, "TestURLFailableOwnershipBalances", balanceWork); got != "PASS" {
		t.Fatalf("replayed TestURLFailableOwnershipBalances: %s: %v\n%s", got, err, out)
	}
	ok, text := runFoundationURLFailablePackage(t, replayDir)
	if why := foundationURLRunNotAResult(text); why != "" {
		t.Fatalf("the replayed package did not run its tests: %s\n%s", why, text)
	}
	for _, gate := range foundationURLFailableGates {
		if !strings.Contains(text, "=== RUN   "+gate) {
			t.Errorf("replayed %s never ran", gate)
		}
		if !strings.Contains(text, "--- PASS: "+gate) {
			t.Errorf("replayed %s failed", gate)
		}
		if strings.Contains(text, "--- SKIP: "+gate) {
			t.Errorf("replayed %s skipped", gate)
		}
	}
	if !ok {
		t.Fatalf("replayed package tests failed:\n%s", text)
	}
	t.Logf("child tests took %v", time.Since(t2))

	// 7. Negative control: Removing recorded admission must refuse constructor rather than silently emit
	refuseDir := writeTempDir(t, "v1urlfailablerefuse")
	refuseMan := man
	refuseMan.FailableInitializers = nil
	refuseArgs := append([]string{"run", "../cmd/swiftgo"}, genArgs(refuseMan, refuseMan.Interface, refuseDir)...)
	t3 := time.Now()
	cmdRefuse := exec.Command("go", refuseArgs...)
	cmdRefuse.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	refuseOut, refuseErr := cmdRefuse.CombinedOutput()
	t.Logf("cmdRefuse took %v", time.Since(t3))
	if refuseErr == nil {
		t.Fatalf("replay without FailableInitializers unexpectedly succeeded:\n%s", refuseOut)
	}
	if !strings.Contains(string(refuseOut), "initializer selection matched 0 declarations") {
		t.Fatalf("replay without FailableInitializers failed with unexpected message:\n%s", refuseOut)
	}
}
