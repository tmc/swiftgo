//go:build darwin && arm64

package swiftgen

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestB3FrameworkSoleCounterfactual measures B3-shaped declarations in the
// generator's domain. The B3 rows in the M0 census are Go declarations in the
// sibling swiftui package, not SwiftUI framework declarations, and do not
// belong in this denominator.
func TestB3FrameworkSoleCounterfactual(t *testing.T) {
	g, parsed := b3SwiftUIGenerator(t)
	base, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	// 361 before the value chain was admitted by shape; the 46 it moved in
	// SwiftUI are members of conforming resilient structs.
	// 407 -> 409: the owned-value property getter slice bound
	// SwiftUI.ProgressiveImmersionStyle.aspectRatio.getter, whose type is
	// the same-module resilient struct SwiftUI.ProgressiveImmersionAspect,
	// and with it SwiftUI.ProgressiveImmersionStyle.init(), which was
	// refused only because that type had no bound member and so no
	// receiver wrapper. Both are named in requireAcceptedBaseline's doc
	// comment; nothing was lost.
	// 412 -> 413: K8 (docs/specs/owned-value-props-2026-09-03.md) bound
	// the String getter SwiftUI.InterfaceOrientation.id.getter on an
	// init-less struct the generator holds as an owned value. The 27
	// hashValue getters on SwiftUI's other init-less structs are refused
	// by name under the owned-value reason, not accepted.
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

	type familyCount = struct {
		Population int
		Accepted   int
	}
	// Pre-fix (before the path-b brace-tracker correction) this read
	// array 114, optional 514, string 147, variadic 10. The parser was
	// swallowing the headers of inlinable/emit-into-client declarations,
	// so their parameters never entered any family. Accepted is unchanged.
	wantFamilies := map[string]familyCount{
		"array":      {156, 0},
		"dictionary": {1, 0},
		"enum":       {92, 0},
		// 0 -> 3: the Double? property lowering
		// (docs/specs/optfloat-prop-2026-09-03.md) bound the three
		// Double? getters of SwiftUI.ProgressiveImmersionStyle named in
		// the baseline note above; each carries a Double? and so counts
		// in the optional family.
		"optional": {691, 4},
		"set":      {6, 0},
		// 5 -> 6: K8 bound SwiftUI.InterfaceOrientation.id.getter, a
		// String getter on an owned value (see the baseline note above).
		// 6 -> 7: the value chain admits a String parameter, which binds
		// SwiftUI.TabViewCustomization.resetSectionOrder(for:). It is a
		// String in an argument register rather than a String answer, and
		// it counts in this family the same way.
		// 8 -> 9: the nested-extension target resolver binds
		// SwiftUI.ext:DropOperation.Set.description.getter, symbol
		// $s7SwiftUI13DropOperationO3SetV11descriptionSSvg, as of 7473db18. It
		// answers a Swift.String and so counts in this family. Measured at
		// 7473db18^ and 7473db18 by diffing the accepted identity sets: one
		// identity added, none removed. No accepted declaration is lost.
		// 9 -> 10: SwiftUI.ext:DragDropPreviewsFormation.description.getter,
		// symbol $s7SwiftUI25DragDropPreviewsFormationV11descriptionSSvg. It
		// was already emitted on the owned value and already answered a
		// Swift.String; what changed is that acceptOwnedValueProperties now
		// matches the blanket string an extension member carries, so the
		// refusal ledger no longer lists a declaration this generator bound.
		// See docs/specs/receiver-construction-root-causes-2026-09-15.md.
		"string":   {266, 10},
		"variadic": {11, 0},
	}
	// Accepted per family is the B3 claim: framework-sole yield was declined by
	// measurement, so no binding moved into any family. Population is the
	// module-wide denominator and drifts with any parser change — it moved once
	// for the brace-tracker fix and again for initDeclAt. Asserting it aborted
	// this gate before the counterfactual table below ever ran.
	if got := b3FrameworkFamilies(parsed.Decls, base); !b3SameAccepted(t, got, wantFamilies) {
		t.Fatalf("B3 family accepted counts moved; got %#v, want %#v", got, wantFamilies)
	}

	tests := []struct {
		name       string
		pick       func(string) bool
		population int
		next       map[string]int
	}{
		{
			name: "array classifier", population: 10,
			pick: func(s string) bool {
				return !strings.Contains(s, "variadic") && (strings.Contains(s, "Array") || strings.Contains(s, "array of"))
			},
			// The two DropInfo methods said "receiver method is ambiguous or
			// unsupported" until the refusal path read the cause the receiver
			// pass recorded: the group has no initializer to build its storage
			// with. A relabel, 2 -> 2; no row changed state.
			next: map[string]int{
				"member of extension DropInfo; no receiver wrapper is built for that type":        2,
				"receiver DropInfo has no initializer the wrapper can construct its storage with": 2,
				"unavailable: unavailable on macOS":                                               1,
				"parameter 0 has type \"[[Swift.String : Any]]\": array element [Swift.String : Any]: dictionary value Any: type \"Any\" is not one swifthashed can build":                1,
				"result type \"[SwiftUI.FrameResizeDirection]\": array of SwiftUI.FrameResizeDirection has no measured element layout; Int, Int64, Double and Float are what is measured": 1,
				"result type \"[SwiftUI.FrameResizePosition]\": array of SwiftUI.FrameResizePosition has no measured element layout; Int, Int64, Double and Float are what is measured":   1,
				"result type \"[SwiftUI.InterfaceOrientation]\": array of SwiftUI.InterfaceOrientation has no measured element layout; Int, Int64, Double and Float are what is measured": 1,
				"result type \"[SwiftUI.SquareAzimuth]\": array of SwiftUI.SquareAzimuth has no measured element layout; Int, Int64, Double and Float are what is measured":               1,
			},
		},
		{
			// population 2 -> 4 and the two new next rows: 026cabd5 classifies
			// concrete initializer types and so reports
			// SwiftUI.TextEditor.init(text: SwiftUICore.Binding<Swift.String>)
			// and its (text:selection:) overload as "unmeasured: String
			// parameter", which brings them into this pick. It is a refusal-reason
			// reclassification: no accepted declaration moved at that commit.
			// This pin was masked behind the family-map gate above until 8 -> 9.
			name: "nested String classifier", population: 4,
			pick: func(s string) bool {
				return !strings.Contains(s, "Array") && !strings.Contains(s, "array of") && strings.Contains(s, "String parameter")
			},
			// The TextEditor pair said "initializer is ambiguous or
			// unsupported" until the refusal path read the parameter refusal
			// the receiver pass recorded. A relabel, 2 -> 2.
			next: map[string]int{`parameter 0 has type "SwiftUICore.Binding<Swift.String>": parameter type generic nominal`: 2, "unavailable: unavailable on macOS": 2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, after := b3LiftClassifierGate(t, g, tt.pick)
			if len(target) != tt.population {
				t.Fatalf("population = %d, want %d", len(target), tt.population)
			}
			got := b3FrameworkDiff(t, target, base, after)
			if got.Sole != 0 || got.Lost != 0 || got.Changed != 0 {
				t.Fatalf("sole/lost/changed = %d/%d/%d, want 0/0/0", got.Sole, got.Lost, got.Changed)
			}
			if !reflect.DeepEqual(got.Next, tt.next) {
				t.Fatalf("next blockers = %#v, want %#v", got.Next, tt.next)
			}
		})
	}

	// No SwiftUI declaration reaches these three B3 gates as its first
	// blocker. Their zero is an empty population and therefore UNMEASURED,
	// not evidence that the family has no value.
	for name, population := range b3DirectPopulations(parsed.Decls, base) {
		if population != 0 {
			t.Errorf("%s direct-gate population = %d, want 0 (UNMEASURED)", name, population)
		}
	}

	// 1 -> 0. SwiftUI._IdentifiedViewsKey.defaultValue was the only SwiftUI
	// declaration reaching this gate, and b3c9e6e refuses it one blocker
	// earlier as "parent type _IdentifiedViewsKey is not client-visible".
	// No refusal now carries the frozen-enum reason, so like the three
	// direct gates above this family is UNMEASURED, not zero-valued.
	//
	// While it had a site it measured that lifting @frozen on
	// SwiftUI._IdentifiedViewTree left exactly one blocker behind:
	//
	//	result type "SwiftUI._IdentifiedViewTree": enum _IdentifiedViewTree
	//	case proxy(SwiftUICore._IdentifiedViewProxy) carries a payload,
	//	whose layout is unmeasured
	//
	// Restoring measurement needs a client-visible declaration returning a
	// non-frozen enum, or this gate lifting client-visibility as well as
	// @frozen. Repinning it to 1 by weakening b3c9e6e would be wrong: the
	// declaration is SPI and the refusal is correct.
	//
	// 0 -> 1, and the site is a parameter rather than a result. e1e1ae7e
	// stopped reporting every extension initializer as "the initializer
	// mangler carries one module and an extension member needs the extended
	// type's as well" and asks the constructor contract in order, so
	// SwiftUI.ext:DropProposal.init(withinApplication:outsideApplication:)
	// now names this gate first. Measured by generating SwiftUI at
	// 28423f3c and at e1e1ae7e: at the parent it refuses on the mangler
	// string and no refusal carries the frozen reason; at e1e1ae7e it
	// refuses as
	//
	//	parameter 0 has type "SwiftUI.DropOperation": enum DropOperation
	//	is not frozen; its cases are not part of its ABI
	//
	// and it is the only row that does. Accepted is 437 at both commits;
	// this is a first-blocker reclassification, not an acceptance move, and
	// this gate was red from e1e1ae7e onward.
	//
	// The family still yields nothing: lifting @frozen on DropOperation
	// leaves SwiftUI accepted at 437 and moves the row to the receiver
	// wrapper the extended type does not have. That is a measured zero
	// rather than an empty population, so the frozen gate is no longer
	// UNMEASURED here. The want below carries no frozen reason, so a lift
	// that failed to apply -- which is what reading the enum off Results
	// did on this row -- fails instead of reporting its own gate back.
	t.Run("resilient enum", func(t *testing.T) {
		target, after := b3LiftEnumFrozenGate(t, g, base)
		if len(target) != 1 {
			t.Fatalf("population = %d, want 1", len(target))
		}
		got := b3FrameworkDiff(t, target, base, after)
		if got.Sole != 0 || got.Lost != 0 || got.Changed != 0 {
			t.Fatalf("sole/lost/changed = %d/%d/%d, want 0/0/0", got.Sole, got.Lost, got.Changed)
		}
		want := map[string]int{"member of extension DropProposal; no receiver wrapper is built for that type": 1}
		if !reflect.DeepEqual(got.Next, want) {
			t.Fatalf("next blockers = %#v, want %#v", got.Next, want)
		}
	})
}

