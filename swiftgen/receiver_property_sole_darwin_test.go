//go:build darwin && arm64

package swiftgen

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

const receiverPropertyTypeReason = "unsupported property type"

// TestReceiverPropertyTypeSoleCounterfactual lifts only the Swift.Int result
// restriction in receiverRefusalKind. The accepted-index diff decides whether
// that named gate alone admits anything; the target-row refusal histogram
// names what remains when it does not.
func TestReceiverPropertyTypeSoleCounterfactual(t *testing.T) {
	g, parsed := b3SwiftUIGenerator(t)
	base, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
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
	requireAcceptedBaseline(t, len(parsed.Decls), len(base.Accepted), len(base.Refused), 417)

	target := make(map[int]bool)
	for _, refusal := range base.Refused {
		if refusal.Reason == receiverPropertyTypeReason {
			target[refusal.Index] = true
		}
	}
	// 483 -> 473 with census hygiene (docs/specs/census-hygiene-2026-09-03.md):
	// ten Never-typed getters are named "noreturn result" before the type
	// table is consulted.
	// 473 -> 463 with the Double?/Float? property lowering
	// (docs/specs/optfloat-prop-2026-09-03.md): ten Optional<floating>
	// properties leave this family, three accepted (the Double? getters of
	// ProgressiveImmersionStyle) and seven refused one step later, by
	// their accessor.
	if got, want := len(target), 463; got != want {
		t.Fatalf("receiver property type population = %d, want %d", got, want)
	}

	alt := g
	alt.measureReceiverPropertyType = true
	after, err := alt.Generate()
	if err != nil {
		t.Fatal(err)
	}
	diff := receiverPropertyAcceptedDiff(base, after)
	if got, want := [3]int{diff.gained, diff.lost, diff.changed}, [3]int{0, 0, 0}; got != want {
		t.Fatalf("gained/lost/changed = %v, want %v", got, want)
	}

	// 480 -> 470 with the Double?/Float? property lowering: the ten
	// Optional<floating> rows that left the population were all headed
	// here (docs/specs/optfloat-prop-2026-09-03.md).
	// 470 -> 460 with census hygiene (docs/specs/census-hygiene-2026-09-03.md):
	// the ten Never-typed getters that left the population were headed here.
	wantBlockers := map[string]int{
		"property accessor is unresolved or unsupported":                                          460,
		"accessor-coroutine: coroutine accessor _modify; the yield-once convention is unmeasured": 3,
	}
	if got := receiverPropertyExpectedNext(parsed.Decls, target); !reflect.DeepEqual(got, wantBlockers) {
		t.Fatalf("declaration-derived next blockers = %#v, want %#v", got, wantBlockers)
	}
	wantCoroutines := []string{
		"SwiftUI.DatePickerStyleConfiguration.selection.getter,setter,_modify",
		"SwiftUI.FileDocumentConfiguration.document.getter,setter,_modify",
		"SwiftUI.ReferenceFileDocumentConfiguration.document.getter,setter,_modify",
	}
	if got := receiverPropertyCoroutineIdentities(parsed.Decls, target); !reflect.DeepEqual(got, wantCoroutines) {
		t.Fatalf("coroutine downstream identities = %#v, want %#v", got, wantCoroutines)
	}
	gotBlockers := make(map[string]int)
	gotOwned := make(map[string]int)
	baseReasons := make(map[int]string, len(base.Refused))
	for _, refusal := range base.Refused {
		baseReasons[refusal.Index] = refusal.Reason
	}
	accounted := 0
	for _, refusal := range after.Refused {
		if !target[refusal.Index] {
			if got, want := refusal.Reason, baseReasons[refusal.Index]; got != want {
				t.Fatalf("non-target index %d reason changed from %q to %q", refusal.Index, want, got)
			}
			continue
		}
		reason := refusal.Reason
		if strings.HasPrefix(reason, "owned value property: ") {
			// K8 (docs/specs/owned-value-props-2026-09-03.md) refines
			// the blanket accessor reason for a property whose parent
			// is an init-less struct held as an owned value: the row
			// still stops at the accessor, and the owned-value reason
			// says which way. Counted under the blanket reason here,
			// and pinned by name below.
			gotOwned[reason]++
			reason = "property accessor is unresolved or unsupported"
		}
		gotBlockers[reason]++
		accounted++
	}
	wantOwned := map[string]int{
		"owned value property: a setter on a String or Optional property is unmeasured, and propertyBinding refuses the pair before it could drop the setter": 4,
		// Census hygiene (docs/specs/census-hygiene-2026-09-03.md): the
		// five rows that read "the getter did not bind" are rawValue
		// getters of OptionSet structs (SubmitTriggers, DatePickerComponents,
		// ...) whose init(rawValue:) the receiver path refused; the
		// reason now says so. Same five rows, same family.
		"owned value property: the parent declares 1 initializer(s) the receiver path refused, and only an init-less struct's getters are read on an owned value": 5,
	}
	if !reflect.DeepEqual(gotOwned, wantOwned) {
		t.Fatalf("owned-value refinements of the accessor blocker = %#v, want %#v", gotOwned, wantOwned)
	}
	if accounted != len(target) {
		t.Fatalf("counterfactual accounted for %d of %d target declarations", accounted, len(target))
	}
	if !reflect.DeepEqual(gotBlockers, wantBlockers) {
		t.Fatalf("next blockers = %#v, want declaration-derived %#v", gotBlockers, wantBlockers)
	}
	t.Logf("population=%d gained/lost/changed=%d/%d/%d next=%v", len(target), diff.gained, diff.lost, diff.changed, gotBlockers)
}

