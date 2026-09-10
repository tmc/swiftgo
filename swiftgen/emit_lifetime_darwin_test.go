//go:build darwin

package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// Presence gates for the capability-selected lifetime suites.
//
// These exist because making selection capability-based changed the SHAPE of
// the failure it produces. Under the type-name gate the setter suite was
// emitted whenever the named receiver bound, whether or not the setter itself
// existed, so deleting a setter produced `a.SetA undefined` -- a compile error
// in the generated package, and a loud one. Under a capability gate the same
// deletion stops the predicate matching, the suite is simply not emitted, and
// nothing anywhere goes red.
//
// That is a silent coverage drop of exactly the kind the conversion was meant
// to remove, moved from the rename axis to the shape axis. A test that fails
// when a suite fails to COMPILE cannot see it; only a test that fails when the
// suite is ABSENT can. These are that second instrument.
//
// They assert against the real fixture rather than synthetic receivers on
// purpose: a synthetic set proves the predicate can match something, not that
// it still matches the module this repo actually measures.

// fixtureVerifySource generates the fixture package and returns its emitted
// differential test.
func fixtureVerifySource(t *testing.T) string {
	t.Helper()
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	g := Generator{
		Module: "swiftfixture", Library: fixtureLib, Header: fixtureHeader,
		MinimumMacOS: "26.0", Decls: fixtureDecls, Protocols: fixtureProtocols,
		Probe: fixtureProbe, SwiftFlags: []string{"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture", "-Xlinker", "-rpath", "-Xlinker", fixtureDir},
		SwiftEnv: []string{"DYLD_LIBRARY_PATH=" + fixtureDir}, AsyncFuncs: fixtureAsyncFuncs,
		VerifySamples: fixtureVerifySamples,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generate fixture package: %v", err)
	}
	for name, content := range res.Files {
		if strings.HasSuffix(name, ".gen_test.go") {
			return string(content)
		}
	}
	t.Fatal("the generated package has no .gen_test.go; every lifetime suite below would vacuously pass")
	return ""
}

// TestLifetimeSuitesAreEmittedForTheFixture fails if a capability predicate
// stops matching the fixture. Each case names what its absence would mean, so
// a failure reads as "this tooth vanished" rather than "a string is missing".
func TestLifetimeSuitesAreEmittedForTheFixture(t *testing.T) {
	src := fixtureVerifySource(t)

	tests := []struct {
		name  string
		want  string
		lost  string
		cause string
	}{{
		name:  "value lifetime suite",
		want:  "func TestReceiverLifetime(",
		lost:  "close-then-call and idempotent-Close on a value receiver",
		cause: "lifetimeReceiver matched no receiver: no value type with a one-Int init and an ordinary one-Int-to-Int method",
	}, {
		name:  "property setter suite",
		want:  "func TestReceiverPropertySetters(",
		lost:  "that a setter WRITES the right value, not merely that it exists",
		cause: "settersReceivers matched nothing: no settable computed property, or none stored on a different receiver to contrast it with. A deleted setter lands here -- it used to be a compile error in the generated package",
	}, {
		name:  "class lifetime suite",
		want:  "func TestClassReceiverLifetime(",
		lost:  "that closing a class handle runs deinit exactly once",
		cause: "classLifetimeReceiver matched nothing: no class receiver with an all-Int init, no *DeinitCount function, or several of them and no recorded deinit observer pairing one with the class",
	}, {
		// Presence alone is not enough for the setter suite: the point of
		// PropertyBinding.IsComputed is that the computed half binds a
		// COMPUTED property. A predicate that regressed to picking a stored
		// one would still emit a suite, and it would still be named the
		// same, so only the expectation distinguishes them.
		name:  "setter suite still asserts the computed expectation",
		want:  "want 165",
		lost:  "the computed-transform assertion; a stored property would round-trip instead",
		cause: "the computed half selected a property whose expectation is not the fixture's computed one",
	}, {
		name:  "class suite still observes deinit",
		want:  "DeinitCount()",
		lost:  "the deinit observation itself",
		cause: "the class suite was emitted without a counter call",
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(src, tt.want) {
				t.Errorf("the generated fixture package does not contain %q.\n"+
					"Lost coverage: %s.\n"+
					"Likely cause: %s.\n"+
					"This assertion exists because a capability predicate that stops matching emits NOTHING, "+
					"which no compile error and no other test can see.", tt.want, tt.lost, tt.cause)
			}
		})
	}
}

// TestFixtureSelectionIsTheExpectedOne pins WHICH receivers the predicates
// choose for the fixture. Presence says a suite exists; this says it is still
// aimed at what it was aimed at, so a predicate change that silently retargets
// a tooth shows up as a diff rather than as a green run.
func TestFixtureSelectionIsTheExpectedOne(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	g := Generator{
		Module: "swiftfixture", Library: fixtureLib, Header: fixtureHeader,
		MinimumMacOS: "26.0", Decls: fixtureDecls, Protocols: fixtureProtocols,
		Probe: fixtureProbe, SwiftFlags: []string{"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture", "-Xlinker", "-rpath", "-Xlinker", fixtureDir},
		SwiftEnv: []string{"DYLD_LIBRARY_PATH=" + fixtureDir}, AsyncFuncs: fixtureAsyncFuncs,
		VerifySamples: fixtureVerifySamples,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generate fixture package: %v", err)
	}

	if got, want := describeLifetimeSelection(res.Receivers, res.Bound, g.deinitObservers()), "lifetime=AccS1.Weighted class=AccClass counter=SwiftaccxClassDeinitCount"; got != want {
		t.Errorf("lifetime selection = %q, want %q", got, want)
	}

	sel, ok := settersReceivers(res.Receivers)
	if !ok {
		t.Fatal("no setter selection for the fixture; TestReceiverPropertySetters would not be emitted at all")
	}
	if got, want := sel.Computed.TypeName+"."+sel.ComputedProp.GoName, "AccComputed.V"; got != want {
		t.Errorf("computed half = %s, want %s", got, want)
	}
	if !sel.ComputedProp.IsComputed {
		t.Error("the computed half selected a property that is not computed; the 165 expectation is false of a stored one")
	}
	// The stored half is AccCoro.Storage rather than AccS1.a because
	// receivers are recorded alphabetically and first match wins; AccCoro's
	// `storage` is a stored settable Int while its `r` property is refused
	// for using _read/_modify. Recorded here so a change of target is a
	// visible diff.
	if got, want := sel.Stored.TypeName+"."+sel.StoredProp.GoName, "AccCoro.Storage"; got != want {
		t.Errorf("stored half = %s, want %s", got, want)
	}
	if sel.StoredProp.IsComputed {
		t.Error("the stored half selected a computed property; the round-trip expectation is false of one")
	}
}
