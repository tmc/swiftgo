//go:build darwin

package swiftgen

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftruntime"
)

// foundationURLFailableGate is carried beside the generated package.
//
//go:embed testdata/v1url_failable/zz_v1url_failable_test.go
var foundationURLFailableGate []byte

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
		balanceWork = "URL failable ownership work: balanced=256 leaked=256 recovered=256 none=256"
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
	// TestURLFailableOwnershipBalances detects live blocks > n/4, logs a semantic mismatch,
	// repairs all 256 retained values, verifies baseline recovery, logs work, and fails.
	omitRetFiles := clonePackageFiles(files)
	omitRetFiles["zz_v1url_failable_test.go"] = []byte(mutateFileOnce(t,
		string(omitRetFiles["zz_v1url_failable_test.go"]),
		"// balanced-close-point\n\t\tif err := u.Close(); err != nil {\n\t\t\tt.Fatal(err)\n\t\t}\n\t\tbalancedRetained[i] = nil",
		"// balanced-close-point: u.Close() deliberately omitted; retained in balancedRetained[i]"))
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

// foundationURLFailableGates are the tests the generated URL package must run.
var foundationURLFailableGates = []string{
	"TestDifferential",
	"TestURLFailableIsNotPOD",
	"TestURLFailableSome",
	"TestURLFailableNone",
	"TestURLFailableDistinctLiveValues",
	"TestURLFailableOwnershipBalances",
	"TestURLFailableDestroyedExactlyOnce",
}

func runFoundationURLFailablePackage(t *testing.T, dir string) (bool, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^("+strings.Join(foundationURLFailableGates, "|")+")$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

func generateFoundationURLFailablePackage(t *testing.T) (*Result, string, map[string][]byte) {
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
		case d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "string":
			sawInit = true
			decls = append(decls, *d)
		case d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name]:
			decls = append(decls, *d)
		}
	}
	if !sawInit {
		t.Fatal("Foundation interface declares no URL.init?(string:) with one parameter")
	}

	g := &Generator{
		Module:               "Foundation",
		Header:               testHeader("Foundation"),
		MinimumMacOS:         "26.0",
		Library:              "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:                decls,
		Probe:                resolveAll,
		ConformingReceivers:  []string{"URL"},
		ReceiverInitializers: map[string][]string{"URL": {"string"}},
		FailableInitializers: []string{"Foundation.URL.init?(string: Swift.String)"},
		VerifySamples: &VerifySamples{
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
		},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Receivers) != 1 || res.Receivers[0].TypeName != "URL" {
		t.Fatalf("generated %d receivers, want exactly URL", len(res.Receivers))
	}

	files := make(map[string][]byte, len(res.Files)+1)
	for name, content := range res.Files {
		files[name] = content
	}
	files["zz_v1url_failable_test.go"] = foundationURLFailableGate

	dir := writeTempPackage(t, files)
	return res, dir, files
}

func clonePackageFiles(files map[string][]byte) map[string][]byte {
	clone := make(map[string][]byte, len(files))
	for name, data := range files {
		clone[name] = append([]byte(nil), data...)
	}
	return clone
}

func mutateFileOnce(t *testing.T, src, old, new string) string {
	t.Helper()
	if n := strings.Count(src, old); n != 1 {
		t.Fatalf("%q appears %d times, want 1", old, n)
	}
	return strings.Replace(src, old, new, 1)
}

