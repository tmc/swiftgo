package swiftmangle

import "testing"

func TestMangleEquality(t *testing.T) {
	for _, labels := range [][]string{{"lhs", "rhs"}, {"", ""}, nil} {
		got, err := MangleFunc(Func{Module: "Foundation", Nominal: "URL", NominalKind: Struct, Name: "==", Params: []string{"Foundation.URL", "Foundation.URL"}, Labels: labels, Result: "Swift.Bool", Static: true})
		if err != nil || got != "$s10Foundation3URLV2eeoiySbAC_ACtFZ" {
			t.Fatalf("labels %v: %q, %v", labels, got, err)
		}
	}
}
