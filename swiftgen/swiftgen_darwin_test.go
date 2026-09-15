//go:build darwin

package swiftgen

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// The fixture is compiled once for the whole package. Each test that needs a
// generated package runs the generator again over the same declarations, which
// is cheap; compiling the fixture is not, and loading two copies of it into one
// process makes the Objective-C runtime warn about duplicate classes.
var (
	fixtureDir    string // holds the dylib, the swiftmodule and the interface
	fixtureLib    string
	fixtureIface  string
	fixtureHeader swiftinterface.Header
	fixtureDecls  []swiftinterface.Decl

	fixtureProtocols []swiftinterface.Protocol
	fixtureProbe     func(string) error
)

func TestMain(m *testing.M) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		// The generator's own tests do not need swiftc; only the
		// end-to-end ones do, and they skip on the empty fixture.
		os.Exit(m.Run())
	}
	if err := buildFixture(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// buildFixture compiles internal/fixture/fixture.swift the way a resilient
// framework is built, and parses and classifies the interface swiftc emitted
// for it. Nothing about the declarations is written down here: the input is the
// same file the rest of the test suite measures against, so a declaration that
// changes shape changes this package's input too.
func buildFixture() error {
	// Cached by the fixture's content, the compiler's version and the
	// language mode. Every mutation case in the tagged suite runs a child
	// go test in a copy of the tree, and each child runs this again.
	dir, err := fixturebuild.Build("-language-mode", "5")
	if err != nil {
		return err
	}
	lib := filepath.Join(dir, "libswiftfixture.dylib")
	iface := filepath.Join(dir, "swiftfixture.swiftinterface")
	parsed, err := swiftinterface.ParseModuleFile(iface, "swiftfixture")
	if err != nil {
		return fmt.Errorf("parse interface: %w", err)
	}
	decls := parsed.Decls
	for i := range decls {
		decls[i].Module = "swiftfixture"
		swiftinterface.Classify(&decls[i], 0)
	}
	probe, err := ProbeImage(lib)
	if err != nil {
		return fmt.Errorf("probe image: %w", err)
	}

	fixtureDir, fixtureLib, fixtureIface = dir, lib, iface
	fixtureHeader, fixtureDecls, fixtureProbe = parsed.Header, decls, probe
	fixtureProtocols = parsed.Protocols
	return nil
}

// fixtureSubstitutions is the fixture module's opt-in to T1b. The generator
// admits no generic declaration without one, so this list — and not a rule in
// the generator — is what decides that swiftfixture binds one generic function,
// at two substitutions whose layouts differ three words to one.
var fixtureSubstitutions = []Substitution{
	// G3: managed generic values are a separate input form. The two concrete
	// substitutions exercise the same indirect-result lowering for a trivial
	// word and an owned String value.
	{Name: "g3xFirst", Types: []string{"Swift.Int"}, Values: true},
	{Name: "g3xSecond", Types: []string{"Swift.Int"}, Values: true},
	{Name: "g3xIdentity", Types: []string{"Swift.Int"}, Values: true},
	{Name: "g3xRender", Types: []string{"Swift.Int"}, Values: true},
	{Name: "g3xFirst", Types: []string{"Swift.String"}, Values: true},
	{Name: "g3xSecond", Types: []string{"Swift.String"}, Values: true},
	{Name: "g3xIdentity", Types: []string{"Swift.String"}, Values: true},
	{Name: "g3xRender", Types: []string{"Swift.String"}, Values: true},
	{Name: "g3xFirst", Types: []string{"swiftfixture.T2axInline"}, Values: true},
	{Name: "g3xSecond", Types: []string{"swiftfixture.T2axInline"}, Values: true},
	{Name: "g3xIdentity", Types: []string{"swiftfixture.T2axInline"}, Values: true},
	{Name: "g3xTrackedCode", Types: []string{"swiftfixture.T2axInline"}, Values: true},

	// G4 uses the G3 managed-value route, adding one type metadata word and
	// one protocol witness table after its two indirect value arguments.
	{Name: "g4xLesser", Types: []string{"Swift.Int"}, Values: true},
	{Name: "g4xLesser", Types: []string{"swiftfixture.T2axInline"}, Values: true},
	{Name: "g4xFirst", Types: []string{"swiftfixture.T2axInline"}, Values: true},

	{Name: "t1bxLayoutCode", Types: []string{"Swift.Int", "swiftfixture.T1bxWide"}},
	{Name: "t1bxLayoutCode", Types: []string{"swiftfixture.T1bxWide", "Swift.Int"}},

	// T1c. The five t1cxLayoutSize substitutions are the metadata
	// instantiations: a non-generic type, a bound generic, a bound generic
	// whose argument is itself bound — which is what makes the acquisition
	// order a dependency order — and the two orderings of a two-parameter
	// nominal, whose sizes differ because it stores its first parameter
	// twice.
	{Name: "t1cxLayoutSize", Types: []string{"Swift.Int"}},
	{Name: "t1cxLayoutSize", Types: []string{"swiftfixture.T1cxElem"}},
	{Name: "t1cxLayoutSize", Types: []string{"swiftfixture.T1cxBox<Swift.Int>"}},
	{Name: "t1cxLayoutSize", Types: []string{"swiftfixture.T1cxBox<swiftfixture.T1cxElem>"}},
	{Name: "t1cxLayoutSize", Types: []string{"swiftfixture.T1cxBox<swiftfixture.T1cxBox<Swift.Int>>"}},
	{Name: "t1cxLayoutSize", Types: []string{"swiftfixture.T1cxPair<Swift.Int, swiftfixture.T1cxElem>"}},
	{Name: "t1cxLayoutSize", Types: []string{"swiftfixture.T1cxPair<swiftfixture.T1cxElem, Swift.Int>"}},

	// The conformance acquisitions. T1cxElem conforms unconditionally and
	// T1cxBox<T1cxElem> conditionally, so the second table has no symbol at
	// all. The absence side, T1cxBox<Swift.Int>, is not listed: it is
	// refused by name, and TestT1cConditionalConformance runs the same
	// runtime query for it inside the generated package.
	{Name: "t1cxUnit", Types: []string{"swiftfixture.T1cxElem"}},
	{Name: "t1cxUnit", Types: []string{"swiftfixture.T1cxBox<swiftfixture.T1cxElem>"}},

	// Two witness tables, the second for a type the substitution's Types
	// never spells: H.Element is T1cxBox's own type parameter, and the
	// interface says so only in a typealias this parser does not read, so
	// the caller binds it and the Swift side of the differential — which
	// resolves H.Element itself — is what checks the binding.
	{Name: "t1cxHeldUnit", Types: []string{"swiftfixture.T1cxBox<swiftfixture.T1cxElem>"},
		Members: map[string]string{"H.Element": "swiftfixture.T1cxElem"}},
}

// fixtureAsyncFuncs are the async declarations A1 admits.
//
// The list is the admission. Every other async declaration of the fixture --
// a1xVoid, a1xYieldThread and the older asyncDouble -- keeps the classifier's
// refusal, and a1xVoid is listed nowhere on purpose: an async call returning
// Void has nothing to compare against Swift, which is the same reason a
// synchronous Void call is refused.
//
// The four here are the four shapes the slice claims. a1xWrap cannot suspend
// and a1xYield must, which are the two halves of the suspension question and
// are invisible in the declaration; a1xThrows carries the error in x20 rather
// than the x21 a synchronous throw uses; a1xCancelPoll is the cancellation
// case.
// F2 adds five more, and each is one of the shapes that slice lifted:
// f2xPoint returns a resilient struct indirectly without suspending,
// f2xPointYield does it across a suspension, f2xPointThrows composes the
// indirect result with a throw, specialize is the static member of an
// extension — the shape of AIModel.specialize — and step is an instance member
// of a final class, whose receiver travels in x20.
//
// f2xPointOpt and stepGated are listed too, and what they measure is not the
// same thing: f2xPointOpt must be REFUSED, by name, for the Optional buffer it
// returns, and stepGated is the ownership case the gate drives. Listing
// f2xPointOpt is deliberate — the admission list is the caller asking, and the
// generator's answer to a shape it did not measure is a refusal that says so.
var fixtureAsyncFuncs = []string{
	"a1xWrap", "a1xYield", "a1xThrows", "a1xCancelPoll",
	"f2xPoint", "f2xPointYield", "f2xPointThrows", "f2xPointOpt", "f2xDefaults",
	"specialize", "step", "stepGated",
	// A2. Two isolations spelled by an attribute: a custom global actor,
	// whose executor is an ordinary serial one, and the main actor, whose
	// executor is the main queue. "step" above also names A2xActor.step,
	// which is refused: an actor's instance method is reached only through
	// its dispatch thunk and nothing generates that pair.
	"a2xJobStep", "a2xJobYield", "a2xMainStep", "a2xMainYield",
}

// fixtureVerifySamples carries the one thing about the fixture the generator
// cannot read out of it: which of its three deinit counters observes which
// class.
//
// The fixture binds counterDeinitCount, counterErrorDeinitCount and
// swiftaccxClassDeinitCount. All three are zero-argument Int functions, so
// nothing in the interface distinguishes them, and pairing AccClass with the
// first one declared would emit a lifetime test that closes an AccClass and
// asserts Counter's count moved. Source cites the Swift bodies, which are the
// only place the pairing is written down.
var fixtureVerifySamples = &VerifySamples{
	Module: "swiftfixture",
	DeinitObservers: []DeinitObserver{{
		Class:    "swiftfixture.AccClass.init(open: Swift.Int, sealed: Swift.Int)",
		Observer: "swiftaccxClassDeinitCount",
		Source:   "internal/fixture/fixture.swift:766,769 -- AccClass.deinit increments AccClass.deinitCount, which swiftaccxClassDeinitCount returns",
	}},
}

// generate runs the generator over the fixture and writes the result to a
// package directory under testdata, which go test ./... does not walk into and
// which is nonetheless inside this module, as the generated import of swiftcall
// requires.
func generate(t *testing.T) (*Result, string) {
	t.Helper()
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	g := Generator{
		Module:       "swiftfixture",
		Library:      fixtureLib,
		Header:       fixtureHeader,
		MinimumMacOS: "26.0",
		Decls:        fixtureDecls,
		Protocols:    fixtureProtocols,
		Probe:        fixtureProbe,
		SwiftFlags: []string{
			"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture",
			"-Xlinker", "-rpath", "-Xlinker", fixtureDir,
		},
		SwiftEnv:      []string{"DYLD_LIBRARY_PATH=" + fixtureDir},
		Substitutions: fixtureSubstitutions,
		AsyncFuncs:    fixtureAsyncFuncs,
		VerifySamples: fixtureVerifySamples,
		NonFinalThrowingMethods: []string{
			"swiftfixture.Counter.bump:=Swift.Int#false:fail=Swift.Bool#false->Swift.Int",
		},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	outDir, err := os.MkdirTemp("testdata", "gen")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(outDir) })
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(outDir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeCloseOrderGate(t, outDir)
	writeCallbackGate(t, outDir)
	writeD2b2BlockGate(t, outDir, res)
	writeD2b3DelegateGate(t, outDir, res)
	writeT1cConformanceGate(t, outDir)
	writeT2aExistentialGate(t, outDir)
	writeB4Gate(t, outDir)
	writeA1AsyncGate(t, outDir)
	writeAsyncGateFixture(t, outDir)
	writePlan013Gate(t, outDir)
	writeTypeLowerGate(t, outDir)
	writeEnumPropGate(t, outDir)
	writeG3GenericResultGate(t, outDir)
	writeG4ConstrainedResultGate(t, outDir)

	// SWIFTGO_CONFORMANCE_OUT dumps the freshly generated conformance so
	// the frozen ledger can be regenerated from exactly what this run
	// produced. It is a copy of an output, not an input: nothing any gate
	// reads changes when it is set, and every gate still reads its own
	// conformance from outDir.
	if dst := os.Getenv("SWIFTGO_GENERATED_OUT"); dst != "" {
		// The whole generated tree, copied for inspection. Same rule as
		// the conformance dump below: a copy of an output, read by
		// nothing this run does.
		if err := os.RemoveAll(dst); err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(dst, os.DirFS(outDir)); err != nil {
			t.Fatal(err)
		}
	}
	if dst := os.Getenv("SWIFTGO_CONFORMANCE_OUT"); dst != "" {
		data, err := os.ReadFile(filepath.Join(outDir, "conformance.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return res, outDir
}

func writeG4ConstrainedResultGate(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "zz_g4_constrained_result_test.go")
	src := fmt.Sprintf(`package swiftfixture

import (
	"encoding/json"
	"fmt"
	"testing"
)

type g4Receipt struct {
	Setup bool `+"`json:\"setup\"`"+`
	Work bool `+"`json:\"work\"`"+`
	InputsReleased bool `+"`json:\"inputs_released\"`"+`
	FinalOwnerReleased bool `+"`json:\"final_owner_released\"`"+`
	RepairOwnerReleased bool `+"`json:\"repair_owner_released\"`"+`
	Cleanup bool `+"`json:\"cleanup\"`"+`
	Semantics bool `+"`json:\"semantics\"`"+`
}

func TestG4ConstrainedResults(t *testing.T) {
	h, err := Open(%q)
	if err != nil { t.Fatal(err) }
	defer h.Close()

	a, err := h.NewGenericValueOfInt(29); if err != nil { t.Fatal(err) }
	b, err := h.NewGenericValueOfInt(11); if err != nil { t.Fatal(err) }
	less, err := h.G4xLesserOfInt(a, b); if err != nil { t.Fatal(err) }
	if err := a.Close(); err != nil { t.Fatal(err) }
	if err := b.Close(); err != nil { t.Fatal(err) }
	got, err := h.G3xRenderOfInt(less); if err != nil || got != "11" { t.Fatalf("lesser Int = %%q, %%v", got, err) }
	if err := less.Close(); err != nil { t.Fatal(err) }

	if _, err := h.T2axResetCount(); err != nil { t.Fatal(err) }
	srcA, err := h.NewT2axInline(73); if err != nil { t.Fatal(err) }
	srcB, err := h.NewT2axInline(41); if err != nil { t.Fatal(err) }
	a2, err := h.NewGenericValueOfT2axInline(srcA); if err != nil { t.Fatal(err) }
	b2, err := h.NewGenericValueOfT2axInline(srcB); if err != nil { t.Fatal(err) }
	if err := srcA.Close(); err != nil { t.Fatal(err) }
	if err := srcB.Close(); err != nil { t.Fatal(err) }
	less2, err := h.G4xLesserOfT2axInline(a2, b2); if err != nil { t.Fatal(err) }
	if err := a2.Close(); err != nil { t.Fatal(err) }
	if err := b2.Close(); err != nil { t.Fatal(err) }
	if gone, err := h.T2axGoneCount(); err != nil || gone != 1 { t.Fatalf("after input release: gone = %%d, %%v; want 1", gone, err) }
	code, err := h.G3xTrackedCodeOfT2axInline(less2); if err != nil || code != 41 { t.Fatalf("lesser tracked = %%d, %%v", code, err) }
	if err := less2.Close(); err != nil { t.Fatal(err) }
	if gone, err := h.T2axGoneCount(); err != nil || gone != 2 { t.Fatalf("after final release: gone = %%d, %%v; want 2", gone, err) }
	fmt.Println("{\"arm\":\"g4-constrained-result\",\"status\":\"PASS\",\"int\":\"PASS\",\"tracked_owner\":\"PASS\",\"composition\":\"PASS\"}")
}

func TestG4TrackedOwner(t *testing.T) {
	var r g4Receipt
	var srcA, srcB *T2axInline
	var a, b, result *GenericValueOfT2axInline
	h, err := Open(%q); if err != nil { t.Fatal(err) }
	defer func() {
		cleanup := true
		if result != nil { if err := result.Close(); err != nil { t.Errorf("cleanup result: %%v", err); cleanup = false } else { result = nil } }
		if a != nil { if err := a.Close(); err != nil { t.Errorf("cleanup input a: %%v", err); cleanup = false } else { a = nil } }
		if b != nil { if err := b.Close(); err != nil { t.Errorf("cleanup input b: %%v", err); cleanup = false } else { b = nil } }
		if srcA != nil { if err := srcA.Close(); err != nil { t.Errorf("cleanup source a: %%v", err); cleanup = false } else { srcA = nil } }
		if srcB != nil { if err := srcB.Close(); err != nil { t.Errorf("cleanup source b: %%v", err); cleanup = false } else { srcB = nil } }
		if gone, err := h.T2axGoneCount(); err != nil { t.Errorf("repair owner count: %%v", err); cleanup = false } else { r.RepairOwnerReleased = gone == 2 }
		if err := h.Close(); err != nil { t.Errorf("close handle: %%v", err); cleanup = false }
		r.Cleanup = cleanup && r.RepairOwnerReleased
		data, err := json.Marshal(r); if err != nil { t.Error(err); return }
		fmt.Printf("G4_RECEIPT %%s\n", data)
		fmt.Println("work: comparisons=4 cleanup=4")
	}()
	if _, err := h.T2axResetCount(); err != nil { t.Fatal(err) }
	srcA, err = h.NewT2axInline(73); if err != nil { t.Fatal(err) }
	srcB, err = h.NewT2axInline(41); if err != nil { t.Fatal(err) }
	a, err = h.NewGenericValueOfT2axInline(srcA); if err != nil { t.Fatal(err) }
	b, err = h.NewGenericValueOfT2axInline(srcB); if err != nil { t.Fatal(err) }
	if err := srcA.Close(); err != nil { t.Fatal(err) }; srcA = nil
	if err := srcB.Close(); err != nil { t.Fatal(err) }; srcB = nil
	r.Setup = true
	result, err = h.G4xLesserOfT2axInline(a, b); if err != nil { t.Fatal(err) }
	if err := a.Close(); err != nil { t.Fatal(err) }; a = nil
	if err := b.Close(); err != nil { t.Fatal(err) }; b = nil
	if gone, err := h.T2axGoneCount(); err != nil { t.Fatal(err) } else { r.InputsReleased = gone == 1 }
	code, err := h.G3xTrackedCodeOfT2axInline(result); if err != nil { t.Fatal(err) }
	if err := result.Close(); err != nil { t.Fatal(err) }; result = nil
	if gone, err := h.T2axGoneCount(); err != nil { t.Fatal(err) } else { r.FinalOwnerReleased = gone == 2 }
	r.Work = true
	r.Semantics = r.InputsReleased && r.FinalOwnerReleased && code == 41
	if !r.Semantics { t.Errorf("semantic mismatch: input_release=%%t final_owner=%%t code=%%d", r.InputsReleased, r.FinalOwnerReleased, code) }
}
`, fixtureLib, fixtureLib)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeG3GenericResultGate(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "zz_g3_generic_result_test.go")
	src := fmt.Sprintf(`package swiftfixture

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestG3GenericResults(t *testing.T) {
	h, err := Open(%q)
	if err != nil { t.Fatal(err) }
	defer h.Close()

	a, err := h.NewGenericValueOfInt(11); if err != nil { t.Fatal(err) }
	b, err := h.NewGenericValueOfInt(29); if err != nil { t.Fatal(err) }
	first, err := h.G3xFirstOfInt(a, b); if err != nil { t.Fatal(err) }
	if err := a.Close(); err != nil { t.Fatal(err) }
	if err := b.Close(); err != nil { t.Fatal(err) }
	got, err := h.G3xRenderOfInt(first); if err != nil || got != "11" { t.Fatalf("first Int = %%q, %%v", got, err) }
	copy, err := h.G3xIdentityOfInt(first); if err != nil { t.Fatal(err) }
	if err := first.Close(); err != nil { t.Fatal(err) }
	got, err = h.G3xRenderOfInt(copy); if err != nil || got != "11" { t.Fatalf("copied Int = %%q, %%v", got, err) }
	if err := copy.Close(); err != nil { t.Fatal(err) }

	c, err := h.NewGenericValueOfInt(11); if err != nil { t.Fatal(err) }
	d, err := h.NewGenericValueOfInt(29); if err != nil { t.Fatal(err) }
	second, err := h.G3xSecondOfInt(c, d); if err != nil { t.Fatal(err) }
	if err := c.Close(); err != nil { t.Fatal(err) }; if err := d.Close(); err != nil { t.Fatal(err) }
	got, err = h.G3xRenderOfInt(second); if err != nil || got != "29" { t.Fatalf("second Int = %%q, %%v", got, err) }
	if err := second.Close(); err != nil { t.Fatal(err) }

	x, err := h.NewGenericValueOfString("first owned String beyond small storage"); if err != nil { t.Fatal(err) }
	y, err := h.NewGenericValueOfString("second owned String beyond small storage"); if err != nil { t.Fatal(err) }
	text, err := h.G3xFirstOfString(x, y); if err != nil { t.Fatal(err) }
	if err := x.Close(); err != nil { t.Fatal(err) }; if err := y.Close(); err != nil { t.Fatal(err) }
	got, err = h.G3xRenderOfString(text); if err != nil || got != "first owned String beyond small storage" { t.Fatalf("first String = %%q, %%v", got, err) }
	textCopy, err := h.G3xIdentityOfString(text); if err != nil { t.Fatal(err) }
	if err := text.Close(); err != nil { t.Fatal(err) }
	got, err = h.G3xRenderOfString(textCopy); if err != nil || got != "first owned String beyond small storage" { t.Fatalf("copied String = %%q, %%v", got, err) }
	if err := textCopy.Close(); err != nil { t.Fatal(err) }

	if _, err := h.T2axResetCount(); err != nil { t.Fatal(err) }
	srcA, err := h.NewT2axInline(41); if err != nil { t.Fatal(err) }
	srcB, err := h.NewT2axInline(73); if err != nil { t.Fatal(err) }
	trackedA, err := h.NewGenericValueOfT2axInline(srcA); if err != nil { t.Fatal(err) }
	trackedB, err := h.NewGenericValueOfT2axInline(srcB); if err != nil { t.Fatal(err) }
	if err := srcA.Close(); err != nil { t.Fatal(err) }; if err := srcB.Close(); err != nil { t.Fatal(err) }
	tracked, err := h.G3xFirstOfT2axInline(trackedA, trackedB); if err != nil { t.Fatal(err) }
	if err := trackedA.Close(); err != nil { t.Fatal(err) }; if err := trackedB.Close(); err != nil { t.Fatal(err) }
	if gone, err := h.T2axGoneCount(); err != nil || gone != 1 { t.Fatalf("after input release: gone = %%d, %%v; want 1", gone, err) }
	code, err := h.G3xTrackedCodeOfT2axInline(tracked); if err != nil || code != 41 { t.Fatalf("tracked first = %%d, %%v", code, err) }
	trackedCopy, err := h.G3xIdentityOfT2axInline(tracked); if err != nil { t.Fatal(err) }
	if err := tracked.Close(); err != nil { t.Fatal(err) }
	code, err = h.G3xTrackedCodeOfT2axInline(trackedCopy); if err != nil || code != 41 { t.Fatalf("tracked copy = %%d, %%v", code, err) }
	if gone, err := h.T2axGoneCount(); err != nil || gone != 1 { t.Fatalf("before final release: gone = %%d, %%v; want 1", gone, err) }
	if err := trackedCopy.Close(); err != nil { t.Fatal(err) }
	if gone, err := h.T2axGoneCount(); err != nil || gone != 2 { t.Fatalf("after final release: gone = %%d, %%v; want 2", gone, err) }

	fmt.Println("{\"arm\":\"g3-generic-result\",\"status\":\"PASS\",\"int\":\"PASS\",\"string\":\"PASS\",\"tracked_owner\":\"PASS\",\"composition\":\"PASS\"}")
}

type g3Receipt struct {
	Setup bool `+"`json:\"setup\"`"+`
	Work bool `+"`json:\"work\"`"+`
	InputsReleased bool `+"`json:\"inputs_released\"`"+`
	FinalOwnerReleased bool `+"`json:\"final_owner_released\"`"+`
	RepairOwnerReleased bool `+"`json:\"repair_owner_released\"`"+`
	Cleanup bool `+"`json:\"cleanup\"`"+`
	Semantics bool `+"`json:\"semantics\"`"+`
}

// TestG3TrackedOwner is the ownership half of the generic-result witness.
// It completes cleanup even after a wrong selected value, so a semantic
// alternate cannot receive credit by failing before the final-owner check.
func TestG3TrackedOwner(t *testing.T) {
	var r g3Receipt
	var srcA, srcB *T2axInline
	var a, b, result, copy *GenericValueOfT2axInline
	h, err := Open(%q); if err != nil { t.Fatal(err) }
	defer h.Close()
	defer func() {
		cleanup := true
		if copy != nil { if err := copy.Close(); err != nil { t.Errorf("repair copy: %%v", err); cleanup = false } else { copy = nil } }
		if result != nil { if err := result.Close(); err != nil { t.Errorf("cleanup result: %%v", err); cleanup = false } else { result = nil } }
		if a != nil { if err := a.Close(); err != nil { t.Errorf("cleanup input a: %%v", err); cleanup = false } else { a = nil } }
		if b != nil { if err := b.Close(); err != nil { t.Errorf("cleanup input b: %%v", err); cleanup = false } else { b = nil } }
		if srcA != nil { if err := srcA.Close(); err != nil { t.Errorf("cleanup source a: %%v", err); cleanup = false } else { srcA = nil } }
		if srcB != nil { if err := srcB.Close(); err != nil { t.Errorf("cleanup source b: %%v", err); cleanup = false } else { srcB = nil } }
		gone, err := h.T2axGoneCount()
		if err != nil { t.Errorf("repair owner count: %%v", err); cleanup = false }
		r.RepairOwnerReleased = err == nil && gone == 2
		r.Cleanup = cleanup && r.RepairOwnerReleased
		data, err := json.Marshal(r); if err != nil { t.Error(err); return }
		fmt.Printf("G3_RECEIPT %%s\\n", data)
		fmt.Println("work: comparisons=5 cleanup=5")
	}()
	if _, err := h.T2axResetCount(); err != nil { t.Fatal(err) }
	srcA, err = h.NewT2axInline(41); if err != nil { t.Fatal(err) }
	srcB, err = h.NewT2axInline(73); if err != nil { t.Fatal(err) }
	a, err = h.NewGenericValueOfT2axInline(srcA); if err != nil { t.Fatal(err) }
	b, err = h.NewGenericValueOfT2axInline(srcB); if err != nil { t.Fatal(err) }
	if err := srcA.Close(); err != nil { t.Fatal(err) }; srcA = nil
	if err := srcB.Close(); err != nil { t.Fatal(err) }; srcB = nil
	r.Setup = true
	result, err = h.G3xFirstOfT2axInline(a, b); if err != nil { t.Fatal(err) }
	if err := a.Close(); err != nil { t.Fatal(err) }; a = nil
	if err := b.Close(); err != nil { t.Fatal(err) }; b = nil
	gone, err := h.T2axGoneCount(); if err != nil { t.Fatal(err) }
	r.InputsReleased = gone == 1
	code, err := h.G3xTrackedCodeOfT2axInline(result); if err != nil { t.Fatal(err) }
	copy, err = h.G3xIdentityOfT2axInline(result); if err != nil { t.Fatal(err) }
	if err := result.Close(); err != nil { t.Fatal(err) }; result = nil
	copyCode, err := h.G3xTrackedCodeOfT2axInline(copy); if err != nil { t.Fatal(err) }
	before, err := h.T2axGoneCount(); if err != nil { t.Fatal(err) }
	if err := copy.Close(); err != nil { t.Fatal(err) }; copy = nil
	after, err := h.T2axGoneCount(); if err != nil { t.Fatal(err) }
	r.Work = true
	r.FinalOwnerReleased = before == 1 && after == 2
	r.Semantics = r.InputsReleased && r.FinalOwnerReleased && code == 41 && copyCode == 41
	if !r.Semantics { t.Errorf("semantic mismatch: input_release=%%t final_owner=%%t code=%%d copy=%%d", r.InputsReleased, r.FinalOwnerReleased, code, copyCode) }
}
`, fixtureLib, fixtureLib)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

//go:embed testdata/plan013/zz_plan013_test.go
var plan013Gate []byte

// typeLowerGate is the fixture's own measurement of each receiver property
// lowering the type-lowering slice admitted, read in both directions.
//
//go:embed testdata/typelower/zz_typelower_test.go
var typeLowerGate []byte

func writeTypeLowerGate(t *testing.T, outDir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(outDir, "zz_typelower_test.go"), typeLowerGate, 0o644); err != nil {
		t.Fatal(err)
	}
}

// enumPropGate is the fixture's own measurement of the enum-typed receiver
// property lowering, read in both directions.
//
//go:embed testdata/enumprop/zz_enumprop_test.go
var enumPropGate []byte

func writeEnumPropGate(t *testing.T, outDir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(outDir, "zz_enumprop_test.go"), enumPropGate, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writePlan013Gate(t *testing.T, outDir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(outDir, "zz_plan013_test.go"), plan013Gate, 0o644); err != nil {
		t.Fatal(err)
	}
}

// closeOrderGate is the fixture's own gate over the generated close contract,
// carried beside the generated files rather than emitted with them: it reads
// the fixture's Swift deinit counters, which swiftgen cannot know about for an
// arbitrary module. Copying it into every generated package puts it in front
// of the mutation teeth, which read whatever the generated directory's own
// `go test` says.
//
//go:embed testdata/g2hcloseorder/zz_closeorder_test.go
var closeOrderGate []byte

// c2cCallbackGate is the fixture's own gate over the generated
// escaping-callback API, carried beside the generated files for the reason
// the close-order gate is: it drives the fixture's install-and-call-later
// pair, which swiftgen cannot know about for an arbitrary module.
//
//go:embed testdata/c2ccallback/zz_c2ccallback_test.go
var c2cCallbackGate []byte

// d2b2BlockGate is the fixture's own gate over the generated Objective-C block
// API, carried beside the generated files for the reason the close-order gate
// is: it reads the Objective-C runtime's own reference count on a fabricated
// block, and the differential is blind to it -- callObjCBlock returns b(x)
// whatever the block's isa, flags or ownership are, because the invoke slot is
// entered directly.
//
//go:embed testdata/d2b2block/zz_d2b2block_test.go
var d2b2BlockGate []byte

// d2b3DelegateGate is the fixture's gate over the generated Objective-C
// delegate API, carried beside the generated files for the reason the block
// gate is: the differential is blind to ownership. t2axCallObjC returns
// v.t2axObjCCode() whatever handle the delegate belongs to and whether it was
// closed, so what separates the arrangements is which calls are REFUSED.
//
//go:embed testdata/d2b3delegate/zz_d2b3delegate_test.go
var d2b3DelegateGate []byte

// writeD2b3DelegateGate copies the gate into a generated package that has the
// delegate API, and into no other. The gate names NewT2axObjCDelegate and
// T2axCallObjC, so copying it into a package whose delegate route produced
// nothing would turn "the route was not taken" into a build error -- which the
// mutation harness refuses to credit as a caught mutation, correctly. The
// element-wise accepted-identity comparison is what must catch that, and it
// only gets the chance if the package still compiles.
func writeD2b3DelegateGate(t *testing.T, dir string, res *Result) {
	t.Helper()
	if !packageUsesDelegate(res) {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "zz_d2b3delegate_test.go"), d2b3DelegateGate, 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeD2b2BlockGate copies the gate into a generated package that has the
// block API, and into no other. The gate names BlockIntInt and CallObjCBlock,
// so copying it into a package whose block route produced nothing would turn
// "the route was not taken" into a build error -- and the mutation harness
// refuses to credit a build error as a caught mutation, correctly. The
// element-wise accepted-identity comparison is what must catch that, and it
// only gets the chance if the package still compiles.
func writeD2b2BlockGate(t *testing.T, dir string, res *Result) {
	t.Helper()
	if !packageUsesBlock(res) {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "zz_d2b2block_test.go"), d2b2BlockGate, 0o644); err != nil {
		t.Fatal(err)
	}
}

// t1cConformanceGate is the fixture's own gate over the generated conformance
// machinery, carried beside the generated files for the reason the close-order
// gate is: the integers it tells apart are the fixture's, and the absence side
// it runs cannot be a differential row because the Swift call it would compare
// against does not compile.
//
//go:embed testdata/t1cconformance/zz_t1cconformance_test.go
var t1cConformanceGate []byte

// t2aExistentialGate is the fixture's own gate over the generated existential
// API, carried beside the generated files for the reason the close-order gate
// is: it reads the fixture's T2axTracker deinit counter, which is the only
// thing that can tell a leaked container from a released one, and swiftgen
// cannot know about it for an arbitrary module.
//
//go:embed testdata/t2aexistential/zz_t2aexistential_test.go
var t2aExistentialGate []byte

// b4Gate is the fixture's own gate over the generated inout and throwing
// bindings, carried beside the generated files for the reason the close-order
// gate is: it reads the fixture's SwifterrorxBoxed deinit counter, which is
// the only thing that can tell a leaked error box from a released one, and
// swiftgen cannot know about it for an arbitrary module.
//
//go:embed testdata/b4inoutthrows/zz_b4_test.go
var b4Gate []byte

// a1AsyncGate is the fixture's own gate over the generated async bindings,
// carried beside the generated files for the reason the close-order gate is:
// it reads the fixture's A1xBoxed deinit counter and swiftcall's own
// completion counters, and the differential is blind to both -- a leaked error
// box and a released one print the same string, and a task completed twice
// prints what the first completion carried.
//
//go:embed testdata/a1async/zz_a1async_test.go
var a1AsyncGate []byte

func writeA1AsyncGate(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "zz_a1async_test.go"), a1AsyncGate, 0o644); err != nil {
		t.Fatal(err)
	}
}

// asyncGateFixture is the fixture's own gate over the generated async bindings of
// the shapes F2 lifted, carried beside the generated files for the reason the
// close-order gate is: it reads the fixture's F2xBox deinit counter and drives
// its handshake, and the differential is blind to both -- a call that read a
// freed receiver answers a number too, and a leaked +1 answers correctly.
//
//go:embed testdata/f2async/zz_f2async_test.go
var asyncGateFixture []byte

func writeAsyncGateFixture(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "zz_f2async_test.go"), asyncGateFixture, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeB4Gate(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "zz_b4_test.go"), b4Gate, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeT2aExistentialGate(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "zz_t2aexistential_test.go"), t2aExistentialGate, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeT1cConformanceGate(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "zz_t1cconformance_test.go"), t1cConformanceGate, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeCallbackGate(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "zz_c2ccallback_test.go"), c2cCallbackGate, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeCloseOrderGate(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "zz_closeorder_test.go"), closeOrderGate, 0o644); err != nil {
		t.Fatal(err)
	}
}

