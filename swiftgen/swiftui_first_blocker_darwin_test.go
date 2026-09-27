//go:build darwin && arm64

package swiftgen

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

// TestSwiftUIFirstBlockerCensus records the generator's first refusal for
// every declaration it declines in the SwiftUI framework interface.
func TestSwiftUIFirstBlockerCensus(t *testing.T) {
	g, parsed := b3SwiftUIGenerator(t)
	res, err := g.Generate()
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
	// whose symbol is $s7SwiftUI25DragDropPreviewsFormationV11descriptionSSvg.
	// dc5d9e50 admits it by no longer refusing a getter the receiver chain
	// has already emitted, which is the same shape as the entry above.
	// Measured, not inferred: the accepted identities were dumped at
	// 7473db18 and at HEAD against one live SDK and diffed in both
	// directions -- one gained, none lost -- and git bisect over the 65
	// revisions between them names dc5d9e50 as the first that admits it.
	// 437 -> 439: SwiftUI.AccessibilitySystemRotor.links(visited:) and
	// SwiftUI.ButtonBorderShape.roundedRectangle(radius:), static methods
	// whose Go names a property held; overloadName now names them by their
	// extra labels. Accepted but unverifiable: neither type has a public
	// initializer, so no differential case can construct one.
	requireAcceptedBaseline(t, len(parsed.Decls), len(res.Accepted), len(res.Refused), 439)

	type row struct {
		reason string
		count  int
	}
	// Six families moved when the initDeclAt restore made generic
	// initializers visible to the parser. The accounting closes with no
	// residue, which is why these counts are derived rather than observed:
	//
	//	module total   5609 -> 6151   +542
	//	refused        5266 -> 5808   +542   (accepted unchanged at 343)
	//
	//	top-level kind is not a function  1402 -> 1868   +466
	//	generic receiver parent            340 ->  394    +54
	//	frozen receiver                    139 ->  150    +11
	//	generic runtime witness table      394 ->  401     +7
	//	actor isolation                    295 ->  298     +3
	//	emit-into-client linkage           344 ->  345     +1
	//	                                                  ----
	//	                                                   542
	//
	// Every new declaration is refused and lands in exactly one family. The
	// +466 cross-checks against top_level_callable_kind_sole, whose "init"
	// population moved 565 -> 1031 by the same 466: the identical generic
	// initializers counted once as a callable kind and once as a first
	// blocker.
	families := swiftUIFirstBlockerCounts(t, res.Refused)
	kinds := make(map[string]map[string]int)
	rawReasons := make(map[string]int)
	for _, refusal := range res.Refused {
		family, ok := swiftUIFirstBlockerFamily(refusal.Reason)
		if !ok {
			t.Fatalf("unclassified first blocker at index %d (%s): %q", refusal.Index, refusal.Identity, refusal.Reason)
		}
		if kinds[family] == nil {
			kinds[family] = make(map[string]int)
		}
		kinds[family][string(parsed.Decls[refusal.Index].Kind)]++
		rawReasons[refusal.Reason]++
	}
	// Corrected denominators (path-b brace-tracker fix). Pre-fix this census
	// counted 306 decls invented from inlinable bodies and missed the real
	// headers that opened them; the accepted set did not move.
	//
	// Two families lost one row each to the owned-value property getter
	// slice, and refused fell 5744 -> 5742 by exactly those two:
	//
	//	receiver property type lowering   501 -> 500
	//	receiver initializer selection    190 -> 189
	//
	// The first is ProgressiveImmersionStyle.aspectRatio.getter, whose
	// type is the same-module resilient struct
	// SwiftUI.ProgressiveImmersionAspect. The second is
	// ProgressiveImmersionStyle.init(), which the property admitted by
	// causing a receiver wrapper to be built for that type at all. No
	// other family moved, so nothing was reclassified: both rows left the
	// refused set by being bound.
	// The main-pi-session merge names a receiver member out of reach at
	// the target by its own availability clause before any other
	// predicate runs, so 116 rows moved into "macOS unavailable" (83 ->
	// 199) out of eleven other families, the largest being receiver
	// initializer selection (-35), receiver method selection (-20) and
	// generic runtime witness table (-19). Module total, refused and
	// accepted (412) are unchanged: a pure re-labeling.
	// 026cabd5 stops reading a generic signature out of an initializer's
	// parameter types: before it, any init line containing "<" and ">" was
	// tagged generic_sig, so a concrete use such as
	// Swift.KeyPath<RowValue, Swift.Int32> named "generic: generic
	// signature" as the first blocker. 161 SwiftUI initializers now fall
	// through to the blocker they always had. They leave three families --
	// generic parameter metadata (194 -> 46), generic runtime substitution
	// map (160 -> 141) and generic runtime witness table (568 -> 567) --
	// and land in eight: extension with conformance (97 -> 173), extension
	// with where clause (75 -> 123), extension target is generic (60 ->
	// 86), extension target in foreign module (562 -> 570), receiver
	// initializer selection (155 -> 158), unsupported scalar or vector type
	// (10 -> 13), extension initializer mangling (3 -> 5) and unmeasured
	// standard type lowering (14 -> 16). The donors give up 168 and the
	// recipients take 168 with no residue; the refused identity set is
	// unchanged, so this is a pure re-labeling.
	// 50d3c734 applies the same correction to subscripts. Three rows leave
	// generic parameter metadata (46 -> 43): IndexedIdentifierCollection
	// and SectionedFetchResults surface the subscript-metadata reason
	// (subscript receiver 9 -> 11) and ext:_ScrollableLayout surfaces its
	// extension's conformance (173 -> 174).
	// 7473db18 keys nested nominals by their parent path, so an extension
	// on a nested target resolves. Five rows leave "extension target
	// missing or ambiguous" (7 -> 2): the four DragSession/DropSession
	// description and debugDescription getters surface "unmeasured:
	// property" (16 -> 20), and SwiftUI.ext:DropOperation.Set
	// .description.getter is accepted (435 -> 436). No accepted
	// declaration is lost at any commit in the range; measured by
	// generating SwiftUI at b379deed and at each later commit that touches
	// the census source set and diffing the accepted identities.
	wantFamilies := map[string]int{
		"Swift callback":             3,
		"accessor coroutine":         5,
		"actor isolation":            360,
		"async call convention":      7,
		"deinitializer":              15,
		"emit-into-client linkage":   590,
		"extension receiver wrapper": 17,
		// 560 -> 562: 2 SwiftUI failable inits on foreign module extensions now visible.
		"extension target in foreign module": 570,
		// The declaration scan no longer reads a declaration out of an
		// attribute's quoted prose, which removes 118 SwiftUI rows, all
		// of them refusals. They land in five families and nowhere else:
		// "extension target is generic" 61 -> 60, "extension with where
		// clause" 85 -> 75, "generic parameter metadata" 251 -> 194,
		// "generic receiver parent" 387 -> 346 and "subscript receiver"
		// 18 -> 9. The drops sum to 118 with no residue.
		"extension target is generic":           86,
		"extension target is protocol":          123,
		"extension target missing or ambiguous": 2,
		"extension with conformance":            174,
		"extension with where clause":           123,
		"frozen receiver":                       146,
		"generic parameter metadata":            43,
		// 383 -> 387: 4 SwiftUI failable inits on generic parents now visible.
		"generic receiver parent":           346,
		"generic runtime layout constraint": 2,
		"generic runtime substitution map":  141,
		"generic runtime witness table":     567,
		"inlinable symbol resolution":       85,
		// hasher-inout (docs/specs/hasher-inout-2026-09-03.md): 40 rows
		// left "inout parameter storage" (50 -> 10), every one a
		// hash(into: inout Swift.Hasher) that swiftinterface no longer
		// refuses. One, SwiftUI.__DesignTimeSelectionIdentifier, is
		// accepted (413 -> 414); the other 39 are on receivers no wrapper
		// is built for and now surface the receiver-inout reason
		// ("receiver inout storage" 1 -> 40).
		"inout parameter storage": 10,
		"macOS unavailable":       203,
		// "mutating self storage" was 21 -> 20 when the value chain
		// admitted a String parameter and
		// SwiftUI.TabViewCustomization.resetSectionOrder(for:) bound.
		// Its other 20 are relabelled below.
		"nested extension":                  21,
		"nested receiver kind":              8,
		"non-final class metatype dispatch": 3,
		// The refusal path reports the cause the receiver pass recorded
		// instead of a default, and the three default families empty.
		// Measured by dumping (identity, reason) at 1376d176 and after,
		// accepted 437 -> 437 with no identity gained or lost:
		//
		//	receiver initializer selection -> parameter type lowering        45
		//	receiver initializer selection -> receiver wraps no member      113
		//	receiver method selection      -> parameter type lowering        27
		//	receiver method selection      -> receiver storage construction  27
		//	mutating self storage          -> mutating value result          10
		//	mutating self storage          -> value chain lowering            6
		//	mutating self storage          -> receiver storage construction   4
		//
		// 158 + 54 + 20 = 232 rows, all relabels. The three keys are
		// dropped rather than pinned at 0 because the map records the
		// families that fire.
		"mutating value result":         10,
		"parameter type lowering":       136,
		"protocol witness dispatch":     25,
		"receiver inheritance":          3,
		"receiver inout storage":        40,
		"receiver storage construction": 31,
		"receiver wraps no member":      113,
		"value chain lowering":          6,
		// 38 -> 40: 2 SwiftUI failable inits on enum parents now visible.
		"receiver parent kind": 40,
		// K8 (docs/specs/owned-value-props-2026-09-03.md): 28 rows left
		// "receiver property accessor selection" (132 -> 104). 27 are
		// hashValue getters on init-less structs held as owned values,
		// refused by name under the new "owned value property" family;
		// the 28th is SwiftUI.InterfaceOrientation.id.getter, accepted
		// (412 -> 413). Refused 5739 -> 5738 by exactly that one.
		// The family is empty from 469989c (landed on main by baa48a5),
		// which routes those getters into TestHashIntoDifferential rather
		// than refusing them. The key is dropped rather than pinned at 0
		// because the map records the families that fire. All 27 became
		// accepted -- the same 27 the 403 -> 430 repin above names -- so
		// this map and requireAcceptedBaseline measure the one move twice.
		// The Double?/Float? property lowering
		// (docs/specs/optfloat-prop-2026-09-03.md): ten
		// Optional<floating> properties left "receiver property type
		// lowering" (483 -> 473); three are accepted (the Double?
		// getters of ProgressiveImmersionStyle, 413 -> 416) and seven
		// are now refused by their accessor (104 -> 111). Refused
		// 5738 -> 5735 by exactly the three.
		// Census hygiene then takes ten more, disjoint from those:
		// a getter typed Swift.Never is named "noreturn result" ahead
		// of the property-type table. The two tens compose, 483 -> 473
		// -> 463, and "noreturn result" is the family they land in.
		"noreturn result":                      10, // MEASURE
		"receiver property accessor selection": 111,
		"receiver property type lowering":      462,
		"result type lowering":                 2,
		"static member metatype":               29,
		"subscript receiver":                   11,
		// "throwing non-function" 5 -> 0 with the throwing-initializer
		// slice (docs/specs/abi-edge-throwing-init-2026-09-02.md): 3 moved
		// to receiver initializer selection (189 -> 192), 2 to protocol
		// witness dispatch (23 -> 25). Refused stays 5739.
		// Census hygiene (docs/specs/census-hygiene-2026-09-03.md): a
		// nested struct, enum or class declaration is refused as "not a
		// function" by receiverRefusalKind instead of by whichever arm
		// its parent or verdict reached first. 97 rows moved in: receiver
		// method selection -45, actor isolation -32, generic receiver
		// parent -11, frozen receiver -4, receiver parent kind -3,
		// generic parameter metadata -1, generic runtime witness table
		// -1. Refused stays 5738 and accepted 413: a pure re-labeling.
		//
		// Re-measured on the merge, not carried over: the seven donors
		// give up exactly 45+32+11+4+3+1+1 = 97 against main's own
		// numbers, and "top-level kind is not a function" takes all 97
		// (679 -> 776). Refused stays 5732 and the families still sum
		// to it, so nothing landed outside the histogram.
		"top-level kind is not a function":  777,
		"unmeasured standard type lowering": 11,
		"unnamed declaration":               1,
		"unsupported scalar or vector type": 13,
		// The static surface (docs/specs/static-surface-by-metadata-2026-09-02.md):
		// 5744 -> 5743 refused (SurroundingsEffect.dim accepted). "static
		// receiver property" (64) is gone: the receiver path now reports
		// the classifier's reason, so 30 landed in inlinable symbol
		// resolution, 11 in actor isolation, 5 in emit-into-client, 3 in
		// generic parameter metadata, 4 in unmeasured standard type
		// lowering, 3 in static property accessors and 8 in static
		// property metatype. "static member metatype" 188 -> 17: 112 are
		// operators (Go identifier spelling), 71 parameter lowering, 5
		// function mangling, 2 result lowering, 1 unavailable, 1 a Go
		// name clash, and 22 enum operators left receiver parent kind
		// (60 -> 38) for Go identifier spelling too.
		// Symbol resolution (docs/specs/symbol-resolution-2026-09-02.md),
		// measured on the integration branch: "function mangling" 5 -> 1,
		// the four TimeInterval and CGFloat spellings the mangler now
		// writes, which go on to "macOS unavailable" (82 -> 83), "Go name
		// clash" (1 -> 2) and accepted (410 -> 412).
		// b3c9e6e refuses declarations whose parent is not client-visible.
		// Sixteen SwiftUI declarations report it as their first blocker, so
		// they leave the families that previously named them: parameter type
		// lowering (72 -> 60), Go identifier spelling (112 -> 105), result
		// type lowering (3 -> 2) and static property metatype (8 -> 7).
		// afcb37f then parses attributed subscripts, adding 11 refusals that
		// land in subscript receiver (9 -> 18), static member metatype
		// (17 -> 29), macOS unavailable (199 -> 203), receiver parent kind
		// (38 -> 41) and actor isolation (390 -> 392). The families sum to
		// +25, which is the refused delta 5734 -> 5759 with no residue.
		//
		// fb15a4d4 -> HEAD, measured by dumping identity/family/reason
		// for every refusal at both commits and diffing as a multiset --
		// 14 rows leave, 13 arrive, and the missing one is the single
		// acceptance 436 -> 437 above. Two commits, no residue:
		//
		// 2419361c reports the derived blocker where "unmeasured:
		// property; no accessor symbol is mangled or called" used to
		// stand, so 9 leave unmeasured standard type lowering (20 -> 11).
		// One of the nine is the getter dc5d9e50 accepts. Of the other
		// eight, _defaultSwiftUIActivityEnvironmentLoggingEnabled.getter
		// is a module-level var and lands in top-level kind is not a
		// function (776 -> 777); the seven remaining are extension
		// members of DragSession.ID, DragSession.Phase, DropProposal,
		// DropSession.ID, DropSession.Phase, DropSession and KeyPress,
		// and land in extension receiver wrapper.
		//
		// e1e1ae7e names the parameter refusal an extension initializer
		// hits instead of the mangler default, emptying extension
		// initializer mangling (5 -> 0): AttributedTextSelection.init()
		// takes no parameter and falls through to extension receiver
		// wrapper, making that family 9 -> 17, and the other four --
		// three AttributedTextSelection.init overloads and
		// DropProposal.init(withinApplication:outsideApplication:) --
		// name a parameter type and land in parameter type lowering
		// (60 -> 64).
		//
		// The families sum to -1, which is the refused delta 5616 ->
		// 5615, so nothing landed outside the histogram.
		"parent not client-visible": 16,
		"Go identifier spelling":    105,
		"function mangling":         1,
		"static property accessors": 3,
		"static property metatype":  7,
	}
	if !reflect.DeepEqual(families, wantFamilies) {
		t.Fatalf("first-blocker families = %#v, want %#v", families, wantFamilies)
	}
	// Census hygiene: the 97 nested nominals that joined the family are
	// 82 structs (636 -> 718) and 15 enums (28 -> 43); no class.
	//
	// The var is the one row 2419361c moved into this family above:
	// _defaultSwiftUIActivityEnvironmentLoggingEnabled.getter, a
	// module-level var whose derived blocker is that a property is not
	// callable as a top-level function. It is the first non-nominal in
	// the family, which is why the kind appears here at all.
	wantNotFunctionKinds := map[string]int{
		"class":  15,
		"enum":   43,
		"struct": 718,
		"var":    1,
	}
	if got := kinds["top-level kind is not a function"]; !reflect.DeepEqual(got, wantNotFunctionKinds) {
		t.Fatalf("not-a-function declaration kinds = %#v, want %#v", got, wantNotFunctionKinds)
	}

	rows := make([]row, 0, len(families))
	for family, count := range families {
		rows = append(rows, row{family, count})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].count != rows[j].count {
			return rows[i].count > rows[j].count
		}
		return rows[i].reason < rows[j].reason
	})
	t.Log("SOURCE-TIED FAMILIES")
	accounted := 0
	for _, row := range rows {
		accounted += row.count
		t.Logf("%4d\t%s\t%v", row.count, row.reason, kinds[row.reason])
	}
	if accounted != len(res.Refused) {
		t.Fatalf("classified %d first blockers, want %d", accounted, len(res.Refused))
	}
	t.Logf("%d verbatim reasons mapped to %d source-tied families", len(rawReasons), len(families))
	if _, ok := swiftUIFirstBlockerFamily("fabricated first blocker"); ok {
		t.Fatal("fabricated first blocker was classified")
	}
}

