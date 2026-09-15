//go:build darwin

// The F1 gate: the second CoreAI call, and the first one that returns a value
// this package owns.
//
// AIModelCache.default is a `public static let` of a `final public class`. F0
// bound a static property of a struct and refused every class one by name, on
// the grounds that a class var selects its override out of the self register.
// That reason is true of a class var and false of a static let, and the
// difference was measured rather than argued: on this host the getter returned
// the same singleton with the self register holding the class's own metatype,
// zero, another type's metatype and the instance itself, and its disassembly
// never reads the register at all, while a two-class probe shows a `class var`
// exporting only a dispatch thunk and selecting its override from exactly that
// register.
//
// What makes this call worth a gate of its own is the ownership. F0's result
// was a small-form String whose release was a no-op, so F0 could not gate the
// ownership half of its own contract and said so. Here the result is a class
// reference at +1 and swift_retainCount reports it, so a dropped release is a
// number that moves — which [TestF1ClassStaticOwnershipIsObservable] requires
// in both directions before it credits the balanced case.

package coreaidelegates

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftgen"
)

// The two symbols of record for this call, written out rather than read off
// the plan so that a change to either is a failure here.
const (
	classStaticSymbol   = "$s15CoreAIDelegates12AIModelCacheC7defaultACvgZ"
	classMetadataSymbol = "$s15CoreAIDelegates12AIModelCacheCMa"
)

// swiftClassStaticExpression is what the oracle prints: the same declaration
// the symbol names, reached the way a Swift client reaches it. A reference has
// no printed value the two sides could compare and its address is a property of
// one process, so what both can name is the instance's dynamic type.
const swiftClassStaticExpression = "String(reflecting: type(of: CoreAIDelegates.AIModelCache.default))"

// TestF1CoreAIClassStatic calls the getter of a static property of a final
// class from Go and compares the answer against Swift's, on this host, in this
// run.
func TestF1CoreAIClassStatic(t *testing.T) {
	present, why := coreAIPresent()
	if !present {
		requireCoreAIHost(t, "%s is not on this host, so no CoreAI function can be called here: %v",
			coreAIFramework, why)
	}
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatalf("%s is present on this host and the generated package did not open against it: %v", coreAIFramework, err)
	}
	defer h.Close()

	if got := planAIModelCacheDefault.Symbol; got != classStaticSymbol {
		t.Fatalf("the binding calls %s, want %s", got, classStaticSymbol)
	}
	if got := planMetadataCoreAIDelegatesAIModelCache.Symbol; got != classMetadataSymbol {
		t.Fatalf("the metadata accessor is %s, want %s", got, classMetadataSymbol)
	}
	if got := planAIModelCacheDefault.Self; got != swiftcall.SelfMetatype {
		t.Fatalf("the call's self kind is %v, want SelfMetatype: a static member's self register carries type metadata", got)
	}

	cache, err := h.AIModelCacheDefault()
	if err != nil {
		t.Fatalf("AIModelCacheDefault: %v", err)
	}
	defer cache.Close()

	got, err := cache.TypeName()
	if err != nil {
		t.Fatalf("TypeName: %v", err)
	}
	ptr, err := cache.Pointer()
	if err != nil {
		t.Fatalf("Pointer: %v", err)
	}
	want := swiftOracleExpr(t, swiftClassStaticExpression)

	t.Logf("Go    coreaidelegates.Handle.AIModelCacheDefault() = instance %#x of type %q", ptr, got)
	t.Logf("Swift print(%s) = %q", swiftClassStaticExpression, want)

	if got != want {
		t.Fatalf("Go = %q, Swift = %q", got, want)
	}
	if got == "" {
		t.Fatalf("both sides produced the empty string, which two broken sides also produce")
	}
	if ptr == 0 {
		t.Fatal("the getter returned a null reference and the wrapper accepted it")
	}

	// The declaration is a `let` of a singleton, so two reads are the same
	// object. This is not decoration: it is the check that the getter
	// returned the global rather than something the call site invented, and
	// it is the fact the ownership test below counts references against.
	second, err := h.AIModelCacheDefault()
	if err != nil {
		t.Fatalf("second AIModelCacheDefault: %v", err)
	}
	defer second.Close()
	secondPtr, err := second.Pointer()
	if err != nil {
		t.Fatalf("second Pointer: %v", err)
	}
	if secondPtr != ptr {
		t.Fatalf("two reads of a static let returned different instances %#x and %#x", ptr, secondPtr)
	}
	identity := swiftOracleExpr(t, "CoreAIDelegates.AIModelCache.default === CoreAIDelegates.AIModelCache.default")
	if identity != "true" {
		t.Fatalf("Swift reports AIModelCache.default === AIModelCache.default as %q, so the Go identity check above is comparing something else", identity)
	}
	t.Logf("Swift print(AIModelCache.default === AIModelCache.default) = %q, and Go read the same instance twice", identity)
}

