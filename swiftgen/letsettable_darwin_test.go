//go:build darwin

package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// A `let` presents as settable, and what stops it.
//
// [Generator.propertyBinding] derives both accessors from the absence of an
// accessor block: `hasGetter, hasSetter := len(d.Accessors) == 0, len(d.Accessors) == 0`.
// A stored `var` prints no block and has both; a `let` prints no block and has
// only a getter. So at that line a `let` claims a setter it does not have, and
// any predicate reading HasSetter alone -- [settersReceivers] is one -- could
// select it and emit a `SetX` call for a symbol that was never compiled.
//
// It does not happen today. This file measures WHY, because the reason decides
// whether the protection survives a change to that line, and plan 013's Step 4
// changes exactly that line.
//
// MEASURED 2026-08-21, on the fixture's 11 `let` properties:
//
//   - 0 of 11 bind at all. Not "bind without a setter" -- they do not appear.
//   - The setter symbol resolves for 0 of 10 manglable pairs; the getter
//     resolves for 9. So it is specifically the SETTER probe that refuses.
//   - 0 of 11 sit under the non-final-class exception.
//
// The mechanism is symbol resolution, and it is blunter than "the setter is
// dropped": the setter symbol does not resolve, so the gate at
// swiftgen.go:3003 refuses the WHOLE property (`return PropertyBinding{},
// false`), and its caller at swiftgen.go:2885 then refuses the WHOLE RECEIVER.
// A `let` does not appear as a non-settable property; it does not appear.
//
// Is that protection load-bearing or incidental? BOTH, and the distinction is
// the point:
//
// It is INCIDENTAL IN DESIGN. Nothing in propertyBinding names `let`. The gate
// asks "does this symbol exist", and refusing immutable properties is a side
// effect. Nobody wrote it to do this and nothing records that anything depends
// on it -- which is exactly the "reliance beyond advertisement" shape.
//
// It is ROBUST IN EFFECT, because it rests on two compiler-level invariants
// rather than on fixture accidents. A `let` has no setter symbol to resolve --
// there is no such thing to compile. And a stored `let` cannot be overridden,
// so the interface prints it `final` even inside a NON-final class: measured
// on SwiftarrayxTracker, a non-final class whose `id` carries IsFinal=true
// while ParentFinal=false. That is what keeps every `let` out of the
// `!(isClass && !d.IsFinal && !d.ParentFinal)` exception, under which an
// unresolvable accessor would NOT refuse because a non-final class member is
// reached through a dispatch thunk. Without that, a `let` on a non-final class
// would bind as settable with a setter symbol that does not exist.
//
// So the risk is not that Swift changes. It is that the protection lives
// DOWNSTREAM of the line that decides HasSetter (swiftgen.go:2972). Anything
// that sets HasSetter from a source the setter probe does not validate, or
// that relaxes or moves the gate at :3003, removes the protection with nothing
// to say so. TestLetNeverBindsAsSettable below is that missing witness: it
// reddens when the gate is removed, which was observed, not assumed.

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

// TestLetNeverBindsAsSettable is the assertion the soundness of
// [settersReceivers] rests on: no `let` in the fixture reaches a
// PropertyBinding that claims a setter.
//
// It asserts the OUTCOME rather than the mechanism, so it keeps holding if the
// mechanism changes -- and it reddens if the outcome ever changes, which is
// what a predicate reading HasSetter needs.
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

		// The claim under test: at this point hasSetter is derived from an
		// empty accessor block, so a let looks settable.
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
	t.Logf("measured %d `let` properties: %d bound at all, %d bound as settable", lets, bound, settable)
}

// TestLetRefusalIsSymbolResolution measures WHICH branch refuses a `let`, so
// the protection is recorded as a mechanism rather than as an observation.
//
// It reports rather than asserts the branch: the property that must hold is
// TestLetNeverBindsAsSettable's outcome, and pinning the branch too tightly
// would redden on a refactor that keeps the outcome. What it does assert is
// that a `let`'s setter symbol genuinely does not resolve -- because that is
// the fact the whole protection rests on, and if it ever became resolvable the
// refusal would stop firing.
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
	t.Logf("measured %d `let` properties: getter resolves for %d, setter resolves for %d, %d sit under the non-final-class exception",
		checked, getterResolves, setterResolves, exempt)
}
