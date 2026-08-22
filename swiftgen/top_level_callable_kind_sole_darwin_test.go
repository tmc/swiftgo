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
	if got, want := [3]int{len(parsed.Decls), len(base.Accepted), len(base.Refused)}, [3]int{5495, 343, 5152}; got != want {
		t.Fatalf("baseline total/accepted/refused = %v, want %v", got, want)
	}

	target := make(map[int]bool)
	kinds := make(map[swiftinterface.DeclKind]int)
	for _, refusal := range base.Refused {
		if refusal.Reason != initializerKindReason {
			continue
		}
		kind := parsed.Decls[refusal.Index].Kind
		if callableNonFunctionKind(kind) {
			target[refusal.Index] = true
			kinds[kind]++
		}
	}
	if len(target) == 0 {
		t.Fatal("callable-kind gate has an empty population")
	}
	wantKinds := map[swiftinterface.DeclKind]int{
		swiftinterface.KindInit: 600, swiftinterface.KindVar: 164, swiftinterface.KindSubscript: 5,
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
	wantBlockers := map[string]int{
		"accessor coroutine":                    3,
		"actor isolation":                       36,
		"async call convention":                 2,
		"emit-into-client linkage":              245,
		"enclosing scope unread":                49,
		"extension target in foreign module":    91,
		"extension target is generic":           46,
		"extension target is protocol":          1,
		"extension target missing or ambiguous": 1,
		"extension with conformance":            57,
		"extension with where clause":           53,
		"generic parameter metadata":            143,
		"generic runtime substitution map":      19,
		"generic runtime witness table":         4,
		"inlinable symbol resolution":           8,
		"nested extension":                      10,
		"unmeasured standard type lowering":     1,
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
	for _, kind := range []swiftinterface.DeclKind{swiftinterface.KindInit, swiftinterface.KindVar, swiftinterface.KindSubscript} {
		d := swiftinterface.Decl{
			Module: "Metric", ManglingModule: "Metric", Kind: kind,
			Name: "positive", Verdict: swiftinterface.VerdictDirect, IsPublic: true,
			Results: []string{"Swift.Int"},
		}
		if _, why := g.bind(&d); why != initializerKindReason {
			t.Fatalf("null-control %s reason = %q, want %q", kind, why, initializerKindReason)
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