// TestB3FrameworkSoleCounterfactualMoves is the positive control. Each lifted
// classifier gate admits exactly its own declaration and leaves the other two
// refused. A counter hard-wired to zero cannot pass this test.
func TestB3FrameworkSoleCounterfactualMoves(t *testing.T) {
	decls := []swiftinterface.Decl{
		b3GatedDecl("array", "[Swift.Int]", "Array parameter"),
		b3GatedDecl("string", "Swift.String", "String parameter"),
		b3GatedDecl("variadic", "Swift.Int...", "variadic of Swift.Int, which Swift passes as an Array: Array parameter"),
		{
			Module: "Metric", Kind: swiftinterface.KindFunc, Name: "negative",
			Verdict: swiftinterface.VerdictUnsupportedShape, Reason: "negative control",
			IsPublic: true, Results: []string{"Swift.Int"},
		},
	}
	g := Generator{
		Module: "Metric", Library: "libMetric.dylib", MinimumMacOS: "26.0",
		Header: testHeader("Metric"), Probe: func(string) error { return nil },
		Decls: decls, skipSoleMetrics: true,
	}
	base, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(base.Accepted) != 0 || len(base.Refused) != 4 {
		t.Fatalf("null control accepted/refused = %d/%d, want 0/4", len(base.Accepted), len(base.Refused))
	}
	tests := []struct {
		name string
		pick func(string) bool
	}{
		{"Array parameter", func(s string) bool { return !strings.Contains(s, "variadic") && strings.Contains(s, "Array parameter") }},
		{"String parameter", func(s string) bool { return strings.Contains(s, "String parameter") }},
		{"variadic", func(s string) bool { return strings.Contains(s, "variadic") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, after := b3LiftClassifierGate(t, g, tt.pick)
			if len(target) != 1 {
				t.Fatalf("population = %d, want 1", len(target))
			}
			got := b3FrameworkDiff(t, target, base, after)
			if got.Sole != 1 || got.Lost != 0 || got.Changed != 0 || len(got.Next) != 0 {
				t.Fatalf("sole/lost/changed/next = %d/%d/%d/%v, want 1/0/0/empty", got.Sole, got.Lost, got.Changed, got.Next)
			}
			if len(after.Accepted) != 1 || len(after.Refused) != 3 {
				t.Fatalf("lifted accepted/refused = %d/%d, want 1/3", len(after.Accepted), len(after.Refused))
			}
		})
	}
}

