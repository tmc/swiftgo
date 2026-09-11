package swiftinterface

import (
	"strings"
	"testing"
)

func TestK5QualifiedExtensionNestedTypesKeepTheirReceiver(t *testing.T) {
	const src = `// swift-interface-format-version: 1.0
// swift-compiler-version: Apple Swift version 6.3.3
// swift-module-flags: -target arm64-apple-macos26.0 -enable-library-evolution -module-name CryptoKit
public enum Insecure {}
extension CryptoKit.Insecure {
  public struct SHA1 : Swift.Sendable {
    public static let byteCount: Swift.Int
    public typealias Digest = CryptoKit.Insecure.SHA1Digest
    public init()
    public mutating func update(bufferPointer: Swift.UnsafeRawBufferPointer)
    public func finalize() -> CryptoKit.Insecure.SHA1.Digest
  }
  public struct MD5 : Swift.Sendable {
    public typealias Digest = CryptoKit.Insecure.MD5Digest
    public init()
  }
}
`
	f, err := Parse(strings.NewReader(src), "CryptoKit")
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		alias string
		want  string
	}{
		{"CryptoKit.Insecure.SHA1.Digest", "CryptoKit.Insecure.SHA1Digest"},
		{"CryptoKit.Insecure.MD5.Digest", "CryptoKit.Insecure.MD5Digest"},
	} {
		if got := f.Typealiases[test.alias]; got != test.want {
			t.Errorf("typealias %s = %q, want %q", test.alias, got, test.want)
		}
	}
	if got, ok := f.Typealiases["CryptoKit.Digest"]; ok {
		t.Errorf("collapsed typealias CryptoKit.Digest = %q; SHA1.Digest and MD5.Digest are distinct keys", got)
	}

	want := []struct {
		label       string
		name        string
		kind        DeclKind
		parent      string
		parentKind  DeclKind
		inheritance bool
	}{
		{"SHA1 nominal", "SHA1", KindStruct, "Insecure", KindEnum, false},
		{"SHA1 byteCount", "byteCount", KindVar, "Insecure.SHA1", KindStruct, true},
		{"SHA1 init", "", KindInit, "Insecure.SHA1", KindStruct, true},
		{"SHA1 update", "update", KindFunc, "Insecure.SHA1", KindStruct, true},
		{"SHA1 finalize", "finalize", KindFunc, "Insecure.SHA1", KindStruct, true},
		{"MD5 nominal", "MD5", KindStruct, "Insecure", KindEnum, false},
		{"MD5 init", "", KindInit, "Insecure.MD5", KindStruct, true},
	}
	for _, test := range want {
		found := false
		for _, d := range f.Decls {
			if d.Name == test.name && d.Kind == test.kind && d.Scope == ScopeType &&
				d.ScopeName == test.parent && d.ParentType == test.parent &&
				d.ParentKind == test.parentKind && d.ParentHasInheritance == test.inheritance {
				if !d.NestedInExtension {
					t.Errorf("%s has corrected type scope but does not retain the extension-nested admission boundary", test.label)
				}
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s was not parsed as kind=%s scope=%s parent=%q parentKind=%s inheritance=%v",
				test.label, test.kind, ScopeType, test.parent, test.parentKind, test.inheritance)
		}
	}
}
