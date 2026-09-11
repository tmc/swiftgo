package swiftinterface

import (
	"reflect"
	"strings"
	"testing"
)

const k6InterfaceHeader = `// swift-interface-format-version: 1.0
// swift-compiler-version: Apple Swift version 6.3.3
// swift-module-flags: -target arm64-apple-macos26.0 -enable-library-evolution -module-name CryptoKit
`

const k6CiphersuiteExtension = `extension CryptoKit.HPKE {
  public struct Ciphersuite : Swift.Sendable {
    public typealias Identifier = Swift.Int
    public static let P256_SHA256_AES_GCM_256: CryptoKit.HPKE.Ciphersuite
  }
}
`

func TestK6QualifiedExtensionNestedTypesAreOrderIndependent(t *testing.T) {
	before := k6ParseNestedExtension(t, k6InterfaceHeader+"public enum HPKE {}\n"+k6CiphersuiteExtension)
	after := k6ParseNestedExtension(t, k6InterfaceHeader+k6CiphersuiteExtension+"public enum HPKE {}\n")

	if !reflect.DeepEqual(after, before) {
		t.Fatalf("parent after extension = %#v, want parent-before result %#v", after, before)
	}
}

func TestK6OrderIndependentNestedTypesKeepConservativeControls(t *testing.T) {
	tests := []struct {
		name      string
		extension string
		parent    string
	}{
		{"unqualified", "extension HPKE", "public enum HPKE {}"},
		{"foreign", "extension Other.HPKE", "public enum HPKE {}"},
		{"constrained", "extension CryptoKit.HPKE where Self : Swift.Sendable", "public enum HPKE {}"},
		{"conforming", "extension CryptoKit.HPKE : Swift.Sendable", "public enum HPKE {}"},
		{"generic parent", "extension CryptoKit.Box", "public struct Box<T> {}"},
		{"ambiguous parent", "extension CryptoKit.HPKE", "public enum HPKE {}\npublic enum HPKE {}"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			src := k6InterfaceHeader + test.extension + ` {
  public struct Nested {
    public static let value: Swift.Int
  }
}
` + test.parent + "\n"
			f, err := Parse(strings.NewReader(src), "CryptoKit")
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				if d.Kind != KindVar || d.Name != "value" {
					continue
				}
				if d.Scope == ScopeType || d.NestedInExtension {
					t.Fatalf("control was admitted as a local nested type: %#v", d)
				}
				return
			}
			t.Fatal("value declaration was not parsed")
		})
	}
}

type k6NestedParse struct {
	Decls       []Decl
	Typealiases map[string]string
}

func k6ParseNestedExtension(t *testing.T, src string) k6NestedParse {
	t.Helper()
	f, err := Parse(strings.NewReader(src), "CryptoKit")
	if err != nil {
		t.Fatal(err)
	}
	var decls []Decl
	for _, d := range f.Decls {
		if d.Name == "Ciphersuite" || d.Name == "P256_SHA256_AES_GCM_256" {
			decls = append(decls, d)
		}
	}
	if len(decls) != 2 {
		t.Fatalf("parsed %d Ciphersuite declarations, want 2: %#v", len(decls), f.Decls)
	}
	if got := f.Typealiases["CryptoKit.HPKE.Ciphersuite.Identifier"]; got != "Swift.Int" {
		t.Fatalf("nested typealias = %q, want Swift.Int", got)
	}
	return k6NestedParse{Decls: decls, Typealiases: f.Typealiases}
}
