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
	requireAcceptedBaseline(t, len(parsed.Decls), len(base.Accepted), len(base.Refused), 343)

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
	// Pre-fix (before the path-b brace-tracker correction) this read
	// init 600, var 164: 294 of those inits and 12 of those vars were
	// invented from inlinable bodies the parser read as declarations.
	wantKinds := map[swiftinterface.DeclKind]int{
		swiftinterface.KindInit: 1031, swiftinterface.KindVar: 152, swiftinterface.KindSubscript: 5,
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
	// Corrected denominators (path-b brace-tracker fix). Pre-fix this map
	// carried "enclosing scope unread": 49 — every one of those was a decl
	// invented from an inlinable body — and understated the real families
	// whose headers the parser had swallowed.
	wantBlockers := map[string]int{
		"accessor coroutine":                    3,
		// The six families below moved by exactly 466 in total when the
		// initDeclAt restore made generic initializers visible: the same
		// 466 that moved this test's "init" population 565 -> 1031, and
		// the same 466 that moved swiftui_first_blocker's "top-level kind
		// is not a function" 1402 -> 1868. Counted three ways, closing
		// each time with no residue, which is why these are derived and
		// not observed.
		//
		//	generic runtime witness table       4 -> 187   +183
		//	generic runtime substitution map   19 -> 159   +140
		//	emit-into-client linkage          147 -> 244    +97
		//	actor isolation                    49 ->  90    +41
		//	generic parameter metadata        204 -> 207     +3
		//	inlinable symbol resolution         5 ->   7     +2
		//	                                               ----
		//	                                                466
		"actor isolation":                       90,
		"async call convention":                 3,
		"emit-into-client linkage":              244,
		"extension target in foreign module":    92,
		"extension target is generic":           53,
		"extension target is protocol":          1,
		"extension target missing or ambiguous": 1,
		"extension with conformance":            66,
		"extension with where clause":           64,
		"generic parameter metadata":            207,
		"generic runtime substitution map":      159,
		"generic runtime witness table":         187,
		"inlinable symbol resolution":           7,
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
