package swiftgen

import (
	"errors"
	"strings"
	"testing"
)

// mpConditional declares the smallest module that has a conditional
// conformance: a protocol with one static requirement, a type that conforms to
// it, a type that does not, a generic type that conforms only when its argument
// does, and one generic function constrained by it.
//
// Every conformance is written as an extension. An inheritance clause names its
// protocols on the type's own line, which the parser records as a bare bool, so
// a conformance written there cannot be read back and the generator refuses
// rather than guesses.
const mpConditional = `public protocol P {
  static func p() -> Swift.Int
}
public struct Yes {
  public init()
}
extension mp.Yes : mp.P {
  public static func p() -> Swift.Int
}
public struct No {
  public init()
}
public struct Box<T> {
  public init()
}
extension mp.Box : mp.P where T : mp.P {
  public static func p() -> Swift.Int
}
public struct Pair<A, B> {
  public init()
}
public struct Trio<A, B, C> {
  public init()
}
`

// TestT1cInstantiatesAndAcquires is the positive control for both halves of
// T1c: the metadata of a bound generic nominal, which no symbol holds, and the
// witness table of a conditional conformance, which no symbol holds either.
//
// The register layout is asserted rather than described. A metatype argument's
// runtime value is the substituted type's metadata, so it takes the first
// argument register; the metadata follows; the witness table follows that. Get
// the last two the wrong way round and the callee reads a witness table as
// metadata, which is the specification's section 3.2.
func TestT1cInstantiatesAndAcquires(t *testing.T) {
	src := mpConditional + "public func unit<T>(_ t: T.Type) -> Swift.Int where T : mp.P\n"
	res, why := generateT1b(t, src, "unit",
		[]Substitution{{Name: "unit", Types: []string{"mp.Box<mp.Yes>"}}}, resolveAll)
	if why != "" {
		t.Fatalf("unit is refused %q", why)
	}
	var bound *Binding
	for i := range res.Bound {
		if res.Bound[i].SwiftName == "unit" {
			bound = &res.Bound[i]
		}
	}
	if bound == nil {
		t.Fatal("unit is neither bound nor refused")
	}
	if bound.GoName != "UnitOfBoxOfYes" {
		t.Errorf("Go name %q, want UnitOfBoxOfYes: a bound generic's arguments are part of what tells two methods apart", bound.GoName)
	}
	if bound.Symbol != "$s2mp4unitySixmAA1PRzlF" {
		t.Errorf("symbol %q, want $s2mp4unitySixmAA1PRzlF", bound.Symbol)
	}
	if len(bound.Params) != 0 {
		t.Errorf("the binding takes %d Go parameters, want none: a metatype argument carries no value", len(bound.Params))
	}
	if len(bound.Plan.Args) != 0 {
		t.Errorf("the plan places %d explicit arguments, want none", len(bound.Plan.Args))
	}

	// The dependency order. md(Box<Yes>) is the answer Box's accessor gives
	// when it is handed md(Yes), so md(Yes) is acquired first and the
	// second acquisition names the first.
	if len(bound.Metadata) != 2 {
		t.Fatalf("%d metadata acquisitions, want 2", len(bound.Metadata))
	}
	for i, want := range []string{"mp.Yes", "mp.Box<mp.Yes>"} {
		if bound.Metadata[i].Type != want {
			t.Errorf("metadata %d is for %q, want %q", i, bound.Metadata[i].Type, want)
		}
	}
	for i, want := range []string{"$s2mp3YesVMa", "$s2mp3BoxVMa"} {
		if bound.Metadata[i].Symbol != want {
			t.Errorf("metadata accessor %d = %q, want %q: a bound generic's accessor is spelled on the unbound nominal", i, bound.Metadata[i].Symbol, want)
		}
	}
	if len(bound.Metadata[0].Args) != 0 {
		t.Errorf("md(mp.Yes) takes %d generic arguments, want none", len(bound.Metadata[0].Args))
	}
	if got := bound.Metadata[1].Args; len(got) != 1 || got[0] != 0 {
		t.Errorf("md(mp.Box<mp.Yes>) takes generic arguments %v, want [0]: it is handed the acquisition before it", got)
	}
	if got := bound.Metadata[1].Plan.Hidden; len(got) != 1 || got[0].Reg != 1 {
		t.Errorf("the accessor's generic argument is placed %v, want one word in x1: x0 carries the metadata request, which the carrier zeroes", got)
	}

	// The conformance. Its descriptor is a symbol; its table is not.
	if len(bound.Witnesses) != 1 {
		t.Fatalf("%d witness acquisitions, want 1", len(bound.Witnesses))
	}
	w := bound.Witnesses[0]
	if w.Descriptor != "$s2mp1PMp" {
		t.Errorf("protocol descriptor %q, want $s2mp1PMp", w.Descriptor)
	}
	if w.Type != "mp.Box<mp.Yes>" || w.Protocol != "mp.P" {
		t.Errorf("witness is %s : %s, want mp.Box<mp.Yes> : mp.P", w.Type, w.Protocol)
	}
	if !w.Conditional {
		t.Error("the conformance is stated under a where clause and is not recorded as conditional")
	}
	if w.Metadata != 1 {
		t.Errorf("the conformance is queried for metadata %d, want 1: it is the box that conforms, not the element", w.Metadata)
	}

	// The trailing words, in the one order the callee reads them in.
	wantHidden := []HiddenWord{
		{Kind: HiddenMetatype, Index: 1},
		{Kind: HiddenMetadata, Index: 1},
		{Kind: HiddenWitness, Index: 0},
	}
	if len(bound.Hidden) != len(wantHidden) {
		t.Fatalf("%d trailing words, want %d", len(bound.Hidden), len(wantHidden))
	}
	for i, want := range wantHidden {
		if bound.Hidden[i] != want {
			t.Errorf("trailing word %d is %+v, want %+v", i, bound.Hidden[i], want)
		}
		if bound.Plan.Hidden[i].Reg != i {
			t.Errorf("trailing word %d is in x%d, want x%d", i, bound.Plan.Hidden[i].Reg, i)
		}
	}
}

