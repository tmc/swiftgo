//go:build darwin

package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
)

// fixtureDylibEnv names an already-built copy of the fixture library. The
// mutation gate sets it so that a child `go test` does not recompile the Swift
// fixture once per mutation; nothing else should.
const fixtureDylibEnv = "SWIFTGO_G1M_FIXTURE_DYLIB"

// g1mCase is one declaration of internal/fixture/fixture.swift together with
// the symbol swiftc exported for it.
//
// The want field is written out rather than taken from nm so that the case
// names a specific declaration: a test that only asked whether MangleFunc's
// output appears somewhere in the export table would pass on any symbol at
// all. TestG1mSignaturesAgainstCompiler then requires want to be in the export
// table, so the literal cannot drift away from the compiler either.
type g1mCase struct {
	fn   Func
	want string
}

func accKinds() map[string]Nominal {
	return map[string]Nominal{
		"swiftfixture.AccF2":       Struct,
		"swiftfixture.AccF4":       Struct,
		"swiftfixture.AccF5":       Struct,
		"swiftfixture.AccComputed": Struct,
		"swiftfixture.G1mHolder":   Struct,
	}
}

func g1mCases() map[string]g1mCase {
	const m = "swiftfixture"
	ints := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = "Swift.Int"
		}
		return out
	}
	return map[string]g1mCase{
		// Declaration-name word compression. F2 is a word of both the
		// function's name and the parameter type's, so Swift writes
		// AccF2 as 03AccD0: the literal Acc, then the word already in
		// the symbol. These are the names roadmap B2 had to rename
		// around.
		"b2xTakeF2": {Func{Module: m, Name: "b2xTakeF2", Params: []string{"swiftfixture.AccF2"},
			Result: "Swift.Int", TypeKinds: accKinds()},
			"$s12swiftfixture9b2xTakeF2ySiAA03AccD0VF"},
		"b2xRetF4": {Func{Module: m, Name: "b2xRetF4", Params: ints(4),
			Result: "swiftfixture.AccF4", TypeKinds: accKinds()},
			"$s12swiftfixture8b2xRetF4yAA03AccD0VSi_S3itF"},
		"b2xRetF5": {Func{Module: m, Name: "b2xRetF5", Params: ints(5),
			Result: "swiftfixture.AccF5", TypeKinds: accKinds()},
			"$s12swiftfixture8b2xRetF5yAA03AccD0VSi_S4itF"},
		"swiftaccxReadComputedV": {Func{Module: m, Name: "swiftaccxReadComputedV",
			Params: []string{"swiftfixture.AccComputed"}, Result: "Swift.Int", TypeKinds: accKinds()},
			"$s12swiftfixture22swiftaccxReadComputedVySiAA03AccD0VF"},
		"swiftaccxReadComputedBase": {Func{Module: m, Name: "swiftaccxReadComputedBase",
			Params: []string{"swiftfixture.AccComputed"}, Result: "Swift.Int", TypeKinds: accKinds()},
			"$s12swiftfixture25swiftaccxReadComputedBaseySiAA03AccD0VF"},
		// A word compressed in the middle of a name, with literal text
		// on both sides of the letter.
		"g1mxPairSumPair": {Func{Module: m, Name: "g1mxPairSumPair",
			Params: []string{"swiftfixture.AccF2", "swiftfixture.AccF2"},
			Result: "Swift.Int", TypeKinds: accKinds()},
			"$s12swiftfixture011g1mxPairSumC0ySiAA5AccF2V_ADtF"},

		// Bound generic argument lists.
		"g1mxSumInts": {Func{Module: m, Name: "g1mxSumInts", Params: []string{"[Swift.Int]"},
			Result: "Swift.Int"},
			"$s12swiftfixture11g1mxSumIntsySiSaySiGF"},
		"g1mxCountPairs": {Func{Module: m, Name: "g1mxCountPairs",
			Params: []string{"[Swift.String : Swift.Int]"}, Result: "Swift.Int"},
			"$s12swiftfixture14g1mxCountPairsySiSDySSSiGF"},
		"g1mxCountSet": {Func{Module: m, Name: "g1mxCountSet",
			Params: []string{"Swift.Set<Swift.Int>"}, Result: "Swift.Int"},
			"$s12swiftfixture12g1mxCountSetySiShySiGF"},
		"g1mxOptionalPair": {Func{Module: m, Name: "g1mxOptionalPair",
			Params: []string{"swiftfixture.AccF2?"}, Result: "Swift.Int", TypeKinds: accKinds()},
			"$s12swiftfixture16g1mxOptionalPairySiAA5AccF2VSgF"},
		"g1mxArrayOfPairs": {Func{Module: m, Name: "g1mxArrayOfPairs",
			Params: []string{"[swiftfixture.AccF2]"}, Result: "Swift.Int", TypeKinds: accKinds()},
			"$s12swiftfixture16g1mxArrayOfPairsySiSayAA5AccF2VGF"},
		"g1mxScaleVector": {Func{Module: m, Name: "g1mxScaleVector",
			Params: []string{"Swift.SIMD4<Swift.Float>"}, Result: "Swift.SIMD4<Swift.Float>"},
			"$s12swiftfixture15g1mxScaleVectorys5SIMD4VySfGAEF"},

		// Back-references for a repeated type.
		"g1mxEchoInts": {Func{Module: m, Name: "g1mxEchoInts", Params: []string{"[Swift.Int]"},
			Result: "[Swift.Int]"},
			"$s12swiftfixture12g1mxEchoIntsySaySiGACF"},
		"g1mxEchoPairs": {Func{Module: m, Name: "g1mxEchoPairs",
			Params: []string{"[Swift.String : Swift.Int]"}, Result: "[Swift.String : Swift.Int]"},
			"$s12swiftfixture13g1mxEchoPairsySDySSSiGACF"},
		"g1mxEchoSet": {Func{Module: m, Name: "g1mxEchoSet", Params: []string{"Swift.Set<Swift.Int>"},
			Result: "Swift.Set<Swift.Int>"},
			"$s12swiftfixture11g1mxEchoSetyShySiGACF"},
		"g1mxOptionalInt": {Func{Module: m, Name: "g1mxOptionalInt", Params: []string{"Swift.Int?"},
			Result: "Swift.Int?"},
			"$s12swiftfixture15g1mxOptionalIntySiSgACF"},
		"g1mxEchoPair": {Func{Module: m, Name: "g1mxEchoPair", Params: []string{"swiftfixture.AccF2"},
			Result: "swiftfixture.AccF2", TypeKinds: accKinds()},
			"$s12swiftfixture12g1mxEchoPairyAA5AccF2VADF"},
		// A run of three identical back-references carries a repeat
		// count rather than being written three times.
		"g1mxThreeArrays": {Func{Module: m, Name: "g1mxThreeArrays",
			Params: []string{"[Swift.Int]", "[Swift.Int]", "[Swift.Int]"}, Result: "Swift.Int"},
			"$s12swiftfixture15g1mxThreeArraysySiSaySiG_A2CtF"},
		// A back-reference adjacent to a module context reference: one
		// A opens the run and each entry contributes a letter.
		"g1mxMixedRun": {Func{Module: m, Name: "g1mxMixedRun",
			Params: []string{"swiftfixture.AccF2", "swiftfixture.AccF2", "swiftfixture.AccF4"},
			Result: "Swift.Int", TypeKinds: accKinds()},
			"$s12swiftfixture12g1mxMixedRunySiAA5AccF2V_AdA0E2F4VtF"},
		// A bound generic whose base nominal repeats but whose
		// argument does not: the base alone is back-referenced.
		"g1mxVectorWidths": {Func{Module: m, Name: "g1mxVectorWidths",
			Params: []string{"Swift.SIMD4<Swift.Float>", "Swift.SIMD4<Swift.Double>"},
			Result: "Swift.Double"},
			"$s12swiftfixture16g1mxVectorWidthsySds5SIMD4VySfG_ADySdGtF"},
		// A standard substitution repeats through the S3S form and
		// never through a back-reference.
		"g1mxThreeStrings": {Func{Module: m, Name: "g1mxThreeStrings",
			Params: []string{"Swift.String", "Swift.String", "Swift.String"}, Result: "Swift.Int"},
			"$s12swiftfixture16g1mxThreeStringsySiSS_S2StF"},

		// Method signatures. A receiver takes entity indices before
		// the signature does, so the numbering differs from the
		// top-level case and the receiver's own type is a
		// back-reference where a top-level function would write it out.
		"G1mHolder.combine": {Func{Module: m, Nominal: "G1mHolder", NominalKind: Struct,
			Name: "combine", Params: []string{"swiftfixture.G1mHolder"}, Result: "Swift.Int",
			TypeKinds: accKinds()},
			"$s12swiftfixture9G1mHolderV7combineySiACF"},
		"G1mHolder.scale": {Func{Module: m, Nominal: "G1mHolder", NominalKind: Struct,
			Name: "scale", Params: []string{"swiftfixture.AccF2"}, Result: "Swift.Int",
			TypeKinds: accKinds()},
			"$s12swiftfixture9G1mHolderV5scaleySiAA5AccF2VF"},

		// An Objective-C block parameter. The convention is part of the
		// type and decides the form letter: XB where a thick escaping
		// closure writes c. The three Swift.Int atoms that fuse into
		// S3i are the function's result, the block's result and the
		// block's parameter, in that order.
		"callObjCBlock": {Func{Module: m, Name: "callObjCBlock",
			Params: []string{"@escaping @convention(block) (Swift.Int) -> Swift.Int", "Swift.Int"},
			Result: "Swift.Int"},
			"$s12swiftfixture13callObjCBlockyS3iXB_SitF"},
	}
}

