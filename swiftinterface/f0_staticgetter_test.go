package swiftinterface

import (
	"strings"
	"testing"
)

// The F0 admission tests. One static shape is admitted — the getter of a
// get-only static property of a non-generic struct — and everything adjacent to
// it keeps a refusal that names its own mechanism. The point of testing the
// neighbours rather than only the admitted case is that "static works" is
// exactly the overclaim this slice must not make.

// parseOne parses src as module and classifies every declaration.
func parseOne(t *testing.T, module, src string) []Decl {
	t.Helper()
	f, err := Parse(strings.NewReader(src), module)
	if err != nil {
		t.Fatal(err)
	}
	for i := range f.Decls {
		f.Decls[i].Module = module
		Classify(&f.Decls[i], 0)
	}
	return f.Decls
}

func findDecl(t *testing.T, decls []Decl, name string) *Decl {
	t.Helper()
	for i := range decls {
		if decls[i].Name == name {
			return &decls[i]
		}
	}
	t.Fatalf("no declaration named %q in %d parsed", name, len(decls))
	return nil
}

// TestF0StaticGetterAdmission is the admitted shape and its five neighbours.
func TestF0StaticGetterAdmission(t *testing.T) {
	const src = `public struct S {
  public static var admitted: Swift.Int {
    get
  }
  public static var settable: Swift.Int {
    get
    set
  }
  public static func method() -> Swift.Int
  public var instance: Swift.Int {
    get
  }
}
public class C {
  public static var onAClass: Swift.Int {
    get
  }
}
public enum E {
  public static var onAnEnum: Swift.Int {
    get
  }
}
public struct G<T> {
  public static var onAGeneric: Swift.Int {
    get
  }
}
`
	decls := parseOne(t, "M", src)
	for _, tt := range []struct {
		name    string
		verdict Verdict
		reason  string // a substring naming the mechanism, empty for the admitted case
	}{
		{"admitted", VerdictDirect, ""},
		{"settable", VerdictUnmeasured, "only the getter of a get-only static property is called"},
		{"method", VerdictMetatypeSelf, "static method; self is type metadata"},
		{"instance", VerdictUnmeasured, "no accessor symbol is mangled or called"},
		{"onAClass", VerdictMetatypeSelf, "a class var selects its override out of that register"},
		{"onAnEnum", VerdictMetatypeSelf, "a class var selects its override out of that register"},
		{"onAGeneric", VerdictMetatypeSelf, "a generic type's metadata is a hidden argument"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := findDecl(t, decls, tt.name)
			if d.Verdict != tt.verdict {
				t.Fatalf("verdict %q (%s), want %q", d.Verdict, d.Reason, tt.verdict)
			}
			if tt.reason != "" && !strings.Contains(d.Reason, tt.reason) {
				t.Fatalf("reason %q does not name %q", d.Reason, tt.reason)
			}
		})
	}
}

// TestF0PropertyInAnExtensionIsNotNested is the ordering defect the F0 parse
// had to lose. A property opens a brace of its own on its declaration line, so
// reading the nesting after that line was consumed counted the property's own
// accessor block and reported every property of every extension as nested.
//
// The func in the same block is the control: it opens no brace, so it read as
// not nested even before the fix, and a fix that merely stopped setting the
// flag at all would leave both cases looking the same. The nested case below is
// what keeps the flag meaning something.
func TestF0PropertyInAnExtensionIsNotNested(t *testing.T) {
	const src = `public struct T {}
extension M::T {
  public var withBlock: Swift.Int {
    get
  }
  public func withoutBlock() -> Swift.Int
}
public struct Outer {
  public struct Inner {}
}
extension M::Outer {
  extension M::Inner {
    public var reallyNested: Swift.Int {
      get
    }
  }
}
`
	decls := parseOne(t, "M", src)
	for _, tt := range []struct {
		name   string
		nested bool
	}{
		{"withBlock", false},
		{"withoutBlock", false},
		{"reallyNested", true},
	} {
		d := findDecl(t, decls, tt.name)
		if d.ExtensionNested != tt.nested {
			t.Errorf("%s: ExtensionNested = %v, want %v (why: %q)", tt.name, d.ExtensionNested, tt.nested, d.ExtensionResolutionWhy)
		}
	}
}

