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
	requireAcceptedBaseline(t, len(parsed.Decls), len(base.Accepted), len(base.Refused), 407)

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
	// Admitting throwing initializers (docs/specs/abi-edge-throwing-init-
	// 2026-09-02.md) returned 6 inits, 256 -> 262: SwiftUI's throwing
	// initializers were refused for the throw before their kind was
	// reached; now the kind is the sole refusal.
	wantKinds := map[swiftinterface.DeclKind]int{
		swiftinterface.KindInit: 262, swiftinterface.KindVar: 90,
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
	// became 271, and the other five buckets did not move. The six throwing
	// initializers that joined the population go to method selection (271
	// -> 274), generic receiver parent (50 -> 51) and protocol witness
	// dispatch (0 -> 2); gained/lost/changed stays 0/0/0.
	wantBlockers := map[string]int{
		"extension receiver wrapper": 3,
		"frozen receiver":            20,
		"generic receiver parent":    51,
		"protocol witness dispatch":  2,
		"receiver method selection":  274,
		"receiver parent kind":       1,
		"static member metatype":     1,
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