// TestSwiftUIFirstBlockerCensusMoves is the movement control. Reclassifying
// one row must decrement only its old family and increment only its new one.
func TestSwiftUIFirstBlockerCensusMoves(t *testing.T) {
	base := []Refusal{
		{Reason: "not a function; only functions are bound"},
		{Reason: "unsupported property type"},
		{Reason: "emit-into-client: body is emitted into the client; no ABI symbol exists to call"},
	}
	// Three synthetic rows, one per family: the control counts the slice
	// above, not the census. (A merge once pinned the census totals here,
	// and the control went red on the integration branch.)
	wantBase := map[string]int{
		"top-level kind is not a function": 1,
		"receiver property type lowering":  1,
		"emit-into-client linkage":         1,
	}
	if got := swiftUIFirstBlockerCounts(t, base); !reflect.DeepEqual(got, wantBase) {
		t.Fatalf("null-control counts = %#v, want %#v", got, wantBase)
	}

	mutated := append([]Refusal(nil), base...)
	mutated[0].Reason = "unsupported property type"
	wantMutated := map[string]int{
		"receiver property type lowering": 2,
		"emit-into-client linkage":        1,
	}
	if got := swiftUIFirstBlockerCounts(t, mutated); !reflect.DeepEqual(got, wantMutated) {
		t.Fatalf("mutated counts = %#v, want %#v", got, wantMutated)
	}
}

