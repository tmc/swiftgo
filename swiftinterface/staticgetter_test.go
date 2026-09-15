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
  public class var overridableOnAnOpenClass: Swift.Int {
    get
  }
}
final public class F {
  public static var onAFinalClass: Swift.Int {
    get
  }
  public static let storedOnAFinalClass: Swift.Int
  public class var overridableOnAFinalClass: Swift.Int {
    get
  }
}
public enum E {
  public static var onAnEnum: Swift.Int {
    get
  }
}
extension M::E {
  public static var onAnEnumExtension: Swift.Int {
    get
  }
}
public protocol P {
}
extension M::P {
  public static var onAProtocolExtension: Swift.Int {
    get
  }
}
public struct G<T> {
  public static var onAGeneric: Swift.Int {
    get
  }
}
extension M::G {
  public static var onAGenericExtension: Swift.Int {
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
		// An instance property gets the classifier's default, which
		// names no mechanism because this branch evaluates none. The
		// whole string is pinned rather than a substring of it: the
		// point of the default is what it does not say.
		{"instance", VerdictUnmeasured, UnmeasuredPropertyDefault},
		// Changed by F1, which measured the class case rather than
		// assuming it. The refusal for a non-final class stays, and its
		// reason is now the one the measurement supports: the boundary
		// is static against overridable, not struct against class.
		{"onAClass", VerdictMetatypeSelf, "static property of non-final class"},
		{"onAFinalClass", VerdictDirect, ""},
		{"storedOnAFinalClass", VerdictDirect, ""},
		{"overridableOnAFinalClass", VerdictMetatypeSelf, "it cannot be overridden, so it exports a concrete getter and no thunk"},
		{"overridableOnAnOpenClass", VerdictClassDispatch, "an overridable type member exports a dispatch thunk"},
		// Changed by K1, which measured the enum case rather than
		// leaving it refused for want of a measurement. The old value
		// was {VerdictMetatypeSelf, "static property of enum"}. An
		// enum cannot be subclassed, so a static member of one exports
		// a concrete getter and no thunk, which swiftmangle's
		// TestK1EnumStaticAgainstCompiler holds against the compiler,
		// and internal/cryptokit calls the shipped one.
		{"onAnEnum", VerdictDirect, ""},
		// The extension form of the same declaration, which is how
		// CryptoKit writes SecureEnclave.isAvailable. It reaches the
		// admission by a different route -- the extension resolver
		// records the kind, rather than the parent's own declaration --
		// so a fix that only taught the body case would leave this red.
		{"onAnEnumExtension", VerdictDirect, ""},
		// The control that keeps the enum admission from reading as
		// "any nominal now". A protocol extension's static is still
		// refused, and for its own reason.
		{"onAProtocolExtension", VerdictUnsupportedShape, "extension target is a protocol"},
		{"onAGeneric", VerdictMetatypeSelf, "a generic type's metadata is a hidden argument"},
		{"onAGenericExtension", VerdictUnsupportedShape, "extension target is generic"},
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

// TestNestedExtensionTargetResolvesFromItsDeclaredPath keeps a nested target
// distinct from a nested extension block. The latter remains refused, while
// an extension whose header names a public nested nominal can use the
// declaration path read from the same interface.
func TestNestedExtensionTargetResolvesFromItsDeclaredPath(t *testing.T) {
	const src = `public struct Outer {
  public struct Inner {}
}
extension M::Outer.Inner {
  public var description: Swift.String {
    get
  }
}
extension M::Outer {
  extension M::Inner {
    public var nestedBlock: Swift.Int {
      get
    }
  }
}
`
	decls := parseOne(t, "M", src)
	d := findDecl(t, decls, "description")
	if !d.ExtensionResolved || d.ExtensionResolutionWhy != "" {
		t.Fatalf("nested target unresolved: resolved=%v why=%q", d.ExtensionResolved, d.ExtensionResolutionWhy)
	}
	if d.ExtensionNominalKind != KindStruct {
		t.Fatalf("nested target kind = %q, want struct", d.ExtensionNominalKind)
	}
	n := findDecl(t, decls, "nestedBlock")
	if !n.ExtensionNested || n.ExtensionResolved {
		t.Fatalf("nested extension block resolution changed: nested=%v resolved=%v why=%q", n.ExtensionNested, n.ExtensionResolved, n.ExtensionResolutionWhy)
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
public protocol Shape {}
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
extension Other::Shape {
  public static var onAProtocol: Swift.Int {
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
	nominals := NominalsWithProtocols(of.Decls, of.Protocols, "Other")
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
		{name: "onAProtocol", why: "extension target is a protocol"},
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
	// is admitted. Changed by F1: F0 refused it here and recorded that the
	// refusal was about the kind rather than the provenance, which was the
	// honest answer while the class case was unmeasured. It has since been
	// measured, on H27 against AIModelCache.default and under controlled
	// variation on a two-class probe, and the boundary it found is static
	// against overridable. The open class above is the control that keeps
	// this from being a widening: it is still refused, by the provenance.
	d := findDecl(t, f.Decls, "onASealedClass")
	if d.Verdict != VerdictDirect {
		t.Fatalf("a static property of a final class has verdict %q (%s), want %q", d.Verdict, d.Reason, VerdictDirect)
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

// TestF1LetDeclarationsAreVisible is the parser defect F1 had to lose. Before
// it, "let" named no keyword the declaration scan read, so a stored constant
// was swallowed whole: not accepted, not refused, invisible, and therefore
// uncountable and undisclosable. The declaration this slice calls in CoreAI is
// one of these.
//
// The backquote case is the second half. swiftc prints `default` because
// default is a Swift keyword; the quoting is source syntax and the identifier
// is seven characters, so a name kept with its quotes mangles a nine-character
// one that no image exports.
func TestF1LetDeclarationsAreVisible(t *testing.T) {
	const src = `final public class Cache {
  public static let ` + "`default`" + `: Swift.Int
  public let instanceConstant: Swift.Int
}
public struct Plain {
  public static var computed: Swift.Int {
    get
  }
}
`
	decls := parseOne(t, "M", src)
	// Five: the two nominals and the three properties. The count is
	// asserted because the failure this test exists for is a declaration
	// that is not there at all.
	if len(decls) != 5 {
		var names []string
		for i := range decls {
			names = append(names, string(decls[i].Kind)+" "+decls[i].Name)
		}
		t.Fatalf("parsed %d declarations %v, want 5: a let that is not parsed is invisible rather than refused", len(decls), names)
	}

	d := findDecl(t, decls, "default")
	if !d.IsLet || !d.IsStatic || d.Kind != KindVar {
		t.Fatalf("`default` parsed as kind %q, static %v, let %v", d.Kind, d.IsStatic, d.IsLet)
	}
	if len(d.Results) != 1 || d.Results[0] != "Swift.Int" {
		t.Fatalf("`default` result %v, want [Swift.Int]", d.Results)
	}
	if d.Verdict != VerdictDirect {
		t.Fatalf("`default` verdict %q (%s), want direct: a let is get-only by construction", d.Verdict, d.Reason)
	}

	// The instance let is visible and refused, which is the other half of
	// "invisible is not refused".
	i := findDecl(t, decls, "instanceConstant")
	if i.Verdict != VerdictUnmeasured {
		t.Fatalf("the instance let has verdict %q (%s), want unmeasured", i.Verdict, i.Reason)
	}
	if !i.IsLet || i.IsStatic {
		t.Fatalf("the instance let parsed as static %v, let %v", i.IsStatic, i.IsLet)
	}
}