// TestT1cAnUnconditionalConformanceIsNotConditional is the control on the
// Conditional flag: the same machinery reads an extension with no where clause
// and must not call the conformance conditional, or the record doc's claim
// that both kinds are acquired the same way would be untestable.
func TestT1cAnUnconditionalConformanceIsNotConditional(t *testing.T) {
	src := mpConditional + "public func unit<T>(_ t: T.Type) -> Swift.Int where T : mp.P\n"
	res, why := generateT1b(t, src, "unit",
		[]Substitution{{Name: "unit", Types: []string{"mp.Yes"}}}, resolveAll)
	if why != "" {
		t.Fatalf("unit is refused %q", why)
	}
	for _, b := range res.Bound {
		if b.SwiftName != "unit" {
			continue
		}
		if len(b.Witnesses) != 1 {
			t.Fatalf("%d witness acquisitions, want 1", len(b.Witnesses))
		}
		if b.Witnesses[0].Conditional {
			t.Error("mp.Yes : mp.P is stated with no where clause and is recorded as conditional")
		}
		return
	}
	t.Fatal("unit is neither bound nor refused")
}

// TestT1cRefusals is T1c's disclosed-limits table, in the shape T1b's is: every
// widening this slice does not make is refused by its own name, and each row
// here is that name produced by the machinery that produces it.
//
// Six of the rows exist because they were named as ungated in the T1b record's
// follow-up: the availability refusal, the duplicate-name refusal, the
// shapeOf-failure result refusal, the unmanglable signature, the unmanglable
// metadata accessor, and the substituted type of another module.
func TestT1cRefusals(t *testing.T) {
	refuseDescriptors := func(sym string) error {
		if strings.HasSuffix(sym, "Mp") {
			return errors.New("symbol not found")
		}
		return nil
	}
	refuseAccessors := func(sym string) error {
		if strings.HasSuffix(sym, "Ma") {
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
			name: "a same-type requirement keeps T1a's answer",
			src:  "public func layout<A, B>(_ a: A, _ b: B) -> Swift.Int where A == B",
			decl: "layout", types: []string{"Swift.Int", "Swift.Int"},
			want: "generic-runtime: same-type requirement A == B",
		},
		{
			name: "a conformance requirement on a protocol of another module",
			src:  "public func layout<A>(_ a: A) -> Swift.Int where A : Swift.Equatable",
			decl: "layout", types: []string{"Swift.Int"},
			want: "protocol Swift.Equatable is declared by another module; whether a substitution conforms to it cannot be decided from this interface",
		},
		{
			// Nit #61: T1a names an inverse constraint and a marker
			// protocol as conformance requirements, which tells the
			// caller to find a witness table that does not exist.
			// T1c is where that stops being cosmetic, because it is
			// the slice that goes looking for the table.
			name: "an inverse constraint",
			src:  "public func layout<A>(_ a: A) -> Swift.Int where A : ~Copyable",
			decl: "layout", types: []string{"Swift.Int"},
			want: "is an inverse constraint; it withdraws a default conformance rather than stating one, so there is no witness table to acquire",
		},
		{
			name: "a marker protocol",
			src:  "public func layout<A>(_ a: A) -> Swift.Int where A : Swift.Sendable",
			decl: "layout", types: []string{"Swift.Int"},
			want: "requirement Swift.Sendable names a marker protocol; the compiler checks it and emits no descriptor and no witness table, so there is nothing to acquire",
		},
		{
			name: "the substituted type does not satisfy the conformance",
			src:  mpConditional + "public func unit<T>(_ t: T.Type) -> Swift.Int where T : mp.P",
			decl: "unit", types: []string{"mp.Box<mp.No>"},
			want: `substituted type "mp.Box<mp.No>" does not conform to mp.P, which the declaration requires of T; no witness table exists for this substitution`,
		},
		{
			name: "the substituted type conforms to nothing at all",
			src:  mpConditional + "public func unit<T>(_ t: T.Type) -> Swift.Int where T : mp.P",
			decl: "unit", types: []string{"mp.No"},
			want: `substituted type "mp.No" does not conform to mp.P`,
		},
		{
			name: "a dependent member the substitution does not bind",
			src:  mpConditional + "public func held<H>(_ h: H.Type) -> Swift.Int where H : mp.P, H.Element : mp.P",
			decl: "held", types: []string{"mp.Yes"},
			want: "requirement H.Element : mp.P constrains a dependent member the substitution does not bind; the interface does not say which type H.Element is, so the caller names it",
		},
		{
			name: "a member of a member",
			src:  mpConditional + "public func held<H>(_ h: H.Type) -> Swift.Int where H : mp.P, H.Element.Index : mp.P",
			decl: "held", types: []string{"mp.Yes"},
			want: "requirement H.Element.Index : mp.P constrains a member of a member; a path of more than one component is unmeasured",
		},
		{
			name: "a nominal of three type parameters",
			src:  mpConditional + "public func size<T>(_ t: T.Type) -> Swift.Int",
			decl: "size", types: []string{"mp.Trio<mp.Yes, mp.No, mp.Yes>"},
			want: "3 generic arguments; at three the accessor takes a pointer to an array rather than a register each, which is unmeasured",
		},
		{
			name: "a metatype of a concrete type",
			src:  "public func size<A>(_ a: A.Type, _ t: Swift.Int.Type) -> Swift.Int",
			decl: "size", types: []string{"Swift.Int"},
			want: `parameter 1 has type "Swift.Int.Type", which is not one of the declaration's type parameters`,
		},
		{
			name: "a value parameter beside a metatype parameter",
			src:  "public func size<A, B>(_ a: A, _ b: B.Type) -> Swift.Int",
			decl: "size", types: []string{"Swift.Int", "Swift.Int"},
			want: "some parameters carry a value and some carry a metatype; a call carrying both is unmeasured",
		},
		{
			name: "a value of a bound generic nominal",
			src:  mpConditional + "public func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"mp.Box<mp.Yes>"},
			want: "has no measured Go lowering",
		},
		{
			name: "unbalanced angle brackets in the substituted type",
			src:  mpConditional + "public func size<T>(_ t: T.Type) -> Swift.Int",
			decl: "size", types: []string{"mp.Box<mp.Yes"},
			want: `unbalanced angle brackets in "mp.Box<mp.Yes"`,
		},
		{
			name: "the declaration is out of reach at the target",
			src:  "@available(macOS 99.0, *)\npublic func layout<A>(_ a: A) -> Swift.Int",
			decl: "layout", types: []string{"Swift.Int"},
			want: "unavailable: introduced in macOS 99.0",
		},
		{
			name: "a result shape the generator cannot lower",
			src:  "public func layout<A>(_ a: A) -> Foundation.Data",
			decl: "layout", types: []string{"Swift.Int"},
			want: `result type "Foundation.Data":`,
		},
		{
			name: "the protocol descriptor does not resolve",
			src:  mpConditional + "public func unit<T>(_ t: T.Type) -> Swift.Int where T : mp.P",
			decl: "unit", types: []string{"mp.Yes"},
			probe: refuseDescriptors,
			want:  "protocol descriptor $s2mp1PMp does not resolve",
		},
		{
			name: "the accessor of an instantiation's generic argument does not resolve",
			src:  mpConditional + "public func size<T>(_ t: T.Type) -> Swift.Int",
			decl: "size", types: []string{"mp.Box<mp.Yes>"},
			probe: refuseAccessors,
			want:  "metadata accessor $s2mp3YesVMa does not resolve",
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
				t.Fatalf("%s was bound; T1c must admit only the shape it executes", tt.decl)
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

// TestT1cADependentMemberBoundToANonConformerIsRefused is separate because it
// needs a substitution with a Members entry, which the table above has no
// column for. It is the absence side of the dependent-member requirement: the
// caller names the member, and naming one that does not conform is refused at
// generation rather than discovered as a nil table at run time.
func TestT1cADependentMemberBoundToANonConformerIsRefused(t *testing.T) {
	src := mpConditional + "public func held<H>(_ h: H.Type) -> Swift.Int where H : mp.P, H.Element : mp.P\n"
	_, why := generateT1b(t, src, "held", []Substitution{{
		Name: "held", Types: []string{"mp.Yes"},
		Members: map[string]string{"H.Element": "mp.No"},
	}}, resolveAll)
	const want = `substituted type "mp.No" does not conform to mp.P, which the declaration requires of H.Element`
	if !strings.Contains(why, want) {
		t.Errorf("refusal %q does not contain %q", why, want)
	}
}

// TestT1cADependentMemberIsAcquiredForTheMemberNotTheParent pins which
// metadata the second witness table is queried for. Both mp.Yes and its
// member conform, so a query for the wrong one still answers, and the only
// thing that says which was asked is the recorded index.
func TestT1cADependentMemberIsAcquiredForTheMemberNotTheParent(t *testing.T) {
	src := mpConditional + "public func held<H>(_ h: H.Type) -> Swift.Int where H : mp.P, H.Element : mp.P\n"
	res, why := generateT1b(t, src, "held", []Substitution{{
		Name: "held", Types: []string{"mp.Box<mp.Yes>"},
		Members: map[string]string{"H.Element": "mp.Yes"},
	}}, resolveAll)
	if why != "" {
		t.Fatalf("held is refused %q", why)
	}
	for _, b := range res.Bound {
		if b.SwiftName != "held" {
			continue
		}
		if len(b.Witnesses) != 2 {
			t.Fatalf("%d witness acquisitions, want 2", len(b.Witnesses))
		}
		if b.Witnesses[0].Type != "mp.Box<mp.Yes>" {
			t.Errorf("the first witness is for %q, want mp.Box<mp.Yes>", b.Witnesses[0].Type)
		}
		if b.Witnesses[1].Type != "mp.Yes" {
			t.Errorf("the second witness is for %q, want mp.Yes: H.Element's conformance is the element's, not the box's", b.Witnesses[1].Type)
		}
		if b.Witnesses[0].Metadata == b.Witnesses[1].Metadata {
			t.Errorf("both witnesses are queried for metadata %d; the two requirements constrain different types", b.Witnesses[0].Metadata)
		}
		// Two metadata, two witnesses, one metatype: five words is more
		// than the four this call places, so the order is what the
		// register assignment has to get right.
		want := []HiddenWord{
			{Kind: HiddenMetatype, Index: 1},
			{Kind: HiddenMetadata, Index: 1},
			{Kind: HiddenWitness, Index: 0},
			{Kind: HiddenWitness, Index: 1},
		}
		if len(b.Hidden) != len(want) {
			t.Fatalf("%d trailing words, want %d", len(b.Hidden), len(want))
		}
		for i, w := range want {
			if b.Hidden[i] != w {
				t.Errorf("trailing word %d is %+v, want %+v", i, b.Hidden[i], w)
			}
		}
		return
	}
	t.Fatal("held is neither bound nor refused")
}

// TestT1cDuplicateSubstitutionIsRefused is separate because it is the one
// refusal that needs two substitutions rather than one: the same types listed
// twice produce one method name for two methods, which would silently drop
// one of them.
func TestT1cDuplicateSubstitutionIsRefused(t *testing.T) {
	src := mpConditional + "public func size<T>(_ t: T.Type) -> Swift.Int\n"
	subs := []Substitution{
		{Name: "size", Types: []string{"mp.Box<mp.Yes>"}},
		{Name: "size", Types: []string{"mp.Box<mp.Yes>"}},
	}
	_, why := generateT1b(t, src, "size", subs, resolveAll)
	const want = "two substitutions of size are both named SizeOfBoxOfYes"
	if !strings.Contains(why, want) {
		t.Errorf("refusal %q does not contain %q", why, want)
	}
}

// TestT1cGenericEntryPointDoesNotResolve is separate because the probe it
// needs refuses a whole class of symbol: the entry point of a constrained
// generic function carries its requirement in the symbol, so this is the row
// that says the requirement text is part of what is probed rather than
// decoration.
func TestT1cGenericEntryPointDoesNotResolve(t *testing.T) {
	src := mpConditional + "public func unit<T>(_ t: T.Type) -> Swift.Int where T : mp.P\n"
	_, why := generateT1b(t, src, "unit",
		[]Substitution{{Name: "unit", Types: []string{"mp.Yes"}}}, func(sym string) error {
			if strings.HasSuffix(sym, "F") {
				return errors.New("symbol not found")
			}
			return nil
		})
	const want = "symbol $s2mp4unitySixmAA1PRzlF does not resolve"
	if !strings.Contains(why, want) {
		t.Errorf("refusal %q does not contain %q", why, want)
	}
}
