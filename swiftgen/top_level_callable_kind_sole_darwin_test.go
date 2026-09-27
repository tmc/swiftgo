//go:build darwin && arm64

package swiftgen

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestTopLevelCallableKindSoleCounterfactual lifts only bind's declaration-kind
// gate for callable declaration kinds. Nominal declarations and deinitializers
// remain refused because they name no call entry point.
func TestTopLevelCallableKindSoleCounterfactual(t *testing.T) {
	g, parsed := b3SwiftUIGenerator(t)
	g.skipSoleMetrics = true
	base, err := g.Generate()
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
	// 412 -> 413: K8 (docs/specs/owned-value-props-2026-09-03.md) bound
	// SwiftUI.InterfaceOrientation.id.getter, a String getter on an
	// init-less struct held as an owned value.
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
	requireAcceptedBaseline(t, len(parsed.Decls), len(base.Accepted), len(base.Refused), 439)

	target := make(map[int]bool)
	kinds := make(map[swiftinterface.DeclKind]int)
	for _, refusal := range base.Refused {
		d := &parsed.Decls[refusal.Index]
		if callableNonFunctionKind(d.Kind) && !blockingVerdict(d.Verdict) {
			target[refusal.Index] = true
			kinds[d.Kind]++
		}
	}
	t.Logf("MEASURED callable-kind population = %#v (total %d)", kinds, len(target))
	if len(target) == 0 {
		t.Fatal("callable-kind gate has an empty population")
	}
	// Derived from the run this test performs, not carried over. The
	// selector above changed with the Phase 1 gate repair: it used to match
	// the blanket refusal string, which labelled every non-function member
	// alike, so it swept in 1031 inits, 152 vars and 5 subscripts whose real
	// blocker was their own verdict — generic signature, actor isolation,
	// emit-into-client — and not their kind at all. The structural selector
	// keeps only declarations bind refuses SOLELY for their kind, which is
	// what the counterfactual asks about. That is the whole 1188 -> 389 drop.
	// No subscript survives it: every subscript in this fixture carries a
	// blocking verdict of its own, so the kind gate is not what refuses it.
	// The value chain admitted by shape then took 1 init and 42 vars out of
	// this population: members of a nested non-frozen struct that used to be
	// refused for their kind now reach the receiver route and are accepted
	// or refused there, so the kind gate no longer sees them.
	// The owned-value property getter slice took one more init out:
	// SwiftUI.ProgressiveImmersionStyle.init(), which is accepted now and
	// so is no longer in base.Refused for this selector to see. The var
	// count is unchanged at 90, and that is the check on the story: the
	// property that admitted the initializer,
	// ProgressiveImmersionStyle.aspectRatio.getter, was never in this
	// population, because it is a member of a value-chain receiver and was
	// already refused on the receiver route ("unsupported property type"),
	// not by the kind gate.
	//
	// 255 -> 261 with the throwing-initializer slice
	// (docs/specs/abi-edge-throwing-init-2026-09-02.md): SwiftUI's throwing
	// initializers were refused for the throw before their kind was
	// reached; now the kind is the sole refusal. The slice alone showed
	// 256 -> 262; the integration branch had already bound one of those.
	// var 90 -> 88: b3c9e6e refuses the two client-invisible defaultValue
	// getters (_IdentifiedViewsKey and IsSelectionEnabledTraitKey) one
	// blocker before their kind is reached, so they leave this population.
	// init is unchanged at 261: none of the sixteen is an initializer.
	wantKinds := map[swiftinterface.DeclKind]int{
		// init 261 -> 225: the same 36 phantom initializers the prose
		// fix removes from SwiftUI. var is unchanged at 88.
		// init 223 -> 232: this population is the same computed set as
		// TestInitializerCensus's SwiftUI initializer-kind population
		// (refusals whose kind is callable-non-function and whose verdict
		// does not itself block), which moved 223 -> 232 over the same
		// ladder; 026cabd5 fixes a verdict misclassification that had been
		// hiding them behind a generic-signature blocker. var is unchanged
		// at 88 and no accepted declaration is lost.
		swiftinterface.KindInit: 232, swiftinterface.KindVar: 88,
	}
	if !reflect.DeepEqual(kinds, wantKinds) {
		t.Fatalf("callable-kind population = %#v, want %#v", kinds, wantKinds)
	}

	alt := g
	alt.Decls = append([]swiftinterface.Decl(nil), g.Decls...)
	for index := range target {
		alt.Decls[index].Kind = swiftinterface.KindFunc
	}
	after, err := alt.Generate()
	if err != nil {
		t.Fatal(err)
	}
	diff := receiverPropertyAcceptedDiff(base, after)

	blockers := make(map[string]int)
	accounted := diff.gained
	for _, refusal := range after.Refused {
		if !target[refusal.Index] {
			continue
		}
		family, ok := swiftUIFirstBlockerFamily(refusal.Reason)
		if !ok {
			switch {
			case strings.HasPrefix(refusal.Reason, "accessor-coroutine: "):
				family = "accessor coroutine"
			case strings.HasPrefix(refusal.Reason, "static method of extension "):
				family = "static member metatype"
			case refusal.Reason == "unsupported-shape: enclosing scope unread":
				family = "enclosing scope unread"
			default:
				t.Fatalf("counterfactual index %d has unclassified next reason %q", refusal.Index, refusal.Reason)
			}
		}
		blockers[family]++
		accounted++
	}
	if accounted != len(target) {
		t.Fatalf("counterfactual accounted for %d of %d target declarations", accounted, len(target))
	}
	// Observed from the lifted run. Every one of the 346 is still refused
	// after the kind gate is lifted, and the receiver path is what refuses
	// them: 271 fail receiver method selection alone. gained/lost/changed is
	// 0/0/0 below, so the measured worth of the kind gate is zero accepted
	// declarations — the kinds it blocks would be blocked by the receiver
	// path regardless. The 43 that left this population when the value chain
	// was admitted by shape were all in the method-selection bucket: 314
	// became 271, and the other five buckets did not move.
	//
	// 271 -> 270 with the owned-value property getter slice: the one
	// initializer that left the population above,
	// SwiftUI.ProgressiveImmersionStyle.init(), was in this bucket, so it
	// leaves the histogram with it. The other five buckets again did not
	// move, and the counterfactual still admits nothing
	// (gained/lost/changed 0/0/0): the departure is a binding at baseline,
	// not a reclassification.
	//
	// The six throwing initializers that joined the population
	// (docs/specs/abi-edge-throwing-init-2026-09-02.md) go to method
	// selection (270 -> 273), generic receiver parent (50 -> 51) and
	// protocol witness dispatch (0 -> 2); gained/lost/changed stays 0/0/0.
	wantBlockers := map[string]int{
		// The nine initializers the population gained (init 223 -> 232)
		// distribute here as extension receiver wrapper 3 -> 5, frozen
		// receiver 20 -> 21, generic receiver parent 15 -> 18 and receiver
		// method selection 155 -> 158. That is the same nine, and the same
		// +2/+1/+3/+3 shape, that TestInitializerCensus records for SwiftUI
		// under its own label vocabulary. 026cabd5 fixes the verdict
		// misclassification that had been hiding them. Nothing is lost.
		// macOS unavailable 115 -> 114 and receiver method selection
		// 158 -> 157: the two defaultValue getters b3c9e6e refuses are
		// gone from this population, so their next blockers go with them.
		"extension receiver wrapper": 5,
		"frozen receiver":            21,
		// 51 -> 15: the same 36 phantom initializers the prose fix
		// removes from SwiftUI, all of which blocked here.
		"generic receiver parent":   18,
		"protocol witness dispatch": 2,
		// 273 until the main-pi-session merge named unavailable
		// receiver members ahead of method selection: 115 of the
		// 273 are out of reach at macOS 26.0.
		"macOS unavailable": 114,
		// "receiver method selection" 158 -> 0 when the refusal path
		// began reporting the cause the receiver pass recorded: the kind
		// lift makes each initializer a method named init, which Go
		// cannot spell. The same 158 rows; a relabel.
		"Go identifier spelling": 158,
		"receiver parent kind":   1,
		// "static member metatype" until the static surface
		// (docs/specs/static-surface-by-metadata-2026-09-02.md): the one
		// static member here is a class's, which the static-method
		// path now refuses by its parent's kind.
		"static method receiver kind": 1,
	}
	if got, want := [3]int{diff.gained, diff.lost, diff.changed}, [3]int{0, 0, 0}; got != want {
		t.Fatalf("gained/lost/changed = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(blockers, wantBlockers) {
		t.Fatalf("next blockers = %#v, want %#v", blockers, wantBlockers)
	}

	var names []string
	for family := range blockers {
		names = append(names, family)
	}
	sort.Strings(names)
	t.Logf("population=%d kinds=%v gained/lost/changed=%d/%d/%d", len(target), kinds, diff.gained, diff.lost, diff.changed)
	for _, family := range names {
		t.Logf("next blocker %d %s", blockers[family], family)
	}
}

func callableNonFunctionKind(kind swiftinterface.DeclKind) bool {
	switch kind {
	case swiftinterface.KindInit, swiftinterface.KindVar, swiftinterface.KindSubscript:
		return true
	}
	return false
}

// TestTopLevelCallableKindCounterfactualMoves proves the zero above is not a
// counter stuck at zero. Each selected kind reaches a binding after the same
// kind lift; declaration-only kinds and deinit remain outside its population.
func TestTopLevelCallableKindCounterfactualMoves(t *testing.T) {
	g := Generator{Module: "Metric", MinimumMacOS: "26.0", Probe: func(string) error { return nil }}
	expectedReasons := map[swiftinterface.DeclKind]string{
		swiftinterface.KindInit:      "initializer is ambiguous or unsupported",
		swiftinterface.KindVar:       "property is not callable as a top-level function",
		swiftinterface.KindSubscript: "subscript is unsupported",
	}
	for _, kind := range []swiftinterface.DeclKind{swiftinterface.KindInit, swiftinterface.KindVar, swiftinterface.KindSubscript} {
		d := swiftinterface.Decl{
			Module: "Metric", ManglingModule: "Metric", Kind: kind,
			Name: "positive", Verdict: swiftinterface.VerdictDirect, IsPublic: true,
			Results: []string{"Swift.Int"},
		}
		wantReason := expectedReasons[kind]
		if _, why := g.bind(&d); why != wantReason {
			t.Fatalf("null-control %s reason = %q, want %q", kind, why, wantReason)
		}
		d.Kind = swiftinterface.KindFunc
		if binding, why := g.bind(&d); why != "" || binding.Symbol == "" {
			t.Fatalf("lifted %s control: binding=%+v reason=%q", kind, binding, why)
		}
	}
	for _, kind := range []swiftinterface.DeclKind{swiftinterface.KindStruct, swiftinterface.KindEnum, swiftinterface.KindClass, swiftinterface.KindDeinit} {
		if callableNonFunctionKind(kind) {
			t.Fatalf("correctness kind %s entered callable counterfactual", kind)
		}
	}
}
