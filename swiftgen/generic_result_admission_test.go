package swiftgen

import (
	"strings"
	"testing"
)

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

func TestConstrainedGenericResultAdmission(t *testing.T) {
	src := mpConditional + mpResilient + `
extension mp.Wide : mp.P {
  public static func p() -> Swift.Int
}
public func choose<T>(_ a: T, _ b: T) -> T where T : mp.P
`
	res, why := generateT1b(t, src, "choose", []Substitution{{
		Name: "choose", Types: []string{"mp.Wide"}, Values: true,
	}}, resolveAll)
	if why != "" {
		t.Fatalf("choose refused: %s", why)
	}
	if len(res.Bound) != 1 {
		t.Fatalf("bound %d declarations, want 1", len(res.Bound))
	}
	b := res.Bound[0]
	if !b.GenericResult || b.Result != "*GenericValueOfWide" || !b.Plan.IndirectResult {
		t.Fatalf("generic result binding = %+v", b)
	}
	if len(b.Witnesses) != 1 || b.Witnesses[0].Type != "mp.Wide" || b.Witnesses[0].Protocol != "mp.P" {
		t.Fatalf("witnesses = %+v", b.Witnesses)
	}
	if len(b.Plan.Args) != 2 || len(b.Plan.Hidden) != 2 || b.Plan.Hidden[0].Reg != 2 || b.Plan.Hidden[1].Reg != 3 {
		t.Fatalf("generic result plan = %+v", b.Plan)
	}
	if got, want := b.Hidden, []HiddenWord{{Kind: HiddenMetadata, Index: 0}, {Kind: HiddenWitness, Index: 0}}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("hidden words = %+v, want %+v", got, want)
	}
}

func TestConstrainedGenericResultMissingConformanceIsRefused(t *testing.T) {
	src := mpConditional + mpResilient + `
extension mp.Wide : mp.P {
  public static func p() -> Swift.Int
}
public func choose<T>(_ a: T, _ b: T) -> T where T : mp.P
`
	_, why := generateT1b(t, src, "choose", []Substitution{{
		Name: "choose", Types: []string{"mp.No"}, Values: true,
	}}, resolveAll)
	if want := `substituted type "mp.No" does not conform to mp.P`; !strings.Contains(why, want) {
		t.Fatalf("missing conformance refusal = %q, want %q", why, want)
	}
}
