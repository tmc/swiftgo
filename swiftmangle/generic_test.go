package swiftmangle

import (
	"strings"
	"testing"
)

// TestMangleGenericRefusals pins what a generic signature may not be.
//
// The manglings themselves are gated against the compiler's export table in
// TestMangleFuncAgainstCompiler; this is the other half, the shapes that must
// be an error rather than a plausible symbol. Each row is a signature whose
// mangling this package has not measured, and a symbol assembled for one of
// them would name a declaration that does not exist.
func TestMangleGenericRefusals(t *testing.T) {
	tests := []struct {
		name string
		fn   Func
		want string
	}{
		{
			// A generic member's mangled signature also carries the
			// enclosing type's parameters and their depth, which
			// this type cannot spell.
			name: "a generic member of a nominal type",
			fn: Func{Module: "mp", Name: "f", Nominal: "Box", NominalKind: Struct,
				Params: []string{"T"}, Result: "Swift.Int", GenericParams: []string{"T"}},
			want: "not encodable here",
		},
		{
			name: "a type parameter that is not an identifier",
			fn: Func{Module: "mp", Name: "f",
				Params: []string{"T"}, Result: "Swift.Int", GenericParams: []string{"each T"}},
			want: `type parameter "each T" is not a plain identifier`,
		},
		{
			name: "one type parameter declared twice",
			fn: Func{Module: "mp", Name: "f",
				Params: []string{"A", "A"}, Result: "Swift.Int", GenericParams: []string{"A", "A"}},
			want: `type parameter "A" declared twice`,
		},
		{
			// A parameter spelled with a name the signature does not
			// declare is not a type parameter, and it is not a type
			// either: it has no module, so it names nothing.
			name: "a parameter naming an undeclared type parameter",
			fn: Func{Module: "mp", Name: "f",
				Params: []string{"U"}, Result: "Swift.Int", GenericParams: []string{"T"}},
			want: `unqualified type "U"`,
		},
		{
			// A type parameter inside a bound generic, a tuple or a
			// function type is a nesting no golden pins, so only the
			// whole spelling is read as a parameter reference.
			name: "a type parameter inside a bound generic",
			fn: Func{Module: "mp", Name: "f",
				Params: []string{"[T]"}, Result: "Swift.Int", GenericParams: []string{"T"}},
			want: `unqualified type "T"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MangleFunc(tt.fn)
			if err == nil {
				t.Fatalf("MangleFunc returned %q for a signature it has not measured", got)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}

// TestGenericSignatureSuffix pins the two spellings of the signature that
// follows the argument tuple, and the type-parameter references inside it,
// away from the compiler gate so that the encoding is stated as a rule as well
// as reproduced as a string.
//
// One parameter at depth zero writes l with no r; more write r followed by
// Swift's INDEX of the count less one. INDEX writes zero as a bare underscore
// and every other value as the decimal of one less.
func TestGenericSignatureSuffix(t *testing.T) {
	for _, tt := range []struct {
		n    int
		want string
	}{
		{1, "l"},
		{2, "r0_l"},
		{3, "r1_l"},
		{4, "r2_l"},
	} {
		if got := genericSignature(tt.n); got != tt.want {
			t.Errorf("genericSignature(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
	for _, tt := range []struct {
		i    int
		want string
	}{
		{0, "x"},
		{1, "q_"},
		{2, "q0_"},
		{3, "q1_"},
	} {
		if got := genericParamRef(tt.i); got != tt.want {
			t.Errorf("genericParamRef(%d) = %q, want %q", tt.i, got, tt.want)
		}
	}
}

// TestGenericParamTakesNoEntityIndex pins the fact the compiler gate observes
// but does not state: a type parameter is not an entity, so the same one
// written twice is written out twice rather than back-referenced, and it does
// not shift the index a later nominal type takes.
func TestGenericParamTakesNoEntityIndex(t *testing.T) {
	got, err := MangleFunc(Func{Module: "mp", Name: "identity",
		Params: []string{"T"}, Result: "T", GenericParams: []string{"T"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "$s2mp8identityyxxlF"; got != want {
		t.Errorf("MangleFunc = %q, want %q", got, want)
	}
}
