package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestA1AsyncAdmissionRefusesByName pins the async admission surface.
//
// The interesting direction is a shape appearing where it should not. Every
// row below is something this project measured the ABI of but never drove to
// completion, or never measured at all, and each must be refused with a reason
// that names the missing measurement rather than with a blanket string.
//
// The control is the first row: an async declaration of the one shape A1 did
// measure is admitted by the same function, so a suite in which everything is
// refused would fail here rather than look strict.
func TestA1AsyncAdmissionRefusesByName(t *testing.T) {
	g := &Generator{
		Module:       "m",
		MinimumMacOS: "26.0",
		// Both the direct symbol and the async function pointer resolve,
		// so nothing below is refused for a symbol that is missing: the
		// refusal under test is the shape.
		Probe: func(string) error { return nil },
	}
	intParam := func(label string) swiftinterface.Param {
		return swiftinterface.Param{Label: label, Type: "Swift.Int"}
	}
	base := func() swiftinterface.Decl {
		return swiftinterface.Decl{
			Kind:    swiftinterface.KindFunc,
			Name:    "f",
			Scope:   swiftinterface.ScopeTopLevel,
			IsAsync: true,
			Params:  []swiftinterface.Param{intParam("")},
			Results: []string{"Swift.Int"},
			Verdict: swiftinterface.VerdictAsync,
			Reason:  "async signature",
		}
	}
	nine := base()
	for i := 0; i < 8; i++ {
		nine.Params = append(nine.Params, intParam(""))
	}
	member := base()
	member.ParentType = "m.C"
	actor := base()
	actor.Attributes = []string{"@MainActor"}
	inActor := base()
	inActor.Scope = swiftinterface.ScopeActor
	inActor.ScopeName = "m.A"
	typed := base()
	typed.IsThrows = true
	typed.ThrowsType = "m.E"
	voidResult := base()
	voidResult.Results = nil
	stringParam := base()
	stringParam.Params = []swiftinterface.Param{{Type: "Swift.String"}}
	inoutParam := base()
	inoutParam.Params = []swiftinterface.Param{{Type: "Swift.Int", InOut: true}}
	stringResult := base()
	stringResult.Results = []string{"Swift.String"}
	notAsync := base()
	notAsync.IsAsync = false

	for _, tc := range []struct {
		name string
		decl swiftinterface.Decl
		// want is a substring of the refusal, or "" for a shape that is
		// admitted.
		want string
	}{
		{"the measured shape", base(), ""},
		{"a ninth argument", nine, "stack slot"},
		{"an async member of a type", member, "dispatch thunk"},
		// A1 refused this and A2 admits it. The refusal is not deleted:
		// it is recorded here as a changed expectation, with the reason
		// it changed. A1 refused every isolation because entering a
		// serial executor was unmeasured; A2 measured entering one, and
		// an isolation spelled by an ATTRIBUTE — @MainActor or a custom
		// @globalActor — leaves the callable pair and the caller's
		// obligations exactly as they were, because the hop is emitted
		// in the callee's prologue. Isolation written in an ACTOR'S
		// BODY is still refused, which is the next case.
		{"a global-actor-isolated async declaration", actor, ""},
		{"an async member of an actor body", inActor, "not a top-level function"},
		{"a typed async throw", typed, "value witness table"},
		{"an async Void result", voidResult, "no result to compare"},
		{"a String parameter", stringParam, "only a single integer word"},
		{"an inout parameter", inoutParam, "inout or escaping"},
		{"a String result", stringResult, "async result type"},
		{"a declaration the interface does not call async", notAsync, "does not declare it async"},
	} {
		d := tc.decl
		_, why := g.bindAsync(&d)
		switch {
		case tc.want == "" && why != "":
			t.Errorf("%s: refused with %q; the control shape must be admitted or nothing below is a refusal", tc.name, why)
		case tc.want != "" && why == "":
			t.Errorf("%s: admitted", tc.name)
		case tc.want != "" && !strings.Contains(why, tc.want):
			t.Errorf("%s: refused with %q, want it to mention %q", tc.name, why, tc.want)
		case why != "":
			t.Logf("%s: %s", tc.name, why)
		}
	}
}

// TestA1AsyncAdmissionIsOptIn requires the opt-in to be the admission rather
// than a filter over one: an async declaration the generator was not told
// about keeps the classifier's own refusal, whatever its shape.
func TestA1AsyncAdmissionIsOptIn(t *testing.T) {
	d := swiftinterface.Decl{
		Kind:    swiftinterface.KindFunc,
		Name:    "f",
		Scope:   swiftinterface.ScopeTopLevel,
		IsAsync: true,
		Params:  []swiftinterface.Param{{Type: "Swift.Int"}},
		Results: []string{"Swift.Int"},
		Verdict: swiftinterface.VerdictAsync,
		Reason:  "async signature",
	}
	silent := &Generator{Module: "m", MinimumMacOS: "26.0", Probe: func(string) error { return nil }}
	if _, why := silent.bind(&d); why != "async: async signature" {
		t.Errorf("an async declaration not named in AsyncFuncs was refused with %q, want the classifier's own reason", why)
	}
	told := &Generator{Module: "m", MinimumMacOS: "26.0", Probe: func(string) error { return nil }, AsyncFuncs: []string{"f"}}
	if b, why := told.bind(&d); why != "" {
		t.Errorf("an async declaration named in AsyncFuncs was refused with %q", why)
	} else if !b.Async {
		t.Errorf("the binding is not marked async")
	} else if b.AsyncPointer != b.Symbol+"Tu" {
		t.Errorf("async function pointer %q is not %q", b.AsyncPointer, b.Symbol+"Tu")
	}
}