// TestF1ClassStaticOwnershipIsObservable is the ownership gate F0 could not
// have.
//
// F0's result was a small-form String: no object, so no release, so no mistake
// to see. This result is a class reference the getter returns at +1, and
// swift_retainCount reports the count, so the instrument moves in both
// directions. The test proves that before it credits anything: it drops N
// results and requires the count to climb by N, then closes N results and
// requires the count to come back. A run where the leak did not show would mean
// the instrument is blind and the balanced case below proves nothing.
func TestF1ClassStaticOwnershipIsObservable(t *testing.T) {
	present, why := coreAIPresent()
	if !present {
		requireCoreAIHost(t, "%s is not on this host: %v", coreAIFramework, why)
	}
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatalf("%s is present and the generated package did not open: %v", coreAIFramework, err)
	}
	defer h.Close()

	// The probe holds one reference for the whole test, so the count is
	// always readable and never reaches zero under us.
	probe, err := h.AIModelCacheDefault()
	if err != nil {
		t.Fatalf("AIModelCacheDefault: %v", err)
	}
	defer probe.Close()

	const n = 8
	start, err := probe.RetainCount()
	if err != nil {
		t.Fatalf("RetainCount: %v", err)
	}

	// The control that shows the instrument can see a mistake: N results
	// dropped without Close.
	var leaked []*AIModelCache
	for i := 0; i < n; i++ {
		v, err := h.AIModelCacheDefault()
		if err != nil {
			t.Fatalf("AIModelCacheDefault %d: %v", i, err)
		}
		leaked = append(leaked, v)
	}
	afterLeak, err := probe.RetainCount()
	if err != nil {
		t.Fatalf("RetainCount after the dropped results: %v", err)
	}
	t.Logf("retain count %d -> %d over %d results whose release was not run", start, afterLeak, n)
	if afterLeak != start+n {
		t.Fatalf("the count went %d -> %d over %d dropped results, want +%d: the getter's result is not +1, or the instrument does not see it, and either way the balance below proves nothing",
			start, afterLeak, n, n)
	}

	// The contract: Close releases exactly the one reference each value
	// owns, and the count returns to where it started.
	for i, v := range leaked {
		if err := v.Close(); err != nil {
			t.Fatalf("Close %d: %v", i, err)
		}
	}
	afterClose, err := probe.RetainCount()
	if err != nil {
		t.Fatalf("RetainCount after Close: %v", err)
	}
	t.Logf("retain count %d -> %d over the same %d results closed", afterLeak, afterClose, n)
	if afterClose != start {
		t.Fatalf("the count came back to %d, want %d: Close released %d references for %d values",
			afterClose, start, afterLeak-afterClose, n)
	}

	// A closed value holds nothing, and this is checked before the second
	// Close below rather than after it. A Close that released without
	// ending the value would be caught by the count going below where it
	// started — and by then the singleton would have been over-released and
	// the process would fault instead of reporting a number. This assertion
	// catches the same mistake first, and with an assertion.
	for i, v := range leaked {
		if _, err := v.Pointer(); err == nil {
			t.Fatalf("value %d still reports a pointer after Close, so Close released a reference without ending the value and a second Close would release it again", i)
		}
	}

	// A second Close is a no-op and must not release a second time.
	for i, v := range leaked {
		if err := v.Close(); err != nil {
			t.Fatalf("second Close %d: %v", i, err)
		}
	}
	afterDouble, err := probe.RetainCount()
	if err != nil {
		t.Fatalf("RetainCount after the second Close: %v", err)
	}
	if afterDouble != start {
		t.Fatalf("a second Close moved the count %d -> %d; it must release nothing", afterClose, afterDouble)
	}
	t.Logf("a second Close left the count at %d", afterDouble)
}

