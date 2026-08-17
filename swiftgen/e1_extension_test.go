package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestE1OverloadSetGetsDistinctGoNames is the naming half of E1.
//
// A Swift overload set is one base name and several signatures, and Go has no
// overloading to spend on it. The failure this holds off is not a compile
// error — the generator would simply bind whichever member of the set it
// reached first and refuse the rest for a name clash, which is the "resolution
// by name alone picks an arbitrary one" hazard the CoreAI census names.
func TestE1OverloadSetGetsDistinctGoNames(t *testing.T) {
	method := func(name string, params ...swiftinterface.Param) *swiftinterface.Decl {
		return &swiftinterface.Decl{Kind: swiftinterface.KindFunc, Name: name, Params: params,
			Results: []string{"Swift.Int"}}
	}
	one := method("e1xOverloaded", swiftinterface.Param{Label: "a", Type: "Swift.Int"})
	two := method("e1xOverloaded",
		swiftinterface.Param{Label: "a", Type: "Swift.Int"},
		swiftinterface.Param{Label: "b", Type: "Swift.Int"})
	plain := method("e1xSameModule")

	names, refused := receiverMethodGoNames([]*swiftinterface.Decl{plain, one, two}, nil)
	if len(refused) != 0 {
		t.Fatalf("refused %v, want none", refused)
	}
	if got := names[plain]; got != "E1xSameModule" {
		t.Errorf("unique base name = %q, want E1xSameModule; a name that is not overloaded keeps its plain spelling", got)
	}
	if got := names[one]; got != "E1xOverloadedA" {
		t.Errorf("e1xOverloaded(a:) = %q, want E1xOverloadedA", got)
	}
	if got := names[two]; got != "E1xOverloadedAB" {
		t.Errorf("e1xOverloaded(a:b:) = %q, want E1xOverloadedAB", got)
	}
	if names[one] == names[two] {
		t.Fatal("the two overloads share a Go name")
	}
}

// TestE1UnnameableOverloadSetIsRefusedWhole is rule 5 applied to the naming
// scheme: a set the labels do not separate is refused by name, and both
// members are refused, not one.
//
// Binding one of them would be the wrong-answer failure rather than the loud
// one — the caller would get a working method with the wrong signature behind
// it and no way to reach the other.
func TestE1UnnameableOverloadSetIsRefusedWhole(t *testing.T) {
	a := &swiftinterface.Decl{Kind: swiftinterface.KindFunc, Name: "f",
		Params:  []swiftinterface.Param{{Label: "x", Type: "Swift.Int"}},
		Results: []string{"Swift.Int"}}
	b := &swiftinterface.Decl{Kind: swiftinterface.KindFunc, Name: "f",
		Params:  []swiftinterface.Param{{Label: "x", Type: "Swift.Double"}},
		Results: []string{"Swift.Int"}}
	names, refused := receiverMethodGoNames([]*swiftinterface.Decl{a, b}, nil)
	if len(names) != 0 {
		t.Fatalf("named %v, want none; the labels do not distinguish these two", names)
	}
	if len(refused) != 2 {
		t.Fatalf("refused %d declarations, want 2", len(refused))
	}
	for _, d := range []*swiftinterface.Decl{a, b} {
		if !strings.Contains(refused[d], "FX") {
			t.Errorf("refusal %q does not name the colliding Go name", refused[d])
		}
	}
}

// TestE1MethodCannotShadowThePropertyOrTheWrapper holds the other half of the
// name space: the wrapper declares Close, and a property declares its own
// accessor pair, so a method wanting one of those names is refused rather than
// emitted into a collision the plan and symbol variables would share.
func TestE1MethodCannotShadowThePropertyOrTheWrapper(t *testing.T) {
	closer := &swiftinterface.Decl{Kind: swiftinterface.KindFunc, Name: "close", Results: []string{"Swift.Int"}}
	shadow := &swiftinterface.Decl{Kind: swiftinterface.KindFunc, Name: "n", Results: []string{"Swift.Int"}}
	props := []PropertyBinding{{Name: "n", GoName: "N", HasSetter: true}}
	names, refused := receiverMethodGoNames([]*swiftinterface.Decl{closer, shadow}, props)
	if len(names) != 0 {
		t.Fatalf("named %v, want none", names)
	}
	if !strings.Contains(refused[closer], "Close") {
		t.Errorf("close refusal = %q, want it to name Close", refused[closer])
	}
	if !strings.Contains(refused[shadow], "N ") {
		t.Errorf("n refusal = %q, want it to name the property accessor N", refused[shadow])
	}
}

// TestE1SwiftSelectorNamesTheSignature pins the spelling the ledger, the
// differential case names and the generated doc comments distinguish an
// overload set by.
func TestE1SwiftSelectorNamesTheSignature(t *testing.T) {
	for _, tt := range []struct {
		labels []string
		want   string
	}{
		{nil, ""},
		{[]string{"a"}, "a:"},
		{[]string{"a", "b"}, "a:b:"},
		{[]string{""}, "_:"},
		{[]string{"", "b"}, "_:b:"},
	} {
		if got := swiftSelector(tt.labels); got != tt.want {
			t.Errorf("swiftSelector(%v) = %q, want %q", tt.labels, got, tt.want)
		}
	}
}
