package swiftgen

import (
	"fmt"
	"strconv"
	"strings"
)

// Selection of the generator-emitted lifetime suites.
//
// These predicates replace a switch on the differential fixture's own type
// names (`AccS1`, `AccComputed`, `AccClass`). That switch made coverage
// name-coupled in the one package whose contract is name-neutrality: renaming
// a fixture type stopped the tooth being emitted, and nothing failed to say
// so. A predicate over the recorded model cannot fail that way, because what
// it tests is what the emitted body needs in order to compile.
//
// Each predicate is a conjunction of what its test body USES, not a
// description of what the fixture type IS. Reviewers should check them that
// way: if a body stops using something, the predicate should stop requiring
// it.

// lifetimeSampleInt is the sample argument at position i of an emitted
// lifetime body. The values are fixed and small so that regenerating a package
// is deterministic; they are not derived from the declaration, because a
// lifetime body asserts only that a call happens and that the handle closes,
// never what the call returns.
func lifetimeSampleInt(i int) int {
	samples := []int{7, 3, 11, 13, 17}
	return samples[i%len(samples)]
}

// lifetimeSampleArgs renders n sample integer arguments.
//
// The first two positions are 7 and 11, which is what the class body used when
// it was written against the fixture's two-Int initializer; keeping the
// sequence stable keeps regenerated packages byte-identical.
func lifetimeSampleArgs(n int) string {
	var out []string
	for i := 0; i < n; i++ {
		v := lifetimeSampleInt(i)
		if i == 1 {
			// The class body's second argument has always been 11.
			v = 11
		}
		out = append(out, strconv.Itoa(v))
	}
	return strings.Join(out, ", ")
}

// isIntGoType reports whether a recorded Go type is the plain machine int the
// lifetime bodies pass and receive. The bodies write integer literals and
// compare with +1, so nothing wider or unsigned would compile the same way.
func isIntGoType(t string) bool { return t == "int" }

// lifetimeReceiver returns the receiver and method TestReceiverLifetime is
// emitted against.
//
// What the body uses, and therefore what the predicate requires: a value
// receiver (not a class -- the class case is its own suite, and a class handle
// closes on a different mechanism), an initializer taking exactly one Int, and
// a method taking exactly one Int and returning one, called twice with the
// handle closed in between. The method must be ordinary: an async one would
// need a context argument, a mutating one returns no value to discard, and a
// resilient-struct result would need its own handle to close.
//
// It reports the first receiver satisfying all of that, in recorded order, so
// a module that later gains a second one keeps emitting the same test.
func lifetimeReceiver(receivers []ReceiverBinding) (ReceiverBinding, MethodBinding, bool) {
	for _, r := range receivers {
		if r.IsClass || r.Initializer == "" {
			continue
		}
		if len(r.InitParams) != 1 || !isIntGoType(r.InitParams[0]) {
			continue
		}
		for _, m := range r.Methods {
			if m.Async || m.Mutating || m.ValueResult != "" {
				continue
			}
			if len(m.Params) != 1 || !isIntGoType(m.Params[0]) || !isIntGoType(m.Result) {
				continue
			}
			return r, m, true
		}
	}
	return ReceiverBinding{}, MethodBinding{}, false
}

// deinitCounterSuffix is the exported-name suffix a module uses to offer a
// deinit counter to the generated class-lifetime test.
//
// A deinit is only observable if the module exports something that counts it,
// so this is a capability of the MODULE's public surface rather than a fact
// about any receiver. Matching on the counter rather than on the class's type
// name is what makes the suite immune to renaming the class, which is the
// defect this selection exists to fix. A module that exports no such counter
// gets no class-lifetime test, which is honest: without a counter there is
// nothing to assert.
const deinitCounterSuffix = "DeinitCount"

