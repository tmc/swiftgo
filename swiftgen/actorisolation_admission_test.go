package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// A2's admission surface: which isolations are generated and which are not.
//
// The distinction is not "isolated or not". It is WHERE the isolation is
// spelled, because that decides what the caller must do:
//
//   - spelled by an ATTRIBUTE — @MainActor or a custom @globalActor — the
//     declaration keeps the callable pair it would have had without it, and
//     the hop is emitted in the callee's own prologue. The caller passes
//     nothing extra. Admitted.
//   - written in an ACTOR'S BODY, the declaration is a class member reached
//     only through its dispatch thunk Tj/TjTu. That call is run in
//     swiftmainloop's A2 gates and is generated for nothing. Refused.
//
// And among the admitted, the MAIN actor is separated from every other,
// because its executor is libdispatch's main queue: a process that does not
// drain it does not fail the call, it never completes it.
func TestA2IsolationAdmission(t *testing.T) {
	g := &Generator{Module: "m", MinimumMacOS: "26.0", Probe: func(string) error { return nil }}
	base := func() swiftinterface.Decl {
		return swiftinterface.Decl{
			Kind:    swiftinterface.KindFunc,
			Name:    "f",
			Scope:   swiftinterface.ScopeTopLevel,
			IsAsync: true,
			Params:  []swiftinterface.Param{{Type: "Swift.Int"}},
			Results: []string{"Swift.Int"},
			Verdict: swiftinterface.VerdictAsync,
			Reason:  "async signature",
		}
	}
	mainActor := base()
	mainActor.Attributes = []string{"@_Concurrency.MainActor"}
	jobActor := base()
	jobActor.Attributes = []string{"@m.JobActor"}
	inActor := base()
	inActor.Scope = swiftinterface.ScopeActor
	inActor.ScopeName = "m.A"

	for _, tc := range []struct {
		name       string
		decl       swiftinterface.Decl
		wantWhy    string // "" for admitted
		wantMain   bool
		wantIsMain bool // what MainActorIsolated must say
	}{
		{"not isolated at all", base(), "", false, false},
		{"@MainActor", mainActor, "", true, true},
		{"a custom global actor", jobActor, "", false, false},
		{"written in an actor's body", inActor, "not a top-level function", false, false},
	} {
		d := tc.decl
		b, why := g.bindAsync(&d)
		switch {
		case tc.wantWhy == "" && why != "":
			t.Errorf("%s: refused with %q", tc.name, why)
			continue
		case tc.wantWhy != "" && why == "":
			t.Errorf("%s: admitted, want a refusal mentioning %q", tc.name, tc.wantWhy)
			continue
		case tc.wantWhy != "" && !strings.Contains(why, tc.wantWhy):
			t.Errorf("%s: refused with %q, want it to mention %q", tc.name, why, tc.wantWhy)
			continue
		case why != "":
			continue
		}
		if b.AsyncMainActor != tc.wantMain {
			t.Errorf("%s: AsyncMainActor = %v, want %v", tc.name, b.AsyncMainActor, tc.wantMain)
		}
		if got := swiftinterface.MainActorIsolated(&d); got != tc.wantIsMain {
			t.Errorf("%s: MainActorIsolated = %v, want %v", tc.name, got, tc.wantIsMain)
		}
		if got := packageUsesMainActor(&Result{Bound: []Binding{b}}); got != tc.wantMain {
			t.Errorf("%s: packageUsesMainActor = %v, want %v", tc.name, got, tc.wantMain)
		}
	}

	// Both polarities of the package-level question, because the emitter
	// keys the generated main-thread pump off it: a package of one
	// non-isolated binding must NOT get a pump, and a package holding one
	// main-actor binding among many must.
	if packageUsesMainActor(&Result{}) {
		t.Error("an empty package reports that it needs a main-thread pump")
	}
	plain, why := g.bindAsync(&[]swiftinterface.Decl{base()}[0])
	if why != "" {
		t.Fatalf("control: %v", why)
	}
	main, why := g.bindAsync(&[]swiftinterface.Decl{mainActor}[0])
	if why != "" {
		t.Fatalf("control: %v", why)
	}
	if packageUsesMainActor(&Result{Bound: []Binding{plain, plain}}) {
		t.Error("a package of non-isolated bindings reports that it needs a main-thread pump")
	}
	if !packageUsesMainActor(&Result{Bound: []Binding{plain, main, plain}}) {
		t.Error("a package holding one main-actor binding reports that it needs no pump")
	}
}

// TestA2GlobalActorIsolationNamesTheActor requires the fact to carry the
// actor's name rather than a boolean, and requires it to say nothing about a
// declaration written in an actor's body — which IS isolated, and is not
// isolated by an attribute.
func TestA2GlobalActorIsolationNamesTheActor(t *testing.T) {
	for _, tc := range []struct {
		name   string
		decl   swiftinterface.Decl
		want   string
		wantOK bool
	}{
		{"@MainActor", swiftinterface.Decl{Attributes: []string{"@MainActor"}}, "MainActor", true},
		{"@_Concurrency.MainActor", swiftinterface.Decl{Attributes: []string{"@_Concurrency.MainActor"}}, "MainActor", true},
		{"a custom global actor", swiftinterface.Decl{Attributes: []string{"@m.JobActor"}}, "JobActor", true},
		{"no attribute", swiftinterface.Decl{}, "", false},
		{"in an actor's body", swiftinterface.Decl{Scope: swiftinterface.ScopeActor, ScopeName: "m.A"}, "", false},
	} {
		got, ok := swiftinterface.GlobalActorIsolation(&tc.decl)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("%s: GlobalActorIsolation = %q,%v, want %q,%v", tc.name, got, ok, tc.want, tc.wantOK)
		}
		// ActorIsolated must still be true for the actor-body case, or
		// the two facts have collapsed into one and the refusal above
		// would have nothing to key on.
		if tc.decl.Scope == swiftinterface.ScopeActor && !swiftinterface.ActorIsolated(&tc.decl) {
			t.Error("a declaration in an actor's body is not reported as actor-isolated")
		}
	}
}
