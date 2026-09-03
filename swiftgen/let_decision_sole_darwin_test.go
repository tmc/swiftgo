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
	// 407 -> 409: the owned-value property getter slice bound
	// SwiftUI.ProgressiveImmersionStyle.aspectRatio.getter, whose type is
	// the same-module resilient struct SwiftUI.ProgressiveImmersionAspect,
	// and with it SwiftUI.ProgressiveImmersionStyle.init(), which was
	// refused only because that type had no bound member and so no
	// receiver wrapper. Both are named in requireAcceptedBaseline's doc
	// comment; nothing was lost.
	// 412 -> 413: K8 bound SwiftUI.InterfaceOrientation.id.getter, a String
	// getter on an init-less struct held as an owned value
	// (docs/specs/owned-value-props-2026-09-03.md).
	// 413 -> 414: hasher-inout (docs/specs/hasher-inout-2026-09-03.md) bound
	// SwiftUI.__DesignTimeSelectionIdentifier.hash(into:) as Hash().
	requireAcceptedBaseline(t, len(parsed.Decls), len(current.Accepted), len(current.Refused), 414)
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
		"SwiftUI.PreviewDevice.rawValue.getter",
		// A stored let whose type is not a scalar or a String. It
		// reaches a decision site for the first time with the
		// owned-value property getter slice, because
		// ownedValuePropertyBinding calls propertyBindingVisit too --
		// deliberately, so this census keeps seeing every stored let
		// the generator decides about rather than only the ones the
		// scalar path handles. Its type is the same-module resilient
		// struct SwiftUI.ProgressiveImmersionAspect.
		//
		// It is not in wantGained below, and that is the assertion
		// that matters here: the owned-value path is getter-only by
		// construction (it refuses any accessor that is not "get" and
		// any stored var), so measureStoredLetAsSettable cannot move
		// it. The counterfactual's gains stay at the same 14.
		"SwiftUI.ProgressiveImmersionStyle.aspectRatio.getter",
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
		"SwiftUI.PreviewDevice.init(rawValue: Swift.String)",
		"SwiftUI.PreviewDevice.init(stringLiteral: Swift.String)",
		"SwiftUI.PreviewDevice.rawValue.getter",
		"SwiftUI._PlatformViewRepresentableLayoutOptions.init(rawValue: Swift.Int)",
		"SwiftUI._PlatformViewRepresentableLayoutOptions.rawValue.getter",
		"SwiftUI.__DesignTimeSelectionIdentifier.identifier.getter",
	}
	if got, want := [3]int{diff.gained, diff.lost, diff.changed}, [3]int{14, 0, 0}; got != want {
		t.Fatalf("corrected-vs-broken gained/lost/changed = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(gained, wantGained) {
		t.Fatalf("corrected-vs-broken gains = %#v, want %#v", gained, wantGained)
	}
	// Six rawValue/identifier properties bring their receiver's initializers with
	// them, yielding 14 declarations total.
	if got, want := 14, diff.gained; got != want {
		t.Fatalf("receiver couplings = %d, measured %d", got, want)
	}
	t.Logf("decision-site population=%d corrected-vs-broken gained/lost/changed=%d/%d/%d", len(population), diff.gained, diff.lost, diff.changed)
}
