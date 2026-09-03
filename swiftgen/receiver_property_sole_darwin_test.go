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
	// 407 -> 409: the owned-value property getter slice bound
	// SwiftUI.ProgressiveImmersionStyle.aspectRatio.getter, whose type is
	// the same-module resilient struct SwiftUI.ProgressiveImmersionAspect,
	// and with it SwiftUI.ProgressiveImmersionStyle.init(), which was
	// refused only because that type had no bound member and so no
	// receiver wrapper. Both are named in requireAcceptedBaseline's doc
	// comment; nothing was lost.
	requireAcceptedBaseline(t, len(parsed.Decls), len(base.Accepted), len(base.Refused), 409)

	target := make(map[int]bool)
	for _, refusal := range base.Refused {
		if refusal.Reason == receiverPropertyTypeReason {
			target[refusal.Index] = true
		}
	}
	// 501 -> 500. The owned-value property getter slice took exactly one
	// SwiftUI declaration out of this refusal family --
	// ProgressiveImmersionStyle.aspectRatio.getter, whose type is the
	// same-module resilient struct ProgressiveImmersionAspect -- so the
	// population this counterfactual lifts is one smaller, and the blocker
	// histogram below falls with it, 498 -> 497 on "property accessor is
	// unresolved or unsupported". That pairing is the accounting: the one
	// declaration that left the population is the same one that left the
	// histogram, so it left by being bound and not by moving between
	// refusal strings. The counterfactual itself still admits nothing
	// (gained/lost/changed stays 0/0/0), so lifting the scalar
	// restriction is still not what would move the remaining 500.
	if got, want := len(target), 500; got != want {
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

	wantBlockers := map[string]int{
		"property accessor is unresolved or unsupported":                                          497,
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
		gotBlockers[refusal.Reason]++
		accounted++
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
