package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// arrayOfStringUnmeasured is the sentence an Array of String is refused with
// in the direction that was never measured. It is asserted verbatim because
// cmd/sdkcensus classifies the refusal by matching it, so rewording it here
// without reworking classify.go would leave that rule matching nothing.
const arrayOfStringUnmeasured = "array of String: each element carries its own storage and ownership, which is unmeasured inside a buffer"

// TestArrayOfStringIsResultOnly pins the asymmetry the measurement bought.
//
// Reading a Swift-built Array of String was measured -- the stride comes from
// String's value witness table, an element is copied out at +0, and the buffer
// arrives at +1 -- so the shape is admitted as a RESULT. Building one was not
// measured: the emitter would have to construct each element's storage into a
// buffer the callee borrows, and nothing has watched who owns those elements
// when the call returns. So the argument direction stays refused by name.
//
// Without the parameter clause this test guards, deleting arrayShape's refusal
// would silently admit a []string ARGUMENT whose element store writes a Go
// string header into Swift's buffer. swiftinterface.Classify happens to refuse
// such a function upstream today, so the hole would be invisible in this SDK
// and would open the first time that classifier widened.
func TestArrayOfStringIsResultOnly(t *testing.T) {
	g := &Generator{Module: "Foundation"}

	for _, spelling := range []string{"[Swift.String]", "[String]"} {
		s, reason := g.shapeOf(spelling)
		if reason != "" {
			t.Fatalf("shapeOf(%q) refused a measured result shape: %s", spelling, reason)
		}
		if s.kind != shapeArray {
			t.Fatalf("shapeOf(%q).kind = %v, want shapeArray", spelling, s.kind)
		}
		if s.goType != "[]string" {
			t.Errorf("shapeOf(%q).goType = %q, want []string", spelling, s.goType)
		}
		// One integer word in x0, which is what the disassembly of a
		// Swift caller showed: no indirect result and nothing in x1.
		if s.words != 1 || s.file != 0 {
			t.Errorf("shapeOf(%q) travels in %d words of file %v, want 1 integer word", spelling, s.words, s.file)
		}
		// The element's mangled name is what resolves Array<String>'s
		// metadata and String's value witness table at Open, and so
		// what the stride is read from rather than written down.
		if s.elemMangled != "SS" {
			t.Errorf("shapeOf(%q).elemMangled = %q, want SS", spelling, s.elemMangled)
		}
		if len(s.elems) != 1 || s.elems[0].kind != shapeString {
			t.Errorf("shapeOf(%q) does not carry a String element", spelling)
		}

		if _, reason := g.paramShapeOf(swiftinterface.Param{Label: "components", Type: spelling}); reason != arrayOfStringUnmeasured {
			t.Errorf("paramShapeOf(%q) refused with %q, want %q", spelling, reason, arrayOfStringUnmeasured)
		}
	}

	// The refusal is the String element and not the Array: an element
	// whose layout carries no reference is still admitted in both
	// directions, so this narrows nothing that was already measured.
	if _, reason := g.paramShapeOf(swiftinterface.Param{Label: "values", Type: "[Swift.Int]"}); reason != "" {
		t.Errorf("paramShapeOf([Swift.Int]) = %q, want it still admitted", reason)
	}
	if _, reason := g.paramShapeOf(swiftinterface.Param{Label: "values", Type: "[Swift.Double]"}); reason != "" {
		t.Errorf("paramShapeOf([Swift.Double]) = %q, want it still admitted", reason)
	}

	// An Array of Array of String is refused for being nested, which is a
	// different unmeasured thing, and admitting the String element must not
	// have changed that answer.
	if _, reason := g.shapeOf("[[Swift.String]]"); reason == "" {
		t.Error("shapeOf([[Swift.String]]) was admitted; a buffer of buffers is unmeasured")
	}
}

// TestArrayOfStringPropertyLowering pins what the property path answers for the
// spelling, which is the admission Foundation.URL.pathComponents rides on.
func TestArrayOfStringPropertyLowering(t *testing.T) {
	g := &Generator{Module: "Foundation"}

	got, ok := propertyGoType("[Swift.String]")
	if !ok || got != "[]string" {
		t.Fatalf("propertyGoType([Swift.String]) = %q, %v; want []string, true", got, ok)
	}
	if !propertyGoTypeSupported(got) {
		t.Errorf("propertyGoTypeSupported(%q) = false; the receiver refusal list and this one must agree", got)
	}
	s, ok := g.propertyArrayShape("[Swift.String]")
	if !ok {
		t.Fatal("propertyArrayShape([Swift.String]) = false; the emitters have no element name to resolve the stride from")
	}
	if s.elemMangled != "SS" {
		t.Errorf("propertyArrayShape([Swift.String]).elemMangled = %q, want SS", s.elemMangled)
	}
	// Only a String element. An Array of Int reaches no receiver property
	// in the SDK this measured, so emitting a reader for one would emit an
	// element decode nothing observed on that path.
	if _, ok := g.propertyArrayShape("[Swift.Int]"); ok {
		t.Error("propertyArrayShape([Swift.Int]) = true; no receiver property of that shape was measured")
	}
}
