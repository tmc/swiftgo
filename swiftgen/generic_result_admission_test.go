package swiftgen

import "testing"

func TestGenericResultAdmission(t *testing.T) {
	src := `public func first<T>(_ a: T, _ b: T) -> T
public func metatype<T>(_ t: T.Type) -> Swift.Int
`
	res, why := generateT1b(t, src, "first", []Substitution{{Name: "first", Types: []string{"Swift.Int"}, Values: true}}, resolveAll)
	if why != "" {
		t.Fatalf("first refused: %s", why)
	}
	if len(res.Bound) != 1 {
		t.Fatalf("bound %d declarations, want 1", len(res.Bound))
	}
	b := res.Bound[0]
	if !b.GenericResult || b.Result != "*GenericValueOfInt" || !b.Plan.IndirectResult {
		t.Fatalf("generic result binding = %+v", b)
	}
	if len(b.Plan.Args) != 2 || b.Plan.Args[0].Reg != 0 || b.Plan.Args[1].Reg != 1 || len(b.Plan.Hidden) != 1 || b.Plan.Hidden[0].Reg != 2 {
		t.Fatalf("generic result plan = %+v", b.Plan)
	}

	_, why = generateT1b(t, src, "metatype", []Substitution{{Name: "metatype", Types: []string{"Swift.Int"}, Values: true}}, resolveAll)
	if why != "managed generic values cannot supply a metatype parameter" {
		t.Fatalf("metatype Values refusal = %q", why)
	}
}