func b3GatedDecl(name, param, reason string) swiftinterface.Decl {
	return swiftinterface.Decl{
		Module: "Metric", Kind: swiftinterface.KindFunc, Name: name,
		Verdict: swiftinterface.VerdictUnmeasured, Reason: reason, IsPublic: true,
		Params: []swiftinterface.Param{{Type: param}}, Results: []string{"Swift.Int"},
	}
}

func b3SwiftUIGenerator(t *testing.T) (Generator, *swiftinterface.File) {
	t.Helper()
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatalf("xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	iface := filepath.Join(sdk, "System/Library/Frameworks/SwiftUI.framework/Versions/A/Modules/SwiftUI.swiftmodule/arm64e-apple-macos.swiftinterface")
	parsed, err := swiftinterface.ParseModuleFile(iface, "SwiftUI")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "SwiftUI"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	require, err := RequirementsFor("SwiftUI", "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := ProbeImage("/System/Library/Frameworks/SwiftUI.framework/SwiftUI")
	if err != nil {
		t.Fatal(err)
	}
	if err := probe("$s7SwiftUI19HorizontalAlignmentV6centerACvgZ"); err != nil {
		t.Fatalf("positive symbol control: %v", err)
	}
	if err := probe("$s999swiftgoB3FabricatedNegative"); err == nil {
		t.Fatal("fabricated negative symbol resolved")
	}
	return Generator{
		Module: "SwiftUI", Library: "/System/Library/Frameworks/SwiftUI.framework/SwiftUI",
		Interface: iface, Header: parsed.Header, Require: &require, MinimumMacOS: "26.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe: probe, skipSoleMetrics: true,
	}, parsed
}

func b3LiftClassifierGate(t *testing.T, g Generator, pick func(string) bool) (map[int]bool, *Result) {
	t.Helper()
	target := make(map[int]bool)
	g.Decls = append([]swiftinterface.Decl(nil), g.Decls...)
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Verdict == swiftinterface.VerdictUnmeasured && pick(d.Reason) {
			target[i] = true
			d.Verdict = swiftinterface.VerdictDirect
			d.Reason = "direct call"
		}
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return target, res
}

// b3FrozenEnumName reads the enum out of the refusal shape.go:801 writes. The
// reason is "enum <name> is not frozen; its cases are not part of its ABI",
// optionally behind a "parameter N has type ..." or "result type ..." prefix.
func b3FrozenEnumName(reason string) (string, bool) {
	const (
		head = "enum "
		tail = " is not frozen;"
	)
	i := strings.Index(reason, head)
	if i < 0 {
		return "", false
	}
	rest := reason[i+len(head):]
	j := strings.Index(rest, tail)
	if j <= 0 {
		return "", false
	}
	return rest[:j], true
}

func b3LiftEnumFrozenGate(t *testing.T, g Generator, base *Result) (map[int]bool, *Result) {
	t.Helper()
	target := make(map[int]bool)
	var enumNames []string
	g.Decls = append([]swiftinterface.Decl(nil), g.Decls...)
	for _, r := range base.Refused {
		if !strings.Contains(r.Reason, " is not frozen; its cases are not part of its ABI") {
			continue
		}
		target[r.Index] = true
		// The enum comes from the refusal itself, not from the
		// declaration's result: shape.go:801 reports this reason for a
		// parameter as readily as for a result, and reading Results[0]
		// lifted nothing on a row whose enum is an argument. A lift
		// that names no enum re-reports the reason it was meant to
		// remove, which this project counts as not applied.
		name, ok := b3FrozenEnumName(r.Reason)
		if !ok {
			t.Fatalf("no enum name in frozen refusal %q", r.Reason)
		}
		enumNames = append(enumNames, name)
	}
	for i := range g.Decls {
		for _, name := range enumNames {
			if g.Decls[i].Kind == swiftinterface.KindEnum && g.Decls[i].Name == name {
				g.Decls[i].Attributes = append(g.Decls[i].Attributes, "@frozen")
			}
		}
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return target, res
}

type b3FrameworkDiffResult struct {
	Sole, Lost, Changed int
	Next                map[string]int
}

func b3FrameworkDiff(t *testing.T, target map[int]bool, before, after *Result) b3FrameworkDiffResult {
	t.Helper()
	baseAccepted := make(map[int]AcceptedDeclaration, len(before.Accepted))
	for _, a := range before.Accepted {
		baseAccepted[a.Index] = a
	}
	afterAccepted := make(map[int]AcceptedDeclaration, len(after.Accepted))
	out := b3FrameworkDiffResult{Next: make(map[string]int)}
	for _, a := range after.Accepted {
		afterAccepted[a.Index] = a
		old, ok := baseAccepted[a.Index]
		if !ok {
			if target[a.Index] {
				out.Sole++
			}
			continue
		}
		if strings.Join(old.Symbols, "\x00") != strings.Join(a.Symbols, "\x00") {
			out.Changed++
		}
	}
	for index := range baseAccepted {
		if _, ok := afterAccepted[index]; !ok {
			out.Lost++
		}
	}
	accounted := out.Sole
	for _, r := range after.Refused {
		if target[r.Index] {
			out.Next[r.Reason]++
			accounted++
		}
	}
	if accounted != len(target) {
		t.Fatalf("counterfactual accounted for %d of %d target declarations", accounted, len(target))
	}
	return out
}

func b3DirectPopulations(decls []swiftinterface.Decl, base *Result) map[string]int {
	out := map[string]int{"optional": 0, "dictionary/set result": 0, "variadic": 0}
	for _, r := range base.Refused {
		switch {
		case strings.Contains(r.Reason, "optional of "):
			out["optional"]++
		case strings.Contains(r.Reason, "hashed collection"):
			out["dictionary/set result"]++
		case decls[r.Index].Verdict == swiftinterface.VerdictUnmeasured && strings.Contains(decls[r.Index].Reason, "variadic"):
			out["variadic"]++
		}
	}
	return out
}

func b3FrameworkFamilies(decls []swiftinterface.Decl, res *Result) map[string]struct {
	Population int
	Accepted   int
} {
	accepted := make(map[int]bool, len(res.Accepted))
	for _, a := range res.Accepted {
		accepted[a.Index] = true
	}
	enums := make(map[string]bool)
	for i := range decls {
		d := &decls[i]
		if d.Kind != swiftinterface.KindEnum {
			continue
		}
		name := d.Name
		if d.ParentType != "" {
			name = d.ParentType + "." + name
		}
		enums[name] = true
		enums["SwiftUI."+name] = true
	}
	out := make(map[string]struct {
		Population int
		Accepted   int
	})
	for i := range decls {
		d := &decls[i]
		if len(d.Params) == 0 && len(d.Results) == 0 {
			continue
		}
		for _, family := range b3DeclarationFamilies(d, enums) {
			c := out[family]
			c.Population++
			if accepted[i] {
				c.Accepted++
			}
			out[family] = c
		}
	}
	return out
}

func b3DeclarationFamilies(d *swiftinterface.Decl, enums map[string]bool) []string {
	seen := make(map[string]bool)
	var types []string
	for _, p := range d.Params {
		types = append(types, p.Type)
	}
	types = append(types, d.Results...)
	for _, typ := range types {
		typ = strings.TrimSpace(typ)
		if strings.HasSuffix(typ, "...") {
			seen["variadic"] = true
		}
		if _, ok := optionalPayload(typ); ok {
			seen["optional"] = true
		}
		if _, ok := arrayElement(typ); ok {
			seen["array"] = true
		}
		if _, _, ok := splitDictionary(typ); ok {
			seen["dictionary"] = true
		}
		if _, ok := splitSet(typ); ok {
			seen["set"] = true
		}
		if typ == "Swift.String" || typ == "String" {
			seen["string"] = true
		}
		if enums[typ] {
			seen["enum"] = true
		}
	}
	out := make([]string, 0, len(seen))
	for family := range seen {
		out = append(out, family)
	}
	sort.Strings(out)
	return out
}

// requireAcceptedBaseline asserts the accepted count and records the module
// total and refused count without asserting them.
//
// Accepted is what these gates are about: each measures a specific refusal
// family or decision site against a stable set of accepted declarations. The
// module total and the refused count move with any parser change anywhere in
// the module — the brace-tracker fix moved them once (5495 -> 5609) and the
// initDeclAt generic-init recognition moved them again (5609 -> 6151) — while
// accepted stayed at 343 through both. No binding moved either time.
//
// Pinning all three with a t.Fatalf aborted every one of these gates before
// its own subject ran, so their real assertions went unexecuted for as long as
// the pins were stale. Re-pinning to the new totals would restore the green
// and leave the subjects unverified, which is worse than the red.
//
// Accepted moved for the first time at 407 -> 409, when getter-only
// properties whose type is a same-module resilient struct became bindable as
// owned values. The two declarations are:
//
//	SwiftUI.ProgressiveImmersionStyle.aspectRatio.getter
//	SwiftUI.ProgressiveImmersionStyle.init()
//
// The first is the property itself: its type ProgressiveImmersionAspect is a
// public non-frozen non-generic struct of the same module, so it answers
// through the x8 indirect-result register. The second came with it.
// ProgressiveImmersionStyle had no bound member before, so the generator
// built no receiver wrapper for it and its no-argument initializer had
// nowhere to land; the wrapper the property created is what admitted it. Both
// were verified against the SDK census join (0 lost, 0 regressed): see
// docs/specs/owned-value-property-getters-2026-09-02.md.
func requireAcceptedBaseline(t *testing.T, total, accepted, refused, wantAccepted int) {
	t.Helper()
	if accepted != wantAccepted {
		t.Fatalf("baseline accepted = %d, want %d", accepted, wantAccepted)
	}
	t.Logf("baseline total = %d, refused = %d (recorded, not asserted)", total, refused)
}

// b3SameAccepted compares the Accepted count of every family and records the
// populations without asserting them. It reports whether the accepted sets are
// identical, and logs any family whose population drifted so the movement stays
// visible in the run output.
func b3SameAccepted(t *testing.T, got, want map[string]struct {
	Population int
	Accepted   int
}) bool {
	t.Helper()
	same := len(got) == len(want)
	for name, w := range want {
		g, ok := got[name]
		if !ok {
			t.Errorf("family %q is missing", name)
			same = false
			continue
		}
		if g.Accepted != w.Accepted {
			t.Errorf("family %q accepted = %d, want %d", name, g.Accepted, w.Accepted)
			same = false
		}
		if g.Population != w.Population {
			t.Logf("family %q population = %d (was %d; recorded, not asserted)", name, g.Population, w.Population)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("unexpected family %q", name)
			same = false
		}
	}
	return same
}
