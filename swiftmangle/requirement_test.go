package swiftmangle

import (
	"strings"
	"testing"
)

// TestMangleFuncRequirements pins the two things a constrained generic symbol
// carries that an unconstrained one does not: a metatype parameter, and the
// requirement text of the generic signature.
//
// Every want below was read off a compiled dylib with nm, not derived from the
// grammar. The first three are the fixture's own declarations and are probed
// again end to end by swiftgen, which refuses a binding whose symbol does not
// resolve; the last three come from a scratch module built to reach the
// parameter indices the fixture has no declaration for.
func TestMangleFuncRequirements(t *testing.T) {
	tests := []struct {
		name string
		f    Func
		want string
	}{
		{
			name: "a metatype parameter and no requirement",
			f: Func{Module: "swiftfixture", Name: "t1cxLayoutSize", Params: []string{"T.Type"},
				Labels: []string{""}, Result: "Swift.Int", GenericParams: []string{"T"}},
			want: "$s12swiftfixture14t1cxLayoutSizeySixmlF",
		},
		{
			name: "one conformance requirement on the only type parameter",
			f: Func{Module: "swiftfixture", Name: "t1cxUnit", Params: []string{"T.Type"},
				Labels: []string{""}, Result: "Swift.Int", GenericParams: []string{"T"},
				Requirements: []Requirement{{Subject: "T", Protocol: "swiftfixture.T1cxUnit"}}},
			want: "$s12swiftfixture8t1cxUnitySixmAA04T1cxC0RzlF",
		},
		{
			name: "a requirement on an associated type",
			f: Func{Module: "swiftfixture", Name: "t1cxHeldUnit", Params: []string{"H.Type"},
				Labels: []string{""}, Result: "Swift.Int", GenericParams: []string{"H"},
				Requirements: []Requirement{
					{Subject: "H", Protocol: "swiftfixture.T1cxHolder"},
					{Subject: "H.Element", Protocol: "swiftfixture.T1cxUnit"},
				}},
			want: "$s12swiftfixture12t1cxHeldUnitySixmAA10T1cxHolderRzAA0eD07ElementRpzlF",
		},
		{
			name: "one requirement on each of two type parameters",
			f: Func{Module: "q", Name: "two", Params: []string{"A.Type", "B.Type"},
				Labels: []string{"", ""}, Result: "Swift.Int", GenericParams: []string{"A", "B"},
				Requirements: []Requirement{{Subject: "A", Protocol: "q.Pa"}, {Subject: "B", Protocol: "q.Pb"}}},
			want: "$s1q3twoySixm_q_mtAA2PaRzAA2PbR_r0_lF",
		},
		{
			name: "a requirement on the third type parameter",
			f: Func{Module: "q", Name: "three", Params: []string{"A.Type", "B.Type", "C.Type"},
				Labels: []string{"", "", ""}, Result: "Swift.Int", GenericParams: []string{"A", "B", "C"},
				Requirements: []Requirement{{Subject: "C", Protocol: "q.Pa"}}},
			want: "$s1q5threeySixm_q_mq0_mtAA2PaR0_r1_lF",
		},
		{
			name: "two requirements on one type parameter",
			f: Func{Module: "q", Name: "both", Params: []string{"A.Type"},
				Labels: []string{""}, Result: "Swift.Int", GenericParams: []string{"A"},
				Requirements: []Requirement{{Subject: "A", Protocol: "q.Pa"}, {Subject: "A", Protocol: "q.Pb"}}},
			want: "$s1q4bothySixmAA2PaRzAA2PbRzlF",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MangleFunc(tt.f)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("MangleFunc =\n %s\nwant\n %s", got, tt.want)
			}
		})
	}
}

// TestMangleFuncRequirementRefusals is the mangler's own disclosed limits. A
// shape it cannot spell is an error, not a plausible symbol naming another
// declaration.
func TestMangleFuncRequirementRefusals(t *testing.T) {
	tests := []struct {
		name string
		f    Func
		want string
	}{
		{
			name: "a metatype of a concrete type",
			f: Func{Module: "q", Name: "f", Params: []string{"Swift.Int.Type"},
				Labels: []string{""}, Result: "Swift.Int", GenericParams: []string{"A"}},
			want: `metatype "Swift.Int.Type": only a type parameter's metatype is measured`,
		},
		{
			name: "a requirement on something that is not a type parameter",
			f: Func{Module: "q", Name: "f", Params: []string{"A.Type"},
				Labels: []string{""}, Result: "Swift.Int", GenericParams: []string{"A"},
				Requirements: []Requirement{{Subject: "B", Protocol: "q.Pa"}}},
			want: `subject "B" is not one of the signature's type parameters`,
		},
		{
			name: "a requirement on a member of a member",
			f: Func{Module: "q", Name: "f", Params: []string{"A.Type"},
				Labels: []string{""}, Result: "Swift.Int", GenericParams: []string{"A"},
				Requirements: []Requirement{{Subject: "A.Element.Index", Protocol: "q.Pa"}}},
			want: "a path of more than one component is unmeasured",
		},
		{
			name: "a standard protocol with no measured abbreviation",
			f: Func{Module: "q", Name: "f", Params: []string{"A.Type"},
				Labels: []string{""}, Result: "Swift.Int", GenericParams: []string{"A"},
				Requirements: []Requirement{{Subject: "A", Protocol: "Swift.Comparable"}}},
			want: `standard protocol "Swift.Comparable" has no measured abbreviation`,
		},
		{
			name: "a protocol that is not module-qualified",
			f: Func{Module: "q", Name: "f", Params: []string{"A.Type"},
				Labels: []string{""}, Result: "Swift.Int", GenericParams: []string{"A"},
				Requirements: []Requirement{{Subject: "A", Protocol: "Pa"}}},
			want: `protocol "Pa" is not module-qualified`,
		},
		{
			name: "requirements with no type parameters",
			f: Func{Module: "q", Name: "f", Params: []string{"Swift.Int"},
				Labels: []string{""}, Result: "Swift.Int",
				Requirements: []Requirement{{Subject: "A", Protocol: "q.Pa"}}},
			want: "1 requirements with no type parameters",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MangleFunc(tt.f)
			if err == nil {
				t.Fatalf("MangleFunc returned %s; the shape is unmeasured and must be an error", got)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}

// TestMangleFuncSwiftEquatableRequirement is the one standard protocol with a
// measured abbreviation that a requirement can name: SQ, not s9Equatable.
func TestMangleFuncSwiftEquatableRequirement(t *testing.T) {
	got, err := MangleFunc(Func{Module: "q", Name: "f", Params: []string{"A.Type"},
		Labels: []string{""}, Result: "Swift.Int", GenericParams: []string{"A"},
		Requirements: []Requirement{{Subject: "A", Protocol: "Swift.Equatable"}}})
	if err != nil {
		t.Fatal(err)
	}
	const want = "$s1q1fySixmSQRzlF"
	if got != want {
		t.Errorf("MangleFunc = %s, want %s", got, want)
	}
}
