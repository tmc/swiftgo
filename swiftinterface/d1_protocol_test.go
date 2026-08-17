package swiftinterface

import (
	"strings"
	"testing"
)

// d1Fragment is a .swiftinterface fragment in the shape swiftc prints: one
// protocol whose members are deliberately not in the order a witness table
// groups them, a refining protocol, a marker protocol, and a struct whose
// members are printed between them so that a parser recording positions off a
// flat declaration list would interleave the two bodies.
const d1Fragment = `// swift-interface-format-version: 1.0
// swift-module-flags: -module-name d1x -enable-library-evolution
import Swift
public protocol D1xOrdered {
  mutating func first(_ a: inout Swift.Int) -> Swift.Int
  associatedtype Element
  func second(_ e: Self.Element) -> Swift.Int
  static func third() -> Swift.Int
  var fourth: Swift.Int { get }
  subscript(i: Swift.Int) -> Swift.Int { get }
}
public struct D1xBetween {
  public func notARequirement() -> Swift.Int
}
public protocol D1xRefining : d1x.D1xOrdered {
  func fifth() -> Swift.Int
}
@_marker public protocol D1xMarked {
}
@objc public protocol D1xSelectored {
  @objc func sixth() -> Swift.Int
}
`

func protoNamed(t *testing.T, f *File, name string) Protocol {
	t.Helper()
	for _, p := range f.Protocols {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("protocol %s was not parsed", name)
	return Protocol{}
}

// TestD1ProtocolRequirementsAreRetainedInPrintedOrder is the parse-side gate
// over D1's order contract.
//
// The order is retained as a source fact. It is not a witness table index and
// nothing derives one from it: the associated type is written second here and
// occupies a slot ahead of every value requirement, which is exactly why a
// position is not a slot. What the parse must not do is lose the order, drop a
// member, or pick up the struct's method that is printed between the two
// protocols.
func TestD1ProtocolRequirementsAreRetainedInPrintedOrder(t *testing.T) {
	f, err := Parse(strings.NewReader(d1Fragment), "d1x")
	if err != nil {
		t.Fatal(err)
	}
	p := protoNamed(t, f, "D1xOrdered")

	type want struct {
		name string
		kind DeclKind
	}
	wants := []want{
		{"first", KindFunc},
		{"Element", KindAssociatedType},
		{"second", KindFunc},
		{"third", KindFunc},
		{"fourth", KindVar},
		{"", KindSubscript},
	}
	if len(p.Requirements) != len(wants) {
		var got []string
		for _, r := range p.Requirements {
			got = append(got, string(r.Kind)+" "+r.Name)
		}
		t.Fatalf("D1xOrdered has %d requirements %v, want %d in printed order", len(p.Requirements), got, len(wants))
	}
	for i, w := range wants {
		r := p.Requirements[i]
		if r.Name != w.name || r.Kind != w.kind {
			t.Errorf("requirement %d is %q %s, want %q %s", i, r.Name, r.Kind, w.name, w.kind)
		}
	}

	// Each requirement that declares something callable points at its own
	// Decl, and that Decl says it is a member of this protocol. A
	// name-matched index would be wrong for an overload set; this one is
	// built at the moment the Decl is appended.
	for i, r := range p.Requirements {
		if r.Kind == KindAssociatedType {
			if r.Decl != -1 {
				t.Errorf("requirement %d is an associatedtype and points at Decl %d; it declares nothing callable", i, r.Decl)
			}
			continue
		}
		if r.Decl < 0 || r.Decl >= len(f.Decls) {
			t.Fatalf("requirement %d has Decl index %d, out of range", i, r.Decl)
		}
		d := f.Decls[r.Decl]
		if d.Name != r.Name || d.Kind != r.Kind {
			t.Errorf("requirement %d names %q %s, its Decl is %q %s", i, r.Name, r.Kind, d.Name, d.Kind)
		}
		if d.ParentType != "D1xOrdered" {
			t.Errorf("requirement %d's Decl says its parent is %q", i, d.ParentType)
		}
		if d.ParentKind != KindProtocol {
			t.Errorf("requirement %d's Decl has ParentKind %q, want %q: without it "+
				"the only test for a protocol requirement is the absence of a parent kind, "+
				"which is also what an unread enclosing scope looks like", i, d.ParentKind, KindProtocol)
		}
	}

	// The struct printed between the two protocols is not a requirement of
	// either.
	for _, r := range p.Requirements {
		if r.Name == "notARequirement" {
			t.Fatal("a member of the struct printed between the protocols was recorded as a requirement")
		}
	}
	if got := protoNamed(t, f, "D1xRefining"); len(got.Requirements) != 1 || got.Requirements[0].Name != "fifth" {
		t.Errorf("D1xRefining's own body is %v, want just fifth", got.Requirements)
	}
}

// TestD1UnrecoverableRequirementOrderIsNamed is the refusal side. Each of these
// three shapes makes "the printed body is the requirement list" false, and each
// is named rather than approximated: a positional table punishes a guess with a
// plausible number, not with a fault.
func TestD1UnrecoverableRequirementOrderIsNamed(t *testing.T) {
	f, err := Parse(strings.NewReader(d1Fragment), "d1x")
	if err != nil {
		t.Fatal(err)
	}
	if why := protoNamed(t, f, "D1xOrdered").RequirementOrderWhy; why != "" {
		t.Errorf("D1xOrdered's requirement order was refused as %q; its printed body is its requirement list", why)
	}
	for _, tt := range []struct{ name, want string }{
		{"D1xRefining", "refines"},
		{"D1xMarked", "marker protocol"},
		{"D1xSelectored", "selector"},
	} {
		got := protoNamed(t, f, tt.name).RequirementOrderWhy
		if got == "" {
			t.Errorf("%s's requirement order was recorded as recoverable", tt.name)
			continue
		}
		if !strings.Contains(got, tt.want) {
			t.Errorf("%s is refused as %q, want a reason mentioning %q", tt.name, got, tt.want)
		}
	}
}
