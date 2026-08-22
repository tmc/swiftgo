package swiftinterface

import (
	"reflect"
	"strings"
	"testing"
)

const k7DeepNestedExtension = `extension CryptoKit.P256 {
  public enum Signing : Swift.Sendable {
    public struct PrivateKey : Swift.Sendable {
      public init(compactRepresentable: Swift.Bool = true)
      public var marker: Swift.String { get }
    }
  }
}
`

func TestK7DeepNestedExtensionKeepsItsReceiverPath(t *testing.T) {
	f := k7ParseDeepNestedExtension(t, k6InterfaceHeader+"public enum P256 {}\n"+k7DeepNestedExtension)
	want := []k7DeepDecl{
		{Kind: KindEnum, Name: "Signing", ParentType: "P256", ParentKind: KindEnum},
		{Kind: KindStruct, Name: "PrivateKey", ParentType: "P256.Signing", ParentKind: KindEnum, ParentHasInheritance: true},
		{Kind: KindInit, ParentType: "P256.Signing.PrivateKey", ParentKind: KindStruct, ParentHasInheritance: true},
		{Kind: KindVar, Name: "marker", ParentType: "P256.Signing.PrivateKey", ParentKind: KindStruct, ParentHasInheritance: true},
	}
	if !reflect.DeepEqual(f, want) {
		t.Fatalf("deep nested declarations = %#v, want %#v", f, want)
	}
}

func TestK7DeepNestedExtensionIsOrderIndependent(t *testing.T) {
	before := k7ParseDeepNestedExtension(t, k6InterfaceHeader+"public enum P256 {}\n"+k7DeepNestedExtension)
	after := k7ParseDeepNestedExtension(t, k6InterfaceHeader+k7DeepNestedExtension+"public enum P256 {}\n")
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("parent after extension = %#v, want parent-before result %#v", after, before)
	}
}

func TestK7DeepNestedExtensionKeepsConservativeIntermediates(t *testing.T) {
	tests := []struct {
		name   string
		header string
	}{
		{"non-public", "enum Signing"},
		{"generic", "public enum Signing<T>"},
		{"class", "public final class Signing"},
		{"protocol", "public protocol Signing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := k6InterfaceHeader + `public enum P256 {}
extension CryptoKit.P256 {
  ` + tt.header + ` {
    public struct PrivateKey {
      public var marker: Swift.String { get }
    }
  }
}
`
			f, err := Parse(strings.NewReader(src), "CryptoKit")
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				if d.Kind != KindVar || d.Name != "marker" {
					continue
				}
				if d.Scope == ScopeType || d.NestedInExtension {
					t.Fatalf("control was admitted as a deep local nested type: %#v", d)
				}
				return
			}
			t.Fatal("marker declaration was not parsed")
		})
	}
}

func TestK7DirectExtensionMemberStaysAnExtensionMember(t *testing.T) {
	const src = k6InterfaceHeader + `public struct Host {}
extension CryptoKit.Host {
  public func value() -> Swift.Int
}
`
	f, err := Parse(strings.NewReader(src), "CryptoKit")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		if d.Kind != KindFunc || d.Name != "value" {
			continue
		}
		if d.Scope != ScopeExtension || d.NestedInExtension {
			t.Fatalf("direct member has scope %s nested=%v, want extension/false", d.Scope, d.NestedInExtension)
		}
		return
	}
	t.Fatal("value declaration was not parsed")
}

type k7DeepDecl struct {
	Kind                 DeclKind
	Name                 string
	ParentType           string
	ParentKind           DeclKind
	ParentHasInheritance bool
}

func k7ParseDeepNestedExtension(t *testing.T, src string) []k7DeepDecl {
	t.Helper()
	f, err := Parse(strings.NewReader(src), "CryptoKit")
	if err != nil {
		t.Fatal(err)
	}
	var out []k7DeepDecl
	for _, d := range f.Decls {
		if d.Name != "Signing" && d.Name != "PrivateKey" && d.Name != "marker" && d.Kind != KindInit {
			continue
		}
		if d.Scope != ScopeType || !d.NestedInExtension {
			t.Fatalf("%s %q has scope %s nested=%v, want type/true", d.Kind, d.Name, d.Scope, d.NestedInExtension)
		}
		out = append(out, k7DeepDecl{
			Kind: d.Kind, Name: d.Name, ParentType: d.ParentType,
			ParentKind: d.ParentKind, ParentHasInheritance: d.ParentHasInheritance,
		})
	}
	return out
}
