//go:build darwin

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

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
	fixtureProbe  func(string) error
)

func TestMain(m *testing.M) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		// The generator's own tests do not need swiftc; only the
		// end-to-end ones do, and they skip on the empty fixture.
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "swiftgen-fixture")
	if err != nil {
		fmt.Fprintf(os.Stderr, "temp dir: %v\n", err)
		os.Exit(1)
	}
	code := func() int {
		defer os.RemoveAll(dir)
		if err := buildFixture(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return m.Run()
	}()
	os.Exit(code)
}

// buildFixture compiles internal/fixture/fixture.swift the way a resilient
// framework is built, and parses and classifies the interface swiftc emitted
// for it. Nothing about the declarations is written down here: the input is the
// same file the rest of the test suite measures against, so a declaration that
// changes shape changes this package's input too.
func buildFixture(dir string) error {
	lib := filepath.Join(dir, "libswiftfixture.dylib")
	iface := filepath.Join(dir, "swiftfixture.swiftinterface")
	src := filepath.Join("..", "internal", "fixture", "fixture.swift")
	cmd := exec.Command("swiftc",
		"-language-mode", "5",
		"-emit-library", "-enable-library-evolution",
		"-module-name", "swiftfixture",
		"-emit-module", "-emit-module-path", filepath.Join(dir, "swiftfixture.swiftmodule"),
		"-emit-module-interface", "-emit-module-interface-path", iface,
		"-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("swiftc: %w\n%s", err, out)
	}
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
	return nil
}

