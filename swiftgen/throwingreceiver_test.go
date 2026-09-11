package swiftgen

import (
	"errors"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// TestB4ThrowingReceiverMethodIsRefusedByName is the gate over the refusals
// around a throwing receiver method, and records one it used to pin that
// turned out wrong.
//
// Before B4 the classifier refused every throwing declaration, so a throwing
// method never reached the receiver tier at all. B4 lifted that, and
// addReceiverMember's filter — which appended nothing and said nothing for a
// throwing method — became the deciding gate, so B4 composed a reason naming
// the throw: x20 self and x21 error were two measurements and only the second
// had been made. This test pinned that reason.
//
// The prediction behind the pin was that the second measurement would need
// its own work. It did not: the aex fixture (AexThrower.fallible, a resilient
// struct) makes both on one call and the generated differential is green
// with four RED arms (TestAexThrowingReceiverTeeth), so a throwing method of
// a struct is now bound and the refusal no longer exists. The refusal that
// remains is narrower: a throwing method of a NON-final class is reached
// through its dispatch thunk, and whether the thunk relays x21 is unmeasured.
// The three cases below pin the boundary rather than the old prediction.
func TestB4ThrowingReceiverMethodIsRefusedByName(t *testing.T) {
	base := swiftinterface.Decl{
		Kind:       swiftinterface.KindFunc,
		Name:       "fallible",
		ParentType: "Holder",
		ParentKind: swiftinterface.KindStruct,
		Verdict:    swiftinterface.VerdictDirect,
		Results:    []string{"Swift.Int"},
	}

	// The refuted prediction: a throwing struct method is NOT refused for
	// throwing. receiverRefusal composes only reasons, so an admitted shape
	// falls through to the generic fallback, which must not name the throw.
	throwing := base
	throwing.IsThrows = true
	if got := receiverRefusal(&throwing, false); strings.Contains(got, "throwing") {
		t.Errorf("a throwing struct method is refused as %q; the aex fixture measured x20 and x21 on one call, so no reason may name the throw", got)
	}

	// The default remains a refusal: the same method on a non-final class goes
	// through a dispatch thunk. An explicit identity admission is required.
	thunked := throwing
	thunked.ParentKind = swiftinterface.KindClass
	if got := receiverRefusal(&thunked, false); !strings.Contains(got, "dispatch thunk") {
		t.Errorf("a throwing method of a non-final class is refused as %q, want a reason naming the dispatch thunk", got)
	}
	thunked.Module = "m"
	t.Logf("synthetic thunk fields: Kind=%v IsThrows=%t ParentKind=%v IsFinal=%t ParentFinal=%t IsAsync=%t IsStatic=%t IsMutating=%t", thunked.Kind, thunked.IsThrows, thunked.ParentKind, thunked.IsFinal, thunked.ParentFinal, thunked.IsAsync, thunked.IsStatic, thunked.IsMutating)
	g := Generator{NonFinalThrowingMethods: []string{declIdentity(&thunked)}}
	if !g.nonFinalThrowingMethodAdmitted(&thunked) {
		t.Error("the explicit thunk identity was not admitted")
	}
	wrongIdentity := thunked
	wrongIdentity.Name = "other"
	if g.nonFinalThrowingMethodAdmitted(&wrongIdentity) {
		t.Error("a different declaration identity was admitted")
	}
	for _, tc := range []struct {
		name string
		edit func(*swiftinterface.Decl)
	}{
		{"final", func(d *swiftinterface.Decl) { d.IsFinal = true }},
		{"parent final", func(d *swiftinterface.Decl) { d.ParentFinal = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"mutating", func(d *swiftinterface.Decl) { d.IsMutating = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := thunked
			tc.edit(&d)
			if g.nonFinalThrowingMethodAdmitted(&d) {
				t.Error("an excluded thunk shape was admitted")
			}
		})
	}
	group := &receiverGroup{name: "Holder", kind: swiftmangle.Class, isClass: true, manglingModule: "m"}
	missingThunk := Generator{
		Module:                  "m",
		Header:                  testHeader("m"),
		NonFinalThrowingMethods: []string{declIdentity(&thunked)},
		Probe: func(string) error {
			return errors.New("missing dispatch thunk")
		},
	}
	if _, ok := missingThunk.methodBinding(&thunked, group, "Holder", "Fallible"); ok {
		t.Error("an admitted throwing method bound without its dispatch thunk")
	}
	nonThrowing := thunked
	nonThrowing.IsThrows = false
	if _, ok := missingThunk.methodBinding(&nonThrowing, group, "Holder", "Fallible"); !ok {
		t.Error("an ordinary non-final class method changed its established unresolved-thunk behavior")
	}
	finalClass := thunked
	finalClass.ParentFinal = true
	if got := receiverRefusal(&finalClass, false); strings.Contains(got, "dispatch thunk") || strings.Contains(got, "throwing") {
		t.Errorf("a throwing method of a final class is refused as %q, which names a thunk a final class does not have", got)
	}

	inout := base
	inout.Params = []swiftinterface.Param{{Type: "Swift.Int", InOut: true}}
	if got := receiverRefusal(&inout, false); !strings.Contains(got, "inout parameter") {
		t.Errorf("a receiver method with an inout parameter is refused as %q, want a reason naming the parameter", got)
	}

	// The control: without either fact the same declaration falls through
	// to the generic reason, so the rules above are the added rules speaking
	// and not the fallback.
	if got := receiverRefusal(&base, false); strings.Contains(got, "throwing") || strings.Contains(got, "inout") {
		t.Errorf("an ordinary receiver method is refused as %q, which names a fact it does not have", got)
	}
}