// swiftOracleExpr compiles and runs a Swift program on this host that prints
// expr, and returns what it printed. It is a hard failure and never a skip when
// swiftc is absent: every value this file compares is a property of the host,
// so without the oracle the only expectation left would be a literal.
func swiftOracleExpr(t *testing.T, expr string) string {
	t.Helper()
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Fatalf("swiftc is not installed on a host that has CoreAI, so the only expectation left would be a literal: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(src, []byte("import CoreAI\nprint("+expr+")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "oracle")
	if out, err := exec.Command(swiftc, "-O", "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run swift oracle: %v\n%s", err, out)
	}
	return strings.TrimRight(string(out), "\n")
}

// TestF1SkipIsGatedByTheFrameworkItNames gates F1's skip the way
// TestF0SkipIsGatedByTheFrameworkItNames gates F0's, and for the same reason:
// the skip is the outcome on every host but one, so it is the thing most likely
// to be wrong and least likely to be noticed.
func TestF1SkipIsGatedByTheFrameworkItNames(t *testing.T) {
	present, why := coreAIPresent()
	if present {
		if lib == nil {
			t.Fatalf("%s opened here, so the generated handle must be open too: %v", coreAIFramework, imageErr)
		}
		t.Logf("%s is present on this host, so nothing skipped", coreAIFramework)
		return
	}
	if why == nil {
		t.Fatal("the framework is reported absent with no reason, so the skip below would name nothing")
	}
	if !strings.Contains(why.Error(), coreAIFramework) {
		t.Fatalf("the absence is reported as %v, which does not name %s", why, coreAIFramework)
	}
	if _, err := os.Stat("/System/Library/SubFrameworks/CoreAIDelegates.framework"); err == nil {
		t.Fatalf("the framework bundle is on disk and the image did not open: %v", why)
	}
	if os.Getenv("SWIFTGO_F1_NESTED") != "" {
		return
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("go is not on PATH, so the gate's own output cannot be read back: %v", err)
	}
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "TestF1CoreAIClassStatic", ".")
	cmd.Env = append(os.Environ(), "SWIFTGO_F1_NESTED=1")
	out, _ := cmd.CombinedOutput()
	text := string(out)
	switch {
	case !strings.Contains(text, "=== RUN   TestF1CoreAIClassStatic"):
		t.Fatalf("the gate never ran, so its skip is a build failure wearing a skip's clothes:\n%s", text)
	case !strings.Contains(text, "--- SKIP: TestF1CoreAIClassStatic"):
		t.Fatalf("the gate did not skip on a host without %s:\n%s", coreAIFramework, text)
	case !strings.Contains(text, coreAIFramework):
		t.Fatalf("the gate skipped without naming %s:\n%s", coreAIFramework, text)
	}
	t.Logf("the gate skipped, naming %s", coreAIFramework)
}