// TestG1mSignaturesAgainstCompiler is G1m's gate of record. For every case it
// requires three things to agree: the symbol MangleFunc produces, the symbol
// written in the case, and the export table of the compiled fixture. A
// demangler round trip is not used and would not do: the demangler accepts
// forms the linker never emits, so a symbol that demangles cleanly can still
// name nothing.
func TestG1mSignaturesAgainstCompiler(t *testing.T) {
	lib := buildG1mFixture(t)
	exported := exportedSymbolSet(t, lib)

	h, err := dl.Dlopen(lib, dl.RTLD_LAZY)
	if err != nil {
		t.Fatalf("dlopen: %v", err)
	}
	defer dl.Dlclose(h)

	for name, tt := range g1mCases() {
		t.Run(name, func(t *testing.T) {
			got, err := MangleFunc(tt.fn)
			if err != nil {
				t.Fatalf("MangleFunc: %v", err)
			}
			if got != tt.want {
				t.Fatalf("MangleFunc = %q\n            want %q", got, tt.want)
			}
			if !exported[tt.want] {
				t.Fatalf("the fixture exports no symbol %q; the case and the "+
					"compiled fixture disagree about what was built", tt.want)
			}
			if _, err := dl.Dlsym(h, got); err != nil {
				t.Fatalf("dlsym %s: %v", got, err)
			}
		})
	}
}