func swiftUIFirstBlockerCounts(t *testing.T, refusals []Refusal) map[string]int {
	t.Helper()
	out := make(map[string]int)
	for _, refusal := range refusals {
		family, ok := swiftUIFirstBlockerFamily(refusal.Reason)
		if !ok {
			t.Fatalf("unclassified first blocker at index %d (%s): %q", refusal.Index, refusal.Identity, refusal.Reason)
		}
		out[family]++
	}
	return out
}

func swiftUIFirstBlockerFamily(reason string) (string, bool) {
	// Since the main-pi-session merge a receiver member out of reach at
	// the target is named with its own availability clause ("introduced
	// in macOS 26.1; ...") instead of the module-wide spelling below.
	if strings.HasPrefix(reason, "unavailable: ") {
		return "macOS unavailable", true
	}
	// b3c9e6e names the offending parent inside the reason, so this family
	// cannot be matched by the exact-string switch below.
	if strings.HasPrefix(reason, "unsupported-shape: parent type ") &&
		strings.HasSuffix(reason, " is not client-visible") {
		return "parent not client-visible", true
	}
	switch reason {
	case "not a function; only functions are bound",
		// 2419361c reports the derived blocker where the generic
		// "unmeasured: property" default used to stand, so a module
		// level var now says why it is not callable instead. It is the
		// same family as the line above and for the same reason: the
		// declaration is a top-level kind that is not a function.
		// refuse.go:821 spells out that no receiver question arises,
		// which is what makes this a call-shape answer rather than a
		// property one.
		"property is not callable as a top-level function":
		return "top-level kind is not a function", true
	case "unsupported property type":
		return "receiver property type lowering", true
	case noreturnResultReason:
		return "noreturn result", true
	case "emit-into-client: body is emitted into the client; no ABI symbol exists to call":
		return "emit-into-client linkage", true
	case "actor-isolated: actor-isolated declaration":
		return "actor isolation", true
	case "generic receiver parent":
		return "generic receiver parent", true
	case "initializer is ambiguous or unsupported":
		return "receiver initializer selection", true
	case "metatype-self: static method; self is type metadata, which is not obtained":
		return "static member metatype", true
	case "receiver method is ambiguous or unsupported":
		return "receiver method selection", true
	case "frozen receiver":
		return "frozen receiver", true
	case "property accessor is unresolved or unsupported":
		return "receiver property accessor selection", true
	case "static receiver property is unsupported":
		return "static receiver property", true
	case "unavailable: unavailable on macOS":
		return "macOS unavailable", true
	case "receiver parent is not a resilient struct":
		return "receiver parent kind", true
	case "inlinable: inlinable declaration; no function mangler names its symbol to resolve":
		return "inlinable symbol resolution", true
	case "generic: generic signature":
		return "generic parameter metadata", true
	case "mutating-self: mutating method; self is inout and its storage is unmeasured":
		return "mutating self storage", true
	case "protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol":
		return "protocol witness dispatch", true
	case "deinitializer is not callable from Go",
		"deinitializer: deinitializer; the runtime calls it when the last reference drops":
		return "deinitializer", true
	case "non-final class function; metatype dispatch is unmeasured":
		return "non-final class metatype dispatch", true
	case "receiver parent has inheritance or conformance":
		return "receiver inheritance", true
	// The struct-parent refusal this case once named was lifted by the aex
	// fixture (docs/specs/abi-edge-throwing-receiver-2026-09-02.md); SwiftUI's
	// three moved to "receiver method selection", and this narrower reason
	// has no SwiftUI member.
	case "throwing method of a non-final class; whether the dispatch thunk relays x21 is unmeasured":
		return "throwing receiver", true
	case "no-symbol: no declaration name":
		return "unnamed declaration", true
	case "receiver method with an inout parameter; the receiver wrapper takes values, not caller storage":
		return "receiver inout storage", true
	}
	switch {
	case strings.HasPrefix(reason, "generic-runtime: conformance requirement "):
		return "generic runtime witness table", true
	case strings.HasPrefix(reason, "generic-runtime: layout requirement "):
		return "generic runtime layout constraint", true
	case strings.HasPrefix(reason, "generic-runtime: same-type requirement "):
		return "generic runtime substitution map", true
	case strings.HasPrefix(reason, "generic-runtime: superclass requirement "):
		return "generic runtime superclass metadata", true
	case strings.HasPrefix(reason, "unsupported-shape: member of extension ") && strings.HasSuffix(reason, "; extension target is foreign module"):
		return "extension target in foreign module", true
	case strings.HasPrefix(reason, "unsupported-shape: member of extension ") && strings.HasSuffix(reason, "; extension target is missing or ambiguous"):
		return "extension target missing or ambiguous", true
	case strings.HasPrefix(reason, "unsupported-shape: member of extension ") && strings.HasSuffix(reason, "; extension target is a protocol; witness and conforming-self dispatch are unmeasured"):
		return "extension target is protocol", true
	case strings.HasPrefix(reason, "unsupported-shape: member of extension ") && strings.HasSuffix(reason, "; extension target is generic"):
		return "extension target is generic", true
	case strings.HasPrefix(reason, "unsupported-shape: member of extension ") && strings.HasSuffix(reason, "; extension has conformance"):
		return "extension with conformance", true
	case strings.HasPrefix(reason, "unsupported-shape: member of extension ") && strings.HasSuffix(reason, "; extension has where clause"):
		return "extension with where clause", true
	case strings.HasPrefix(reason, "unsupported-shape: member of extension ") && strings.HasSuffix(reason, "; nested extension"):
		return "nested extension", true
	case strings.HasPrefix(reason, "unsupported-shape: inout parameter of type "):
		return "inout parameter storage", true
	case strings.HasPrefix(reason, "nested receiver ") && strings.HasSuffix(reason, " is not part of an admitted value chain"):
		return "nested receiver value chain", true
	case strings.HasPrefix(reason, "nested receiver ") && strings.HasSuffix(reason, " is not a resilient struct"):
		return "nested receiver kind", true
	case strings.HasPrefix(reason, "member of extension ") && strings.HasSuffix(reason, "; no receiver wrapper is built for that type"):
		return "extension receiver wrapper", true
	// The receiver pass's own causes, reported where "initializer is
	// ambiguous or unsupported" and "receiver method is ambiguous or
	// unsupported" used to stand. A group that could bind nothing builds
	// no wrapper, and so has nothing to carry an initializer on.
	case strings.HasPrefix(reason, "receiver ") && strings.HasSuffix(reason, " binds no member, so no wrapper is built"):
		return "receiver wraps no member", true
	case strings.HasPrefix(reason, "receiver ") && (strings.HasSuffix(reason, " has no initializer the wrapper can construct its storage with") ||
		strings.HasSuffix(reason, " has no initializer whose parameters and symbol the wrapper can call")):
		return "receiver storage construction", true
	// Where the mutating-self verdict used to stand. The receiver pass
	// binds a Void mutation of a value-chain type that carries the
	// verdict, so what it recorded is the clause that refused the row.
	case reason == "mutating method that answers a value; only a Void mutation is measured":
		return "mutating value result", true
	case strings.HasPrefix(reason, "value chain: "):
		return "value chain lowering", true
	case strings.HasPrefix(reason, "initializer of extension "):
		return "extension initializer mangling", true
	case strings.HasPrefix(reason, "unsupported-type: "):
		return "unsupported scalar or vector type", true
	case strings.HasPrefix(reason, "accessor-coroutine: "):
		return "accessor coroutine", true
	case strings.HasPrefix(reason, "owned value property: "):
		return "owned value property", true
	case strings.HasPrefix(reason, "subscript: "):
		return "subscript receiver", true
	case strings.HasPrefix(reason, "async: "):
		return "async call convention", true
	case strings.HasPrefix(reason, "throws-unmeasured: "):
		return "throwing non-function", true
	case strings.HasPrefix(reason, "callback-swift: "):
		return "Swift callback", true
	case reason == "name is not spellable as a Go identifier":
		return "Go identifier spelling", true
	case strings.HasPrefix(reason, "cannot be mangled: "):
		return "function mangling", true
	case strings.HasPrefix(reason, "metadata accessor ") && strings.Contains(reason, " does not resolve"):
		return "metadata accessor resolution", true
	case strings.HasPrefix(reason, "Go name ") && strings.Contains(reason, " is already bound"):
		return "Go name clash", true
	case reason == "returns Void; there is no result to compare against Swift":
		return "void result", true
	case strings.HasPrefix(reason, "unmeasured: static property with accessors "):
		return "static property accessors", true
	case strings.HasPrefix(reason, "metatype-self: static property of "):
		return "static property metatype", true
	case strings.HasPrefix(reason, "static method of "):
		return "static method receiver kind", true
	case strings.HasPrefix(reason, "unmeasured: "):
		return "unmeasured standard type lowering", true
	case strings.HasPrefix(reason, "parameter "):
		return "parameter type lowering", true
	case strings.HasPrefix(reason, "result type "):
		return "result type lowering", true
	}
	return "", false
}
