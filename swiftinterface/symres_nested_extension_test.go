package swiftinterface

import (
	"reflect"
	"strings"
	"testing"
)

// The two shapes the 147-framework census counted under "nested extension"
// that this slice admits: a member of an enum declared inside a local
// extension block, and a member of a nominal declared inside an extension of
// a nested local type. Each row records the parent path the member carries,
// which is the receiver the mangler writes; the compiler's own symbols for
// these paths are pinned in swiftmangle's TestNestedExtensionReceiverPath.
func TestSymresNestedExtensionMembersKeepTheirReceiver(t *testing.T) {
	type decl struct {
		Kind       DeclKind
		Name       string
		ParentType string
		ParentKind DeclKind
		Static     bool
	}
	tests := []struct {
		name string
		src  string
		want []decl
	}{
		{
			name: "enum declared in an extension of a top-level enum",
			src: `public enum Host {}
extension CryptoKit.Host {
  public enum Mode : Swift.Int {
    case a
    public static var preferred: Swift.Int { get }
    public var rawValue: Swift.Int { get }
  }
}
`,
			want: []decl{
				{KindEnum, "Mode", "Host", KindEnum, false},
				{KindVar, "preferred", "Host.Mode", KindEnum, true},
				{KindVar, "rawValue", "Host.Mode", KindEnum, false},
			},
		},
		{
			name: "struct declared in an extension of a nested struct",
			src: `public struct Outer {
  public struct Inner {
    public init()
  }
}
extension CryptoKit.Outer.Inner {
  public struct Deep {
    public init(v: Swift.Int)
    public var v: Swift.Int { get }
  }
}
`,
			want: []decl{
				{KindStruct, "Deep", "Outer.Inner", KindStruct, false},
				{KindInit, "", "Outer.Inner.Deep", KindStruct, false},
				{KindVar, "v", "Outer.Inner.Deep", KindStruct, false},
			},
		},
		{
			name: "nested target declared after the extension",
			src: `extension CryptoKit.Outer.Inner {
  public enum Deep {
    public static var v: Swift.Int { get }
  }
}
public struct Outer {
  public enum Inner {}
}
`,
			want: []decl{
				{KindEnum, "Deep", "Outer.Inner", KindEnum, false},
				{KindVar, "v", "Outer.Inner.Deep", KindEnum, true},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := Parse(strings.NewReader(k6InterfaceHeader+tt.src), "CryptoKit")
			if err != nil {
				t.Fatal(err)
			}
			var got []decl
			for _, d := range f.Decls {
				if d.Kind != KindVar && d.Kind != KindInit && d.Kind != KindStruct && d.Kind != KindEnum {
					continue
				}
				if d.Scope == ScopeTopLevel || (d.Scope == ScopeType && !d.NestedInExtension) {
					continue
				}
				if d.Scope != ScopeType || !d.NestedInExtension {
					t.Fatalf("%s %q has scope %s nested=%v, want type/true", d.Kind, d.Name, d.Scope, d.NestedInExtension)
				}
				got = append(got, decl{d.Kind, d.Name, d.ParentType, d.ParentKind, d.IsStatic})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("lifted declarations = %#v, want %#v", got, tt.want)
			}
		})
	}
}

// TestSymresNestedExtensionStaysConservative is the control: the shapes the
// slice did not measure are still extension members, refused as "nested
// extension" exactly as before.
func TestSymresNestedExtensionStaysConservative(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"foreign nested target", `public struct Outer {
  public struct Inner {
  }
}
extension Foundation.Outer.Inner {
  public enum Deep {
    public static var v: Swift.Int { get }
  }
}
`},
		{"generic segment in the target", `public struct Outer<T> {
  public struct Inner {
  }
}
extension CryptoKit.Outer.Inner {
  public enum Deep {
    public static var v: Swift.Int { get }
  }
}
`},
		{"class segment in the target", `public final class Outer {
  public struct Inner {
  }
}
extension CryptoKit.Outer.Inner {
  public enum Deep {
    public static var v: Swift.Int { get }
  }
}
`},
		{"segment not declared", `public struct Outer {}
extension CryptoKit.Outer.Inner {
  public enum Deep {
    public static var v: Swift.Int { get }
  }
}
`},
		{"segment declared twice", `public struct Outer {
  public struct Inner {
  }
}
extension CryptoKit.Outer {
  public struct Inner {
  }
}
extension CryptoKit.Outer.Inner {
  public enum Deep {
    public static var v: Swift.Int { get }
  }
}
`},
		{"class leaf", `public enum Host {}
extension CryptoKit.Host {
  public final class Box {
    public var v: Swift.Int { get }
  }
}
`},
		{"generic enum leaf", `public enum Host {}
extension CryptoKit.Host {
  public enum Box<T> {
    public static var v: Swift.Int { get }
  }
}
`},
		{"where clause on the target", `public struct Outer<T> {
  public struct Inner {
  }
}
extension CryptoKit.Outer.Inner where T == Swift.Int {
  public enum Deep {
    public static var v: Swift.Int { get }
  }
}
`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := Parse(strings.NewReader(k6InterfaceHeader+tt.src), "CryptoKit")
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				if d.Kind != KindVar || d.Name != "v" {
					continue
				}
				if d.Scope == ScopeType || d.NestedInExtension {
					t.Fatalf("control was admitted as a local nested type: %#v", d)
				}
				if !d.ExtensionNested {
					t.Fatalf("control lost its nested-extension mark: %#v", d)
				}
				return
			}
			t.Fatal("v was not parsed")
		})
	}
}
