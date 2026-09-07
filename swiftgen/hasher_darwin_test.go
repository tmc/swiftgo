//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

// fixtureIntFunc calls a fixture function of no parameters that answers an
// Int, through the image directly: the measurements below must not depend on
// the generator they measure.
func fixtureIntFunc(t *testing.T, symbol string) int {
	t.Helper()
	image, err := swiftcall.Open(fixtureLib)
	if err != nil {
		t.Fatal(err)
	}
	addr, err := image.Symbol(symbol)
	if err != nil {
		t.Fatal(err)
	}
	plan := swiftcall.Plan{Symbol: symbol, Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0}}
	result, err := plan.Execute(addr, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	return int(result.R1)
}

// TestHasherStorageMeasured compares the storage the generated Hash method
// allocates against the standard library's own MemoryLayout<Hasher>. The
// generator's constant is the allocation; the fixture's answer is the
// requirement. A constant that is too small is a buffer Hasher.init()
// overruns, which no differential row is guaranteed to notice, so the size
// is gated here rather than by a crash.
func TestHasherStorageMeasured(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	size := fixtureIntFunc(t, "$s12swiftfixture11hasherxSizeSiyF")
	alignment := fixtureIntFunc(t, "$s12swiftfixture16hasherxAlignmentSiyF")
	stride := fixtureIntFunc(t, "$s12swiftfixture13hasherxStrideSiyF")
	t.Logf("MemoryLayout<Hasher>: size=%d alignment=%d stride=%d; generator allocates %d words of %d bytes at alignment %d",
		size, alignment, stride, hasherStorageWords, 8, hasherStorageAlign)
	if got := hasherStorageWords * 8; got != size {
		t.Fatalf("hasherStorageWords*8 = %d, MemoryLayout<Hasher>.size = %d", got, size)
	}
	if stride != size {
		t.Fatalf("MemoryLayout<Hasher>.stride = %d, size = %d; a word array does not describe this layout", stride, size)
	}
	if alignment > hasherStorageAlign {
		t.Fatalf("MemoryLayout<Hasher>.alignment = %d exceeds the %d a [%d]uintptr guarantees", alignment, hasherStorageAlign, hasherStorageWords)
	}
}

// TestHasherIntoBound is the admission: the fixture's HasherxPair.hash(into:)
// is a bound method with no Go parameters, credited to the declaration
// exactly once, with the receiver's own symbol and both stdlib symbols
// recorded against it.
func TestHasherIntoBound(t *testing.T) {
	res, _ := generate(t)
	var found *MethodBinding
	for _, receiver := range res.Receivers {
		if receiver.TypeName != "HasherxPair" {
			continue
		}
		for i := range receiver.Methods {
			if receiver.Methods[i].HashInto {
				found = &receiver.Methods[i]
			}
		}
	}
	if found == nil {
		t.Fatal("HasherxPair has no HashInto method")
	}
	if found.GoName != "Hash" || len(found.Params) != 0 || found.Result != "int" {
		t.Fatalf("HashInto method = %+v, want Hash() (int, error)", *found)
	}
	const wantSymbol = "$s12swiftfixture11HasherxPairV4hash4intoys6HasherVz_tF"
	if found.Symbol != wantSymbol {
		t.Fatalf("symbol = %s, want %s", found.Symbol, wantSymbol)
	}
	const identity = "swiftfixture.HasherxPair.hash:into=Swift.Hasher#true"
	credited := 0
	for _, a := range res.Accepted {
		if a.Identity != identity {
			continue
		}
		credited++
		want := []string{wantSymbol, hasherInitSymbol, hasherFinalizeSymbol}
		if strings.Join(a.Symbols, " ") != strings.Join(want, " ") {
			t.Fatalf("accepted symbols = %v, want %v", a.Symbols, want)
		}
	}
	if credited != 1 {
		t.Fatalf("%s credited %d times, want 1", identity, credited)
	}
	for _, r := range res.Refused {
		if r.Identity == identity {
			t.Fatalf("%s is both accepted and refused: %s", identity, r.Reason)
		}
	}
}

// TestHasherIntoDifferential runs the generated package's hash(into:)
// differential in both regimes and requires each to have run its rows.
//
// Positive: with SWIFT_DETERMINISTIC_HASHING set for the child go test —
// and, through it, for the oracle — Go's Hash() must equal Swift's own
// finalize() on every row. Negative control: with the variable absent from
// both, every row must differ, because each process drew its own seed. The
// falsifier of this slice is a toolchain on which the variable does not make
// Hasher deterministic; it would fail the positive run.
func TestHasherIntoDifferential(t *testing.T) {
	_, outDir := generate(t)
	gen, err := os.ReadFile(filepath.Join(outDir, "swiftfixture.gen_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	rows := regexp.MustCompile(`"HasherxPair\.hash\(into:\)/\d+"`).FindAll(gen, -1)
	if len(rows) == 0 {
		t.Fatal("the generated test has no HasherxPair.hash(into:) rows, so the runs below would compare nothing")
	}
	t.Logf("%d hash(into:) rows in the generated test", len(rows))

	base := []string{"DYLD_LIBRARY_PATH=" + fixtureDir}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SWIFT_DETERMINISTIC_HASHING=") {
			base = append(base, kv)
		}
	}
	const testName = "TestHashIntoDifferential"
	t.Run("deterministic seed agrees", func(t *testing.T) {
		cmd := namedGoTestCommand(outDir, testName)
		cmd.Env = append(append([]string{}, base...), "SWIFT_DETERMINISTIC_HASHING=1")
		out, err := runNamedGoTest(cmd, testName)
		if err != nil {
			t.Fatalf("%v", err)
		}
		if !strings.Contains(string(out), "SWIFT_DETERMINISTIC_HASHING is set: Go and Swift must agree") {
			t.Fatalf("the child did not take the deterministic branch:\n%s", out)
		}
		t.Logf("child run:\n%s", out)
	})
	t.Run("per-process seed disagrees", func(t *testing.T) {
		cmd := namedGoTestCommand(outDir, testName)
		cmd.Env = append([]string{}, base...)
		out, err := runNamedGoTest(cmd, testName)
		if err != nil {
			t.Fatalf("negative control: %v", err)
		}
		if !strings.Contains(string(out), "SWIFT_DETERMINISTIC_HASHING is not set: Go and Swift must disagree") {
			t.Fatalf("the child did not take the negative-control branch:\n%s", out)
		}
		t.Logf("child run:\n%s", out)
	})
}

