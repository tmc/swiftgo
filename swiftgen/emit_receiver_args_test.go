package swiftgen

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// TestEmitReceiverArgsRefusesUnhandledType pins that a parameter type with no
// case in emitReceiverArgs stops the generator rather than emitting a call
// that never appends the argument. Such a binding compiles, counts as
// accepted, and calls Swift with the argument missing.
func TestEmitReceiverArgsRefusesUnhandledType(t *testing.T) {
	for _, test := range []struct {
		name         string
		typ          string
		selfOptional string
	}{
		{name: "pointer to another receiver", typ: "*URL"},
		{name: "pointer to self without selfOptional", typ: "*URLComponents"},
		{name: "pointer to a type other than self", typ: "*URL", selfOptional: "URLComponents"},
		{name: "unhandled optional", typ: "OptionalBool"},
		{name: "unhandled slice", typ: "[]string"},
		{name: "unhandled integer width", typ: "int32"},
		{name: "option enum", typ: "URLFormatStyleComponent"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var b bytes.Buffer
			defer func() {
				r := recover()
				if r == nil {
					t.Fatalf("emitReceiverArgs(%q) did not panic; emitted:\n%s", test.typ, b.String())
				}
				msg := fmt.Sprint(r)
				if !strings.Contains(msg, test.typ) {
					t.Fatalf("panic %q does not name type %q", msg, test.typ)
				}
			}()
			emitReceiverArgs(&b, []string{"int", test.typ}, "a", "", []bool{true, true}, test.selfOptional)
		})
	}
}

// TestEmitReceiverArgsAppendsEveryHandledType is the other side of the
// lockstep: every type with a case appends exactly one argument, so the
// panic above is reached only by a type no case covers.
func TestEmitReceiverArgsAppendsEveryHandledType(t *testing.T) {
	for _, test := range []struct {
		typ          string
		selfOptional string
	}{
		{typ: "string"},
		{typ: "OptionalString"},
		{typ: "int"},
		{typ: "int64"},
		{typ: "uint8"},
		{typ: "bool"},
		{typ: "float64"},
		{typ: "float32"},
		{typ: "OptionalInt"},
		{typ: "*CallbackStringVoid"},
		{typ: "*URL", selfOptional: "URL"},
	} {
		t.Run(test.typ, func(t *testing.T) {
			var b bytes.Buffer
			emitReceiverArgs(&b, []string{test.typ}, "a", "", []bool{true}, test.selfOptional)
			// A Bool picks one of two appends on one line, so count
			// lines rather than occurrences.
			n := 0
			for _, line := range strings.Split(b.String(), "\n") {
				if strings.Contains(line, "args = append(args") {
					n++
				}
			}
			if n != 1 {
				t.Fatalf("emitReceiverArgs(%q) appended %d arguments, want 1:\n%s", test.typ, n, b.String())
			}
		})
	}
}