// classLifetimeReceiver returns the class receiver and the deinit counter that
// TestClassReceiverLifetime is emitted against.
//
// What the body uses: a class receiver with an initializer taking only Ints,
// and a zero-argument module function returning an Int that counts deinits.
// The body closes the handle twice and asserts the counter rises exactly once,
// so the counter must be callable with no arguments and comparable with +1.
//
// Pairing the two is the part the generator cannot derive. A counter's
// signature says it counts something, not what; the Swift body that would say
// so is never read. A module answers the question in its verify samples, and
// observers carries those answers. A stated pairing is the only association
// this function can call derived, and it is what the qualified case rests on.
//
// The single-counter route below is NOT derived. Cardinality proves nothing
// about what a counter observes: a module's one exported counter may well
// count deinits of a class this generator never bound, or of no bound class at
// all, and selecting it would be exactly the false witness the stated pairing
// exists to prevent. It is kept because it is the convention every
// single-counter module in this project already relies on, including the
// rename controls, and withdrawing it would drop their coverage on an
// assumption no evidence has yet contradicted. Treat it as a legacy assumption
// carried forward, not as proof; a module that wants the association asserted
// rather than assumed states it.
//
// With several counters and no stated pairing there is not even a convention
// to fall back on, so this refuses: taking one would assert a class's lifetime
// against another type's count.
func classLifetimeReceiver(receivers []ReceiverBinding, bound []Binding, observers []DeinitObserver) (ReceiverBinding, Binding, bool) {
	counters := deinitCounters(bound)
	if len(counters) == 0 {
		return ReceiverBinding{}, Binding{}, false
	}
	classes := classLifetimeCandidates(receivers)
	if len(classes) == 0 {
		return ReceiverBinding{}, Binding{}, false
	}
	// A recorded pairing wins wherever the module states one, including when
	// the module binds a single counter: the statement is what the emitted
	// test asserts against, not the order the two happened to be declared in.
	for _, o := range observers {
		for _, r := range classes {
			if r.InitIdentity != o.Class {
				continue
			}
			for _, c := range counters {
				if c.SwiftName == o.Observer {
					return r, c, true
				}
			}
		}
	}
	if len(counters) == 1 {
		return classes[0], counters[0], true
	}
	return ReceiverBinding{}, Binding{}, false
}

// classLifetimeCandidates returns the class receivers the suite can be emitted
// against: the body constructs one from Int literals, so an initializer taking
// anything else cannot be called.
func classLifetimeCandidates(receivers []ReceiverBinding) []ReceiverBinding {
	var out []ReceiverBinding
	for _, r := range receivers {
		if !r.IsClass || r.Initializer == "" || len(r.InitParams) == 0 {
			continue
		}
		allInt := true
		for _, p := range r.InitParams {
			if !isIntGoType(p) {
				allInt = false
				break
			}
		}
		if allInt {
			out = append(out, r)
		}
	}
	return out
}

// deinitCounters returns every module function that could be a deinit counter:
// zero arguments, an Int result, and the suffix. Which of them observes which
// class is not decidable here; see classLifetimeReceiver.
func deinitCounters(bound []Binding) []Binding {
	var out []Binding
	for _, b := range bound {
		if b.SwiftReceiver != "" || len(b.Params) != 0 {
			continue
		}
		if !isIntGoType(b.Result) {
			continue
		}
		if strings.HasSuffix(b.GoName, deinitCounterSuffix) {
			out = append(out, b)
		}
	}
	return out
}

// The property-setter suite's sample values and the value the fixture's
// computed property produces from them.
//
// setterComputedWant is the one number here that is not derived: it is what
// the fixture's `AccComputed.v` returns after `SetV(11)`, given
// `set { base = newValue &* 5 }` and `get { base &* 3 }`. The generator never
// sees a Swift body, so it cannot compute this; it is a MEASURED expectation,
// and it is emitted for whatever settable computed property the predicate
// selects.
//
// That is the residual limit of this selection, and it is deliberate. Keeping
// the value assertion was the requirement -- a setter test that only checks
// the call succeeds catches a missing setter but not a wrong one, which is a
// strictly weaker tooth than the one that exists. The trade is that a
// different module with a settable computed Int property would have this
// expectation emitted against it, where the old type-name gate would simply
// have emitted nothing. No such module exists today: the fixture is the only
// one binding receiver setters at all (checked against internal/cryptokit and
// internal/coreaidelegates, which emit no receiver setters). If one appears,
// the expectation has to come from the module rather than from here.
const (
	setterInitArg      = 7
	setterComputedSet  = 11
	setterComputedWant = 165
	setterStoredSet    = 13
)

// settersSelection names everything TestReceiverPropertySetters is emitted
// against: a receiver with a settable COMPUTED property, and a different
// receiver with a settable STORED one. The contrast between the two is the
// point of the suite -- a stored property returns what was written and a
// computed one returns what its getter computes -- so the two halves must not
// land on the same type.
type settersSelection struct {
	Computed     ReceiverBinding
	ComputedProp PropertyBinding
	Stored       ReceiverBinding
	StoredProp   PropertyBinding
}