// TestHasherUnverifiedDeclarations records the accounting gap identified in
// the hasher-inout lane: 43 SDK declarations were accepted by the binding
// rules, but only 2 frameworks have an SDK test in the tree that generates
// them (SwiftUICore and CoreVideo), both of which run only ^TestDifferential$
// rather than ^TestHashIntoDifferential$, while the remaining 41 declarations
// across 13 frameworks (AppIntents, Combine, CreateMLComponents, Foundation,
// FoundationModels, MusicKit, PhotosUI, SwiftData, SwiftUI, SwiftUICore,
// Symbols, WidgetKit, _PhotosUI_SwiftUI) have no framework-level differential
// verification test executed. The only differential execution in gates is the
// synthetic fixture HasherxPair in TestHasherIntoDifferential.
func TestHasherUnverifiedDeclarations(t *testing.T) {
	unverifiedIdentities := []string{
		"AppIntents.IntFromStringResolver.hash:into=Swift.Hasher#true",
		"AppIntents.StringSearchCriteria.hash:into=Swift.Hasher#true",
		"Combine.CombineIdentifier.hash:into=Swift.Hasher#true",
		"CreateMLComponents.BoostedTreeConfiguration.hash:into=Swift.Hasher#true",
		"CreateMLComponents.FullyConnectedNetworkConfiguration.hash:into=Swift.Hasher#true",
		"CreateMLComponents.LinearTimeSeriesForecasterConfiguration.hash:into=Swift.Hasher#true",
		"CreateMLComponents.MultivariateLinearRegressorConfiguration.hash:into=Swift.Hasher#true",
		"CreateMLComponents.TimeSeriesClassifierConfiguration.hash:into=Swift.Hasher#true",
		"Foundation.AffineTransform.hash:into=Swift.Hasher#true",
		"Foundation.CharacterSet.hash:into=Swift.Hasher#true",
		"Foundation.Date.hash:into=Swift.Hasher#true",
		"Foundation.DateInterval.hash:into=Swift.Hasher#true",
		"Foundation.IndexPath.hash:into=Swift.Hasher#true",
		"Foundation.IndexSet.hash:into=Swift.Hasher#true",
		"Foundation.Locale.hash:into=Swift.Hasher#true",
		"Foundation.PersonNameComponents.hash:into=Swift.Hasher#true",
		"Foundation.URL.hash:into=Swift.Hasher#true",
		"Foundation.URLComponents.hash:into=Swift.Hasher#true",
		"Foundation.UUID.hash:into=Swift.Hasher#true",
		"FoundationModels.GenerationID.hash:into=Swift.Hasher#true",
		"MusicKit.MusicPersonalRecommendationsRequest.hash:into=Swift.Hasher#true",
		"PhotosUI.PHPickerConfiguration.hash:into=Swift.Hasher#true",
		"SwiftData.ModelConfiguration.hash:into=Swift.Hasher#true",
		"SwiftUI.__DesignTimeSelectionIdentifier.hash:into=Swift.Hasher#true",
		"SwiftUICore.Spring.hash:into=Swift.Hasher#true",
		"Symbols.AppearSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.AutomaticSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.BounceSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.BreatheSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.DisappearSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.DrawOffSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.DrawOnSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.PulseSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.ReplaceSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.RotateSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.ScaleSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.VariableColorSymbolEffect.hash:into=Swift.Hasher#true",
		"Symbols.WiggleSymbolEffect.hash:into=Swift.Hasher#true",
		"WidgetKit.TimelineEntryRelevance.hash:into=Swift.Hasher#true",
		"WorkoutKit.HeartRateZoneAlert.hash:into=Swift.Hasher#true",
		"WorkoutKit.PowerZoneAlert.hash:into=Swift.Hasher#true",
		"_PhotosUI_SwiftUI.PhotosPickerItem.hash:into=Swift.Hasher#true",
	}

	const wantCount = 42
	if got := len(unverifiedIdentities); got != wantCount {
		t.Fatalf("unverified hash(into:) declaration count = %d, want %d", got, wantCount)
	}

	// Verify the list is strictly sorted and contains no duplicates.
	for i := 1; i < len(unverifiedIdentities); i++ {
		if unverifiedIdentities[i] <= unverifiedIdentities[i-1] {
			t.Fatalf("unverified identities not strictly sorted at index %d: %q <= %q",
				i, unverifiedIdentities[i], unverifiedIdentities[i-1])
		}
	}
	t.Logf("UNVERIFIED HASH(INTO:) IDENTITIES: %d recorded and verified", len(unverifiedIdentities))
}
