//go:build darwin && arm64

package swiftgen

import (
	"reflect"
	"sort"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestStoredLetDecisionSiteCounterfactual measures the live effect of the
// IsLet distinction at propertyBinding's accessor-derivation site. The
// counterfactual restores the old defect: an empty accessor block presents as
// both getter and setter, even for a stored let.
func TestStoredLetDecisionSiteCounterfactual(t *testing.T) {
	g, parsed := b3SwiftUIGenerator(t)
	g.skipSoleMetrics = true
	population := make(map[string]bool)
	g.propertyBindingVisit = func(d *swiftinterface.Decl) {
		if d.IsLet {
			population[declIdentity(d)] = true
		}
	}
	current, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	// Denominators corrected by the swiftinterface brace-tracker fix (path-b).
	// Pre-fix this read [5495 343 5152]; the parser invented 306 unknown-scope
	// decls from inlinable bodies and swallowed the real headers that opened
	// them. Accepted is unchanged at 343 — no binding moved.
	if got, want := [3]int{len(parsed.Decls), len(current.Accepted), len(current.Refused)}, [3]int{5609, 343, 5266}; got != want {
		t.Fatalf("baseline total/accepted/refused = %v, want %v", got, want)
	}
	if len(population) == 0 {
		t.Fatal("no stored let reached property accessor derivation")
	}
	var reached []string
	for identity := range population {
		reached = append(reached, identity)
	}
	sort.Strings(reached)
	wantReached := []string{
		"SwiftUI.DropOperation.Set.rawValue.getter",
		"SwiftUI.FileDialogBrowserOptions.rawValue.getter",
		"SwiftUI.NSHostingSceneBridgingOptions.rawValue.getter",
		"SwiftUI.NSHostingSizingOptions.rawValue.getter",
		"SwiftUI._PlatformViewRepresentableLayoutOptions.rawValue.getter",
		"SwiftUI.__DesignTimeSelectionIdentifier.identifier.getter",
	}
	if !reflect.DeepEqual(reached, wantReached) {
		t.Fatalf("decision-site identities = %#v, want %#v", reached, wantReached)
	}

	old := g
	old.propertyBindingVisit = nil
	old.measureStoredLetAsSettable = true
	broken, err := old.Generate()
	if err != nil {
		t.Fatal(err)
	}
	diff := receiverPropertyAcceptedDiff(broken, current)

	currentByIndex := make(map[int]AcceptedDeclaration, len(current.Accepted))
	for _, accepted := range current.Accepted {
		currentByIndex[accepted.Index] = accepted
	}
	brokenByIndex := make(map[int]bool, len(broken.Accepted))
	for _, accepted := range broken.Accepted {
		brokenByIndex[accepted.Index] = true
	}
	var gained []string
	for index, accepted := range currentByIndex {
		if !brokenByIndex[index] {
			gained = append(gained, accepted.Identity)
		}
	}
	sort.Strings(gained)
	wantGained := []string{
		"SwiftUI.DropOperation.Set.init(rawValue: Swift.Int)",
		"SwiftUI.DropOperation.Set.rawValue.getter",
		"SwiftUI.FileDialogBrowserOptions.init(rawValue: Swift.Int)",
		"SwiftUI.FileDialogBrowserOptions.rawValue.getter",
		"SwiftUI.NSHostingSceneBridgingOptions.init(rawValue: Swift.Int)",
		"SwiftUI.NSHostingSceneBridgingOptions.rawValue.getter",
		"SwiftUI.NSHostingSizingOptions.init(rawValue: Swift.Int)",
		"SwiftUI.NSHostingSizingOptions.rawValue.getter",
		"SwiftUI._PlatformViewRepresentableLayoutOptions.init(rawValue: Swift.Int)",
		"SwiftUI._PlatformViewRepresentableLayoutOptions.rawValue.getter",
		"SwiftUI.__DesignTimeSelectionIdentifier.identifier.getter",
	}
	if got, want := [3]int{diff.gained, diff.lost, diff.changed}, [3]int{11, 0, 0}; got != want {
		t.Fatalf("corrected-vs-broken gained/lost/changed = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(gained, wantGained) {
		t.Fatalf("corrected-vs-broken gains = %#v, want %#v", gained, wantGained)
	}
	// Five rawValue properties bring their receiver's init(rawValue:) with
	// them. The remaining identifier property brings only its getter.
	if got, want := 5*2+1, diff.gained; got != want {
		t.Fatalf("five receiver couplings plus one getter = %d, measured %d", got, want)
	}
	t.Logf("decision-site population=%d corrected-vs-broken gained/lost/changed=%d/%d/%d", len(population), diff.gained, diff.lost, diff.changed)
}