// TestF1GeneratedFilesMatchTheirManifest reads swiftgen.json back off disk and
// requires every file it owns to hash to what it recorded, every route it
// claims to be present in the code, and — on a host that has the interface —
// the interface to be the one the output was generated against.
//
// It is the check that makes "generated, not written" a fact rather than a
// claim in a comment. The generated files here cross two hosts on their way
// into the tree: they are produced on H27, copied to DEV and committed from
// there, and a hand edit anywhere along that path would otherwise be invisible.
// It needs no CoreAI and runs on DEV, which is the point: the hash check must
// not be one of the things that skips.
func TestF1GeneratedFilesMatchTheirManifest(t *testing.T) {
	// The one condition under which this declines to run: the test binary
	// is not standing in its own source directory. That happens on H27,
	// where only a cross-built binary crosses and no repository is checked
	// out, and it is a property of the transport rather than of the output.
	// The check belongs on DEV, where the tree is, and it does not skip
	// there.
	if _, err := os.Stat("swiftgen.json"); err != nil {
		t.Skipf("SKIP, which is not a pass: swiftgen.json is not beside this test binary, so the generated "+
			"output cannot be hashed against its manifest here: %v", err)
	}
	man, err := swiftgen.ReadManifest(".")
	if err != nil {
		t.Fatalf("read swiftgen.json: %v", err)
	}
	if err := man.Verify("."); err != nil {
		t.Fatalf("the checked-in generated output does not match its manifest:\n%v", err)
	}
	if man.Compatibility.Accepted != 4 {
		t.Fatalf("the manifest records %d accepted declarations, want 4: this package binds "+
			"CoreAIRuntime.AIModel.deviceArchitectureName, CoreAIDelegates.AIModelCache.default, "+
			"and CoreAIDelegates.SpecializationOptions.default and .cpuOnly",
			man.Compatibility.Accepted)
	}
	if man.Compatibility.Declarations != 43 {
		t.Fatalf("the manifest records %d declarations in the interface, want 43", man.Compatibility.Declarations)
	}
	t.Logf("swiftgen.json: %d declarations, %d accepted, %d refused, interface %s",
		man.Compatibility.Declarations, man.Compatibility.Accepted, man.Compatibility.Refused,
		man.Compatibility.InterfaceSHA256)
}

const coreAIModelEnv = "SWIFTGO_COREAI_MODEL"

func modelChainMissingPrecondition(coreAI bool, why, model string) string {
	if !coreAI {
		return fmt.Sprintf("UNRESOLVED, which is not a pass: missing precondition CoreAI framework: %s", why)
	}
	if model == "" {
		return "UNRESOLVED, which is not a pass: missing precondition " + coreAIModelEnv +
			": set it to a loadable .aimodel and re-run"
	}
	return ""
}

func TestF1ModelChainPreconditionDiagnostics(t *testing.T) {
	tests := []struct {
		name    string
		coreAI  bool
		why     string
		model   string
		missing string
	}{
		{
			name:    "CoreAI-absent",
			why:     "framework not found",
			missing: "UNRESOLVED, which is not a pass: missing precondition CoreAI framework: framework not found",
		},
		{
			name:    "model-input-absent",
			coreAI:  true,
			missing: "UNRESOLVED, which is not a pass: missing precondition SWIFTGO_COREAI_MODEL: set it to a loadable .aimodel and re-run",
		},
		{
			name:   "all-present",
			coreAI: true,
			model:  "/models/tiny.aimodel",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := modelChainMissingPrecondition(test.coreAI, test.why, test.model); got != test.missing {
				t.Fatalf("modelChainMissingPrecondition() = %q, want %q", got, test.missing)
			}
		})
	}
}