func writeTempDir(t *testing.T, prefix string) string {
	t.Helper()
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("testdata", prefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func writeTempPackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := writeTempDir(t, "v1urlfailablegen")
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestFailableNontrivialOwnerWitness calibrates the generic failable storage mechanism
// (copying from an Optional<T> temporary, dynamic tag reading, destroying the optional
// temporary, and releasing the target value) against swiftfixture's tracked class owner
// (T2axInline / T2axTracker).
//
// URL execution establishes:
// 1. Live Foundation.URL(string:) execution across the Darwin ABI.
// 2. Dynamic single payload tag reading on Optional<URL> distinguishing .some from .none.
// 3. Proper returning of (*URL, nil) on .some and (nil, nil) on .none.
// 4. LiveBlocks malloc block balance across allocation, leak detection, recovery, and .none.
//
// URL execution does NOT establish:
// Direct inspection of Swift reference counting at the pointer level, because Foundation.URL's
// internal ARC representation is opaque in Darwin.
//
// This test provides the companion proof that the generic storage mechanism properly
// manages ARC reference lifecycles:
// - The copied target value preserves the tracked owner when the optional temporary is destroyed.
// - An omitted destroy of the target value preserves the owner (gone count remains 0).
// - Repairing/releasing the target value deallocates the owner (gone count becomes 1).
// - A .none optional temporary is destroyed without spurious deallocations.
func TestFailableNontrivialOwnerWitness(t *testing.T) {
	if fixtureLib == "" {
		t.Skip("swiftfixture not available")
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if err := rt.Load(fixtureLib); err != nil {
		t.Fatal(err)
	}

	symReset, err := rt.Symbol("$s12swiftfixture14t2axResetCountSiyF")
	if err != nil {
		t.Fatal(err)
	}
	symGone, err := rt.Symbol("$s12swiftfixture13t2axGoneCountSiyF")
	if err != nil {
		t.Fatal(err)
	}
	symInit, err := rt.Symbol("$s12swiftfixture10T2axInlineV4codeACSi_tcfC")
	if err != nil {
		t.Fatal(err)
	}

	callCount := func(sym uintptr) int {
		p := swiftcall.Plan{
			Symbol: "count",
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1},
		}
		res, err := p.Execute(sym, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return int(res.R1)
	}
	resetCount := func() { callCount(symReset) }
	goneCount := func() int { return callCount(symGone) }

	typ, err := rt.TypeByMangledName("$s12swiftfixture10T2axInlineV")
	if err != nil {
		t.Fatal(err)
	}
	optType, err := rt.OptionalType(typ)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Qualified positive copy-and-cleanup flow:
	resetCount()
	if g := goneCount(); g != 0 {
		t.Fatalf("baseline gone count = %d, want 0", g)
	}

	// Allocate and initialize optional buffer with a live T2axInline
	optVal, err := swiftruntime.NewManagedValue(optType)
	if err != nil {
		t.Fatal(err)
	}
	// Call init(code: 42) into optVal.Pointer()
	// Swift: T2axInline.init(code:) allocates one T2axTracker(id: 42)
	initPlan := swiftcall.Plan{
		Symbol:         "$s12swiftfixture10T2axInlineV4codeACSi_tcfC",
		Self:           swiftcall.SelfMetatype,
		IndirectResult: true,
		Args:           []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
	}
	_, err = initPlan.Execute(symInit, uintptr(typ.Pointer()), uintptr(optVal.Pointer()), []swiftcall.Arg{swiftcall.Int(42)})
	if err != nil {
		optVal.Discard()
		t.Fatal(err)
	}
	optVal.SetInitialized()
	// Explicitly establish tag 0 (.some) via measured StoreSinglePayloadTag
	if err := typ.StoreSinglePayloadTag(optVal.Pointer(), 0, 1); err != nil {
		_ = optVal.Destroy()
		t.Fatal(err)
	}

	// Verify SinglePayloadTag reads 0 (.some)
	tag, err := typ.SinglePayloadTag(optVal.Pointer(), 1)
	if err != nil {
		_ = optVal.Destroy()
		t.Fatal(err)
	}
	if tag != 0 {
		_ = optVal.Destroy()
		t.Fatalf("SinglePayloadTag = %d, want 0 (.some)", tag)
	}

	// InitializeCopy into target ManagedValue
	target, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		_ = optVal.Destroy()
		t.Fatal(err)
	}
	if err := target.InitializeCopy(optVal.Pointer()); err != nil {
		target.Discard()
		_ = optVal.Destroy()
		t.Fatal(err)
	}

	// Destroy the optional temporary
	if err := optVal.Destroy(); err != nil {
		t.Fatalf("optVal.Destroy(): %v", err)
	}

	// CALIBRATION POINT 1: Owner preserved after optional temporary destruction
	if g := goneCount(); g != 0 {
		t.Fatalf("owner was deallocated after optVal.Destroy(); gone=%d, want 0 (target still owns copy)", g)
	}

	// CALIBRATION POINT 2: Repair/release of target releases the owner
	if err := target.Destroy(); err != nil {
		t.Fatalf("target.Destroy(): %v", err)
	}
	if g := goneCount(); g != 1 {
		t.Fatalf("owner was NOT deallocated after target.Destroy(); gone=%d, want 1", g)
	}

	// 2. None flow: ensure .none cleans up with zero deallocations
	resetCount()
	noneVal, err := swiftruntime.NewManagedValue(optType)
	if err != nil {
		t.Fatal(err)
	}
	if err := typ.StoreSinglePayloadTag(noneVal.Pointer(), 1, 1); err != nil {
		noneVal.Discard()
		t.Fatal(err)
	}
	noneVal.SetInitialized()
	noneTag, err := typ.SinglePayloadTag(noneVal.Pointer(), 1)
	if err != nil {
		_ = noneVal.Destroy()
		t.Fatal(err)
	}
	if noneTag != 1 {
		_ = noneVal.Destroy()
		t.Fatalf("noneTag = %d, want 1 (.none)", noneTag)
	}
	if err := noneVal.Destroy(); err != nil {
		t.Fatalf("noneVal.Destroy(): %v", err)
	}
	if g := goneCount(); g != 0 {
		t.Fatalf("none cleanup caused spurious deallocation; gone=%d, want 0", g)
	}

	// 3. Omitted intermediate destroy arm:
	// If the optional temporary is NOT destroyed, destroying the target copy
	// does not release the owner (gone count remains 0).
	// Subsequent repair (destroying the retained optional temporary) releases the owner (gone count becomes 1).
	resetCount()
	optValOmit, err := swiftruntime.NewManagedValue(optType)
	if err != nil {
		t.Fatal(err)
	}
	_, err = initPlan.Execute(symInit, uintptr(typ.Pointer()), uintptr(optValOmit.Pointer()), []swiftcall.Arg{swiftcall.Int(99)})
	if err != nil {
		optValOmit.Discard()
		t.Fatal(err)
	}
	optValOmit.SetInitialized()
	if err := typ.StoreSinglePayloadTag(optValOmit.Pointer(), 0, 1); err != nil {
		_ = optValOmit.Destroy()
		t.Fatal(err)
	}
	targetOmit, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		_ = optValOmit.Destroy()
		t.Fatal(err)
	}
	if err := targetOmit.InitializeCopy(optValOmit.Pointer()); err != nil {
		targetOmit.Discard()
		_ = optValOmit.Destroy()
		t.Fatal(err)
	}
	// OMIT optValOmit.Destroy() here: optValOmit is deliberately kept alive.
	// Destroy the target:
	if err := targetOmit.Destroy(); err != nil {
		t.Fatalf("targetOmit.Destroy(): %v", err)
	}
	// Target is destroyed, but because optValOmit was not destroyed, owner is still retained!
	if g := goneCount(); g != 0 {
		t.Fatalf("owner was deallocated even though optVal temporary was not destroyed; gone=%d, want 0", g)
	}
	// Now repair: destroy the retained optional temporary.
	if err := optValOmit.Destroy(); err != nil {
		t.Fatalf("repair optValOmit.Destroy(): %v", err)
	}
	// Repaired: now owner is deallocated!
	if g := goneCount(); g != 1 {
		t.Fatalf("owner was NOT deallocated after repair of optVal temporary; gone=%d, want 1", g)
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
		balanceWork = "URL failable ownership work: balanced=256 leaked=256 recovered=256 none=256"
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
