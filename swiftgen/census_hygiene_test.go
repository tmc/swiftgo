package swiftgen

import (
	"errors"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// Census hygiene (docs/specs/census-hygiene-2026-09-03.md). Two relabels
// in receiverRefusalKind and one reason passthrough in ownedValueRefusal
// move rows between refusal reasons; nothing is accepted. Each test here is
// the tooth for one arm: it goes RED when that arm is removed, and its
// controls are the falsifier the slice named -- a real callable (a func,
// an init, a var) must never be relabeled "not a function".

// TestCensusHygieneNominalRelabel: a nested struct, enum or class
// declaration reaches the receiver refusal switch as a member of its parent
// and is refused "not a function; only functions are bound", whichever arm
// its parent's facts or its own verdict would otherwise reach.
func TestCensusHygieneNominalRelabel(t *testing.T) {
	const notFunction = "not a function; only functions are bound"
	parents := []struct {
		name string
		set  func(d *swiftinterface.Decl)
	}{
		{"resilient struct", func(d *swiftinterface.Decl) { d.ParentKind = swiftinterface.KindStruct }},
		{"enum parent", func(d *swiftinterface.Decl) { d.ParentKind = swiftinterface.KindEnum }},
		{"frozen struct", func(d *swiftinterface.Decl) { d.ParentKind = swiftinterface.KindStruct; d.ParentFrozen = true }},
		{"generic struct", func(d *swiftinterface.Decl) { d.ParentKind = swiftinterface.KindStruct; d.ParentGeneric = true }},
		{"inheriting class", func(d *swiftinterface.Decl) {
			d.ParentKind = swiftinterface.KindClass
			d.ParentHasClassInheritance = true
		}},
		{"actor-isolated verdict", func(d *swiftinterface.Decl) {
			d.ParentKind = swiftinterface.KindStruct
			d.Verdict, d.Reason = swiftinterface.VerdictUnmeasured, "actor-isolated declaration"
		}},
	}
	g := Generator{}
	for _, kind := range []swiftinterface.DeclKind{swiftinterface.KindStruct, swiftinterface.KindEnum, swiftinterface.KindClass} {
		for _, p := range parents {
			d := swiftinterface.Decl{Kind: kind, Name: "Nested", Scope: swiftinterface.ScopeType, ParentType: "Outer", Verdict: swiftinterface.VerdictDirect}
			p.set(&d)
			if got := g.receiverRefusalKind(&d, false); got != notFunction {
				t.Errorf("%s under %s: reason = %q, want %q", kind, p.name, got, notFunction)
			}
		}
	}
	// Falsifier: a callable under the same parents keeps a reason about
	// the call. The exact string is the arm's own; what is asserted is
	// that none of them is the nominal relabel.
	for _, kind := range []swiftinterface.DeclKind{swiftinterface.KindFunc, swiftinterface.KindInit, swiftinterface.KindVar, swiftinterface.KindSubscript} {
		for _, p := range parents {
			d := swiftinterface.Decl{Kind: kind, Name: "member", Scope: swiftinterface.ScopeType, ParentType: "Outer", Verdict: swiftinterface.VerdictDirect, Results: []string{"Swift.Int"}, Accessors: []string{"get"}}
			p.set(&d)
			if got := g.receiverRefusalKind(&d, false); got == notFunction {
				t.Errorf("FALSIFIED: callable %s under %s relabeled %q", kind, p.name, got)
			}
		}
	}
}

// TestCensusHygieneNeverGetter: a getter whose result is Swift.Never is
// refused "noreturn result" ahead of the property-type table; an Int getter
// and a Never-returning method are not.
func TestCensusHygieneNeverGetter(t *testing.T) {
	g := Generator{}
	never := swiftinterface.Decl{Kind: swiftinterface.KindVar, Name: "body", Scope: swiftinterface.ScopeType, ParentType: "Outer", ParentKind: swiftinterface.KindStruct, Verdict: swiftinterface.VerdictDirect, Results: []string{"Swift.Never"}, Accessors: []string{"get"}}
	if got := g.receiverRefusalKind(&never, false); got != noreturnResultReason {
		t.Fatalf("Never getter reason = %q, want %q", got, noreturnResultReason)
	}
	if !strings.HasPrefix(noreturnResultReason, "noreturn result") {
		t.Fatalf("reason %q does not carry the prefix cmd/sdkcensus marks unreachable", noreturnResultReason)
	}
	// The measure switch that lifts "unsupported property type" must not
	// lift this: a Never getter has no result under any lowering.
	alt := g
	alt.measureReceiverPropertyType = true
	if got := alt.receiverRefusalKind(&never, false); got != noreturnResultReason {
		t.Fatalf("Never getter under measureReceiverPropertyType = %q, want %q", got, noreturnResultReason)
	}
	intGetter := never
	intGetter.Results = []string{"Swift.Int"}
	if got := g.receiverRefusalKind(&intGetter, false); got == noreturnResultReason {
		t.Fatalf("FALSIFIED: Int getter relabeled %q", got)
	}
	spaced := never
	spaced.Results = []string{" Swift.Never "}
	if got := g.receiverRefusalKind(&spaced, false); got != noreturnResultReason {
		t.Fatalf("Never getter with spacing = %q, want %q", got, noreturnResultReason)
	}
	method := never
	method.Kind, method.Accessors = swiftinterface.KindFunc, nil
	if got := g.receiverRefusalKind(&method, false); got == noreturnResultReason {
		t.Fatalf("FALSIFIED: Never-returning method relabeled %q; only a getter is named", got)
	}
}

// TestCensusHygieneOwnedValueRefusalNames: ownedValueRefusal names the
// cause a member of an owned value did not bind, instead of "the getter did
// not bind".
func TestCensusHygieneOwnedValueRefusalNames(t *testing.T) {
	probe := func(sym string) error { return errors.New("symbol not found") }
	g := Generator{Module: "M", Probe: probe}
	initless := &receiverGroup{name: "Point", manglingModule: "M", kind: swiftmangle.Struct}
	inited := &receiverGroup{name: "Triggers", manglingModule: "M", kind: swiftmangle.Struct, inits: []*swiftinterface.Decl{{Kind: swiftinterface.KindInit}}}
	g.initlessGroups = map[string]*receiverGroup{"Point": initless}
	g.unwrappedGroups = map[string]*receiverGroup{"Point": initless, "Triggers": inited}

	x := swiftinterface.Decl{Kind: swiftinterface.KindVar, Name: "x", Scope: swiftinterface.ScopeType, ParentType: "Point", ScopeName: "Point", ParentKind: swiftinterface.KindStruct, Module: "M", Verdict: swiftinterface.VerdictDirect, Results: []string{"Swift.Int"}, Accessors: []string{"get"}}
	got := g.ownedValueRefusal(&x)
	if !strings.HasPrefix(got, "owned value property: getter symbol ") || !strings.Contains(got, "did not probe") {
		t.Fatalf("unbound getter reason = %q, want the probe failure named", got)
	}
	// Triggers declares an initializer the receiver path refused. That used
	// to be the whole reason its members did not bind, and the sentence
	// said so: "only an init-less struct's getters are read on an owned
	// value". ownedValueProperties reads an unwrapped group now, so the
	// initializer is not why anything here failed and the sentence must be
	// gone. See the note in ownedValueRefusal for the accurate pair this
	// gives up to stay inside cmd/sdkcensus/classify.go's rules.
	raw := x
	raw.ParentType, raw.ScopeName, raw.Name = "Triggers", "Triggers", "rawValue"
	if got := g.ownedValueRefusal(&raw); strings.Contains(got, "initializer") {
		t.Fatalf("inited parent reason = %q; a refused initializer is no longer why a getter on an owned value is refused", got)
	}
	orphan := x
	orphan.ParentType, orphan.ScopeName = "Nowhere", "Nowhere"
	if got := g.ownedValueRefusal(&orphan); got != "owned value property: the getter did not bind" {
		t.Fatalf("orphan reason = %q; the blanket string is kept only when no group formed", got)
	}
	// The slice's fourth assertion, that a hashValue getter is named
	// "hashValue is seeded per process, so no oracle can witness its
	// value", is dropped rather than repinned: 469989c deleted that
	// refusal outright, routing such a getter to
	// TestHashIntoDifferential, which asserts agreement only under
	// SWIFT_DETERMINISTIC_HASHING. ownedValuePropertyRefusal names no
	// hashValue reason for this to read, and asserting one would pin a
	// refusal main does not make.
}