// TestG1mInitializerAgainstCompiler covers the allocating initializer, whose
// result is a back-reference to the receiver the context already named.
func TestG1mInitializerAgainstCompiler(t *testing.T) {
	lib := buildG1mFixture(t)
	exported := exportedSymbolSet(t, lib)
	const want = "$s12swiftfixture9G1mHolderV4baseACSi_tcfC"
	got, err := MangleInitializer(Init{Module: "swiftfixture", Nominal: "G1mHolder", NominalKind: Struct,
		Labels: []string{"base"}, Params: []string{"Swift.Int"}})
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("MangleInitializer = %q, want %q", got, want)
	}
	if !exported[want] {
		t.Fatalf("the fixture exports no symbol %q", want)
	}
}

// TestG1mCoversEveryFixtureExport requires every g1mx declaration the fixture
// exports to be asserted above. A declaration added to the fixture and left
// out of the table would otherwise look measured because the suite is green.
func TestG1mCoversEveryFixtureExport(t *testing.T) {
	lib := buildG1mFixture(t)
	asserted := make(map[string]bool)
	for _, c := range g1mCases() {
		asserted[c.want] = true
	}
	for sym := range exportedSymbolSet(t, lib) {
		if !strings.Contains(sym, "g1mx") || !strings.HasSuffix(sym, "F") {
			continue
		}
		if !asserted[sym] {
			t.Errorf("the fixture exports %q and no case asserts it", sym)
		}
	}
}

