package swiftinterface

import (
	"strings"
	"testing"
)

// TestAttributeStringIsNotADeclaration reads the four shapes that decide
// whether a quoted keyword inside an attribute is prose or syntax.
//
// The first two are Foundation's own lines, printed above URL's deprecated
// file-path initializers. Read as syntax they produced an initializer whose
// single parameter is labelled filePath and typed "directoryHint:relativeTo:",
// a declaration Foundation does not declare; the census counted 20 of them on
// URL and refused each as an ambiguous initializer.
//
// The last two are the positive controls, and they are what keeps the fix from
// being "ignore attribute lines": a declaration printed on the same line as its
// attributes must still be read, whether or not the line also quotes one.
func TestAttributeStringIsNotADeclaration(t *testing.T) {
	tests := []struct {
		name string
		line string
		want int
	}{{
		name: "available message quoting an initializer",
		line: `@available(macOS, introduced: 10.10, deprecated: 100000.0, message: "Use init(filePath:directoryHint:relativeTo:) instead")`,
		want: 0,
	}, {
		name: "available renamed quoting an initializer",
		line: `@available(visionOS, unavailable, renamed: "init(filePath:)")`,
		want: 0,
	}, {
		name: "available message quoting a function",
		line: `@available(macOS, deprecated: 13.0, message: "call func reset() instead")`,
		want: 0,
	}, {
		name: "attributes and an initializer on one line",
		line: `@_alwaysEmitIntoClient public init(filePath path: Swift.String) {`,
		want: 1,
	}, {
		name: "an initializer whose attribute also quotes one",
		line: `@available(macOS, deprecated: 26.0, message: "Use init(filePath:) instead") public init(fileURLWithPath path: Swift.String) {`,
		want: 1,
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := "public struct S {\n" + tt.line + "\n}\n"
			f, err := Parse(strings.NewReader(src), "M")
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			var got []Decl
			for _, d := range f.Decls {
				if d.Kind != KindStruct {
					got = append(got, d)
				}
			}
			if len(got) != tt.want {
				for _, d := range got {
					t.Logf("read %s %s params=%v", d.Kind, d.Name, d.Params)
				}
				t.Fatalf("read %d declarations from %q, want %d", len(got), tt.line, tt.want)
			}
		})
	}
}

func TestMaskStringLiterals(t *testing.T) {
	tests := []struct{ in, want string }{
		{`a "bc" d`, `a "  " d`},
		{`"init(x:)"`, `"        "`},
		{`no quotes`, `no quotes`},
		{"\"a\\\"b\"", "\"    \""},
		{`unterminated "abc`, `unterminated "   `},
	}
	for _, tt := range tests {
		got := maskStringLiterals(tt.in)
		if got != tt.want {
			t.Errorf("maskStringLiterals(%q) = %q, want %q", tt.in, got, tt.want)
		}
		if len(got) != len(tt.in) {
			t.Errorf("maskStringLiterals(%q) changed the length", tt.in)
		}
	}
}