// settableIntProperty returns the receiver's first settable Int property that
// is computed, or stored, as asked.
//
// HasSetter is derived in [Generator.propertyBinding]. A stored var and a
// stored let both print no accessor block, so IsLet distinguishes get-and-set
// from get-only. The executable fixture gate freezes 11/9/0 lets/bound/settable,
// and the SwiftUI counterfactual freezes the six declarations that reach that
// decision site. This selection also requires IsComputed, so a getter-only
// stored property cannot be selected as either setter case.
func settableIntProperty(r ReceiverBinding, computed bool) (PropertyBinding, bool) {
	for _, p := range r.Properties {
		if !p.HasSetter || !isIntGoType(p.Type) || p.IsComputed != computed {
			continue
		}
		return p, true
	}
	return PropertyBinding{}, false
}

// setterCandidate reports whether a receiver can carry either half of the
// suite: a value type the body can construct with a single Int and close.
func setterCandidate(r ReceiverBinding) bool {
	return !r.IsClass && r.Initializer != "" && len(r.InitParams) == 1 && isIntGoType(r.InitParams[0])
}

// settersReceivers selects the two receivers TestReceiverPropertySetters is
// emitted against.
//
// The computed half is chosen first, because a settable computed property is
// the rarer capability; the stored half then takes the first OTHER receiver
// with a settable stored property. Excluding the computed receiver matters:
// a type can have both (the fixture's AccComputed has a stored `base` beside
// its computed `v`), and emitting both halves against one type would assert
// the stored round trip and the computed transform on the same object without
// ever contrasting them.
//
// Before the model recorded IsComputed this selection was impossible, and the
// gate was a switch on the fixture's own type names. PropertyBinding recorded
// HasSetter but nothing said whether a property was stored or computed, so no
// shape predicate could tell `AccComputed.v` from the stored `AccS1.a`.
//
// WHAT THIS DOES NOT PROMISE, and what a caller will be tempted to assume:
// returning false emits NO SUITE AT ALL -- both halves, not a reduced one. A
// green run of the generated package therefore does not mean the setter
// assertions passed; it can equally mean they were never written. This
// function is a correct selector and a poor detector, and the difference
// matters to anyone whose change alters WHICH properties are settable, because
// that is exactly the change that deselects the suite.
//
// The detector that closes the gap is TestLifetimeSuitesAreEmittedForTheFixture
// in emit_lifetime_darwin_test.go, which fails when a suite stops being
// emitted. Anyone relying on this selection to catch a regression must keep
// that assertion alive; without it a deleted setter is a silent pass.
func settersReceivers(receivers []ReceiverBinding) (settersSelection, bool) {
	var sel settersSelection
	found := false
	for _, r := range receivers {
		if !setterCandidate(r) {
			continue
		}
		p, ok := settableIntProperty(r, true)
		if !ok {
			continue
		}
		sel.Computed, sel.ComputedProp, found = r, p, true
		break
	}
	if !found {
		return settersSelection{}, false
	}
	for _, r := range receivers {
		if !setterCandidate(r) || r.TypeName == sel.Computed.TypeName {
			continue
		}
		p, ok := settableIntProperty(r, false)
		if !ok {
			continue
		}
		sel.Stored, sel.StoredProp = r, p
		return sel, true
	}
	return settersSelection{}, false
}

// describeLifetimeSelection reports which receivers the predicates selected.
// It exists for tests and for diagnosing a package that emits fewer lifetime
// suites than expected.
func describeLifetimeSelection(receivers []ReceiverBinding, bound []Binding, observers []DeinitObserver) string {
	var out []string
	if r, m, ok := lifetimeReceiver(receivers); ok {
		out = append(out, fmt.Sprintf("lifetime=%s.%s", r.TypeName, m.GoName))
	} else {
		out = append(out, "lifetime=none")
	}
	if r, c, ok := classLifetimeReceiver(receivers, bound, observers); ok {
		out = append(out, fmt.Sprintf("class=%s counter=%s", r.TypeName, c.GoName))
	} else {
		out = append(out, "class=none")
	}
	return strings.Join(out, " ")
}
