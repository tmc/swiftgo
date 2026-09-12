package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// The receiver-member-widen slice (docs/specs/receiver-member-widen-2026-09-03.md)
// admits a Float or an Int? parameter on a receiver initializer or method,
// and a Void method whose effect the receiver's own properties witness. These
// tests need no compiler: they pin the placements the plan records and the
// admission rule, against the measurements the spec cites.

// TestRmwReceiverParamPlacement pins where the receiver path puts the two
// widened parameter types, which must be where the top-level shape path puts
// them: a Float is the low 32 bits of the next s register and consumes one
// index of the float file (mixIntDoubleFloat is x0, d0, s1); an Int? is two
// consecutive integer words, payload then tag. A spilled Float packs to four
// bytes, as [alloc.place] packs it.
func TestRmwReceiverParamPlacement(t *testing.T) {
	spec := func(kind swiftcall.Kind, width, reg, stack, stackByte, count int) swiftcall.ArgSpec {
		return swiftcall.ArgSpec{Kind: kind, Width: width, Align: width, Reg: reg, Stack: stack, StackByte: stackByte, Count: count}
	}
	cases := []struct {
		name   string
		params []string
		want   []swiftcall.ArgSpec
	}{
		{"float then int", []string{"float32", "int"}, []swiftcall.ArgSpec{
			spec(swiftcall.KindFloat, 4, 0, -1, 0, 0),
			spec(swiftcall.KindInt, 8, 0, -1, 0, 0),
		}},
		{"int, double, float", []string{"int", "float64", "float32"}, []swiftcall.ArgSpec{
			spec(swiftcall.KindInt, 8, 0, -1, 0, 0),
			spec(swiftcall.KindFloat, 8, 0, -1, 0, 0),
			spec(swiftcall.KindFloat, 4, 1, -1, 0, 0),
		}},
		{"optional then int", []string{"OptionalInt", "int"}, []swiftcall.ArgSpec{
			spec(swiftcall.KindInt, 8, 0, -1, 0, 2),
			spec(swiftcall.KindInt, 8, 2, -1, 0, 0),
		}},
		{"nine floats pack the spill", []string{"float32", "float32", "float32", "float32", "float32", "float32", "float32", "float32", "float32", "float32"}, []swiftcall.ArgSpec{
			spec(swiftcall.KindFloat, 4, 0, -1, 0, 0), spec(swiftcall.KindFloat, 4, 1, -1, 0, 0),
			spec(swiftcall.KindFloat, 4, 2, -1, 0, 0), spec(swiftcall.KindFloat, 4, 3, -1, 0, 0),
			spec(swiftcall.KindFloat, 4, 4, -1, 0, 0), spec(swiftcall.KindFloat, 4, 5, -1, 0, 0),
			spec(swiftcall.KindFloat, 4, 6, -1, 0, 0), spec(swiftcall.KindFloat, 4, 7, -1, 0, 0),
			spec(swiftcall.KindFloat, 4, -1, 0, 0, 0), spec(swiftcall.KindFloat, 4, -1, 0, 4, 0),
		}},
		{"a spilled word after a spilled float aligns up", []string{"float32", "float32", "float32", "float32", "float32", "float32", "float32", "float32", "float32", "int", "int", "int", "int", "int", "int", "int", "int", "int"}, []swiftcall.ArgSpec{
			spec(swiftcall.KindFloat, 4, 0, -1, 0, 0), spec(swiftcall.KindFloat, 4, 1, -1, 0, 0),
			spec(swiftcall.KindFloat, 4, 2, -1, 0, 0), spec(swiftcall.KindFloat, 4, 3, -1, 0, 0),
			spec(swiftcall.KindFloat, 4, 4, -1, 0, 0), spec(swiftcall.KindFloat, 4, 5, -1, 0, 0),
			spec(swiftcall.KindFloat, 4, 6, -1, 0, 0), spec(swiftcall.KindFloat, 4, 7, -1, 0, 0),
			spec(swiftcall.KindFloat, 4, -1, 0, 0, 0),
			spec(swiftcall.KindInt, 8, 0, -1, 0, 0), spec(swiftcall.KindInt, 8, 1, -1, 0, 0),
			spec(swiftcall.KindInt, 8, 2, -1, 0, 0), spec(swiftcall.KindInt, 8, 3, -1, 0, 0),
			spec(swiftcall.KindInt, 8, 4, -1, 0, 0), spec(swiftcall.KindInt, 8, 5, -1, 0, 0),
			spec(swiftcall.KindInt, 8, 6, -1, 0, 0), spec(swiftcall.KindInt, 8, 7, -1, 0, 0),
			spec(swiftcall.KindInt, 8, -1, 1, 0, 0),
		}},
	}
	for _, c := range cases {
		got := planPlacements(c.params)
		if len(got) != len(c.want) {
			t.Fatalf("%s: %d placements, want %d", c.name, len(got), len(c.want))
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: param %d (%s) = %+v, want %+v", c.name, i, c.params[i], got[i], c.want[i])
			}
		}
	}
}