// TestF1ModelChainReachability asks the question this slice could not answer
// from the ABI side: whether a CoreAI model and one of its inference functions
// are loadable on this host.
//
// It is a Swift probe rather than a Go one on purpose. `model(for:options:)`
// takes two resilient struct arguments this generator refuses by name — one of
// them a Foundation.URL, whose module was not read — so no generated binding
// calls it, and the question of whether an asset exists must not be confused
// with the question of whether swiftgo can call the function. Swift can call
// it; this test takes the model as an explicit input so a search that finds
// nothing cannot pass.
//
// REFUTED 2026-08-26: the previous probe passed 300 candidate directories to
// AIModelCache.default.model(for:options:) and reported that none loaded. That
// API only looks for an existing specialization in the cache; it does not
// specialize its input. On mac2, it returned nil for a valid manufactured
// asset that try await AIModel(contentsOf:options:) then loaded, after which
// loadFunction(named: "main") also succeeded. The 300 nil results measured the
// cache, not whether those assets were loadable.
//
// A run with an input first drives a corrupt planted asset through the same
// probe and requires it to fail. Only then may the supplied asset and its main
// function load. With no input the test skips explicitly; a build failure,
// corrupt control that loads, or valid control that does not load is a hard
// failure.
func TestF1ModelChainReachability(t *testing.T) {
	present, why := coreAIPresent()
	model := os.Getenv(coreAIModelEnv)
	missing := modelChainMissingPrecondition(present, fmt.Sprint(why), model)
	if missing != "" {
		if !present {
			requireCoreAIHost(t, "%s", missing)
		}
		t.Skip(missing)
	}
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Fatalf("swiftc is not installed on a host that has CoreAI: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(src, []byte(modelChainProbe), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "chain")
	// The probe uses async @main, so Swift requires -parse-as-library. Its
	// omission was observed making swiftc fail here, before either arm ran.
	// Keep a compiler failure fatal: an instrument that did not build has not
	// measured a model.
	if out, err := exec.Command(swiftc, "-parse-as-library", "-O", "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("the probe did not build, so nothing was tried:\nswiftc: %v\n%s", err, out)
	}
	corrupt := filepath.Join(dir, "corrupt.aimodel")
	if err := os.Mkdir(corrupt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(corrupt, "invalid"), []byte("not a model"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Run("planted-corrupt-asset-RED", func(t *testing.T) {
		out, err := exec.Command(bin, corrupt).CombinedOutput()
		if err == nil {
			t.Fatalf("planted corrupt asset loaded; the gate cannot distinguish a valid model from invalid input:\n%s", out)
		}
		if !strings.Contains(string(out), "MODEL ERROR") {
			t.Fatalf("planted corrupt asset went red for an unknown reason: %v\n%s", err, out)
		}
		// This decoy proves that the loader rejects a malformed package before
		// inspecting its graph. It does not prove semantic graph validation.
		t.Logf("planted corrupt asset RED:\n%s", out)
	})

	t.Run("valid-asset-missing-function-RED", func(t *testing.T) {
		out, err := exec.Command(bin, model, "planted-missing").CombinedOutput()
		if err == nil {
			t.Fatalf("a missing function loaded from the valid asset:\n%s", out)
		}
		if !strings.Contains(string(out), "FUNCTION MISSING planted-missing") {
			t.Fatalf("the missing-function decoy went red for an unknown reason: %v\n%s", err, out)
		}
		t.Logf("valid asset with missing function RED:\n%s", out)
	})

	t.Run("supplied-model-and-main-GREEN", func(t *testing.T) {
		out, err := exec.Command(bin, model, "main").CombinedOutput()
		if err != nil {
			t.Fatalf("the supplied model did not load: %v\n%s", err, out)
		}
		text := string(out)
		if !strings.Contains(text, "MODEL LOADED") || !strings.Contains(text, "FUNCTION LOADED main") {
			t.Fatalf("the supplied model did not prove the complete model/function chain:\n%s", text)
		}
		t.Logf("valid asset GREEN:\n%s", text)
	})
}

// modelChainProbe specializes one explicit input and loads its main function.
const modelChainProbe = `
import CoreAI
import Foundation

@main
struct Probe {
  static func main() async {
    guard CommandLine.arguments.count == 2 || CommandLine.arguments.count == 3 else {
      print("USAGE ERROR")
      exit(64)
    }
    let url = URL(fileURLWithPath: CommandLine.arguments[1])
    let functionName = CommandLine.arguments.count == 3 ? CommandLine.arguments[2] : "main"
    do {
      let model = try await AIModel(contentsOf: url, options: .default)
      print("MODEL LOADED")
      guard let function = try model.loadFunction(named: functionName) else {
        print("FUNCTION MISSING \(functionName)")
        exit(3)
      }
      _ = function
      print("FUNCTION LOADED \(functionName)")
    } catch {
      print("MODEL ERROR \(type(of: error)): \(error)")
      exit(1)
    }
  }
}
`