// generate runs the generator over the fixture and writes the result to a
// package directory under testdata, which go test ./... does not walk into and
// which is nonetheless inside this module, as the generated import of swiftcall
// requires.
func generate(t *testing.T) (*Result, string) {
	t.Helper()
	if fixtureLib == "" {
		t.Skip("swiftc not installed")
	}
	g := Generator{
		Module:       "swiftfixture",
		Library:      fixtureLib,
		Header:       fixtureHeader,
		MinimumMacOS: "26.0",
		Decls:        fixtureDecls,
		Probe:        fixtureProbe,
		SwiftFlags: []string{
			"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture",
			"-Xlinker", "-rpath", "-Xlinker", fixtureDir,
		},
		SwiftEnv: []string{"DYLD_LIBRARY_PATH=" + fixtureDir},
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
	return res, outDir
}

// runDifferential runs the generated package's own differential test and
// reports whether it passed, along with its output.
func runDifferential(t *testing.T, dir string) (bool, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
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
		"DictionaryLookup",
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
		"GetDestroyCount",
		"MakeIntArray",
		"MakeThreeTuple",
		"MakeTwoTuple",
		"MixIntDoubleFloat",
		"ProcessEnum",
		"ProcessSIMD",
		"ReturnDouble",
		"ReturnFPTuple",
		"SetContains",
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
		"SwiftgenxAdd",
		"SwiftgenxBools",
		"SwiftgenxIsPositive",
		"SwiftgenxNegate",
		"SwiftgenxNoArgs",
		"SwiftgenxSelect",
		"SwiftgenxSevenInts",
		"SwiftstringxChecksum",
		"SwiftstringxMakeBridged",
		"SwiftstringxMakeLong",
		"SwiftstringxUTF8Count",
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
		if receiver.SwiftMethodName != "" {
			members = append(members, "method="+receiver.SwiftMethodName)
		}
		for _, property := range receiver.Properties {
			members = append(members, "property="+property.Name)
		}
		accepted = append(accepted, receiver.TypeName+":"+strings.Join(members, ","))
	}
	wantAccepted := "AccClass:property=sealed;AccComputed:property=base,property=v;AccCoro:property=storage;AccS1:method=weighted,property=a;AccS2:property=a,property=b;AccS3:property=a,property=b,property=c;AccS4:property=a,property=b,property=c,property=d;AccS5:method=weighted,property=a,property=b,property=c,property=d,property=e;NonTrivialValue:property=val;ResilientLargeStruct:property=a,property=b,property=c,property=d,property=e,property=total;ResilientPoint:property=x,property=y,property=sum;SwiftwitnessyNonConformer:property=base"
	if got := strings.Join(accepted, ";"); got != wantAccepted {
		t.Errorf("accepted receiver members = %q\nwant %q", got, wantAccepted)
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
		"swiftfixture..add:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..getDestroyCount->Swift.Int",
		"swiftfixture..makeTwoTuple:=Swift.Int#false:=Swift.Int#false->Swift.Int->Swift.Int",
		"swiftfixture..makeThreeTuple:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int->Swift.Int->Swift.Int",
		"swiftfixture..wrapOptionalInt:=Swift.Int64#false->Swift.Int64?",
		"swiftfixture..processEnum:=swiftfixture.SimpleEnum#false->swiftfixture.SimpleEnum",
		"swiftfixture..sumEightArgs:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false:=Swift.Int#false->Swift.Int",
		"swiftfixture..mixIntDoubleFloat:=Swift.Int#false:=Swift.Double#false:=Swift.Float#false->Swift.Double",
		"swiftfixture..returnDouble:=Swift.Double#false:=Swift.Double#false->Swift.Double",
		"swiftfixture..returnFPTuple:=Swift.Double#false:=Swift.Double#false->Swift.Double->Swift.Double",
		"swiftfixture..processSIMD:=Swift.SIMD4<Swift.Float>#false->Swift.SIMD4<Swift.Float>",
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
	}
	var gotIdentities []string
	for _, accepted := range res.Accepted {
		gotIdentities = append(gotIdentities, accepted.Identity)
	}
	if strings.Join(gotIdentities, "\n") != strings.Join(wantIdentities, "\n") {
		t.Errorf("accepted identities =\n%s\nwant =\n%s", strings.Join(gotIdentities, "\n"), strings.Join(wantIdentities, "\n"))
	}
	if !strings.Contains(strings.Join(receivers, ","), "AccS1") || !strings.Contains(strings.Join(receivers, ","), "AccS5") {
		t.Errorf("receivers %v, want AccS1 and AccS5", receivers)
	}
	if len(res.Accepted)+len(res.Refused) != len(fixtureDecls) {
		t.Errorf("fixture census lost declarations: %d accepted + %d refused, want %d", len(res.Accepted), len(res.Refused), len(fixtureDecls))
	}
	for _, b := range res.Bound {
		if !strings.HasPrefix(b.Symbol, "$s12swiftfixture") {
			t.Errorf("%s: symbol %q does not name the fixture module", b.GoName, b.Symbol)
		}
	}

	if ok, out := runDifferential(t, outDir); !ok {
		t.Fatalf("generated differential test failed:\n%s", out)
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
		{"swifterrorxNative", "throwing declaration"},
		{"genericIdentity", "generic"},
		{"genericUnspecialized", "generic"},
		{"callExistential", "no measured Go lowering"},
		{"incrementScalarInout", "inout parameter"},
		{"updatePointInout", "inout parameter"},
		{"(unnamed deinit)", "deinitializer is not callable from Go"},
		{"deinitCount", "static receiver property is unsupported"},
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
		{"objcPing", "receiver parent is not a resilient struct"},
		{"callObjCBlock", "a block must be fabricated"},
		{"readKeyPath", "key path parameter"},
		{"swiftclosurexEscapingNative", "function-type parameter"},
		{"asyncDouble", "async signature"},
		{"mainActorIdentity", "actor-isolated declaration"},
		{"makeOpaqueValue", "no measured Go lowering"},
		// B2 admits frozen and resilient struct values, homogeneous
		// tuples and packed stack arguments. These are the aggregate
		// shapes it leaves refused, each for a measured reason.
		{"makeResilientLargeStruct", "size is not part of its ABI"},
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
	for _, want := range []struct{ name, reason string }{
		{"zeta", "generic receiver parent"},
		{"alpha", "generic receiver parent"},
		{"getValue", "receiver parent has inheritance or conformance"},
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
	wantReceiverReasons := map[string]int{
		"deinitializer is not callable from Go":                                   5,
		"frozen receiver":                                                         5,
		"generic receiver parent":                                                 3,
		"non-final class property dispatch is unmeasured":                         1,
		"property accessor is unresolved or unsupported":                          23,
		"receiver parent has inheritance or conformance":                          20,
		"receiver parent is not a resilient struct":                               26,
		"static receiver property is unsupported":                                 3,
		"unsupported accessor _read":                                              1,
		"unsupported property type":                                               7,
		"unsupported-shape: member of extension swiftfixture.SwiftwitnessxImpl":   2,
		"unsupported-shape: member of extension swiftfixture.SwiftwitnessyBox":    1,
		"unsupported-shape: member of extension swiftfixture.SwiftwitnessyImpl":   1,
		"unsupported-shape: member of extension swiftfixture.SwiftwitnessyShapes": 1,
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

	src, err := os.ReadFile(filepath.Join(outDir, "swiftfixture.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		if strings.Contains(string(src), "func "+exportedName(tt.name)+"(") {
			t.Errorf("generated a call for the refused declaration %s", tt.name)
		}
	}
}

// TestDifferentialCatchesAWrongBinding is the mutation check, kept as a test
// rather than run by hand. It rewrites one generated lowering into a wrong one
// and requires the differential harness to notice. A harness that passed here
// would be one that cannot fail, which is what it replaced.
//
// Each mutation is anchored on the symbol variable of a specific binding.
// Anchoring matters: an earlier revision mutated the first two-argument call in
// the file, which was swiftfixture.add, and swapping the arguments of an
// addition changes nothing. The mutation survived because the declaration it
// landed on could not tell the difference, not because the harness was blind.
func TestDifferentialCatchesAWrongBinding(t *testing.T) {
	mutations := []mutation{
		{
			// Swift returns a Bool in the low byte of x0. Reading
			// the complement is the mistake this catches.
			name: "inverted Bool result",
			old:  "result, err := planSwiftgenxIsPositive.Execute(lib.symSwiftgenxIsPositive, 0, 0, args)",
			new:  "result, err := planSwiftgenxIsPositive.Execute(lib.symSwiftgenxIsPositive, 0, 0, args)\n\tresult.R1 = ^result.R1",
		},
		{
			// Delivering an argument to the wrong register is the
			// specification's section 3.2 hazard: it does not fault.
			// swiftgenxAdd weights its arguments, so a swap is a
			// wrong number rather than the same one.
			name: "swapped Int arguments",
			old:  "args = append(args, swiftcall.Int(uintptr(a)))\n\targs = append(args, swiftcall.Int(uintptr(b)))\n\tresult, err := planSwiftgenxAdd.Execute(lib.symSwiftgenxAdd",
			new:  "args = append(args, swiftcall.Int(uintptr(b)))\n\targs = append(args, swiftcall.Int(uintptr(a)))\n\tresult, err := planSwiftgenxAdd.Execute(lib.symSwiftgenxAdd",
		},
		{
			// A Bool argument that never reaches the callee leaves
			// whatever the register held.
			name: "dropped Bool argument",
			old:  "if b {\n\t\targs = append(args, swiftcall.Int(1))\n\t} else {\n\t\targs = append(args, swiftcall.Int(0))\n\t}\n\tresult, err := planSwiftgenxSelect.Execute(lib.symSwiftgenxSelect",
			new:  "if false {\n\t\targs = append(args, swiftcall.Int(1))\n\t} else {\n\t\targs = append(args, swiftcall.Int(0))\n\t}\n\tresult, err := planSwiftgenxSelect.Execute(lib.symSwiftgenxSelect",
		},
		{
			name: "Double argument in integer register",
			old:  "args = append(args, swiftcall.Float(math.Float64bits(a)))\n\targs = append(args, swiftcall.Float(math.Float64bits(b)))\n\tresult, err := planReturnDouble.Execute(lib.symReturnDouble",
			new:  "args = append(args, swiftcall.Int(uintptr(math.Float64bits(a))))\n\targs = append(args, swiftcall.Float(math.Float64bits(b)))\n\tresult, err := planReturnDouble.Execute(lib.symReturnDouble",
		},
		{
			name: "Double result read from integer register",
			old:  "return math.Float64frombits(uint64(result.F[0][0]))",
			new:  "return math.Float64frombits(uint64(result.R1))",
		},
		{
			name: "ninth Double stack slot",
			old:  "args = append(args, swiftcall.Float(math.Float64bits(i)))\n\targs = append(args, swiftcall.Float(math.Float64bits(j)))\n\tresult, err := planAbiSumTenDoubles.Execute(lib.symAbiSumTenDoubles",
			new:  "args = append(args, swiftcall.Float(math.Float64bits(a)))\n\targs = append(args, swiftcall.Float(math.Float64bits(j)))\n\tresult, err := planAbiSumTenDoubles.Execute(lib.symAbiSumTenDoubles",
		},
		{
			name: "tenth Double stack slot",
			old:  "args = append(args, swiftcall.Float(math.Float64bits(i)))\n\targs = append(args, swiftcall.Float(math.Float64bits(j)))\n\tresult, err := planAbiSumTenDoubles.Execute(lib.symAbiSumTenDoubles",
			new:  "args = append(args, swiftcall.Float(math.Float64bits(i)))\n\targs = append(args, swiftcall.Float(math.Float64bits(a)))\n\tresult, err := planAbiSumTenDoubles.Execute(lib.symAbiSumTenDoubles",
		},
		{
			name: "receiver self address",
			old:  "planAccS1Weighted.Execute(v.lib.symAccS1Weighted, uintptr(v.value.Pointer()), 0, args)",
			new:  "planAccS1Weighted.Execute(v.lib.symAccS1Weighted, uintptr(v.value.Pointer())+8, 0, args)",
		},
		{
			name: "receiver constructor result pointer",
			old:  "planAccS1Init.Execute(lib.symAccS1Init, meta.R1, uintptr(value.Pointer()), args)",
			new:  "planAccS1Init.Execute(lib.symAccS1Init, meta.R1, 0, args)",
		},
		{
			// The guard is now the handle rule — v.check — rather than a
			// nil test written at each method, so the anchor is the check
			// in AccS1.Weighted, held in place by the call that follows it.
			name: "receiver close guard",
			old:  "if err := v.check(nil); err != nil {\n\t\treturn 0, err\n\t}\n\targs := make([]swiftcall.Arg, 0, 1)\n\targs = append(args, swiftcall.Int(uintptr(a0)))\n\tresult, err := planAccS1Weighted.Execute(",
			new:  "if err := v.check(nil); err != nil && false {\n\t\treturn 0, err\n\t}\n\targs := make([]swiftcall.Arg, 0, 1)\n\targs = append(args, swiftcall.Int(uintptr(a0)))\n\tresult, err := planAccS1Weighted.Execute(",
		},
		{
			name: "property getter symbol",
			old:  "planAccComputedVGetter.Execute(v.lib.symAccComputedVGetter, uintptr(v.value.Pointer()), 0, nil)",
			new:  "planAccComputedVGetter.Execute(v.lib.symAccComputedBaseGetter, uintptr(v.value.Pointer()), 0, nil)",
		},
		{
			name: "property setter self value",
			old:  "planAccComputedVSetter.Execute(v.lib.symAccComputedVSetter, uintptr(v.value.Pointer()), 0, []swiftcall.Arg{swiftcall.Int(uintptr(x))})",
			new:  "planAccComputedVSetter.Execute(v.lib.symAccComputedVSetter, uintptr(x), 0, []swiftcall.Arg{swiftcall.Int(uintptr(v.value.Pointer()))})",
		},
		{
			name: "class release",
			old:  "v.lib.runtime.Release(v.object)",
			new:  "_ = v.object",
		},
		// A mutation of the argument count was tried here and survived.
		// It is not a hole in the harness: the trampoline loads x0
		// through x7 from the argument block unconditionally, so
		// swiftcall.Call's count is validated rather than used, and
		// lowering it changes nothing the callee can observe. Left
		// recorded so it is not tried again as though it were new.
	}

	runMutationTeeth(t, mutations)
}

// A mutation rewrites one anchored span of the generated package into a wrong
// one. The differential must fail for every one of them.
type mutation struct {
	name, old, new string
	// then is a second anchored rewrite applied after this one. A mistake
	// that spans the plan and the code that fills it is not expressible by
	// either half alone: rewriting one and leaving the other makes the
	// executor refuse the call, which proves the validation rather than the
	// lowering.
	then *mutation
}

// runMutationTeeth regenerates the fixture package for each mutation, applies
// it to the generated source, reads the file back from disk, and requires the
// generated differential to fail. A mutation whose anchor is absent is a
// failure in itself: it proves nothing about a binding it never reached.
func runMutationTeeth(t *testing.T, mutations []mutation) {
	t.Helper()
	// Null control. Every case below reads a failing differential as
	// evidence, and that reading is valid only if a passing one was
	// reachable from the same generated package.
	if _, outDir := generate(t); true {
		if ok, out := runDifferential(t, outDir); !ok {
			t.Fatalf("null control RED: the unmutated generated package does not pass "+
				"its differential, so no mutation below proves anything:\n%s", out)
		}
	}
	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			_, outDir := generate(t)
			path := filepath.Join(outDir, "swiftfixture.go")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			mutated := string(src)
			for step := &m; step != nil; step = step.then {
				if !strings.Contains(mutated, step.old) {
					t.Fatalf("the generated package does not contain %q, so this "+
						"mutation never applied and proves nothing", step.old)
				}
				mutated = strings.Replace(mutated, step.old, step.new, 1)
			}
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
			// Read the file back before believing a survivor: a
			// rewrite that never landed makes an untested binding
			// look tested.
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for step := &m; step != nil; step = step.then {
				if !strings.Contains(string(check), step.new) {
					t.Fatalf("mutation %q is not in the file on disk", step.new)
				}
			}
			ok, out := runDifferential(t, outDir)
			if ok {
				t.Fatalf("the differential test passed against a mutated binding, "+
					"so it has no teeth:\n%s", out)
			}
			// A non-zero exit is only evidence if it is a disagreement.
			// A mutation that stops the generated package compiling
			// scores exactly like a caught one otherwise, which is how
			// a tooth comes to prove nothing.
			if differentialNeverRan(out) {
				t.Fatalf("the mutated package failed before the differential ran, "+
					"so this is a build error rather than a caught mutation:\n%s", out)
			}
			if differentialDisagreed(out) {
				t.Log("caught by disagreement")
			} else {
				t.Log("caught by a fault during the differential, not by a disagreement")
			}
		})
	}
}

// TestB2AggregateMutationTeeth is roadmap B2's mutation gate. Each mutation
// moves one of the cutovers B2 measured, misplaces one packed stack value, or
// classifies a resilient value by its size rather than by the fact that its
// layout is not part of its ABI. Every one of them must make the differential
// fail; a cutover that can be moved without being noticed was never measured.
func TestB2AggregateMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// The argument cutover is eight integer registers, then
			// the packed stack area. abiNinthInt returns its ninth
			// argument, which is the first stacked one, so moving
			// the cutover to seven registers returns the eighth.
			name: "argument register/stack cutover moved one word",
			old: `	Symbol: "$s12swiftfixture11abiNinthIntyS2i_S8itF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 4, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 5, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 6, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 7, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: -1, Stack: 0},
	},`,
			new: `	Symbol: "$s12swiftfixture11abiNinthIntyS2i_S8itF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 4, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 5, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 6, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: -1, Stack: 0},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: -1, Stack: 1},
	},`,
		},
		{
			// A frozen struct of four words or fewer travels in
			// registers; a wider one travels as an address. Moving
			// that cutover down by one word sends AccF2's address
			// where the callee reads its two fields.
			name: "frozen struct argument cutover moved one word",
			old:  "\targs = append(args, swiftcall.Arg{Lo: uintptr(a.A), Hi: uintptr(a.B), Kind: swiftcall.KindInt})",
			new: "\tvar mbuf [2]uintptr\n" +
				"\tmbuf[0] = uintptr(a.A)\n" +
				"\tmbuf[1] = uintptr(a.B)\n" +
				"\targs = append(args, swiftcall.Int(uintptr(unsafe.Pointer(&mbuf))))",
		},
		{
			// The result cutover is four words in x0 through x3,
			// then an indirect buffer through x8. Moving it up by
			// one word reads a five-word value out of the four
			// result registers and loses the fifth.
			name: "result register/indirect cutover moved one word",
			old: "\t_, err := planB2xMakeQuint.Execute(lib.symB2xMakeQuint, 0, uintptr(unsafe.Pointer(&buf)), args)\n" +
				"\tif err != nil {\n" +
				"\t\tpanic(fmt.Sprintf(\"swiftfixture: B2xMakeQuint: %v\", err))\n" +
				"\t}\n" +
				"\treturn AccF5{A: int(buf[0]), B: int(buf[1]), C: int(buf[2]), D: int(buf[3]), E: int(buf[4])}, nil",
			new: "\tresult, err := planB2xMakeQuint.Execute(lib.symB2xMakeQuint, 0, uintptr(unsafe.Pointer(&buf)), args)\n" +
				"\tif err != nil {\n" +
				"\t\tpanic(fmt.Sprintf(\"swiftfixture: B2xMakeQuint: %v\", err))\n" +
				"\t}\n" +
				"\treturn AccF5{A: int(result.R1), B: int(result.R2), C: int(result.R3), D: int(result.R4), E: 0}, nil",
		},
		{
			// The Int16 is packed at byte 10 of the stack area, two
			// bytes past the Int8 at byte 8, because two-byte
			// alignment puts it there. Byte 11 is the same value at
			// an odd offset, which the plan must refuse.
			name: "misaligned packed stack value",
			old:  "{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 2},",
			new:  "{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 3},",
		},
		{
			// Byte 12 is aligned and wrong: the callee still reads
			// bytes 10 and 11, so the packed value it sees is
			// whatever the area held.
			name: "displaced packed stack value",
			old:  "{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 2},",
			new:  "{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 4},",
		},
		{
			// AccS1 is one word wide and travels as an address
			// anyway, because it is not @frozen: its layout is not
			// part of its ABI. Classifying it by size instead sends
			// the word the address points at.
			name: "resilient value classified by size",
			old:  "\targs = append(args, swiftcall.Int(uintptr(a.value.Pointer())))\n\tresult, err := planSwiftaccxReadS1a.Execute(lib.symSwiftaccxReadS1a",
			new:  "\targs = append(args, swiftcall.Int(*(*uintptr)(a.value.Pointer())))\n\tresult, err := planSwiftaccxReadS1a.Execute(lib.symSwiftaccxReadS1a",
		},
	})
}