// TestRmwReceiverParamsAdmit pins the parameter set: the five types the path
// always took, plus Float and Int?, and nothing else. The accounting
// predicate receiverParamsMatch must admit exactly the same set, or a bound
// declaration is reported refused (the E1 defect, which recurred while this
// slice was written).
func TestRmwReceiverParamsAdmit(t *testing.T) {
	cases := []struct {
		swift    string
		escaping bool
		want     string
		ok       bool
	}{
		{"Swift.Int", false, "int", true},
		{"Swift.Int64", false, "int64", true},
		{"Swift.String", false, "string", true},
		{"Swift.Bool", false, "bool", true},
		{"Swift.Double", false, "float64", true},
		{"Swift.Float", false, "float32", true},
		{"Swift.Int?", false, "OptionalInt", true},
		{"Swift.Int32", false, "", false},
		{"Swift.Float?", false, "", false},
		{"Swift.String?", false, "", false},
		{"Swift.Double?", false, "", false},
		{"(Swift.String) -> Swift.Void", true, "", false},
	}
	for _, c := range cases {
		params := []swiftinterface.Param{{Label: "a", Type: c.swift, Escaping: c.escaping}}
		types, labels, ok := receiverParams(params)
		if ok != c.ok {
			t.Errorf("receiverParams(%s) ok = %t, want %t", c.swift, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if types[0] != c.want || labels[0] != "a" {
			t.Errorf("receiverParams(%s) = %v %v, want [%s] [a]", c.swift, types, labels, c.want)
		}
		if !receiverParamsMatch(params, types, labels, "", "") {
			t.Errorf("receiverParamsMatch does not match what receiverParams admitted for %s: the declaration would be bound and reported refused", c.swift)
		}
	}
}

func TestReceiverMethodStringCallbackParams(t *testing.T) {
	g := Generator{}
	for _, tc := range []struct {
		name string
		typ  string
		want bool
	}{
		{"string argument", "(Swift.String) -> Swift.Void", true},
		{"integer argument", "(Swift.Int) -> Swift.Int", false},
		{"string result", "() -> Swift.String", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			params := []swiftinterface.Param{{Label: "callback", Type: tc.typ, Escaping: true}}
			types, _, shapes, ok := g.receiverMethodParamShapes(params)
			if ok != tc.want {
				t.Fatalf("receiverMethodParamShapes(%q) ok = %t, want %t", tc.typ, ok, tc.want)
			}
			if ok && (len(types) != 1 || types[0] != "*CallbackStringVoid" || len(shapes) != 1 || shapes[0].callbackFunc != "func(string)") {
				t.Fatalf("receiverMethodParamShapes(%q) = %v %#v", tc.typ, types, shapes)
			}
		})
	}
}

func TestReceiverCallbackMethodScope(t *testing.T) {
	base := swiftinterface.Decl{
		Params:  []swiftinterface.Param{{Type: "(Swift.String) -> Swift.Void", Escaping: true}},
		Results: []string{"Swift.Int"},
	}
	for _, tc := range []struct {
		name string
		edit func(*swiftinterface.Decl)
		want bool
	}{
		{"value result", func(*swiftinterface.Decl) {}, true},
		{"void result", func(d *swiftinterface.Decl) { d.Results = nil }, false},
		{"throwing", func(d *swiftinterface.Decl) { d.IsThrows = true }, false},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := base
			tc.edit(&d)
			if got := receiverCallbackMethodAllowed(&d); got != tc.want {
				t.Errorf("receiverCallbackMethodAllowed(%#v) = %t, want %t", d, got, tc.want)
			}
		})
	}
}