// TestG1mRefusesUnmeasuredGrammar pins the productions G1m did not measure.
// Each must be an error naming the production: a wrong symbol is worse than no
// symbol, because it silently names another declaration.
func TestG1mRefusesUnmeasuredGrammar(t *testing.T) {
	tests := []struct {
		name string
		fn   Func
		want string
		// mangles is set for a case whose verdict changed: the grammar
		// it names is now encodable, and the symbol below is the one
		// swiftc emits for it. C1a admitted the nonescaping thick
		// function type; every other function type is still refused.
		mangles string
	}{
		{"generic type", Func{Module: "m", Name: "f",
			Params: []string{"Swift.Range<Swift.Int>"}}, "unmeasured generic type", ""},
		{"stdlib type", Func{Module: "m", Name: "f",
			Params: []string{"Swift.UInt16"}}, "unmeasured stdlib type", ""},
		{"module type without a kind", Func{Module: "m", Name: "f",
			Params: []string{"m.Thing"}}, "needs a nominal kind", ""},
		{"unqualified type", Func{Module: "m", Name: "f",
			Params: []string{"Thing"}}, "unqualified type", ""},
		{"nested type", Func{Module: "m", Name: "f",
			Params: []string{"Swift.String.Index"}}, "nested type", ""},
		// Was a refusal before C1a. Measured: swiftc emits
		// $s1m1fyyS2iXEF for public func f(_ g: (Int) -> Int) {}.
		{"function type", Func{Module: "m", Name: "f",
			Params: []string{"(Swift.Int) -> Swift.Int"}}, "", "$s1m1fyyS2iXEF"},
		{"two-parameter function type", Func{Module: "m", Name: "f",
			Params: []string{"(Swift.Int, Swift.Int) -> Swift.Int"}}, "only one is measured", ""},
		{"function type returning a function", Func{Module: "m", Name: "f",
			Params: []string{"(Swift.Int) -> (Swift.Int) -> Swift.Int"}}, "function type", ""},
		{"existential", Func{Module: "m", Name: "f",
			Params: []string{"any Swift.Error"}}, "unsupported type", ""},
		{"implicitly unwrapped optional", Func{Module: "m", Name: "f",
			Params: []string{"Swift.Int!"}}, "unsupported type", ""},
		// Was a refusal before the word-substitution slice, which needed
		// the labelled tuple for CoreAIRuntime's
		// tensorShapeAndType(atInout:) result. Measured: swiftc emits
		// $s1m1fyySi1a_Si1bt_tF for
		// public func f(_ g: (a: Swift.Int, b: Swift.Int)) {}. The
		// trailing _t is the lone tuple parameter's own wrapping, which
		// the same measurement pinned.
		{"labelled tuple element", Func{Module: "m", Name: "f",
			Params: []string{"(a: Swift.Int, b: Swift.Int)"}}, "", "$s1m1fyySi1a_Si1bt_tF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MangleFunc(tt.fn)
			if tt.mangles != "" {
				if err != nil {
					t.Fatalf("MangleFunc = %v, want %q", err, tt.mangles)
				}
				if got != tt.mangles {
					t.Errorf("MangleFunc = %q, want %q", got, tt.mangles)
				}
				return
			}
			if err == nil {
				t.Fatalf("MangleFunc = %q, want a refusal mentioning %q", got, tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("refused as %q, want a reason mentioning %q", err, tt.want)
			}
		})
	}
}

// TestG1mRefusesUnnameableEntity requires a signature past the last entity a
// letter can name to be refused rather than wrapped around into a
// back-reference naming a different entity.
func TestG1mRefusesUnnameableEntity(t *testing.T) {
	kinds := make(map[string]Nominal)
	var params []string
	for i := 0; i < 14; i++ {
		name := "swiftfixture.T" + string(rune('a'+i))
		kinds[name] = Struct
		params = append(params, name)
	}
	params = append(params, params[len(params)-1])
	_, err := MangleFunc(Func{Module: "swiftfixture", Name: "f", Params: params, TypeKinds: kinds})
	if err == nil {
		t.Fatal("a back-reference past the letter form was produced, want a refusal")
	}
	if !strings.Contains(err.Error(), "back-reference to entity") {
		t.Errorf("refused as %q, want a reason naming the back-reference limit", err)
	}
}

// buildG1mFixture compiles internal/fixture/fixture.swift the way a resilient
// framework is built and returns the library path.
func buildG1mFixture(t *testing.T) string {
	t.Helper()
	if lib := os.Getenv(fixtureDylibEnv); lib != "" {
		if _, err := os.Stat(lib); err == nil {
			return lib
		}
	}
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	lib := filepath.Join(t.TempDir(), "libswiftfixture.dylib")
	cmd := exec.Command(swiftc, "-emit-library", "-enable-library-evolution",
		"-module-name", "swiftfixture", "-o", lib,
		filepath.Join("..", "internal", "fixture", "fixture.swift"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	return lib
}

// exportedSymbolSet reads the fixture's exported Swift symbols.
func exportedSymbolSet(t *testing.T, lib string) map[string]bool {
	t.Helper()
	out, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatalf("nm: %v", err)
	}
	syms := make(map[string]bool)
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		s := strings.TrimPrefix(fields[2], "_")
		if strings.HasPrefix(s, "$s") {
			syms[s] = true
		}
	}
	if len(syms) == 0 {
		t.Fatal("no Swift symbols in the fixture; nm or the build is wrong")
	}
	return syms
}