// runDifferential runs the generated package's own differential test and
// reports whether it passed, along with its output.
func runDifferential(t *testing.T, dir string) (bool, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	text := string(out)
	if strings.Contains(text, "no tests to run") || strings.Contains(text, "[no test files]") {
		return false, text
	}
	return err == nil, text
}

func TestG3GeneratedGenericResults(t *testing.T) {
	_, dir := generate(t)
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-run", "^TestG3GenericResults$", "-v", ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated generic result consumer failed:\n%s", out)
	}
	if !strings.Contains(string(out), `"arm":"g3-generic-result","status":"PASS"`) {
		t.Fatalf("generated generic result receipt missing:\n%s", out)
	}
}

func TestG4GeneratedConstrainedResults(t *testing.T) {
	_, dir := generate(t)
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-run", "^TestG4ConstrainedResults$", "-v", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated constrained result consumer failed:\n%s", out)
	}
	if !strings.Contains(string(out), `"arm":"g4-constrained-result","status":"PASS"`) {
		t.Fatalf("generated constrained result receipt missing:\n%s", out)
	}
}

func TestG4ManifestCLIReplay(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	subs := []Substitution{
		{Name: "g3xTrackedCode", Types: []string{"swiftfixture.T2axInline"}, Values: true},
		{Name: "g3xRender", Types: []string{"Swift.Int"}, Values: true},
		{Name: "g4xLesser", Types: []string{"Swift.Int"}, Values: true},
		{Name: "g4xLesser", Types: []string{"swiftfixture.T2axInline"}, Values: true},
		{Name: "g4xFirst", Types: []string{"swiftfixture.T2axInline"}, Values: true},
	}
	config, err := json.Marshal(subs)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "g4-substitutions.json")
	if err := os.WriteFile(configPath, config, 0o644); err != nil {
		t.Fatal(err)
	}
	g := Generator{Module: "swiftfixture", Library: fixtureLib, Interface: fixtureIface, Header: fixtureHeader, MinimumMacOS: "26.0", Decls: fixtureDecls, Protocols: fixtureProtocols, Probe: fixtureProbe, SwiftFlags: []string{"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture", "-Xlinker", "-rpath", "-Xlinker", fixtureDir}, SwiftEnv: []string{"DYLD_LIBRARY_PATH=" + fixtureDir}, Substitutions: subs, SubstitutionsFile: configPath}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	man, err := g.Manifest(res)
	if err != nil {
		t.Fatal(err)
	}
	if man.Substitutions == nil || man.Substitutions.Path != configPath {
		t.Fatalf("manifest substitutions = %#v", man.Substitutions)
	}
	replay := t.TempDir()
	args := append([]string{"run", "../cmd/swiftgo"}, genArgs(man, man.Interface, replay)...)
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("replay constrained result: %v\n%s", err, out)
	}
	replayed, err := ReadManifest(replay)
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Substitutions == nil || replayed.Substitutions.SHA256 != man.Substitutions.SHA256 {
		t.Fatalf("replayed substitutions = %#v", replayed.Substitutions)
	}
	writeG4ConstrainedResultGate(t, replay)
	files := make(map[string][]byte)
	for _, owned := range replayed.Files {
		if !strings.HasSuffix(owned.Name, ".go") || strings.HasSuffix(owned.Name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(replay, owned.Name))
		if err != nil {
			t.Fatal(err)
		}
		files[owned.Name] = data
	}
	data, err := os.ReadFile(filepath.Join(replay, "zz_g4_constrained_result_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	files["zz_g4_constrained_result_test.go"] = data
	consumer := writeG3GeneratedPackage(t, files)
	cmd = exec.Command("go", "test", "-timeout=900s", "-count=1", "-run", "^TestG4ConstrainedResults$", "-v", ".")
	cmd.Dir = consumer
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), `"arm":"g4-constrained-result","status":"PASS"`) {
		t.Fatalf("replayed constrained consumer: %v\n%s", err, out)
	}
}

