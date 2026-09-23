package swiftgen

import (
	"errors"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// mpResilient declares the two module types the refusal table needs: Wide, a
// resilient struct with one initializer and one property, which is what makes it
// a bound receiver and so an admissible substitution; and Ref, a class, which
// has a nominal kind and no measured Go lowering.
const mpResilient = `public struct Wide {
  public var a: Swift.Int
  public init(a: Swift.Int)
}
public class Ref {
  public init(a: Swift.Int)
}
`

// generateT1b runs the generator over one source fragment with the given
// substitutions and returns the refusal reason recorded for the named
// declaration, or the empty string when it was bound.
func generateT1b(t *testing.T, src, name string, subs []Substitution, probe func(string) error) (*Result, string) {
	t.Helper()
	parsed, err := swiftinterface.Parse(strings.NewReader(src), "mp")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	decls := parsed.Decls
	for i := range decls {
		decls[i].Module = "mp"
		swiftinterface.Classify(&decls[i], 0)
	}
	g := Generator{Module: "mp", Header: testHeader("mp"), MinimumMacOS: "26.0",
		Library: "libmp.dylib", Decls: decls, Probe: probe, Substitutions: subs}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, r := range res.Refused {
		if r.Name == name {
			return res, r.Reason
		}
	}
	return res, ""
}

// TestT1bAdmitsNothingWithoutASubstitution is the admission rule stated as a
// gate: an interface says nothing about which types a generic declaration
// should be instantiated at, so the generator instantiates none of them unless
// a caller names one.
//
// The control matters as much as the case. The same declaration, with a
// substitution, binds; without one it keeps the exact string T1a gave it. A
// generator that had quietly widened would fail the second half.
func TestT1bAdmitsNothingWithoutASubstitution(t *testing.T) {
	src := mpResilient + "public func layout<A, B>(_ a: A, _ b: B) -> Swift.Int\n"

	res, why := generateT1b(t, src, "layout", nil, resolveAll)
	if why != "generic: generic signature" {
		t.Errorf("with no substitution, layout is refused %q, want T1a's %q", why, "generic: generic signature")
	}
	for _, b := range res.Bound {
		if len(b.Substitution) != 0 {
			t.Errorf("an empty Substitutions bound %s at %v", b.GoName, b.Substitution)
		}
	}

	res, why = generateT1b(t, src, "layout",
		[]Substitution{{Name: "layout", Types: []string{"Swift.Int", "mp.Wide"}}}, resolveAll)
	if why != "" {
		t.Fatalf("with a substitution, layout is refused %q", why)
	}
	var bound *Binding
	for i := range res.Bound {
		if res.Bound[i].SwiftName == "layout" {
			bound = &res.Bound[i]
		}
	}
	if bound == nil {
		t.Fatal("layout is neither bound nor refused")
	}
	if bound.GoName != "LayoutOfIntWide" {
		t.Errorf("Go name %q, want LayoutOfIntWide: the substituted types are what tells two methods apart", bound.GoName)
	}
	if bound.Symbol != "$s2mp6layoutySix_q_tr0_lF" {
		t.Errorf("symbol %q, want $s2mp6layoutySix_q_tr0_lF", bound.Symbol)
	}
	// Trailing, in the registers that follow the formal arguments, and one
	// per type parameter.
	if len(bound.Plan.Args) != 2 || len(bound.Plan.Hidden) != 2 {
		t.Fatalf("plan places %d arguments and %d hidden words, want 2 and 2", len(bound.Plan.Args), len(bound.Plan.Hidden))
	}
	for i, want := range []int{0, 1} {
		if bound.Plan.Args[i].Reg != want {
			t.Errorf("argument %d in x%d, want x%d", i, bound.Plan.Args[i].Reg, want)
		}
	}
	for i, want := range []int{2, 3} {
		if bound.Plan.Hidden[i].Reg != want {
			t.Errorf("hidden word %d in x%d, want x%d: the metadata trails every formal argument", i, bound.Plan.Hidden[i].Reg, want)
		}
	}
	if len(res.Metadata) != 2 {
		t.Fatalf("%d metadata accessors, want 2", len(res.Metadata))
	}
	for i, want := range []string{"$sSiMa", "$s2mp4WideVMa"} {
		if res.Metadata[i].Symbol != want {
			t.Errorf("metadata accessor %d = %q, want %q", i, res.Metadata[i].Symbol, want)
		}
	}
}

// TestT1bTwoSubstitutionsShareOneDeclaration pins the accounting: two
// substitutions of one declaration are two methods and one accepted
// declaration, because the ledger counts declarations.
func TestT1bTwoSubstitutionsShareOneDeclaration(t *testing.T) {
	src := mpResilient + "public func layout<A, B>(_ a: A, _ b: B) -> Swift.Int\n"
	res, why := generateT1b(t, src, "layout", []Substitution{
		{Name: "layout", Types: []string{"Swift.Int", "mp.Wide"}},
		{Name: "layout", Types: []string{"mp.Wide", "Swift.Int"}},
	}, resolveAll)
	if why != "" {
		t.Fatalf("layout is refused %q", why)
	}
	var names []string
	for _, b := range res.Bound {
		if b.SwiftName == "layout" {
			names = append(names, b.GoName)
		}
	}
	if strings.Join(names, ",") != "LayoutOfIntWide,LayoutOfWideInt" {
		t.Errorf("bound %v, want LayoutOfIntWide and LayoutOfWideInt", names)
	}
	n := 0
	for _, a := range res.Accepted {
		if strings.Contains(a.Identity, "layout") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("layout is credited %d times, want 1: two substitutions are call sites of one declaration", n)
	}
	// The two share one accessor per type, in first-use order.
	if len(res.Metadata) != 2 {
		t.Errorf("%d metadata accessors for two substitutions over two types, want 2", len(res.Metadata))
	}
}

// TestT1bUnmatchedSubstitutionIsAnError requires a substitution that names no
// declaration to stop generation. A substitution that quietly bound nothing
// would read, from the ledger, as an admission that was made.
func TestT1bUnmatchedSubstitutionIsAnError(t *testing.T) {
	parsed, err := swiftinterface.Parse(strings.NewReader("public func layout<A>(_ a: A) -> Swift.Int\n"), "mp")
	if err != nil {
		t.Fatal(err)
	}
	decls := parsed.Decls
	for i := range decls {
		decls[i].Module = "mp"
		swiftinterface.Classify(&decls[i], 0)
	}
	g := Generator{Module: "mp", Header: testHeader("mp"), MinimumMacOS: "26.0",
		Library: "libmp.dylib", Decls: decls, Probe: resolveAll,
		Substitutions: []Substitution{{Name: "notThere", Types: []string{"Swift.Int"}}}}
	if _, err := g.Generate(); err == nil {
		t.Fatal("Generate accepted a substitution naming no declaration")
	} else if !strings.Contains(err.Error(), `substitution names "notThere"`) {
		t.Errorf("error %q does not name the unmatched substitution", err)
	}
}

// TestT1bRefusals is the disclosed-limits table. Every shape T1b does not
// execute is refused by its own name, and each row here is that name produced
// by the machinery that produces it, not written down beside it.
func TestT1bRefusals(t *testing.T) {
	refuseAccessors := func(sym string) error {
		if strings.HasSuffix(sym, "Ma") {
			return errors.New("symbol not found")
		}
		return nil
	}
	refuseFunctions := func(sym string) error {
		if strings.HasSuffix(sym, "F") {
			return errors.New("symbol not found")
		}
		return nil
	}
	tests := []struct {
		name  string
		src   string
		decl  string
		types []string
		probe func(string) error
		want  string
	}{
		{
			// Changed by T1c, which acquires witness tables: a
			// conformance requirement is no longer refused with the
			// verdict's own words, it is refused by the conformance
			// machinery. The property this row used to carry — a
			// requirement keeps T1a's answer — is still gated, by
			// TestT1cRefusals/a_same-type_requirement_keeps_T1a's_answer.
			name: "a requirement keeps T1a's answer",
			src:  "public func layout<A, B>(_ a: A, _ b: B) -> Swift.Int where A : Swift.Equatable",
			decl: "layout", types: []string{"Swift.Int", "Swift.Int"},
			want: "requirement A : Swift.Equatable: protocol Swift.Equatable is declared by another module",
		},
		{
			name: "a parameter pack is not an enumerated list",
			src:  "public func layout<each A>(_ a: repeat each A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Int"},
			want: "generic parameter list was not read",
		},
		{
			name: "a dependent member names an associated type",
			src:  "public func layout<A>(_ a: A.Element) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Int"},
			want: "dependent member A.Element; no associated type is resolved",
		},
		{
			name: "a concrete formal parameter beside a substituted one",
			src:  "public func layout<A>(_ a: Swift.Int, _ b: A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Int"},
			want: `parameter 0 has type "Swift.Int", which is not one of the declaration's type parameters`,
		},
		{
			name: "a type parameter no parameter uses",
			src:  "public func layout<A, B>(_ a: A, _ b: A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Int", "Swift.Int"},
			want: "type parameter B is no parameter's type",
		},
		{
			name: "a Void result",
			src:  "public func layout<A>(_ a: A)",
			decl: "layout", types: []string{"Swift.Int"},
			want: "returns Void or a tuple",
		},
		{
			name: "a generic result",
			src:  "public func layout<A>(_ a: A) -> A",
			decl: "layout", types: []string{"Swift.Int"},
			want: "generic result requires a managed-value substitution",
		},
		{
			name: "a result returned indirectly",
			src:  mpResilient + "public func layout<A>(_ a: A) -> mp.Wide",
			decl: "layout", types: []string{"Swift.Int"},
			want: "result type mp.Wide is returned indirectly",
		},
		{
			name: "more values than the argument registers hold",
			src:  "public func layout<A, B, C, D, E>(_ a: A, _ b: B, _ c: C, _ d: D, _ e: E) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Int", "Swift.Int", "Swift.Int", "Swift.Int", "Swift.Int"},
			// Changed by T1c: the budget is arguments, metadata and
			// witness tables together, so the sentence counts three
			// things rather than two.
			want: "5 arguments, 5 metadata words and 0 witness tables need more than the 8 integer argument registers",
		},
		{
			name: "a substitution of the wrong arity",
			src:  "public func layout<A, B>(_ a: A, _ b: B) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Int"},
			want: "substitution names 1 types for 2 type parameters",
		},
		{
			name: "an unqualified substituted type",
			src:  "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"Int"},
			want: "a substituted type is written module-qualified",
		},
		{
			name: "a nested substituted type",
			src:  "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.String.Index"},
			want: "type \"Swift.String.Index\" has no measured Go lowering",
		},
		{
			name: "a substituted type of a third module",
			src:  "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"Foundation.Data"},
			want: "a type of another module has no nominal kind on any line of this interface",
		},
		{
			name: "a substituted type this module does not declare",
			src:  "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"mp.Absent"},
			want: "no top-level declaration of this module names it",
		},
		{
			name: "a substituted type with no Go lowering",
			src:  mpResilient + "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"mp.Ref"},
			want: "has no measured Go lowering",
		},
		{
			name: "a substituted Double",
			src:  "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Double"},
			want: "no measured indirect form",
		},
		{
			name: "a substituted Bool",
			src:  "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Bool"},
			want: "no measured indirect form",
		},
		{
			name: "a substituted String",
			src:  "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.String"},
			want: "no measured indirect form",
		},
		{
			name: "a resilient struct whose initializer is not bound",
			// An initializer with an unsupported type (e.g. Any), so the receiver machinery declines
			// the type and nothing can produce its storage.
			src: "public struct Twice {\n  public var a: Swift.Int\n  public init(a: Any)\n}\n" +
				"public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"mp.Twice"},
			want: "which is not bound",
		},
		{
			// A whole word, but no sample renders a uint64: admitting it
			// crashed Generate instead of refusing the row.
			name: "a substituted UInt64",
			src:  "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.UInt64"},
			want: "no measured indirect form",
		},
		{
			name: "the metadata accessor does not resolve",
			src:  "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Int"},
			probe: refuseAccessors,
			want:  "metadata accessor $sSiMa does not resolve",
		},
		{
			name: "the generic entry point does not resolve",
			src:  "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Int"},
			probe: refuseFunctions,
			want:  "symbol $s2mp6layoutySixlF does not resolve",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			probe := tt.probe
			if probe == nil {
				probe = resolveAll
			}
			res, why := generateT1b(t, tt.src+"\n", tt.decl,
				[]Substitution{{Name: tt.decl, Types: tt.types}}, probe)
			if why == "" {
				t.Fatalf("%s was bound; T1b must admit only the shape it executes", tt.decl)
			}
			if !strings.Contains(why, tt.want) {
				t.Errorf("refusal %q does not contain %q", why, tt.want)
			}
			for _, b := range res.Bound {
				if b.SwiftName == tt.decl {
					t.Errorf("%s is refused and also bound as %s", tt.decl, b.GoName)
				}
			}
		})
	}
}

// TestT1bOperatorNameIsRefused is separate because it is the one refusal whose
// declaration cannot be spelled in the table above: an operator's name is what
// a substitution is matched by, and it is not a Go identifier.
func TestT1bOperatorNameIsRefused(t *testing.T) {
	src := "public func +<A>(_ a: A, _ b: A) -> Swift.Bool\n"
	_, why := generateT1b(t, src, "+", []Substitution{{Name: "+", Types: []string{"Swift.Int"}}}, resolveAll)
	if !strings.Contains(why, "not spellable as a Go identifier") {
		t.Errorf("refusal %q does not name the unspellable name", why)
	}
}
