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
	// 413 -> 416: the Double? property lowering
	// (docs/specs/optfloat-prop-2026-09-03.md) bound the three Double?
	// getters of SwiftUI.ProgressiveImmersionStyle (initialImmersionAmount,
	// maximumImmersionAmount, minimumImmersionAmount), refused before as
	// "unsupported property type". Nothing was lost.
	// 416 -> 417: hasher-inout (docs/specs/hasher-inout-2026-09-03.md) bound
	// SwiftUI.__DesignTimeSelectionIdentifier.hash(into:) as Hash().
	// 417 -> 403: b3c9e6e refuses declarations whose parent is not
	// client-visible. Sixteen SwiftUI declarations refuse on that reason
	// (_EventDirections x7, _SystemShapeStyle x4, _ScrollViewConfig x2,
	// IsSelectionEnabledTraitKey, _IdentifiedViewsKey and
	// _PreviewProviderLocator); two already refused for another reason, so
	// the net is -14. All sixteen are SPI. Nothing client-visible was lost.
	// 403 -> 430: 469989c routes owned-value hashValue getters into
	// TestHashIntoDifferential instead of refusing them as "owned value
	// property: hashValue is seeded per process, so no oracle can witness its
	// value"; baa48a5 landed it on main. Twenty-seven SwiftUI declarations are
	// admitted and none is lost. All twenty-seven are a hashValue getter that
	// refused on exactly that reason at 370eaf5, measured by generating
	// SwiftUI at 370eaf5 and at baa48a5 and diffing the accepted identities.
	// Its author measured Foundation and SwiftUICore and named the CryptoKit
	// eight in c265c39; SwiftUI went unmeasured until this repin.
	// 430 -> 431: TabViewCustomization.resetSectionOrder(for:), which the
	// value chain now binds. See docs/specs/value-chain-string-parameters-2026-09-12.md.
	// 435 -> 436: SwiftUI.ext:DropOperation.Set.description.getter, whose
	// symbol $s7SwiftUI13DropOperationO3SetV11descriptionSSvg the receiver
	// chain binds as of 7473db18. No accepted declaration is lost.
	// 436 -> 437: SwiftUI.ext:DragDropPreviewsFormation.description.getter,
	// which this generator already emitted on the owned value and the
	// refusal ledger still listed, because acceptOwnedValueProperties
	// matched one of the two blanket strings. See
	// docs/specs/receiver-construction-root-causes-2026-09-15.md.
	// 437 -> 439: SwiftUI.AccessibilitySystemRotor.links(visited:) and
	// SwiftUI.ButtonBorderShape.roundedRectangle(radius:), static methods
	// whose Go names a property held; overloadName now names them by their
	// extra labels. Accepted but unverifiable: neither type has a public
	// initializer, so no differential case can construct one.
	requireAcceptedBaseline(t, len(parsed.Decls), len(current.Accepted), len(current.Refused), 439)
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
		// it. The counterfactual's gains stay at the same 13.
		"SwiftUI.ProgressiveImmersionStyle.aspectRatio.getter",
		// Three stored lets of type Double? reach the decision site
		// once the Double? property lowering
		// (docs/specs/optfloat-prop-2026-09-03.md) gives them a Go type.
		// Predicted not to appear in wantGained below because the
		// lowering is getter-only (the optional-float setter is dropped).
		// Refuted: measureStoredLetAsSettable is judged first, by the
		// non-scalar-with-setter refusal in propertyBinding, which runs
		// before the setter drop, so under the counterfactual the whole
		// property is refused and the corrected generator gains all three
		// (13 -> 16).
		"SwiftUI.ProgressiveImmersionStyle.initialImmersionAmount.getter",
		"SwiftUI.ProgressiveImmersionStyle.maximumImmersionAmount.getter",
		"SwiftUI.ProgressiveImmersionStyle.minimumImmersionAmount.getter",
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
		// 17 -> 16: SwiftUI.DropOperation.Set.init(rawValue: Swift.Int)
		// ($s7SwiftUI13DropOperationO3SetV8rawValueAESi_tcfC) left the delta
		// without leaving the build. 7473db18 resolves nested extension
		// targets, which binds SwiftUI.ext:DropOperation.Set.description.getter
		// ($s7SwiftUI13DropOperationO3SetV11descriptionSSvg) -- an instance
		// member the broken generator keeps too, so DropOperation.Set has a
		// receiver wrapper on both sides and its initializer no longer depends
		// on rawValue.getter to have somewhere to land. Measured: broken
		// accepted 418 -> 420 and corrected 435 -> 436 across 7473db18, 0 lost
		// on either side. rawValue.getter below is still differential.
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
		// 13 -> 16: see the wantReached note on these three.
		"SwiftUI.ProgressiveImmersionStyle.initialImmersionAmount.getter",
		"SwiftUI.ProgressiveImmersionStyle.maximumImmersionAmount.getter",
		"SwiftUI.ProgressiveImmersionStyle.minimumImmersionAmount.getter",
		"SwiftUI._PlatformViewRepresentableLayoutOptions.init(rawValue: Swift.Int)",
		"SwiftUI._PlatformViewRepresentableLayoutOptions.rawValue.getter",
		"SwiftUI.__DesignTimeSelectionIdentifier.identifier.getter",
	}
	if got, want := [3]int{diff.gained, diff.lost, diff.changed}, [3]int{16, 0, 0}; got != want {
		t.Fatalf("corrected-vs-broken gained/lost/changed = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(gained, wantGained) {
		t.Fatalf("corrected-vs-broken gains = %#v, want %#v", gained, wantGained)
	}
	// Seven rawValue/identifier getters bring six of their receivers'
	// initializers with them, yielding 13 declarations, plus the three
	// Double? getters (16). DropOperation.Set's initializer is the seventh
	// receiver's, and since 7473db18 it is no longer coupled.
	if got, want := 16, diff.gained; got != want {
		t.Fatalf("receiver couplings = %d, measured %d", got, want)
	}
	t.Logf("decision-site population=%d corrected-vs-broken gained/lost/changed=%d/%d/%d", len(population), diff.gained, diff.lost, diff.changed)
}