// TestB2vVectorMutationTeeth is roadmap B2v's mutation gate. A vector is the
// one value that occupies a whole register rather than a word of one, so the
// mistakes worth catching are placing it in the wrong register of the shared
// floating-point file, exchanging its halves, and treating it as two words of
// its size instead of as one vector.
func TestB2vVectorMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// b2vxMixVector was measured as d0, q1, d2: the vector
			// takes one index of the file the scalars fill. Moving
			// it to v3 leaves the callee reading a register the
			// caller never wrote.
			name: "vector argument in the wrong vector register",
			old: `	Symbol: "$s12swiftfixture13b2vxMixVectoryS2d_s5SIMD4VySfGSdtF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindVector, Width: 16, Align: 16, Reg: 1, Stack: -1},`,
			new: `	Symbol: "$s12swiftfixture13b2vxMixVectoryS2d_s5SIMD4VySfGSdtF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindVector, Width: 16, Align: 16, Reg: 3, Stack: -1},`,
		},
		{
			// Lanes 0 and 1 live in the low half of the register and
			// lanes 2 and 3 in the high half. Exchanging the halves
			// delivers a permutation of the same four numbers, which
			// is the mistake a sum would hide and a returned vector
			// does not.
			name: "vector halves exchanged",
			old: "\targs = append(args, swiftcall.Vector(uint64(math.Float32bits(b[0]))|uint64(math.Float32bits(b[1]))<<32, uint64(math.Float32bits(b[2]))|uint64(math.Float32bits(b[3]))<<32))\n" +
				"\tresult, err := planB2vxScaleWithBias.Execute(lib.symB2vxScaleWithBias",
			new: "\targs = append(args, swiftcall.Vector(uint64(math.Float32bits(b[2]))|uint64(math.Float32bits(b[3]))<<32, uint64(math.Float32bits(b[0]))|uint64(math.Float32bits(b[1]))<<32))\n" +
				"\tresult, err := planB2vxScaleWithBias.Execute(lib.symB2vxScaleWithBias",
		},
		{
			// Classifying the value by its size makes it two 8-byte
			// words of the floating-point file, so lanes 2 and 3
			// arrive in v1 rather than in the high half of v0. The
			// plan and the argument have to move together: changing
			// one alone is refused by the executor before the call.
			name: "vector classified by size as two float words",
			old: `		{Kind: swiftcall.KindVector, Width: 16, Align: 16, Reg: 0, Stack: -1},
	},
	Result: swiftcall.ResultSpec{Kind: swiftcall.ResultVector, Reg: 0},
}

var planG1mxPairSumPair`,
			new: `		{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 2},
	},
	Result: swiftcall.ResultSpec{Kind: swiftcall.ResultVector, Reg: 0},
}

var planG1mxPairSumPair`,
			then: &mutation{
				old: "\targs = append(args, swiftcall.Vector(uint64(math.Float32bits(a[0]))|uint64(math.Float32bits(a[1]))<<32, uint64(math.Float32bits(a[2]))|uint64(math.Float32bits(a[3]))<<32))\n" +
					"\tresult, err := planG1mxScaleVector.Execute(lib.symG1mxScaleVector",
				new: "\targs = append(args, swiftcall.Arg{Lo: uintptr(uint64(math.Float32bits(a[0]))|uint64(math.Float32bits(a[1]))<<32), Hi: uintptr(uint64(math.Float32bits(a[2]))|uint64(math.Float32bits(a[3]))<<32), Kind: swiftcall.KindFloat})\n" +
					"\tresult, err := planG1mxScaleVector.Execute(lib.symG1mxScaleVector",
			},
		},
		{
			// The whole register is the result. Reading only its low
			// half leaves lanes 2 and 3 as a copy of lanes 0 and 1.
			name: "vector result read from the low half only",
			old: "\tresult, err := planG1mxScaleVector.Execute(lib.symG1mxScaleVector, 0, 0, args)\n" +
				"\tif err != nil {\n" +
				"\t\tpanic(fmt.Sprintf(\"swiftfixture: G1mxScaleVector: %v\", err))\n" +
				"\t}\n" +
				"\treturn [4]float32{math.Float32frombits(uint32(result.F[0][0])), math.Float32frombits(uint32(uint64(result.F[0][0]) >> 32)), math.Float32frombits(uint32(result.F[0][1])), math.Float32frombits(uint32(uint64(result.F[0][1]) >> 32))}, nil",
			new: "\tresult, err := planG1mxScaleVector.Execute(lib.symG1mxScaleVector, 0, 0, args)\n" +
				"\tif err != nil {\n" +
				"\t\tpanic(fmt.Sprintf(\"swiftfixture: G1mxScaleVector: %v\", err))\n" +
				"\t}\n" +
				"\treturn [4]float32{math.Float32frombits(uint32(result.F[0][0])), math.Float32frombits(uint32(uint64(result.F[0][0]) >> 32)), math.Float32frombits(uint32(result.F[0][0])), math.Float32frombits(uint32(uint64(result.F[0][0]) >> 32))}, nil",
		},
	})
}