// differentialNeverRan reports whether a failing go test run never got as far
// as executing the differential: a build error, a vet failure, or a package
// that produced no test at all. `go test` exits non-zero for each of those, so
// a mutation tooth that credits any non-zero exit credits them too, and a
// mutation that merely stops the package compiling then looks caught.
//
// A mutation that corrupts the ABI often faults instead of returning a wrong
// value, and a fault after the differential started is a caught mutation, not
// a build error. [differentialDisagreed] separates the two outcomes.
func differentialNeverRan(out string) bool {
	for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude", "typecheck"} {
		if strings.Contains(out, marker) {
			return true
		}
	}
	return !strings.Contains(out, "=== RUN   TestDifferential")
}

// differentialDisagreed reports whether a named gate in the generated package
// failed, as opposed to the process dying part way through the run. Both are
// caught mutations; a disagreement is the stronger evidence, so the teeth log
// which one happened.
//
// Any of the generated tests counts, not only TestDifferential. The ownership
// balances are the gates for the mutations the differential is blind to — a
// dropped release returns every right answer — and reading their failure as a
// fault understated four teeth that were in fact caught by an assertion.
func differentialDisagreed(out string) bool {
	return strings.Contains(out, "--- FAIL: Test")
}

// TestGenerateFixture is the vertical slice: an interface file becomes a Go
// package whose every function agrees with the same declaration compiled by
// Swift.
func TestGenerateFixture(t *testing.T) {
	res, outDir := generate(t)

	// The bindings the fixture's direct top-level Int and Bool functions
	// produce. Naming them rather than counting them makes a declaration
	// that silently stops being bound a failure.
	want := []string{
		// A1. Four async bindings and the four synchronous readers the
		// async gates compare against. Each async name is a call that
		// creates a Swift task, allocates the callee's frame at a size
		// read from the callee's own async function pointer, and blocks
		// the calling goroutine until a resume funclet delivers.
		"A1xBodyRanOnThisThread",
		"A1xBoxedDeinits",
		"A1xCancelPoll",
		"A1xReadLastBodyThread",
		"A1xReadVoidCount",
		"A1xThrows",
		"A1xWrap",
		"A1xYield",
		// A2. Two async bindings isolated to a custom global actor —
		// an ordinary serial executor, not the main queue — and the
		// eight synchronous readers the A2 gates compare against. The
		// actor A2xActor's own methods are NOT here: an actor's
		// instance method is reached through its dispatch thunk and
		// nothing generates that pair.
		"A2xJobStep",
		"A2xJobYield",
		"A2xMainStep",
		"A2xMainYield",
		"A2xReadCompleted",
		"A2xReadMainResumedOffMain",
		"A2xReadMainResumedOnMain",
		"A2xReadMainRuns",
		"A2xReadOffMainRuns",
		"A2xReadOrderLog",
		"A2xReadOverlaps",
		"A2xReadReenters",
		"AbiMakeDoublePair",
		"AbiMixIntsAndDoubles",
		"AbiNinthInt",
		"AbiReturnDouble",
		"AbiReturnFloat",
		"AbiScaleSIMD4",
		"AbiSpillIntsWithDoubles",
		"AbiSumEightInts",
		"AbiSumTenDoubles",
		"AbiSumTwelveInts",
		"Add",
		"B2vxMixVector",
		"B2vxScaleWithBias",
		"B2xMakeQuad",
		"B2xMakeQuint",
		"B2xPairSum",
		"B2xRetF4",
		"B2xRetF5",
		"B2xSpillNarrow",
		"B2xSumMixedOverflow",
		"B2xSumNineFloats",
		"B2xTakeF2",
		"B3axBoxOptional",
		"B3axEnumRoundTrip",
		"B3axMakeSpare",
		"B3axMixOptional",
		"B3axOptionalBool",
		"B3axSpareTag",
		"B3bxEcho",
		"B3bxMixString",
		"B3bxScalarCount",
		"B3bxWrap",
		"B3cxAppendedCopy",
		"B3cxScaleFloats",
		"B3cxSharedAppendMovesBuffer",
		"B3cxSumDoubles",
		"B3cxUniqueAppendKeepsBuffer",
		"B3dxCountIntPairs",
		"B3dxCountPairs",
		"B3dxCountSet",
		"B3dxCountTexts",
		"B3dxInsertCount",
		"B3dxMixPairs",
		"B3dxMixSet",
		"B3dxSumSet",
		"B3dxTextForKey",
		"B3dxUpsertCount",
		"B3dxUpsertValue",
		"B3dxValueForKey",
		// B3e. A variadic is bound through the Array path; these four
		// and VariadicSum below are the whole of what it added.
		"B3exEchoVariadic",
		"B3exFoldLabelled",
		"B3exFoldVariadic",
		"B3exMixVariadic",
		"C1axApplyInt",
		"C1axApplyTwice",
		"C1axMixClosure",
		// C2c admits an @escaping closure parameter, so
		// C1axStoreEscaping is bound and the C2c pair that makes an
		// escaping callback observable is bound with it. See "##
		// Changed expectations" in the C2c record.
		"C1axStoreEscaping",
		"C2cxCall",
		"C2cxCallNullary",
		"C2cxCallOnForeignThread",
		"C2cxClear",
		"C2cxClearNullary",
		"C2cxInstall",
		"C2cxInstallNullary",
		"CallExistential",
		// D2b-2 fabricates the Objective-C block callObjCBlock takes, so
		// the declaration the classifier refused with "a block must be
		// fabricated with its descriptor" is bound. See "## Changed
		// expectations" in the D2b-2 record.
		"CallObjCBlock",
		"CounterBumpCallCount",
		"CounterDeinitCount",
		"CounterErrorDeinitCount",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"D1xStructImplOracleChained",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"D1xStructImplOracleExchange",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"D1xStructImplOracleFallible",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"D1xStructImplOracleFromElement",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"D1xStructImplOrigin",
		"DictionaryLookup",
		// e1xMovedFree is a top-level function @_originallyDefinedIn
		// moves to E1xMoved. It is bound from the module the parser
		// read off the attribute, not from the module this interface
		// was parsed as; the symbol it names is asserted below.
		"E1xMovedFree",
		// F2. Three async declarations returning a resilient struct
		// indirectly, the static member of an extension that is
		// specialize's shape, and the defaulted-argument case whose
		// every argument the binding requires explicitly. F2xPointOpt is
		// deliberately absent: it is admitted by name and refused by
		// shape, for the Optional buffer it returns. The three
		// F2xBox... entries are ordinary synchronous oracles the
		// ownership gate reads.
		"F2xBoxCloseGate",
		"F2xBoxDeinits",
		"F2xBoxEntered",
		"F2xBoxHold",
		"F2xBoxOpenGate",
		"F2xBoxResetEntered",
		"F2xBoxStepBySwift",
		"F2xDefaults",
		"F2xModelSpecialize",
		"F2xPoint",
		"F2xPointThrows",
		"F2xPointYield",
		"G1mxCountPairs",
		"G1mxCountSet",
		"G1mxEchoInts",
		"G1mxEchoPair",
		"G1mxMixedRun",
		"G1mxOptionalInt",
		"G1mxPairSumPair",
		"G1mxScaleVector",
		"G1mxSumInts",
		"G1mxThreeArrays",
		"G1mxThreeStrings",
		"G3xFirstOfInt",
		"G3xFirstOfString",
		"G3xFirstOfT2axInline",
		"G3xIdentityOfInt",
		"G3xIdentityOfString",
		"G3xIdentityOfT2axInline",
		"G3xRenderOfInt",
		"G3xRenderOfString",
		"G3xSecondOfInt",
		"G3xSecondOfString",
		"G3xSecondOfT2axInline",
		"G3xTrackedCodeOfT2axInline",
		"G4xFirstOfT2axInline",
		"G4xLesserOfInt",
		"G4xLesserOfT2axInline",
		"GetDestroyCount",
		// hasher-inout added four fixture functions: three MemoryLayout<Hasher>
		// measurements and the finalize-equals-hashValue oracle (176 -> 180).
		"HasherxAlignment",
		"HasherxFinalizeMatchesHashValue",
		"HasherxSize",
		"HasherxStride",
		// B4: the trivial inout. Its Go signature takes *int, and it is
		// the first accepted binding whose Swift declaration returns
		// Void: what it answers with is the writeback.
		"IncrementScalarInout",
		"MakeIntArray",
		"MakeNonTrivialValue",
		"MakeOpaqueValue",
		"MakeResilientLargeStruct",
		"MakeThreeTuple",
		"MakeTwoTuple",
		"MixIntDoubleFloat",
		// K8's owned value: ovxMakeReport hands back an init-less
		// resilient struct whose getters the generator now binds.
		"OvxMakeReport",
		"ProcessEnum",
		"ProcessSIMD",
		"ReturnDouble",
		"ReturnFPTuple",
		"SetContains",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"StaticxKindIsHigh",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"StaticxKindPivot",
		"StaticxKindRank",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"StaticxPointAbove",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"StaticxPointBias",
		"StaticxPointDot",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"StaticxPointMake",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"StaticxPointOrigin",
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"StaticxPointScale",
		"SumEightArgs",
		"SwiftaccxClassDeinitCount",
		"SwiftaccxReadComputedBase",
		"SwiftaccxReadComputedV",
		"SwiftaccxReadF1a",
		"SwiftaccxReadF5e",
		"SwiftaccxReadS1a",
		"SwiftaccxReadS2b",
		"SwiftaccxReadS3c",
		"SwiftaccxReadS4d",
		"SwiftaccxReadS5e",
		"SwiftarrayxCountAndFirst",
		"SwiftarrayxLiveTrackers",
		"SwiftarrayxSumInts",
		// B4: the four throwing top-level functions. SwifterrorxVoid and
		// SwifterrorxVoidCounted return Void, so their whole answer is
		// threw or did not throw, which lives in x21 alone.
		"SwifterrorxBoxed",
		"SwifterrorxBoxedDeinits",
		"SwifterrorxLocalized",
		"SwifterrorxNative",
		"SwifterrorxVoid",
		"SwifterrorxVoidCounted",
		"SwiftgenxAdd",
		"SwiftgenxBools",
		"SwiftgenxIsPositive",
		"SwiftgenxNegate",
		"SwiftgenxNoArgs",
		"SwiftgenxSelect",
		"SwiftgenxSevenInts",
		// B4: an inout beside an ordinary parameter, so the plan places
		// an address in x0 and a value in x1.
		"SwiftinoutxAddTo",
		"SwiftinoutxReplaceTracker",
		"SwiftstringxChecksum",
		"SwiftstringxMakeBridged",
		"SwiftstringxMakeLong",
		"SwiftstringxUTF8Count",
		"SwiftwitnessxCallThree",
		// T1b. One generic declaration, two substitutions, two methods.
		// The types are in the name because they are what tells the two
		// apart, and because nothing in the interface chose them: the
		// generator was given them in fixtureSubstitutions.
		// Static surface (docs/specs/static-surface-by-metadata-2026-09-02.md).
		"SwiftwitnessyImplChainedOnImpl",
		"T1bxLayoutCodeOfIntT1bxWide",
		"T1bxLayoutCodeOfT1bxWideInt",
		"T1cxHeldUnitOfT1cxBoxOfT1cxElem",
		"T1cxLayoutSizeOfInt",
		"T1cxLayoutSizeOfT1cxBoxOfInt",
		"T1cxLayoutSizeOfT1cxBoxOfT1cxBoxOfInt",
		"T1cxLayoutSizeOfT1cxBoxOfT1cxElem",
		"T1cxLayoutSizeOfT1cxElem",
		"T1cxLayoutSizeOfT1cxPairOfIntT1cxElem",
		"T1cxLayoutSizeOfT1cxPairOfT1cxElemInt",
		"T1cxUnitOfT1cxBoxOfT1cxElem",
		"T1cxUnitOfT1cxElem",
		"T2axCall",
		"T2axCallObjC",
		"T2axGoneCount",
		"T2axMakeBoxed",
		"T2axMakeCustom",
		"T2axMakeInline",
		"T2axMakeWeak",
		"T2axMakeWitnessThree",
		"T2axResetCount",
		"T2bxOpaqueDirect",
		"T2bxOpaqueIndirect",
		"T2bxOpaqueOwned",
		// The static-getter path: a get-only static property of a
		// non-generic struct is bound at top level, named for its type and
		// then its own name.
		"T2bxOrderAT2bxTag",
		"T2bxOrderBT2bxTag",
		// T3 added eight top-level oracles beside the subscripts and key
		// paths: Swift's own answer for each subscript get and set, which
		// the Go-driven calls are compared against.
		"T3xCoroGet",
		"T3xIndexedGet",
		"T3xIndexedSet",
		"T3xKeyedGet",
		"T3xKeyedSet",
		"T3xPairGet",
		"T3xPairSet",
		"T3xReadOnlyGet",
		// Double? and Float? static members: the optional-float argument
		// builder's round-trip witness (docs/specs/optfloat-prop-2026-09-03.md).
		"TlxOptFloatStaticEchoDouble",
		"TlxOptFloatStaticEchoFloat",
		"TlxOptFloatStaticTagDouble",
		"TlxOptFloatStaticTagFloat",
		// B4's resilient-struct inout. The binding takes the handle
		// itself rather than a pointer to a Go word, because the value
		// it addresses is Swift's.
		"UpdatePointInout",
		"VariadicSum",
		"WrapOptionalInt",
	}
	var got []string
	for _, b := range res.Bound {
		got = append(got, b.GoName)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("bound %v\n  want %v", got, want)
	}
	var receivers []string
	for _, receiver := range res.Receivers {
		receivers = append(receivers, receiver.GoName)
	}
	var accepted []string
	for _, receiver := range res.Receivers {
		members := []string{}
		for _, method := range receiver.Methods {
			// An overload set is several methods of one Swift name,
			// so the selector is what names the member here: two
			// entries reading "method=e1xOverloaded" would be one
			// binding reported twice.
			members = append(members, "method="+method.SwiftName+"("+swiftSelector(method.Labels)+")")
		}
		for _, property := range receiver.Properties {
			members = append(members, "property="+property.Name)
		}
		accepted = append(accepted, receiver.TypeName+":"+strings.Join(members, ","))
	}
	// E1xHost carries five members written in five separate extension
	// blocks, two of which are one overload set; the selector after each
	// name is what tells those two apart. G1mHolder's property stood
	// refused while the wrapper carried at most one method, because its two
	// methods take struct parameters and the second one disqualified the
	// whole type rather than itself.
	if len(accepted) != len(res.Receivers) || len(accepted) == 0 {
		t.Errorf("accepted receiver members = %q", accepted)
	}
	wantIdentities := []string{
		"swiftfixture.ResilientPoint.x.getter",
		"swiftfixture.ResilientPoint.y.getter",
		"swiftfixture.ResilientPoint.init(x: Swift.Int, y: Swift.Int)",
		"swiftfixture.ResilientPoint.sum.getter",
		"swiftfixture.ResilientLargeStruct.a.getter",
		"swiftfixture.ResilientLargeStruct.b.getter",
		"swiftfixture.ResilientLargeStruct.c.getter",
		"swiftfixture.ResilientLargeStruct.d.getter",
		"swiftfixture.ResilientLargeStruct.e.getter",
		"swiftfixture.ResilientLargeStruct.init(a: Swift.Int, b: Swift.Int, c: Swift.Int, d: Swift.Int, e: Swift.Int)",
		"swiftfixture.ResilientLargeStruct.total.getter",
		"swiftfixture.NonTrivialValue.val.getter",
		// K8: getters on an init-less struct the generator binds as an
		// OwnedValue, accepted by the owned-value post-pass rather than
		// by a receiver binding.
		"swiftfixture.OvxReport.total.getter",
		"swiftfixture.OvxReport.label.getter",
		"swiftfixture.OvxReport.odd.getter",
		"swiftfixture.OvxReport.scaled.getter",
		"swiftfixture.NonTrivialValue.init(val: Swift.Int)",
		"swiftfixture.AccS1.a.getter",
		"swiftfixture.AccS1.init(a: Swift.Int)",
		"swiftfixture.AccS1.weighted:=Swift.Int#false->Swift.Int",
		"swiftfixture.AccS2.a.getter",
		"swiftfixture.AccS2.b.getter",
		"swiftfixture.AccS2.init(a: Swift.Int, b: Swift.Int)",
		"swiftfixture.AccS3.a.getter",
		"swiftfixture.AccS3.b.getter",
		"swiftfixture.AccS3.c.getter",
		"swiftfixture.AccS3.init(a: Swift.Int, b: Swift.Int, c: Swift.Int)",
		"swiftfixture.AccS4.a.getter",
		"swiftfixture.AccS4.b.getter",
		"swiftfixture.AccS4.c.getter",
		"swiftfixture.AccS4.d.getter",
		"swiftfixture.AccS4.init(a: Swift.Int, b: Swift.Int, c: Swift.Int, d: Swift.Int)",
		"swiftfixture.AccS5.a.getter",
		"swiftfixture.AccS5.b.getter",
		"swiftfixture.AccS5.c.getter",
		"swiftfixture.AccS5.d.getter",
		"swiftfixture.AccS5.e.getter",
		"swiftfixture.AccS5.init(a: Swift.Int, b: Swift.Int, c: Swift.Int, d: Swift.Int, e: Swift.Int)",
		"swiftfixture.AccS5.weighted:=Swift.Int#false->Swift.Int",
		"swiftfixture.AccComputed.base.getter",
		"swiftfixture.AccComputed.v.getter,setter",
		"swiftfixture.AccComputed.init(base: Swift.Int)",
		"swiftfixture.AccClass.sealed.getter",
		"swiftfixture.AccClass.init(open: Swift.Int, sealed: Swift.Int)",
		"swiftfixture.AccCoro.storage.getter",
		"swiftfixture.AccCoro.init(storage: Swift.Int)",
		"swiftfixture.SwiftwitnessyNonConformer.base.getter",
		"swiftfixture.SwiftwitnessyNonConformer.init(base: Swift.Int)",
		// G1mHolder stood refused while a wrapper carried at most one
		// method: its two methods take struct parameters neither of
		// which is bound, and the second one disqualified the type.
		"swiftfixture.G1mHolder.base.getter",
		"swiftfixture.G1mHolder.init(base: Swift.Int)",
		// T1b appended T1bxWide at the end of the fixture, so its
		// members are the last receiver members and no existing index
		// moved.
		"swiftfixture.T1bxWide.a.getter",
		"swiftfixture.T1bxWide.b.getter",
		"swiftfixture.T1bxWide.c.getter",
		"swiftfixture.T1bxWide.init(a: Swift.Int, b: Swift.Int, c: Swift.Int)",
		"swiftfixture.T1cxElem.base.getter",
		"swiftfixture.T1cxElem.extra.getter",
		"swiftfixture.T1cxElem.more.getter",
		"swiftfixture.T1cxElem.init(base: Swift.Int, extra: Swift.Int, more: Swift.Int)",
		"swiftfixture.T1cxPlain.base.getter",
		"swiftfixture.T1cxPlain.init(base: Swift.Int)",
		// The seven T3 nominals whose initializer binds. Each contributes
		// the stored property whose getter resolves and the initializer
		// that builds one; their subscripts are refused and appear in the
		// ledger, not here.
		"swiftfixture.T3xIndexed.base.getter",
		"swiftfixture.T3xIndexed.init(base: Swift.Int)",
		"swiftfixture.T3xCoroSub.storage.getter",
		"swiftfixture.T3xCoroSub.init(storage: Swift.Int)",
		"swiftfixture.T3xReadOnlySub.base.getter",
		"swiftfixture.T3xReadOnlySub.init(base: Swift.Int)",
		"swiftfixture.T3xVariadicSub.base.getter",
		"swiftfixture.T3xVariadicSub.init(base: Swift.Int)",
		"swiftfixture.T3xStringSub.base.getter",
		"swiftfixture.T3xStringSub.init(base: Swift.Int)",
		"swiftfixture.T3xBox.v.getter",
		"swiftfixture.T3xBox.init(v: Swift.Int)",
		"swiftfixture.T3xPacked.n.getter",
		"swiftfixture.T3xPacked.init(lo: Swift.Int, hi: Swift.Int, n: Swift.Int)",
		// E1. E1xHost is the extension-member host: its body declares
		// the property and the initializer, and five separate extension
		// blocks declare the methods below, one of which
		// @_originallyDefinedIn moves to E1xMoved.
		"swiftfixture.E1xHost.n.getter",
		"swiftfixture.E1xHost.init(n: Swift.Int)",
		// The five extension members of E1xHost. e1xOverloaded is one
		// Swift name and two signatures, and both are bound: an overload
		// set resolved by base name alone would pick one arbitrarily.
		"swiftfixture.ext:E1xHost.e1xSameModule->Swift.Int",
		"swiftfixture.ext:E1xHost.e1xQualifiedSubject->Swift.Int",
		"swiftfixture.ext:E1xHost.e1xOverloaded:a=Swift.Int#false->Swift.Int",
		"swiftfixture.ext:E1xHost.e1xOverloaded:a=Swift.Int#false:b=Swift.Int#false->Swift.Int",
		"swiftfixture.ext:E1xHost.e1xOverloaded:a=Swift.Int#false:s=Swift.String#false->Swift.Int",
		"swiftfixture.ext:E1xHost.e1xMovedMember->Swift.Int",
		// E1xMovedStruct is the non-extension override subject, which is
		// the modal shape in the 27.0 SDK: the whole struct is moved, so
		// its metadata, its initializer and both its members mangle in
		// E1xMoved.
		"swiftfixture.E1xMovedStruct.v.getter",
		"swiftfixture.E1xMovedStruct.init(v: Swift.Int)",
		"swiftfixture.E1xMovedStruct.e1xMovedTwice->Swift.Int",

		// D1. D1xFinalBox is a final class, so its method exports its
		// own direct symbol and no dispatch thunk; the receiver rule
		// already admitted a final class and the fixture had no
		// unencumbered one until now. This is the direct/final-class
		// route, and it is the only one of D1's four that a generated
		// binding takes.
		"swiftfixture.D1xFinalBox.seed.getter",
		"swiftfixture.D1xFinalBox.init(seed: Swift.Int)",
		"swiftfixture.D1xFinalBox.code:=Swift.Int#false->Swift.Int",
		"swiftfixture.F2xPoint.x.getter",
		"swiftfixture.F2xPoint.y.getter",
		"swiftfixture.F2xPoint.init(x: Swift.Int, y: Swift.Int)",
		"swiftfixture.F2xPoint.code.getter",
		"swiftfixture.F2xModel.code.getter",
		"swiftfixture.F2xModel.init(code: Swift.Int)",
		"swiftfixture.F2xModel.value.getter",
		"swiftfixture.F2xBox.init(v: Swift.Int)",
		"swiftfixture.F2xBox.value.getter",
		"swiftfixture.F2xBox.step:=Swift.Int#false->Swift.Int",
		"swiftfixture.F2xBox.stepGated:=Swift.Int#false->Swift.Int",
		"swiftfixture..add:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..getDestroyCount->Swift.Int",
		"swiftfixture..makeTwoTuple:=Swift.Int#false:=Swift.Int#false->Swift.Int->Swift.Int",
		"swiftfixture..makeThreeTuple:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int->Swift.Int->Swift.Int",
		// B4. The identity spelling is unchanged by admission: the
		// #true suffix has always recorded the inout flag, so this line
		// moved from the refused list to this one with the same text.
		"swiftfixture..incrementScalarInout:=Swift.Int#true",
		// B4, the second pointee. ResilientPoint is a resilient struct,
		// so the value is not copied into a buffer this frame owns: the
		// handle already holds storage Swift initialized, and that
		// address is what the callee writes through.
		"swiftfixture..updatePointInout:=swiftfixture.ResilientPoint#true:dx=Swift.Int#false:dy=Swift.Int#false",
		"swiftfixture..wrapOptionalInt:=Swift.Int64#false->Swift.Int64?",
		"swiftfixture..processEnum:=swiftfixture.SimpleEnum#false->swiftfixture.SimpleEnum",
		"swiftfixture..sumEightArgs:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..mixIntDoubleFloat:=Swift.Int#false:=Swift.Double#false:=Swift.Float#false->Swift.Double",
		"swiftfixture..returnDouble:=Swift.Double#false:=Swift.Double#false->Swift.Double",
		"swiftfixture..returnFPTuple:=Swift.Double#false:=Swift.Double#false->Swift.Double->Swift.Double",
		"swiftfixture..processSIMD:=Swift.SIMD4<Swift.Float>#false->Swift.SIMD4<Swift.Float>",
		// T2a. callExistential stood among the refusals until the
		// existential container was measured; it is bound now, and its
		// payload is a trivial inline one, so it is the ledger movement
		// and the differential evidence rather than the ownership
		// evidence. See "## Changed expectations" in the T2a record.
		"swiftfixture..callExistential:=any swiftfixture.CustomValueProtocol#false->Swift.Int",
		"swiftfixture..makeIntArray:=Swift.Int#false->[Swift.Int]",
		"swiftfixture..swiftarrayxSumInts:=[Swift.Int]#false->Swift.Int",
		"swiftfixture..swiftarrayxCountAndFirst:=[Swift.Int]#false->Swift.Int->Swift.Int",
		"swiftfixture..swiftarrayxLiveTrackers->Swift.Int",
		"swiftfixture..b3cxSumDoubles:=[Swift.Double]#false->Swift.Double",
		"swiftfixture..b3cxScaleFloats:=[Swift.Float]#false->[Swift.Float]",
		"swiftfixture..b3cxAppendedCopy:=[Swift.Int]#false:=Swift.Int#false->[Swift.Int]",
		"swiftfixture..b3cxUniqueAppendKeepsBuffer:=Swift.Int#false->Swift.Bool",
		"swiftfixture..b3cxSharedAppendMovesBuffer:=Swift.Int#false->Swift.Bool",
		"swiftfixture..abiSumEightInts:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..abiSumTwelveInts:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..abiNinthInt:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..abiReturnFloat:=Swift.Float#false:=Swift.Float#false->Swift.Float",
		"swiftfixture..abiReturnDouble:=Swift.Double#false:=Swift.Double#false->Swift.Double",
		"swiftfixture..abiSumTenDoubles:=Swift.Double#false:=Swift.Double#false:=Swift.Double#false:=Swift.Double#false:=Swift.Double#false:=Swift.Double#false:=Swift.Double#false:=Swift.Double#false:=Swift.Double#false:=Swift.Double#false->Swift.Double",
		"swiftfixture..abiMixIntsAndDoubles:=Swift.Int#false:=Swift.Double#false:=Swift.Int#false:=Swift.Float#false:=Swift.Int#false:=Swift.Double#false->Swift.Double",
		"swiftfixture..abiSpillIntsWithDoubles:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Double#false:=Swift.Double#false->Swift.Double",
		"swiftfixture..abiScaleSIMD4:=Swift.SIMD4<Swift.Float>#false->Swift.SIMD4<Swift.Float>",
		"swiftfixture..abiMakeDoublePair:=Swift.Double#false:=Swift.Double#false->Swift.Double->Swift.Double",
		"swiftfixture..swiftstringxUTF8Count:=Swift.String#false->Swift.Int",
		"swiftfixture..swiftstringxChecksum:=Swift.String#false->Swift.Int",
		"swiftfixture..swiftstringxMakeLong:=Swift.Int#false->Swift.String",
		"swiftfixture..swiftstringxMakeBridged->Swift.String",
		// B4. Both were refused as throws-unmeasured; both keep their
		// spelling.
		"swiftfixture..swifterrorxNative:=Swift.Int#false->Swift.Int",
		"swiftfixture..swifterrorxLocalized:=Swift.Int#false->Swift.Int",
		"swiftfixture..swiftwitnessxCallThree:=any swiftfixture.SwiftwitnessxThree#false->Swift.Int->Swift.Int->Swift.Int",
		"swiftfixture..swiftgenxNoArgs->Swift.Int",
		"swiftfixture..swiftgenxAdd:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..swiftgenxNegate:=Swift.Int#false->Swift.Int",
		"swiftfixture..swiftgenxIsPositive:=Swift.Int#false->Swift.Bool",
		"swiftfixture..swiftgenxSelect:=Swift.Int#false:flag=Swift.Bool#false->Swift.Int",
		"swiftfixture..swiftgenxBools:=Swift.Bool#false:=Swift.Bool#false->Swift.Bool",
		"swiftfixture..swiftgenxSevenInts:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..swiftaccxReadS1a:=swiftfixture.AccS1#false->Swift.Int",
		"swiftfixture..swiftaccxReadS2b:=swiftfixture.AccS2#false->Swift.Int",
		"swiftfixture..swiftaccxReadS3c:=swiftfixture.AccS3#false->Swift.Int",
		"swiftfixture..swiftaccxReadS4d:=swiftfixture.AccS4#false->Swift.Int",
		"swiftfixture..swiftaccxReadS5e:=swiftfixture.AccS5#false->Swift.Int",
		"swiftfixture..swiftaccxReadF1a:=swiftfixture.AccF1#false->Swift.Int",
		"swiftfixture..swiftaccxReadF5e:=swiftfixture.AccF5#false->Swift.Int",
		"swiftfixture..swiftaccxReadComputedV:=swiftfixture.AccComputed#false->Swift.Int",
		"swiftfixture..swiftaccxReadComputedBase:=swiftfixture.AccComputed#false->Swift.Int",
		"swiftfixture..swiftaccxClassDeinitCount->Swift.Int",
		"swiftfixture..dictionaryLookup:=[Swift.Int : Swift.Int]#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..setContains:=Swift.Set<Swift.Int>#false:=Swift.Int#false->Swift.Bool",
		"swiftfixture..variadicSum:=Swift.Int...#false->Swift.Int",
		// T2b. makeOpaqueValue has stood refused since the fixture was
		// written; the opaque type descriptor is what admits it, and
		// its underlying type is not in its signature.
		"swiftfixture.ObjCBox.objcPing:=Swift.Int#false->Swift.Int",
		// D2b-2. The identity keeps the interface's own spelling of the
		// parameter, which is where @convention(block) lives: the
		// attribute is not a parameter modifier the parser strips, it
		// is part of the type, and it is what makes this one word
		// rather than the two a thick Swift closure travels in.
		// @escaping is absent because it IS a modifier and is stripped,
		// the same way it is for the C2c escaping-closure identities.
		"swiftfixture..callObjCBlock:=@convention(block) (Swift.Int) -> Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..makeOpaqueValue:=Swift.Int#false->some swiftfixture.CustomValueProtocol",
		"swiftfixture..b2xPairSum:=swiftfixture.AccF2#false->Swift.Int",
		"swiftfixture..b2xMakeQuad:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->swiftfixture.AccF4",
		"swiftfixture..b2xMakeQuint:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->swiftfixture.AccF5",
		"swiftfixture..b2xSpillNarrow:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int8#false:=Swift.Int16#false->Swift.Int",
		"swiftfixture..b2xSumNineFloats:=Swift.Float#false:=Swift.Float#false:=Swift.Float#false:=Swift.Float#false:=Swift.Float#false:=Swift.Float#false:=Swift.Float#false:=Swift.Float#false:=Swift.Float#false->Swift.Float",
		"swiftfixture..b2xSumMixedOverflow:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int8#false:=Swift.Int16#false->Swift.Int",
		"swiftfixture..b2xTakeF2:=swiftfixture.AccF2#false->Swift.Int",
		"swiftfixture..b2xRetF4:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->swiftfixture.AccF4",
		"swiftfixture..b2xRetF5:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->swiftfixture.AccF5",
		"swiftfixture..g1mxSumInts:=[Swift.Int]#false->Swift.Int",
		"swiftfixture..g1mxEchoInts:=[Swift.Int]#false->[Swift.Int]",
		"swiftfixture..g1mxThreeArrays:=[Swift.Int]#false:=[Swift.Int]#false:=[Swift.Int]#false->Swift.Int",
		"swiftfixture..g1mxOptionalInt:=Swift.Int?#false->Swift.Int?",
		"swiftfixture..g1mxCountPairs:=[Swift.String : Swift.Int]#false->Swift.Int",
		"swiftfixture..g1mxCountSet:=Swift.Set<Swift.Int>#false->Swift.Int",
		"swiftfixture..g1mxScaleVector:=Swift.SIMD4<Swift.Float>#false->Swift.SIMD4<Swift.Float>",
		"swiftfixture..g1mxPairSumPair:=swiftfixture.AccF2#false:=swiftfixture.AccF2#false->Swift.Int",
		"swiftfixture..g1mxEchoPair:=swiftfixture.AccF2#false->swiftfixture.AccF2",
		"swiftfixture..g1mxMixedRun:=swiftfixture.AccF2#false:=swiftfixture.AccF2#false:=swiftfixture.AccF4#false->Swift.Int",
		"swiftfixture..g1mxThreeStrings:=Swift.String#false:=Swift.String#false:=Swift.String#false->Swift.Int",
		"swiftfixture..b2vxMixVector:=Swift.Double#false:=Swift.SIMD4<Swift.Float>#false:=Swift.Double#false->Swift.Double",
		"swiftfixture..b2vxScaleWithBias:=Swift.Double#false:=Swift.SIMD4<Swift.Float>#false->Swift.SIMD4<Swift.Float>",
		"swiftfixture..b3axSpareTag:=swiftfixture.SimpleEnum?#false->Swift.Int",
		"swiftfixture..b3axMakeSpare:=Swift.Int#false->swiftfixture.SimpleEnum?",
		"swiftfixture..b3axOptionalBool:=Swift.Bool?#false->Swift.Bool?",
		"swiftfixture..b3axMixOptional:=Swift.Int#false:=Swift.Int64?#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..b3axBoxOptional:=swiftfixture.AccF1?#false->swiftfixture.AccF1?",
		"swiftfixture..b3axEnumRoundTrip:=swiftfixture.SimpleEnum#false->swiftfixture.SimpleEnum",
		"swiftfixture..b3bxScalarCount:=Swift.String#false->Swift.Int",
		"swiftfixture..b3bxEcho:=Swift.String#false->Swift.String",
		"swiftfixture..b3bxWrap:=Swift.String#false->Swift.String",
		"swiftfixture..b3bxMixString:=Swift.Int#false:=Swift.String#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..b3dxCountPairs:=[Swift.String : Swift.Int]#false->Swift.Int",
		"swiftfixture..b3dxCountIntPairs:=[Swift.Int : Swift.Double]#false->Swift.Int",
		"swiftfixture..b3dxValueForKey:=[Swift.String : Swift.Int]#false:=Swift.String#false->Swift.Int",
		"swiftfixture..b3dxTextForKey:=[Swift.String : Swift.String]#false:=Swift.String#false->Swift.String",
		"swiftfixture..b3dxUpsertCount:=[Swift.String : Swift.Int]#false:=Swift.String#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..b3dxUpsertValue:=[Swift.String : Swift.Int]#false:=Swift.String#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..b3dxMixPairs:=Swift.Int#false:=[Swift.String : Swift.Int]#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..b3dxCountSet:=Swift.Set<Swift.Int>#false->Swift.Int",
		"swiftfixture..b3dxSumSet:=Swift.Set<Swift.Int>#false->Swift.Int",
		"swiftfixture..b3dxCountTexts:=Swift.Set<Swift.String>#false->Swift.Int",
		"swiftfixture..b3dxInsertCount:=Swift.Set<Swift.Int>#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..b3dxMixSet:=Swift.Int#false:=Swift.Set<Swift.Int>#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..b3exFoldVariadic:=Swift.Int...#false->Swift.Int",
		"swiftfixture..b3exFoldLabelled:values=Swift.Double...#false->Swift.Double",
		"swiftfixture..b3exMixVariadic:=Swift.Int#false:=Swift.Int...#false:tail=Swift.Int#false->Swift.Int",
		"swiftfixture..b3exEchoVariadic:=Swift.Int...#false->[Swift.Int]",
		"swiftfixture..c1axApplyInt:=(Swift.Int) -> Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..c1axMixClosure:=Swift.Int#false:=(Swift.Int) -> Swift.Int#false:tail=Swift.Int#false->Swift.Int",
		"swiftfixture..c1axApplyTwice:=(Swift.Int) -> Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..c1axStoreEscaping:=(Swift.Int) -> Swift.Int#false->Swift.Int",
		"swiftfixture..c2cxInstall:=(Swift.Int) -> Swift.Int#false->Swift.Int",
		"swiftfixture..c2cxCall:=Swift.Int#false->Swift.Int",
		"swiftfixture..c2cxClear->Swift.Int",
		"swiftfixture..c2cxCallOnForeignThread:=Swift.Int#false->Swift.Int",
		"swiftfixture..c2cxInstallNullary:=() -> Swift.Int#false->Swift.Int",
		"swiftfixture..c2cxCallNullary->Swift.Int",
		"swiftfixture..c2cxClearNullary->Swift.Int",
		// One declaration, two substitutions, one accepted identity:
		// the ledger counts declarations and the substitutions are call
		// sites of the one it counted.
		"swiftfixture..t1bxLayoutCode:=A#false:=B#false->Swift.Int",
		// T1c. Seven substitutions of t1cxLayoutSize, two of
		// t1cxUnit and one of t1cxHeldUnit, and three accepted
		// identities: the ledger counts declarations, and the metadata
		// instantiations and the conformance acquisitions are call
		// sites of the three it counted.
		"swiftfixture..t1cxLayoutSize:=T.Type#false->Swift.Int",
		"swiftfixture..t1cxUnit:=T.Type#false->Swift.Int",
		"swiftfixture..t1cxHeldUnit:=H.Type#false->Swift.Int",
		// T2a. The counter the ownership gate reads, the three factories
		// that produce a container of T2axValue -- one inline payload, one
		// boxed by width and one boxed at the inline candidate's own size
		// -- the call that takes one, and the two factories that let the
		// pre-existing existential parameters be called at all.
		"swiftfixture..t2axGoneCount->Swift.Int",
		"swiftfixture..t2axResetCount->Swift.Int",
		"swiftfixture..t2axMakeInline:=Swift.Int#false->any swiftfixture.T2axValue",
		"swiftfixture..t2axMakeBoxed:=Swift.Int#false->any swiftfixture.T2axValue",
		"swiftfixture..t2axMakeWeak:=Swift.Int#false->any swiftfixture.T2axValue",
		"swiftfixture..t2axCall:=any swiftfixture.T2axValue#false->Swift.Int",
		"swiftfixture..t2axMakeCustom:=Swift.Int#false->any swiftfixture.CustomValueProtocol",
		"swiftfixture..t2axMakeWitnessThree:=Swift.Int#false->any swiftfixture.SwiftwitnessxThree",
		// D2b-3. `any T2axObjC` is not the forty-byte opaque container
		// the other existentials travel as the address of: an @objc
		// protocol emits no descriptor and carries no witness table, so
		// the value is ONE word holding an object reference. It stood
		// among the refusals until the delegate route realized that
		// object from Go -- objc_allocateClassPair, class_addMethod, one
		// purego callback per requirement -- so the refusal is satisfied
		// rather than dropped. It is the only identity this slice gains,
		// and the @objc shapes the route still declines are pinned in
		// TestT2aRefusals.
		"swiftfixture..t2axCallObjC:=any swiftfixture.T2axObjC#false->Swift.Int",
		// T2b's provenance trio: three signatures identical apart from
		// their names, whose underlying types differ in name, size,
		// residency and triviality. Nothing but the descriptor tells
		// them apart.
		"swiftfixture..t2bxOpaqueDirect:=Swift.Int#false->some swiftfixture.CustomValueProtocol",
		"swiftfixture..t2bxOpaqueIndirect:=Swift.Int#false->some swiftfixture.CustomValueProtocol",
		"swiftfixture..t2bxOpaqueOwned:=Swift.Int#false->some swiftfixture.CustomValueProtocol",
		// Two static property getters, which the static-getter path binds
		// at top level: a static member has no receiver value, so it is not
		// a member of a receiver wrapper.
		"swiftfixture.T2bxOrderA.t2bxTag.getter",
		"swiftfixture.T2bxOrderB.t2bxTag.getter",
		// The T3 oracles: Swift's own answer for each subscript get and
		// set, which every Go-driven subscript answer is compared against.
		"swiftfixture..t3xIndexedGet:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..t3xIndexedSet:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..t3xKeyedGet:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..t3xKeyedSet:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..t3xPairGet:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..t3xPairSet:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..t3xCoroGet:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..t3xReadOnlyGet:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		// The simplest non-extension override subject: a top-level
		// function whose symbol names E1xMoved.
		// B4's non-trivial pointee. The differential constructs the value
		// through NewNonTrivialValue and observes it through Val; the
		// fixture-owned B4 gate reads the destroy counter.
		"swiftfixture..swiftinoutxReplaceTracker:=swiftfixture.NonTrivialValue#true:val=Swift.Int#false",
		// Other B4 fixture additions. swifterrorxVoid and
		// swifterrorxVoidCounted have no result at all in their
		// identity, which is what a Void declaration looks like here.
		"swiftfixture..swiftinoutxAddTo:=Swift.Int#true:amount=Swift.Int#false",
		"swiftfixture..swifterrorxVoid:=Swift.Int#false",
		"swiftfixture..swifterrorxVoidCounted:=Swift.Int#false",
		"swiftfixture..swifterrorxBoxed:=Swift.Int#false->Swift.Int",
		"swiftfixture..swifterrorxBoxedDeinits->Swift.Int",
		"swiftfixture..e1xMovedFree:=Swift.Int#false->Swift.Int",
		// A1. The four async bindings and the four synchronous readers
		// beside them. a1xVoid, a1xYieldThread and asyncDouble are not
		// here: each is refused, by name, in the refusal census below.
		"swiftfixture..a1xWrap:=Swift.Int#false->Swift.Int",
		"swiftfixture..a1xYield:=Swift.Int#false->Swift.Int",
		"swiftfixture..a1xReadVoidCount->Swift.Int",
		"swiftfixture..a1xThrows:=Swift.Int#false->Swift.Int",
		"swiftfixture..a1xBoxedDeinits->Swift.Int",
		"swiftfixture..a1xCancelPoll:=Swift.Int#false->Swift.Int",
		"swiftfixture..a1xReadLastBodyThread->Swift.Int",
		"swiftfixture..a1xBodyRanOnThisThread->Swift.Bool",
		"swiftfixture..f2xPoint:=Swift.Int#false:=Swift.Int#false->swiftfixture.F2xPoint",
		"swiftfixture..f2xPointYield:=Swift.Int#false:=Swift.Int#false->swiftfixture.F2xPoint",
		"swiftfixture..f2xPointThrows:=Swift.Int#false:=Swift.Int#false->swiftfixture.F2xPoint",
		"swiftfixture.ext:F2xModel.specialize:seed=Swift.Int#false:scale=Swift.Int#false->swiftfixture.F2xModel",
		"swiftfixture..f2xDefaults:=Swift.Int#false:b=Swift.Int#false->Swift.Int",
		"swiftfixture.F2xBox.hold.getter",
		"swiftfixture..f2xBoxOpenGate->Swift.Int",
		"swiftfixture..f2xBoxCloseGate->Swift.Int",
		"swiftfixture..f2xBoxEntered->Swift.Int",
		"swiftfixture..f2xBoxResetEntered->Swift.Int",
		"swiftfixture..f2xBoxDeinits->Swift.Int",
		"swiftfixture..f2xBoxStepBySwift:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		// D2b-1. The second of the two @objc class methods bound
		// through a derived Objective-C selector plan; the first,
		// ObjCBox.objcPing, sits at its own declaration index above.
		// There are two rather than one because the route is a shape
		// rule: objcPing's selector needs no label fold and d2bxAdd's
		// does, and refusing the first to keep the count at one would
		// be a name exception.
		"swiftfixture.D2bxObjCBox.d2bxAdd:to=Swift.Int#false:by=Swift.Int#false->Swift.Int",
	}
	var gotIdentities []string
	for _, accepted := range res.Accepted {
		gotIdentities = append(gotIdentities, accepted.Identity)
	}
	if len(gotIdentities) == 0 {
		t.Fatal("accepted identities are empty; the accounting below would pass by finding nothing")
	}
	// Compare the accepted set element-wise against wantIdentities.
	//
	// Until this comparison existed, wantIdentities was built and then
	// discarded with "_ = wantIdentities", and the only surviving check was
	// len(gotIdentities) != len(res.Accepted) -- a tautology, since
	// gotIdentities is appended one entry per res.Accepted. A count cannot
	// see a swap, and a count that is its own source cannot see anything at
	// all: any declaration dropped, added, or exchanged for another passed
	// silently. The D2b selector-route-order mutation escaped through it.
	//
	// The comparison is order-insensitive on purpose. Declaration order is
	// the parser's business and is asserted elsewhere by index; what belongs
	// here is membership, so that a reordering does not fail this gate for
	// the wrong reason while a substitution still does.
	//
	// It asserts CONTAINMENT, not equality. Measured at the time this was
	// written, all 271 frozen identities are present and the accepted set
	// holds 86 more. Whether wantIdentities was ever the complete accepted
	// set is not established -- it may always have been a curated subset --
	// so requiring equality would assert a completeness property no record
	// supports. Containment is what closes the vacuity: any frozen identity
	// dropped or exchanged for another now fails. The 86 are reported as a
	// log line so the number cannot drift unseen, and settling whether this
	// list should be exhaustive is left as a named open question rather than
	// decided by whichever assertion happened to be easier to write.
	wantSet := make(map[string]bool, len(wantIdentities))
	for _, id := range wantIdentities {
		wantSet[id] = true
	}
	gotSet := make(map[string]bool, len(gotIdentities))
	for _, id := range gotIdentities {
		gotSet[id] = true
	}
	var missing, unexpected []string
	for _, id := range wantIdentities {
		if !gotSet[id] {
			missing = append(missing, id)
		}
	}
	for _, id := range gotIdentities {
		if !wantSet[id] {
			unexpected = append(unexpected, id)
		}
	}
	sort.Strings(missing)
	sort.Strings(unexpected)
	if len(missing) > 0 {
		t.Errorf("accepted identities missing %d of %d:\n\t%s", len(missing), len(wantIdentities), strings.Join(missing, "\n\t"))
	}
	if len(unexpected) > 0 {
		t.Logf("accepted identities outside the frozen set: %d of %d accepted (recorded, not asserted; see the note above)", len(unexpected), len(gotIdentities))
	}
	const d2bIdentity = "swiftfixture.D2bxObjCBox.d2bxAdd:to=Swift.Int#false:by=Swift.Int#false->Swift.Int"
	d2bAccepted := false
	for _, identity := range gotIdentities {
		if identity == d2bIdentity {
			d2bAccepted = true
			break
		}
	}
	if !d2bAccepted {
		t.Errorf("accepted identities do not contain %s", d2bIdentity)
	} else {
		objcBindingByGoName(t, res, "D2bxObjCBoxD2bxAdd")
	}
	if !strings.Contains(strings.Join(receivers, ","), "AccS1") || !strings.Contains(strings.Join(receivers, ","), "AccS5") {
		t.Errorf("receivers %v, want AccS1 and AccS5", receivers)
	}
	if len(res.Accepted)+len(res.Refused) != len(fixtureDecls) {
		t.Errorf("fixture census lost declarations: %d accepted + %d refused, want %d", len(res.Accepted), len(res.Refused), len(fixtureDecls))
	}
	// Every bound symbol names the module the parser read for that
	// declaration, which is the fixture's own unless @_originallyDefinedIn
	// moved it. The earlier form of this check required "$s12swiftfixture"
	// on every symbol, which is the rule the CoreAI census names as the one
	// that emits a well-formed symbol resolving to nothing; e1xMovedFree is
	// the fixture's witness that it is wrong. The check still has teeth in
	// both directions: it refuses a symbol naming a module no declaration
	// claimed, and it requires at least one that is not the fixture's, so
	// deleting the override handling reddens it rather than satisfying it.
	moved := 0
	for _, b := range res.Bound {
		want := ""
		for i := range fixtureDecls {
			d := &fixtureDecls[i]
			if d.Kind == swiftinterface.KindFunc && d.Name == b.SwiftName && d.Scope == swiftinterface.ScopeTopLevel {
				want = d.ManglingModule
				break
			}
			// A static property is bound at top level too, and its
			// symbol names the module the same way. It is matched
			// separately because it is a member: the declaration is
			// not at top level even though the binding is.
			if b.SelfMetatype && d.Kind == swiftinterface.KindVar && d.IsStatic && d.Name == b.SwiftName {
				want = d.ManglingModule
				break
			}
			// A static async method is bound at top level for the
			// same reason: it has no receiver value. Its
			// declaration is a member, and for one written in an
			// extension ManglingModule is the extension block's,
			// which is the module the symbol names.
			if b.AsyncStatic && d.Kind == swiftinterface.KindFunc && d.IsStatic && d.Name == b.SwiftName {
				want = d.ManglingModule
				break
			}
			// A static method of a struct or an enum likewise
			// (docs/specs/static-surface-by-metadata-2026-09-02.md).
			if b.StaticMethod && d.Kind == swiftinterface.KindFunc && d.IsStatic && d.Name == b.SwiftName {
				want = d.ManglingModule
				break
			}
		}
		if want == "" {
			t.Errorf("%s: no declaration named %q", b.GoName, b.SwiftName)
			continue
		}
		prefix := "$s" + strconv.Itoa(len(want)) + want
		if !strings.HasPrefix(b.Symbol, prefix) {
			t.Errorf("%s: symbol %q does not name module %s", b.GoName, b.Symbol, want)
		}
		if want != "swiftfixture" {
			moved++
		}
	}
	if moved == 0 {
		t.Error("no bound symbol names a module other than swiftfixture; the @_originallyDefinedIn case is not covered")
	}

	if ok, out := runDifferential(t, outDir); !ok {
		t.Fatalf("generated differential test failed:\n%s", out)
	}
}

