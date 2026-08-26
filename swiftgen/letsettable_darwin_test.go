//go:build darwin

package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// Stored `let` accessor derivation.
//
// A stored property prints no accessor block. For a var that means get and
// set; for a let it means get only. [Generator.propertyBinding] therefore uses
// IsLet when deriving HasSetter. The fixture counts below are assertions, not
// prose: the old 0-of-11 prediction was refuted by dc74e9a, which made 9 of 11
// bind getter-only.

// letNominal maps a parent declaration kind onto the mangling's nominal kind.
func letNominal(k swiftinterface.DeclKind) (swiftmangle.Nominal, bool) {
	switch k {
	case swiftinterface.KindStruct:
		return swiftmangle.Struct, true
	case swiftinterface.KindClass:
		return swiftmangle.Class, true
	case swiftinterface.KindEnum:
		return swiftmangle.Enum, true
	}
	return "", false
}

// TestLetNeverBindsAsSettable freezes both parts of the corrected behavior:
// nine fixture lets bind getter-only and none bind as settable.
func TestLetNeverBindsAsSettable(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	g := Generator{Module: "swiftfixture", Library: fixtureLib, Header: fixtureHeader, MinimumMacOS: "26.0", Probe: fixtureProbe}

	var lets, bound, settable int
	for i := range fixtureDecls {
		d := &fixtureDecls[i]
		if d.Kind != swiftinterface.KindVar || !d.IsLet || d.ParentType == "" {
			continue
		}
		kind, ok := letNominal(d.ParentKind)
		if !ok {
			continue
		}
		lets++

		// Stored lets have no printed accessor block. IsLet is the fact that
		// distinguishes them from stored vars during accessor derivation.
		if len(d.Accessors) != 0 {
			t.Errorf("%s.%s is a let but printed accessors %v; the premise of this test no longer holds",
				d.ParentType, d.Name, d.Accessors)
		}

		pb, okBind := g.propertyBinding(d, kind, d.ParentKind == swiftinterface.KindClass)
		if !okBind {
			continue
		}
		bound++
		if pb.HasSetter {
			settable++
			t.Errorf("%s.%s is a `let` but bound with HasSetter=true and Setter=%q.\n"+
				"settersReceivers could select it and emit Set%s for a symbol that does not exist. "+
				"The resolution gate in propertyBinding no longer covers this case.",
				d.ParentType, d.Name, pb.Setter, pb.GoName)
		}
	}

	if lets == 0 {
		t.Fatal("no `let` property found in the fixture; this test would pass vacuously")
	}
	// 11 became 12 when A2 added A2xJobActor.shared — a @globalActor's
	// required `static let shared`. The refuted prediction is kept: it was
	// 11/0/0, meaning no `let` would bind at all, and nine of them do.
	if got, want := [3]int{lets, bound, settable}, [3]int{12, 9, 0}; got != want {
		t.Fatalf("let/bound/settable = %v, want %v; the refuted prediction was 11/0/0 and the count before A2 added A2xJobActor.shared was 11/9/0", got, want)
	}
	t.Logf("measured %d `let` properties: %d bound at all, %d bound as settable", lets, bound, settable)
}

// TestLetRefusalIsSymbolResolution preserves the compiler fact behind the old
// accidental protection: no fixture let has a setter symbol. It is no longer
// the admission mechanism, but remains a useful negative control.
func TestLetRefusalIsSymbolResolution(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	g := Generator{Module: "swiftfixture", Library: fixtureLib, Header: fixtureHeader, MinimumMacOS: "26.0", Probe: fixtureProbe}

	var checked, getterResolves, setterResolves, exempt int
	for i := range fixtureDecls {
		d := &fixtureDecls[i]
		if d.Kind != swiftinterface.KindVar || !d.IsLet || d.ParentType == "" || len(d.Results) != 1 {
			continue
		}
		kind, ok := letNominal(d.ParentKind)
		if !ok {
			continue
		}
		p := swiftmangle.Property{Module: "swiftfixture", Nominal: d.ParentType, NominalKind: kind, Name: d.Name, Type: d.Results[0]}
		getter, gerr := swiftmangle.MangleAccessor(p, swiftmangle.Get)
		setter, serr := swiftmangle.MangleAccessor(p, swiftmangle.Set)
		if gerr != nil || serr != nil {
			continue
		}
		checked++

		isClass := d.ParentKind == swiftinterface.KindClass
		if isClass && !d.IsFinal && !d.ParentFinal {
			// The exception: an unresolvable accessor does NOT refuse here,
			// because a non-final class member is reached through a thunk.
			// These are the cases where resolution is not the protection.
			exempt++
		}
		if g.Probe(getter) == nil {
			getterResolves++
		}
		if g.Probe(setter) == nil {
			setterResolves++
			t.Errorf("%s.%s is a `let` but its SETTER symbol %q resolves in the image.\n"+
				"The refusal that keeps a let out of PropertyBinding is symbol resolution; "+
				"a resolvable setter removes it.", d.ParentType, d.Name, setter)
		}
	}

	if checked == 0 {
		t.Fatal("no `let` property with a manglable accessor pair; this test would pass vacuously")
	}
	if got, want := [4]int{checked, getterResolves, setterResolves, exempt}, [4]int{10, 9, 0, 0}; got != want {
		t.Fatalf("checked/getter/setter/exempt = %v, want %v", got, want)
	}
	t.Logf("measured %d `let` properties: getter resolves for %d, setter resolves for %d, %d sit under the non-final-class exception",
		checked, getterResolves, setterResolves, exempt)
}