// TestReceiverPropertyTypeSoleCounterfactualMoves is the movement and
// isolation control. The switch must move a non-Int property to its next
// blocker and leave an Int property unchanged.
func TestReceiverPropertyTypeSoleCounterfactualMoves(t *testing.T) {
	nonInt := swiftinterface.Decl{
		Kind: swiftinterface.KindVar, ParentKind: swiftinterface.KindStruct,
		Results: []string{"SwiftUI.Color"}, Accessors: []string{"get"},
		Verdict: swiftinterface.VerdictDirect,
	}
	intProperty := nonInt
	intProperty.Results = []string{"Swift.Int"}

	base := Generator{}
	if got := base.receiverRefusalKind(&nonInt, false); got != receiverPropertyTypeReason {
		t.Fatalf("null-control non-Int reason = %q, want %q", got, receiverPropertyTypeReason)
	}
	if got := base.receiverRefusalKind(&intProperty, false); got != "property accessor is unresolved or unsupported" {
		t.Fatalf("null-control Int reason = %q", got)
	}

	alt := Generator{measureReceiverPropertyType: true}
	if got := alt.receiverRefusalKind(&nonInt, false); got != "property accessor is unresolved or unsupported" {
		t.Fatalf("lifted non-Int reason = %q", got)
	}
	if got := alt.receiverRefusalKind(&intProperty, false); got != "property accessor is unresolved or unsupported" {
		t.Fatalf("lifted Int reason = %q", got)
	}

	coroutine := nonInt
	coroutine.Accessors = []string{"get", "_modify"}
	coroutine.Verdict = swiftinterface.VerdictAccessorCoroutine
	coroutine.Reason = "coroutine accessor _modify; the yield-once convention is unmeasured"
	if got := base.receiverRefusalKind(&coroutine, false); got != receiverPropertyTypeReason {
		t.Fatalf("null-control coroutine reason = %q, want %q", got, receiverPropertyTypeReason)
	}
	if got := alt.receiverRefusalKind(&coroutine, false); got != verdictReason(&coroutine) {
		t.Fatalf("lifted coroutine reason = %q, want %q", got, verdictReason(&coroutine))
	}
}

type receiverPropertyDiff struct {
	gained, lost, changed int
}

func receiverPropertyAcceptedDiff(before, after *Result) receiverPropertyDiff {
	base := make(map[int]AcceptedDeclaration, len(before.Accepted))
	for _, accepted := range before.Accepted {
		base[accepted.Index] = accepted
	}
	next := make(map[int]AcceptedDeclaration, len(after.Accepted))
	var out receiverPropertyDiff
	for _, accepted := range after.Accepted {
		next[accepted.Index] = accepted
		old, ok := base[accepted.Index]
		if !ok {
			out.gained++
			continue
		}
		if strings.Join(old.Symbols, "\x00") != strings.Join(accepted.Symbols, "\x00") {
			out.changed++
		}
	}
	for index := range base {
		if _, ok := next[index]; !ok {
			out.lost++
		}
	}
	return out
}

func receiverPropertyExpectedNext(decls []swiftinterface.Decl, target map[int]bool) map[string]int {
	out := make(map[string]int)
	for index := range target {
		d := &decls[index]
		reason := "property accessor is unresolved or unsupported"
		for _, accessor := range d.Accessors {
			switch accessor {
			case "_read", "_modify", "unsafeAddress", "unsafeMutableAddress":
				reason = verdictReason(d)
			}
		}
		out[reason]++
	}
	return out
}

func receiverPropertyCoroutineIdentities(decls []swiftinterface.Decl, target map[int]bool) []string {
	var out []string
	for index := range target {
		for _, accessor := range decls[index].Accessors {
			if accessor == "_modify" {
				out = append(out, declIdentity(&decls[index]))
				break
			}
		}
	}
	sort.Strings(out)
	return out
}