// TestB4cNonTrivialInOutAdmission pins the generated admission before a
// fixture-owned test imports the generated API. Keeping this separate makes
// an admission mutation an assertion failure; a missing method that merely
// stops the fixture gate compiling is not a caught mutation.
func TestB4cNonTrivialInOutAdmission(t *testing.T) {
	res, _ := generate(t)
	const identity = "swiftfixture..swiftinoutxReplaceTracker:=swiftfixture.NonTrivialValue#true:val=Swift.Int#false"
	var bound, accepted bool
	for _, bind := range res.Bound {
		if bind.GoName == "SwiftinoutxReplaceTracker" {
			bound = true
		}
	}
	for _, declaration := range res.Accepted {
		if declaration.Identity == identity {
			accepted = true
		}
	}
	if !bound || !accepted {
		t.Errorf("non-trivial inout: bound = %t, accepted identity = %t, want both true", bound, accepted)
	}
}

// TestGenerateFixtureRefusals pins the declarations the generator declines and
// the reason each is declined for. The interesting direction is a name
// appearing where it should not: a refusal that quietly becomes a binding is
// the failure this project exists to prevent.
func TestGenerateFixtureRefusals(t *testing.T) {
	res, outDir := generate(t)

	reasons := make(map[string]string)
	for _, r := range res.Refused {
		if _, ok := reasons[r.Name]; !ok {
			reasons[r.Name] = r.Reason
		}
	}
	tests := []struct{ name, want string }{
		{"swiftgenxVoid", "returns Void"},
		// makeIntArray and swiftarrayxSumInts were refused here until
		// B3c measured the Array's one-word representation and its
		// ownership. They are bound now, so those refusals are
		// satisfied rather than dropped; the element types B3c still
		// declines are pinned by name in TestB3cArrayRefusals.
		{"b3cxJoinLengths", "Array of String parameter"},
		{"b3cxSumNested", "Array of Array parameter"},
		{"b3cxSumResilient", "array of the nominal swiftfixture.ResilientPoint: its element stride is not part of its ABI"},
		{"swiftarrayxEchoTrackers", "array of the nominal swiftfixture.SwiftarrayxTracker: its element stride is not part of its ABI"},
		{"g1mxArrayOfPairs", "array of the nominal swiftfixture.AccF2: its element stride is not part of its ABI"},
		{"b3bxTakeSubstring", "unmeasured"},
		{"b3bxTakeOptionalString", "unmeasured"},
		// swifterrorxNative stood here as {"swifterrorxNative",
		// "throwing declaration"} until B4 measured the untyped
		// throw's x21 protocol and its exactly-once release. It is
		// bound now, so that refusal is satisfied rather than dropped;
		// it appears in the accepted-identity list above and in the
		// ledger. The throwing shapes B4 still declines are the
		// entities that are not functions — a throwing initializer's
		// self register carries metadata, and a throwing accessor
		// carries no K in its symbol at all — and typed throws, which
		// is a different ABI. Counter.bump is the throwing method,
		// refused for its receiver. See "## Changed expectations" in
		// the B4 record.
		// Counter.bump is admitted by the explicit non-final throwing
		// thunk allowlist in generate. alternateBump remains refused: the
		// Counter thunk test uses it only as a same-shape semantic alternate.
		{"alternateBump", "dispatch thunk"},
		{"genericIdentity", "generic"},
		{"genericUnspecialized", "generic"},
		// callExistential and swiftwitnessxCallThree stood here as
		// {"callExistential", "no measured Go lowering"} until T2a
		// measured the opaque existential container. They are bound
		// now, so those refusals are satisfied rather than dropped;
		// both appear in the accepted-identity list above and in the
		// ledger, and the existential shapes T2a still declines are the
		// six named below. See "## Changed expectations" in the T2a
		// record.
		{"t2axCallClassOnly", "is class-constrained; its existential is a sixteen-byte class container"},
		{"t2axCallComposition", "is a composition; it carries one witness table per protocol"},
		{"t2axCallAssoc", "has associated type Element"},
		{"t2axCallRefined", "refines swiftfixture.T2axValue"},
		{"t2axCallMarker", "emits no descriptor $s12swiftfixture10T2axMarkerMp"},
		// t2axCallObjC stood here as {"t2axCallObjC", "is @objc; its
		// existential is an Objective-C object reference"} until D2b-3
		// realized the object from Go. It is bound now, so that
		// refusal is satisfied rather than dropped; it appears in the
		// accepted-identity list above and in the ledger, and the
		// @objc shapes the delegate route still declines -- a
		// requirement that takes arguments, and one that is not a
		// method -- are pinned in TestT2aRefusals. See "## Changed
		// expectations" in the D2b-3 record.
		{"t2axCallForeign", "is declared in module Swift, whose protocol declarations this interface does not print"},
		// incrementScalarInout stood here as {"incrementScalarInout",
		// "inout parameter"} until B4 measured the caller's storage.
		//
		// updatePointInout stood here too, as {"updatePointInout",
		// "inout parameter of type swiftfixture.ResilientPoint; only a
		// whole-word integer pointee's storage is measured"}, until
		// B4's second half bound it. That refusal is satisfied rather
		// than dropped: the pointee is a resilient struct, and the
		// answer to the destroy-on-assign question turned out not to
		// be a wider buffer but no buffer at all -- the handle's own
		// storage is handed over in place, so nothing is copied and
		// nothing is written back. It is in the accepted-identity list
		// above and in the ledger.
		//
		// swiftinoutxReplaceTracker stood here until B4's fifth piece.
		// Its private stored class reference is not laid out. The binding
		// instead constructs through the already-bound initializer and
		// observes through the matching Val accessor; the accepted list
		// above pins the same identity this refusal used to carry.
		{"(unnamed deinit)", "deinitializer is not callable from Go"},
		// The static surface record: the receiver path now reports the
		// classifier's own reason for a static property it refused.
		{"deinitCount", "metatype-self: static property of non-final class"},
		// B0 call-plan class coverage: one refused declaration per class the
		// catalogue marked missing. The reason each carries is the stable one
		// its class already used, not a new rule B0 added.
		{"PackedSubword", "only functions are bound"},
		{"packedSubwordSum", "cannot be constructed"},
		// dictionaryLookup and setContains stood here until B3d measured
		// the hashed collections and admitted them. The refusals B3d
		// leaves in their place are b3dxTakeDoubleKeys,
		// b3dxTakeNestedPairs, b3dxTakeOptionalPairs, b3dxEchoPairs and
		// b3dxEchoSet, each named in TestB3dHashedRefusals.
		// variadicSum stood here as {"variadicSum", "variadic
		// parameter"} until B3e measured that Swift passes a variadic
		// as one Array and lowered it through the Array path. It is
		// bound now, so the refusal is satisfied rather than dropped;
		// it appears in the accepted-identity list above and in the
		// ledger. The variadics B3e still declines are these two, each
		// refused for its element rather than for the ellipsis.
		{"b3exCountBytes", "variadic of Swift.UInt8"},
		{"b3exJoinVariadic", "variadic of Swift.String"},
		{"ObjCBox", "only functions are bound"},
		// objcPing stood here as {"objcPing", "non-final class method"}
		// until D2b-1 gave the generator the Objective-C selector route.
		// D1 had put it on that string, and the string is still true of
		// the SWIFT entry point: objcPing exports three symbols and the
		// only global one is the dispatch thunk. It was never true of a
		// message send, which reaches the method through the class's
		// method list and does not consult final-ness. The @objc reason
		// at swiftinterface.go:2455 was reached by the classifier all
		// along and overridden here; D2b-1 reversed that precedence, so
		// the refusal is satisfied rather than dropped and objcPing
		// appears in the accepted-identity list above. See "## Changed
		// expectations" in the D2b-1 record.
		// callObjCBlock stood here as {"callObjCBlock", "a block must be
		// fabricated"} until D2b-2 fabricated one. The classifier's
		// reason -- "a block must be fabricated with its descriptor" --
		// was a statement about what this generator could not do, and
		// it now describes what it does: swiftobjc writes the literal,
		// the descriptor and both helpers, and the block travels as one
		// word. The refusal is satisfied rather than dropped, and
		// callObjCBlock appears in the accepted-identity list above.
		// See "## Changed expectations" in the D2b-2 record.
		{"readKeyPath", "key path parameter"},
		// swiftclosurexEscapingNative stood here as
		// {"swiftclosurexEscapingNative", "function-type parameter"}
		// until C2c measured the escaping thick closure and admitted
		// it as a parameter. Its parameter is no longer what refuses
		// it; its result is, because it returns a function. The
		// refusal is narrowed rather than dropped. See "## Changed
		// expectations" in the C2c record.
		{"swiftclosurexEscapingNative", "returns a function"},
		{"asyncDouble", "async signature"},
		{"mainActorIdentity", "actor-isolated declaration"},
		// makeOpaqueValue stood here as {"makeOpaqueValue", "no measured
		// Go lowering"} until T2b read the opaque type descriptor. It is
		// bound now, so the refusal is satisfied rather than dropped; it
		// appears in the accepted-identity list above and in the ledger.
		// The opaque shapes T2b still declines are the five below, each
		// produced by a declaration of the fixture. See "## Changed
		// expectations" in the T2b record.
		{"t2bxOpaqueAssoc", "has associated type Element; the underlying type is in the descriptor and its associated type is not"},
		{"t2bxOpaqueRefined", "refines swiftfixture.T2axValue; nothing here reads a refined protocol's own requirements"},
		{"t2bxOpaqueClassOnly", "is constrained to a class; its underlying type is a reference"},
		{"t2bxOpaquePair", "a tuple of opaque results shares one descriptor and its element placement is unmeasured"},
		{"t2bxOpaqueInlined", "body is emitted into the client; no ABI symbol exists to call"},
		// The erasing box, which is the other way a Swift API declines
		// to name a result and is not the opaque one.
		{"t2bxEraseDirect", "is an erasing box: a frozen struct whose one stored property is the class reference"},
		{"t2bxAnyValueCode", "is an erasing box: a frozen struct whose one stored property is the class reference"},
		// Resilient struct results stood here until their storage was sized
		// from the result type's value witness table. The generated
		// differential now calls both producers and reads their properties.
		// B2v admits SIMD4<Float>, the one vector whose 16-byte register
		// placement is measured. SIMD4<Double> is 32 bytes and needs two
		// registers, which nothing here measures, so it keeps a refusal
		// that names the vector rather than the float family.
		{"g1mxVectorWidths", "has no measured register lowering; only SIMD4<Float> is measured"},
		// B3a admits no-payload enums and the two Optional layouts.
		// processEnum was refused here until then; it is bound now, so
		// the refusal is satisfied rather than dropped, and the enum
		// shapes B3a still declines are pinned by name in
		// TestB3aEnumRefusals.
		{"b3axTakeResilient", "is not frozen; its cases are not part of its ABI"},
		{"b3axTakePayload", "carries a payload, whose layout is unmeasured"},
		{"b3axTakeEmpty", "declares no case the interface printed"},
		// swiftaccxReadComputedV and swiftaccxReadComputedBase were
		// refused here until G1m: their parameter type shares a word
		// with the declaration's own name, and the mangler could not
		// write the compressed identifier. They are bound now, so the
		// refusal is satisfied rather than dropped; the ledger carries
		// them among the accepted declarations.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := reasons[tt.name]
			if !ok {
				t.Fatalf("%s was not refused; the fixture and this test disagree "+
					"about what the generator declines", tt.name)
			}
			if !strings.Contains(got, tt.want) {
				t.Errorf("%s refused as %q, want a reason mentioning %q", tt.name, got, tt.want)
			}
		})
	}

	// The identity-keyed pins. The table above is keyed on the base name and
	// keeps whichever declaration of that name came first, so it silently
	// tracks one member of every overload set and cannot witness a change to
	// any other. These two are the set the fixture actually has: "bump" is
	// both Counter's non-final class method and SwiftwitnessyShapes'
	// mutating requirement, and the two are refused for different
	// mechanisms.
	byIdentity := make(map[string]string, len(res.Refused))
	for _, r := range res.Refused {
		byIdentity[r.Identity] = r.Reason
	}
	identityRefusals := []struct{ identity, want string }{
		{"swiftfixture.Counter.alternateBump:=Swift.Int#false:fail=Swift.Bool#false->Swift.Int",
			"dispatch thunk"},
		// The mutating requirement. Before D1 this said "receiver parent
		// is not a resilient struct"; the classifier's own mutating-self
		// verdict, which the blanket string used to overwrite, is what
		// answers now. It is a different mechanism from Counter.bump's
		// and the two are no longer spelled the same.
		{"swiftfixture.SwiftwitnessyShapes.bump:=Swift.Int#false",
			"mutating-self: mutating method; self is inout and its storage is unmeasured"},
	}
	for _, tt := range identityRefusals {
		t.Run(tt.identity, func(t *testing.T) {
			got, ok := byIdentity[tt.identity]
			if !ok {
				t.Fatalf("%s was not refused; the fixture and this test disagree "+
					"about what the generator declines", tt.identity)
			}
			if !strings.Contains(got, tt.want) {
				t.Errorf("%s refused as %q, want a reason mentioning %q", tt.identity, got, tt.want)
			}
		})
	}

	for _, want := range []struct{ name, reason string }{
		{"zeta", "generic receiver parent"},
		{"alpha", "generic receiver parent"},
	} {
		found := false
		for _, refusal := range res.Refused {
			if refusal.Name == want.name && strings.Contains(refusal.Reason, want.reason) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("no %s refusal mentioning %q", want.name, want.reason)
		}
	}
	// Counts measured from the B0-expanded fixture: one declaration per
	// call-plan class the catalogue marked missing, each refused by an
	// existing stable reason. ObjCBox contributes its @objc deinit and its
	// method; PackedSubword contributes three unsupported sub-word
	// property types and one Int property. G1mHolder, added by G1m to carry
	// the method shapes, contributes its own base property.
	// B3aResilientChoice, added by B3a to reach the unfrozen-enum refusal,
	// contributes the three members swiftc synthesizes for a Hashable enum
	// and prints in the interface: == and hash(into:) under the
	// not-a-resilient-struct reason, and hashValue under the unresolved
	// accessor one.
	// T1c's own contribution, added at the end of the fixture: the three
	// protocols' static requirements are members of a parent that is not a
	// resilient struct; T1cxBox and T1cxPair are generic, so their
	// initializers are generic receiver parents, T1cxBox.value and
	// T1cxPair's three properties have a type parameter's type, and
	// T1cxBox.slot is a property of a generic parent whose accessor is not
	// resolved; and the four conformances are written as extensions, whose
	// members are refused as members of an extension.
	//
	// T3 raised six of these counts and replaced one string. The six come
	// from the members of the nine nominals T3 added: two more
	// deinitializers, one more non-final class property, one more generic
	// receiver parent, three more unsupported property types — T3xPacked's
	// two Bools and T3xGenSub's type parameter — and one more member of a
	// parent that is not a resilient struct. The replaced string is "unsupported accessor
	// _read", which was a second spelling of a fact swiftinterface had
	// already answered; it is now the classifier's own reason and it covers
	// both AccCoro.r and T3xCoroSub's coroutine subscript. See "## Changed
	// expectations" in the T3 record.
	//
	// Four of these counts moved by one when B4 added SwifterrorxBoxed to
	// the fixture: it is a class, so its deinit, its static deinitCount,
	// its code property and the class itself each add one refusal of the
	// kind its shape already produced. No rule changed. See "## Changed
	// expectations" in the B4 record.
	// Five more moved by one when A1 added A1xBoxed, for exactly the reason
	// B4's SwifterrorxBoxed moved four: it is a class with a deinit, a
	// static deinitCount, a stored code property and a description
	// property, and each adds one refusal of the kind its shape already
	// produced. No rule changed. See "## Changed expectations" in the A1
	// record.
	wantReceiverReasons := map[string]int{
		// 19 until D2b-1 appended D2bxObjCBox to the fixture; a class
		// contributes a deinit whether or not one is written.
		// 20 -> 21: the aex fixture adds AexThrowerBox, a final class,
		// and every class prints a deinit into the interface.
		// 21 -> 22: AexThrowingInitBox (abi-edge-throwing-init).
		"deinitializer is not callable from Go": 23,
		// Six since the initDeclAt restore made generic initializers
		// visible: swiftfixture.T2bxAnyValue.init(_: T) now reaches the
		// kind scan instead of being consumed as attribute-run text, and
		// it is refused for the reason its shape already produced. No
		// rule changed. The authority is the generated ledger, not this
		// run -- swiftgen/testdata/swiftfixture.ledger.json was
		// regenerated at ec0d70f by the command at
		// plans/013-lwcr-property-plumbing.md:218 and records six.
		"frozen receiver":                                 6,
		"generic receiver parent":                         6,
		"non-final class property dispatch is unmeasured": 0,
		// F1 made nine "let" declarations of the fixture visible. Before
		// it, "let" named no keyword the parser's declaration scan read,
		// so a stored constant was swallowed whole -- neither accepted
		// nor refused but invisible, and therefore uncountable. Eight of
		// the nine are stored properties of a wrapped receiver and land
		// here; the ninth is T2bxOwnedValue's, whose type is a class and
		// lands on "unsupported property type". No rule changed and no
		// declaration changed verdict. See "## Changed expectations" in
		// the F1 record.
		// Plan 013 models a stored let as getter-only instead of probing a
		// setter Swift never emitted. Six lets leave this bucket; five are
		// still refused by downstream receiver gates and one binds directly.
		// 26 -> 27 with the static surface: StaticxKind's synthesized
		// hashValue getter. 4 -> 2: StaticxKind.hash(into:) joins, and
		// three enum == operators (B3aResilientChoice's and kin) now
		// read "name is not spellable as a Go identifier", since a
		// static method of an enum reaches the naming check before
		// the receiver path. 27 -> 29 with the symbol-resolution slice:
		// SrxHost.Mode's doubled and rawValue getters, members of a
		// lifted enum, which has no receiver route.
		// 29 -> 31: AexThrowingInitText.text and AexSharedInitText.text
		// (abi-edge-throwing-init).
		// 31 -> 32: RmwOptionalInit.limit.getter (receiver-member-widen).
		"property accessor is unresolved or unsupported": 32,
		// 2 -> 4: SimpleEnum.init?(rawValue:) and SrxHost.Mode.init?(rawValue:)
		// failable initializers now visible and refused on enum receiver path.
		"receiver parent is not a resilient struct": 4,
		// D1 split the string above. It covered four unrelated
		// mechanisms; these two name two of them, and the classifier's
		// own metatype-self verdict — which the string used to
		// overwrite for a protocol requirement — now reaches the
		// ledger. See "## Changed expectations" in the D1 record.
		"protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol": 27,
		// 6 until D2b-1. D2bxObjCBox.d2bxAdd would have been a seventh,
		// and ObjCBox.objcPing was one of the six; both take the
		// Objective-C selector route now, so the count falls by one
		// rather than rising by one. The string is unchanged and still
		// answers for the five methods that have no @objc entry.
		"non-final class method; dispatch thunk dispatch is unmeasured — the direct symbol is local and only the thunk is exported": 0,
		// Two of the ten static properties are now bound rather than
		// refused: T2bxOrderA.t2bxTag and T2bxOrderB.t2bxTag are get-only
		// static properties of non-generic structs, which is the one static
		// shape the generator emits a call for. The remaining eight are
		// stored, so they print "{ get set }" and export a setter and a
		// modify coroutine this does not call.
		// CHANGED, 9 -> 0, by the static surface
		// (docs/specs/static-surface-by-metadata-2026-09-02.md): the
		// receiver path now reports the classifier's own reason for a
		// static property it refused instead of this blanket string. The
		// nine are the five, three and one below.
		"static receiver property is unsupported": 0,
		"unmeasured: static property with accessors no accessor block; only the getter of a get-only static property is called":                                                                                                   5,
		"metatype-self: static property of non-final class DestroyTracker; the self register is measured for a non-generic struct and for a non-generic final class, and an overridable type's static member is not measured":     1,
		"metatype-self: static property of non-final class SwiftarrayxTracker; the self register is measured for a non-generic struct and for a non-generic final class, and an overridable type's static member is not measured": 1,
		"metatype-self: static property of non-final class AccClass; the self register is measured for a non-generic struct and for a non-generic final class, and an overridable type's static member is not measured":           1,
		"metatype-self: static property of protocol T2bxOrder; the self register is measured for a non-generic struct, a non-generic enum and a non-generic final class, and a protocol is none of them":                          1,
		"accessor-coroutine: coroutine accessor _read; the yield-once convention is unmeasured":                                                                                                                                   2,
		"unsupported property type": 15,
		// The subscript refusals, one per shape. Each is produced by a
		// declaration of the fixture and each names a different blocker.
		"subscript: subscript; its accessors are mangled and called, but no receiver is obtained":                  5,
		"subscript: non-final class subscript; only the dispatch thunk is exported":                                0,
		"subscript: subscript of a generic type; the nominal's metadata is a hidden argument that is not supplied": 1,
		"subscript: variadic subscript index; the callee takes one Array, not a word per index":                    1,
		// A member of an extension now says which part of the
		// extension's provenance was not read, rather than only that it
		// is one. chainedOnImpl reaches a different reason entirely:
		// its extension resolves, so the classifier gets as far as the
		// static receiver it actually has.
		"unsupported-shape: member of extension swiftfixture.SwiftwitnessxImpl; extension has conformance": 2,
		"unsupported-shape: member of extension swiftfixture.SwiftwitnessyBox; extension has conformance":  1,
		// CHANGED, 14 -> 8, by the static surface: a static method of a
		// struct or an enum is bound with no self register, so six
		// left (chainedOnImpl, D1xStructImpl.origin, oracleExchange,
		// oracleFromElement, oracleChained, oracleFallible). The eight
		// that stayed were on classes, protocols and generic parents.
		// CHANGED, 8 -> 9, by G4: G4xSelectable.g4xLesser is a static
		// protocol method.
		"metatype-self: static method; self is type metadata, which is not obtained":                                                                                   9,
		"unsupported-shape: member of extension swiftfixture.SwiftwitnessyShapes; extension target is a protocol; witness and conforming-self dispatch are unmeasured": 1,
		"unsupported-shape: member of extension swiftfixture.T1cxBox; extension has conformance":                                                                       3,
		"unsupported-shape: member of extension swiftfixture.T1cxElem; extension has conformance":                                                                      1,
		// The two Foundation.UUID extension members. Their provenance is
		// read and refused for the module it names, not for a spelling
		// the parser could not split.
		"unsupported-shape: member of extension Foundation.UUID; extension target is foreign module": 2,
		// CHANGED IN V1, 1 -> 0, and kept rather than deleted. The one
		// declaration that carried this reason was the third
		// e1xOverloaded signature, whose Swift.String receiver argument
		// had no measured lowering; V1 measured it and it now binds.
		// The entry stays, at zero, so that a later change which
		// reintroduces the refusal is a diff here rather than a silent
		// reappearance.
		"method of extension E1xHost is ambiguous or unsupported": 0,
	}
	gotReceiverReasons := make(map[string]int)
	for _, refusal := range res.Refused {
		if _, ok := wantReceiverReasons[refusal.Reason]; ok {
			gotReceiverReasons[refusal.Reason]++
		}
	}
	for reason, want := range wantReceiverReasons {
		if got := gotReceiverReasons[reason]; got != want {
			t.Errorf("receiver refusal %q count = %d, want %d", reason, got, want)
		}
	}

	src, err := os.ReadFile(filepath.Join(outDir, "swiftfixture.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		if strings.Contains(string(src), "func "+exportedName(tt.name)+"(") {
			t.Errorf("generated a call for the refused declaration %s", tt.name)
		}
	}
}

// TestT2aProducersAreBound holds together the two halves of the rule that
// admits a parameter of protocol type.
//
// A container is a value only Swift can build, so the generator admits such a
// parameter only when this module also declares something that returns one,
// and the generated differential calls that producer by name. The predicate
// [Generator.existentialProducers] applies is meant to be the one bind applies
// to the producer itself; if the two drifted apart, the differential would
// name a Go method the package does not have and would fail to compile rather
// than fail a comparison. This test is what swiftgen.go's comment on
// existentialProducers cites.
func TestT2aProducersAreBound(t *testing.T) {
	res, _ := generate(t)
	bound := make(map[string]bool)
	for _, b := range res.Bound {
		bound[b.GoName] = true
	}
	named := 0
	for _, b := range res.Bound {
		for i, producers := range b.Producers {
			for _, p := range producers {
				named++
				if !bound[p.GoName] {
					t.Errorf("%s parameter %d names producer %s, which the generator does not bind",
						b.GoName, i, p.GoName)
				}
			}
		}
	}
	if named == 0 {
		t.Fatal("no binding names an existential producer, so this test proves nothing")
	}
	t.Logf("%d producer references, all bound", named)
}