// TestF0ImportedExtensionResolution covers the second pass and, more
// importantly, what it declines. Nothing about a foreign type is assumed: the
// kind comes out of that type's own interface, and a type absent from what was
// read stays refused with a reason that says the interface was not read rather
// than that the type does not exist.
func TestF0ImportedExtensionResolution(t *testing.T) {
	const other = `public struct Model {}
public class Open {}
public final class Sealed {}
public enum Flavour {}
public struct Generic<T> {}
struct Hidden {}
`
	const src = `extension Other::Model {
  public static var onAStruct: Swift.Int {
    get
  }
}
extension Other::Open {
  public static var onAnOpenClass: Swift.Int {
    get
  }
}
extension Other::Sealed {
  public static var onASealedClass: Swift.Int {
    get
  }
}
extension Other::Flavour {
  public static var onAnEnum: Swift.Int {
    get
  }
}
extension Other::Generic {
  public static var onAGeneric: Swift.Int {
    get
  }
}
extension Other::Hidden {
  public static var onAHiddenType: Swift.Int {
    get
  }
}
extension Absent::Nothing {
  public static var onAnUnreadModule: Swift.Int {
    get
  }
}
`
	of, err := Parse(strings.NewReader(other), "Other")
	if err != nil {
		t.Fatal(err)
	}
	nominals := Nominals(of.Decls, "Other")
	if n, ok := nominals["Other.Model"]; !ok || n.Kind != KindStruct || !n.Public {
		t.Fatalf("Nominals read Other.Model as %+v", n)
	}
	if _, ok := nominals["Other.Hidden"]; !ok {
		t.Fatal("Nominals dropped the non-public Other.Hidden; a type that is present and not public must be reported, not omitted")
	}

	f, err := Parse(strings.NewReader(src), "Ext")
	if err != nil {
		t.Fatal(err)
	}
	ResolveImportedExtensions(f.Decls, "Ext", nominals)
	for i := range f.Decls {
		f.Decls[i].Module = "Ext"
		Classify(&f.Decls[i], 0)
	}
	for _, tt := range []struct {
		name     string
		resolved bool
		kind     DeclKind
		why      string
	}{
		{name: "onAStruct", resolved: true, kind: KindStruct},
		{name: "onASealedClass", resolved: true, kind: KindClass},
		{name: "onAnOpenClass", why: "extension target is not a final class"},
		{name: "onAnEnum", why: "only a struct's and a final class's extension context is measured"},
		{name: "onAGeneric", why: "extension target is generic"},
		{name: "onAHiddenType", why: "extension target is not public"},
		{name: "onAnUnreadModule", why: "whose own module's interface was not read"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := findDecl(t, f.Decls, tt.name)
			if d.ExtensionResolved != tt.resolved {
				t.Fatalf("ExtensionResolved = %v, want %v (why %q)", d.ExtensionResolved, tt.resolved, d.ExtensionResolutionWhy)
			}
			if tt.resolved {
				if d.ExtensionNominalKind != tt.kind {
					t.Fatalf("ExtensionNominalKind = %q, want %q", d.ExtensionNominalKind, tt.kind)
				}
				return
			}
			if !strings.Contains(d.ExtensionResolutionWhy, tt.why) {
				t.Fatalf("why %q does not name %q", d.ExtensionResolutionWhy, tt.why)
			}
		})
	}

	// A final class resolves as an extension target and its static property
	// is still refused, by the kind rather than by the provenance. The two
	// answers are separate on purpose: the symbol can be named for a class,
	// and the call cannot be made for one.
	d := findDecl(t, f.Decls, "onASealedClass")
	if d.Verdict != VerdictMetatypeSelf {
		t.Fatalf("a static property of a final class has verdict %q (%s), want %q", d.Verdict, d.Reason, VerdictMetatypeSelf)
	}

	// Without the imported facts nothing resolves, which is the property
	// that keeps this from being a widening of the default.
	g, err := Parse(strings.NewReader(src), "Ext")
	if err != nil {
		t.Fatal(err)
	}
	for i := range g.Decls {
		if g.Decls[i].ExtensionResolved {
			t.Fatalf("%s resolved with no imported nominals", g.Decls[i].Name)
		}
		if g.Decls[i].ExtensionResolutionWhy != "extension target is foreign module" {
			t.Fatalf("%s: why = %q, want the foreign-module reason", g.Decls[i].Name, g.Decls[i].ExtensionResolutionWhy)
		}
	}
}
