package swiftinterface

import (
	"reflect"
	"strings"
	"testing"
)

// The header of a real interface, as swiftc printed it for a module compiled
// with library evolution on this host.
const realHeader = `// swift-interface-format-version: 1.0
// swift-compiler-version: Apple Swift version 6.4 effective-5.10 (swiftlang-6.4.0.30.4 clang-2100.3.30.1)
// swift-module-flags: -target arm64-apple-macosx26.0 -enable-objc-interop -enable-library-evolution -language-mode 5 -module-name EvoProbe
// swift-module-flags-ignorable:  -formal-cxx-interoperability-mode=off -interface-compiler-version 6.4
import Swift
public func answer() -> Swift.Int
`

func TestParseReadsTheHeader(t *testing.T) {
	f, err := Parse(strings.NewReader(realHeader), "EvoProbe")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	h := f.Header
	want := Header{
		FormatVersion:    "1.0",
		CompilerVersion:  "Apple Swift version 6.4 effective-5.10 (swiftlang-6.4.0.30.4 clang-2100.3.30.1)",
		Module:           "EvoProbe",
		Target:           "arm64-apple-macosx26.0",
		Architecture:     "arm64",
		Vendor:           "apple",
		Platform:         "macosx",
		MinimumOS:        "26.0",
		LibraryEvolution: true,
	}
	got := h
	got.Flags = nil // compared separately
	if !reflect.DeepEqual(got, want) {
		t.Errorf("header = %+v\nwant      %+v", got, want)
	}
	if len(h.Flags) != 8 || h.Flags[0] != "-target" {
		t.Errorf("flags = %q", h.Flags)
	}
	// A header line is not a declaration, and reading it must not make one.
	if len(f.Decls) != 1 || f.Decls[0].Name != "answer" {
		t.Errorf("declarations = %+v, want just answer", f.Decls)
	}
}

// TestParseWithoutAHeader pins that a fragment stays parseable. Refusing an
// interface is the generator's decision, made from the envelope; a parser that
// refused here could not be used to inspect a snippet.
func TestParseWithoutAHeader(t *testing.T) {
	f, err := Parse(strings.NewReader("public func answer() -> Swift.Int\n"), "M")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !reflect.DeepEqual(f.Header, Header{}) {
		t.Errorf("header = %+v, want the zero header", f.Header)
	}
	if len(f.Decls) != 1 {
		t.Fatalf("declarations = %d, want 1", len(f.Decls))
	}
}

// TestHeaderFailsClosed states the rule the generator depends on: every way a
// header can fail to describe a target swiftgo implements is a refusal that
// names what was wrong. A header field that is merely absent is refused too,
// because an interface that does not say how it was built is not evidence that
// it was built correctly.
func TestHeaderFailsClosed(t *testing.T) {
	req := Requirements{Architecture: "arm64", Platform: "macosx", Module: "EvoProbe"}
	tests := []struct {
		name string
		edit func(string) string
		want string
	}{
		{"format version absent", func(s string) string {
			return strings.Replace(s, "// swift-interface-format-version: 1.0\n", "", 1)
		}, "no swift-interface-format-version line"},
		{"compiler absent", func(s string) string {
			return strings.Replace(s, "// swift-compiler-version:", "// not-the-compiler-version:", 1)
		}, "no swift-compiler-version line"},
		{"module flags absent", func(s string) string {
			return strings.Replace(s, "// swift-module-flags:", "// swift-module-flags-x:", 1)
		}, "no swift-module-flags line"},
		{"target absent", func(s string) string {
			return strings.Replace(s, "-target arm64-apple-macosx26.0 ", "", 1)
		}, "no -target in swift-module-flags"},
		{"target not a triple", func(s string) string {
			return strings.Replace(s, "arm64-apple-macosx26.0", "arm64", 1)
		}, `target "arm64" is not an architecture-vendor-os triple`},
		{"wrong architecture", func(s string) string {
			return strings.Replace(s, "arm64-apple", "x86_64-apple", 1)
		}, "is x86_64; swiftgo generates for arm64 only"},
		{"wrong platform", func(s string) string {
			return strings.Replace(s, "macosx26.0", "ios26.0", 1)
		}, "is ios; swiftgo generates for macosx only"},
		{"module name absent", func(s string) string {
			return strings.Replace(s, " -module-name EvoProbe", "", 1)
		}, "no -module-name in swift-module-flags"},
		{"module name differs", func(s string) string {
			return strings.Replace(s, "-module-name EvoProbe", "-module-name Other", 1)
		}, "-module-name is Other; the requested module is EvoProbe"},
		{"no library evolution", func(s string) string {
			return strings.Replace(s, " -enable-library-evolution", "", 1)
		}, "was built without -enable-library-evolution"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := tt.edit(realHeader)
			if src == realHeader {
				t.Fatal("edit changed nothing, so this case proves nothing")
			}
			f, err := Parse(strings.NewReader(src), "EvoProbe")
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			err = f.Header.Validate(req)
			if err == nil {
				t.Fatalf("Validate accepted %+v", f.Header)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Validate: %v\nwant it to mention %q", err, tt.want)
			}
		})
	}
}

func TestHeaderValidateAcceptsTheRealHeader(t *testing.T) {
	f, err := Parse(strings.NewReader(realHeader), "EvoProbe")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	req := Requirements{Architecture: "arm64", Platform: "macosx", Module: "EvoProbe"}
	if err := f.Header.Validate(req); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	// An empty requirement is not checked, so a caller that cares only about
	// provenance still gets the library-evolution refusal and nothing else.
	if err := f.Header.Validate(Requirements{}); err != nil {
		t.Fatalf("Validate with no requirements: %v", err)
	}
}
