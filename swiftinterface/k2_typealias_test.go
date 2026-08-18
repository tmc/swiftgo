package swiftinterface

import (
	"strings"
	"testing"
)

// TestK2TypealiasesAreRecordedAndResolved gates the alias table.
//
// A typealias exports no entry point, so before K2 the line named no keyword
// the scan reads and was dropped. That was harmless until a member's SIGNATURE
// was printed in the alias's spelling: CryptoKit prints
//
//	public typealias Digest = CryptoKit.SHA256Digest
//	public func finalize() -> CryptoKit.SHA256.Digest
//
// and a mangler handed the second spelling names a symbol no image exports.
//
// The table is a side table and not a [Decl], which is the whole reason no
// accounting anywhere moved when it landed: a typealias is still not a
// declaration this package counts, accepts or refuses.
func TestK2TypealiasesAreRecordedAndResolved(t *testing.T) {
	const src = `// swift-interface-format-version: 1.0
// swift-compiler-version: Apple Swift version 6.3.3
// swift-module-flags: -target arm64-apple-macos26.0 -enable-library-evolution -module-name m2
public typealias Top = m2.Named
public struct Named {
  public typealias Inner = m2.Other
  public typealias Chained = m2.Top
  public typealias Generic = Swift.Array<Swift.UInt8>.Iterator
  public func f() -> m2.Named.Inner
}
public struct Other {
  public var x: Swift.Int { get }
}
`
	f, err := Parse(strings.NewReader(src), "m2")
	if err != nil {
		t.Fatal(err)
	}

	for _, row := range []struct{ alias, want string }{
		// A top-level alias, and a nested one, each keyed by the
		// spelling a signature would use.
		{"m2.Top", "m2.Named"},
		{"m2.Named.Inner", "m2.Other"},
		// A chain: the alias names an alias. ResolveAlias follows it.
		{"m2.Named.Chained", "m2.Named"},
		// Not an alias at all: the name comes back unchanged, which is
		// what makes ResolveAlias safe to apply to every spelling.
		{"m2.Other", "m2.Other"},
		{"Swift.Int", "Swift.Int"},
	} {
		if got := f.ResolveAlias(row.alias); got != row.want {
			t.Errorf("ResolveAlias(%q) = %q, want %q", row.alias, got, row.want)
		}
	}

	// A generic alias is refused rather than recorded. Array<UInt8>.Iterator
	// is a spelling no mangler in this repository names, and recording it
	// would hand the generator a right-hand side it cannot use while
	// looking like a resolution that succeeded.
	if got, ok := f.Typealiases["m2.Named.Generic"]; ok {
		t.Errorf("the generic alias was recorded as %q; it should be refused, so that a member "+
			"written in it stays unresolvable rather than resolving to something unmanglable", got)
	}

	// The accounting did not move: a typealias is not a declaration.
	for _, d := range f.Decls {
		if d.Name == "Top" || d.Name == "Inner" || d.Name == "Chained" || d.Name == "Generic" {
			t.Errorf("typealias %q was counted as a %s declaration; the table is a side table "+
				"precisely so that no accounting moves", d.Name, d.Kind)
		}
	}
}