// rmwVoidModule is a struct whose Void method has one witness, one whose Void
// method has none, one whose Void method throws, and one whose Void method
// is mutating.
const rmwVoidModule = `public struct Witnessed {
  public init()
  public func poke()
  public var count: Swift.Int {
    get
  }
}
public struct Unwitnessed {
  public init()
  public func poke()
  public func read() -> Swift.Int
}
public struct Thrower {
  public init()
  public func poke() throws
  public var count: Swift.Int {
    get
  }
}
public struct Mutator {
  public init()
  public mutating func poke()
  public var count: Swift.Int {
    get
  }
}
`

// TestRmwVoidMethodNeedsAWitness pins the admission rule for a Void method:
// bound where the receiver exposes a property the differential reads after
// the call, refused where it does not — a call whose only evidence is that
// it did not crash binds nothing — and refused where it also throws, which
// this slice did not measure.
func TestRmwVoidMethodNeedsAWitness(t *testing.T) {
	parsed, err := swiftinterface.Parse(strings.NewReader(rmwVoidModule), "rmw")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	decls := parsed.Decls
	for i := range decls {
		decls[i].Module = "rmw"
		swiftinterface.Classify(&decls[i], 0)
	}
	g := Generator{Module: "rmw", Header: testHeader("rmw"), MinimumMacOS: "26.0",
		Library: "librmw.dylib", Decls: decls, Probe: resolveAll}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	methods := func(typeName string) []string {
		for _, r := range res.Receivers {
			if r.TypeName != typeName {
				continue
			}
			var out []string
			for _, m := range r.Methods {
				tag := m.SwiftName + "/" + m.Result
				if m.Mutating {
					tag += "/mutating"
				}
				out = append(out, tag)
			}
			return out
		}
		return []string{"(no receiver)"}
	}
	if got := methods("Witnessed"); len(got) != 1 || got[0] != "poke/" {
		t.Errorf("Witnessed methods = %v, want [poke/]: a Void method with a scalar witness is bound with an empty Go result", got)
	}
	if got := methods("Unwitnessed"); len(got) != 1 || got[0] != "read/int" {
		t.Errorf("Unwitnessed methods = %v, want [read/int]: a Void method with no property to read back is refused", got)
	}
	if got := methods("Thrower"); len(got) != 0 {
		t.Errorf("Thrower methods = %v, want none: a throwing Void method is unmeasured on this path", got)
	}
	// The first census at 7259788 bound eleven SDK mutating Void
	// methods (Foundation.URL.appendPathComponent, Date.addTimeInterval,
	// AffineTransform.rotate, ...) as plain methods through the widened
	// path, with Mutating unrecorded. A mutating method is K2's shape:
	// only the value-chain route binds it, and it records Mutating.
	if got := methods("Mutator"); len(got) != 1 || got[0] != "poke//mutating" {
		t.Errorf("Mutator methods = %v, want [poke//mutating]: a mutating Void method is bound only by the value-chain route, with Mutating recorded", got)
	}
	for _, r := range res.Receivers {
		for _, m := range r.Methods {
			if m.Result == "" && m.Plan.Result.Kind != swiftcall.ResultNone {
				t.Errorf("%s.%s: Void method's plan reads result %v, want ResultNone", r.TypeName, m.SwiftName, m.Plan.Result)
			}
		}
	}
	// The bound Void method is credited to its declaration, not reported
	// refused beside it.
	for _, ref := range res.Refused {
		if strings.HasPrefix(ref.Identity, "rmw.Witnessed.poke") {
			t.Errorf("Witnessed.poke is bound and also reported refused: %q", ref.Reason)
		}
	}
}
