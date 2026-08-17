package swiftinterface

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Header lines as the two installed toolchains actually print them. The build
// strings differ from the language versions on purpose: 6.4's SDK interfaces
// are printed by swiftlang-6.4.0.31.4 while the toolchain beside them is
// 6.4.0.30.4, and the grammar tracks neither.
const (
	header63 = "// swift-interface-format-version: 1.0\n" +
		"// swift-compiler-version: Apple Swift version 6.3.3 effective-5.10 (swiftlang-6.3.3.1.3 clang-1700.4.13.1)\n" +
		"// swift-module-flags: -target arm64-apple-macosx26.0 -enable-library-evolution -language-mode 5 -module-name swiftfixture\n"
	header64 = "// swift-interface-format-version: 1.0\n" +
		"// swift-compiler-version: Apple Swift version 6.4 effective-5.10 (swiftlang-6.4.0.31.4 clang-2100.3.30.1)\n" +
		"// swift-module-flags: -target arm64-apple-macosx26.0 -enable-library-evolution -language-mode 5 -module-name swiftfixture\n"
)

func TestSelectGrammarReadsLanguageVersion(t *testing.T) {
	for _, tt := range []struct {
		name, in, sep string
		major, minor  int
		fallback      bool
	}{
		{"6.3.3 release toolchain", "Apple Swift version 6.3.3 effective-5.10 (swiftlang-6.3.3.1.3 clang-1700.4.13.1)", ".", 6, 3, false},
		{"6.3.2 release SDK", "Apple Swift version 6.3.2 effective-5.10 (swiftlang-6.3.2.1.2 clang-1700.4.13.1)", ".", 6, 3, false},
		{"6.4 beta toolchain", "Apple Swift version 6.4 effective-5.10 (swiftlang-6.4.0.30.4 clang-2100.3.30.1)", "::", 6, 4, false},
		{"6.4 beta SDK", "Apple Swift version 6.4 effective-5.10 (swiftlang-6.4.0.31.4 clang-2100.3.30.1)", "::", 6, 4, false},
		{"no version line", "", "", 0, 0, true},
		{"build string only", "swiftlang-6.4.0.31.4", "", 0, 0, true},
	} {
		g := SelectGrammar(tt.in)
		if (g.Fallback != "") != tt.fallback {
			t.Errorf("%s: Fallback = %q, want fallback=%v", tt.name, g.Fallback, tt.fallback)
			continue
		}
		if g.Separator != tt.sep || g.Major != tt.major || g.Minor != tt.minor {
			t.Errorf("%s: got %d.%d %q, want %d.%d %q", tt.name, g.Major, g.Minor, g.Separator, tt.major, tt.minor, tt.sep)
		}
	}
}

// TestGrammarIgnoresTheBuildString is the clause the environment gate would get
// wrong. 6.4.0.30.4 and 6.4.0.31.4 are two compilers shipped in one Xcode, and
// they must select one grammar; 6.3.3 and 6.3.2 likewise.
func TestGrammarIgnoresTheBuildString(t *testing.T) {
	for _, pair := range [][2]string{
		{"Apple Swift version 6.4 (swiftlang-6.4.0.30.4)", "Apple Swift version 6.4 (swiftlang-6.4.0.31.4)"},
		{"Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3)", "Apple Swift version 6.3.2 (swiftlang-6.3.2.1.2)"},
	} {
		a, b := SelectGrammar(pair[0]), SelectGrammar(pair[1])
		if a.Separator != b.Separator {
			t.Errorf("%q selected %q but %q selected %q", pair[0], a.Separator, pair[1], b.Separator)
		}
	}
}

// declsUnderBothPrinters is one declaration block in each printer's spelling.
// The 6.4 half is copied verbatim from what swiftc 6.4 emitted for
// internal/fixture/fixture.swift, so the test needs no 6.4 toolchain to run.
const (
	body63 = `public func makeTwoTuple(_ a: Swift.Int, _ b: Swift.Int) -> (Swift.Int, Swift.Int)
public protocol T2axValue {
  func t2axCode() -> Swift.Int
}
public protocol T2axRefined : swiftfixture.T2axValue {
  func t2axRefinedCode() -> Swift.Int
}
@frozen public enum B3aPayload {
  case empty
  case value(Swift.Int)
}
public func t2axCallRefined(_ v: any swiftfixture.T2axRefined) -> Swift.Int
extension swiftfixture.B3aPayload : Swift.Equatable {}
`
	body64 = `public func makeTwoTuple(_ a: Swift::Int, _ b: Swift::Int) -> (Swift::Int, Swift::Int)
public protocol T2axValue {
  func t2axCode() -> Swift::Int
}
public protocol T2axRefined : swiftfixture::T2axValue {
  func t2axRefinedCode() -> Swift::Int
}
@frozen public enum B3aPayload {
  case empty
  case value(Swift::Int)
}
public func t2axCallRefined(_ v: any swiftfixture::T2axRefined) -> Swift::Int
extension swiftfixture::B3aPayload : Swift::Equatable {}
`
)

// TestBothPrintersReadTheSame is the gate on the seven swiftgen failures. Every
// one of them was a site splitting on ':' meeting a printer that emits '::':
// tuple results parsed to the identity "->:Int->:Int", refinement text carried
// "refines swiftfixture::T2axValue", and enum payloads read "case
// value(Swift::Int)". One declaration must read the same under both printers.
func TestBothPrintersReadTheSame(t *testing.T) {
	a, err := Parse(strings.NewReader(header63+body63), "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Parse(strings.NewReader(header64+body64), "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	if a.Grammar.Separator != "." || b.Grammar.Separator != "::" {
		t.Fatalf("grammars = %v and %v; the two halves must be parsed by different grammars or the test proves nothing", a.Grammar, b.Grammar)
	}
	if len(a.Decls) != len(b.Decls) {
		t.Fatalf("declaration counts = %d and %d", len(a.Decls), len(b.Decls))
	}
	for i := range a.Decls {
		x, y := a.Decls[i], b.Decls[i]
		if x.Name != y.Name || x.Kind != y.Kind {
			t.Fatalf("decl %d: %s %s under 6.3.3, %s %s under 6.4", i, x.Kind, x.Name, y.Kind, y.Name)
		}
		if strings.Join(x.Results, ",") != strings.Join(y.Results, ",") {
			t.Errorf("%s results = %q under 6.3.3, %q under 6.4", x.Name, x.Results, y.Results)
		}
		if len(x.Params) != len(y.Params) {
			t.Fatalf("%s parameter counts = %d and %d", x.Name, len(x.Params), len(y.Params))
		}
		for j := range x.Params {
			if x.Params[j].Type != y.Params[j].Type {
				t.Errorf("%s param %d type = %q under 6.3.3, %q under 6.4", x.Name, j, x.Params[j].Type, y.Params[j].Type)
			}
		}
		if strings.Join(x.Cases, ",") != strings.Join(y.Cases, ",") {
			t.Errorf("%s cases = %q under 6.3.3, %q under 6.4", x.Name, x.Cases, y.Cases)
		}
		if x.ExtensionRawTarget != y.ExtensionRawTarget || x.ScopeName != y.ScopeName {
			t.Errorf("%s scope = %q/%q under 6.3.3, %q/%q under 6.4", x.Name, x.ScopeName, x.ExtensionRawTarget, y.ScopeName, y.ExtensionRawTarget)
		}
	}
	if len(a.Protocols) != len(b.Protocols) {
		t.Fatalf("protocol counts = %d and %d", len(a.Protocols), len(b.Protocols))
	}
	for i := range a.Protocols {
		if strings.Join(a.Protocols[i].Inherited, ",") != strings.Join(b.Protocols[i].Inherited, ",") {
			t.Errorf("%s inherits %q under 6.3.3, %q under 6.4", a.Protocols[i].Name, a.Protocols[i].Inherited, b.Protocols[i].Inherited)
		}
	}
}

// TestSixFourNamesAreDotted pins the values rather than only their agreement:
// two halves that were both broken the same way would satisfy the comparison
// above.
func TestSixFourNamesAreDotted(t *testing.T) {
	f, err := Parse(strings.NewReader(header64+body64), "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	// A tuple result is recorded element by element, so the defect showed
	// as one identity element "->:Int->:Int" rather than as two Ints.
	want := map[string][]string{
		"makeTwoTuple":    {"Swift.Int", "Swift.Int"},
		"t2axCallRefined": {"Swift.Int"},
		"t2axCode":        {"Swift.Int"},
		"t2axRefinedCode": {"Swift.Int"},
	}
	seen := map[string]bool{}
	for _, d := range f.Decls {
		if w, ok := want[d.Name]; ok {
			seen[d.Name] = true
			if strings.Join(d.Results, ",") != strings.Join(w, ",") {
				t.Errorf("%s results = %q, want %q", d.Name, d.Results, w)
			}
		}
		if d.Name == "t2axCallRefined" && (len(d.Params) != 1 || d.Params[0].Type != "any swiftfixture.T2axRefined") {
			t.Errorf("t2axCallRefined params = %+v, want one any swiftfixture.T2axRefined", d.Params)
		}
		if d.Kind == KindEnum && d.Name == "B3aPayload" && strings.Join(d.Cases, ",") != "empty,value(Swift.Int)" {
			t.Errorf("B3aPayload cases = %q, want empty,value(Swift.Int)", d.Cases)
		}
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("%s was not parsed out of a 6.4 interface at all", name)
		}
	}
	for _, p := range f.Protocols {
		if p.Name == "T2axRefined" && strings.Join(p.Inherited, ",") != "swiftfixture.T2axValue" {
			t.Errorf("T2axRefined refines %q, want swiftfixture.T2axValue", p.Inherited)
		}
	}
}

// TestGrammarFallbackIsVisible holds the fallback to the condition that makes
// it admissible: it may exist, but firing it must be observable. A fallback
// that becomes the normal path silently is accept-both under another name.
func TestGrammarFallbackIsVisible(t *testing.T) {
	path := filepath.Join(t.TempDir(), "noheader.swiftinterface")
	if err := os.WriteFile(path, []byte(body64), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	saved := GrammarWarnings
	GrammarWarnings = &buf
	defer func() { GrammarWarnings = saved }()

	f, err := ParseModuleFile(path, "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	if f.Grammar.Fallback == "" {
		t.Fatal("a file with no swift-compiler-version line selected a versioned grammar")
	}
	// 1. It is named on the warning writer, with the path to fix.
	if got := buf.String(); !strings.Contains(got, path) || !strings.Contains(got, "swift-compiler-version") {
		t.Errorf("warning = %q, want it to name %s and the missing line", got, path)
	}
	// 2. It is a field on the result, not only a message.
	if !strings.Contains(f.Grammar.String(), "unversioned") {
		t.Errorf("Grammar.String() = %q, want it to say unversioned", f.Grammar.String())
	}
	// 3. Generating against it is refused outright, so the fallback cannot
	//    become the steady state of the path that emits code.
	if err := f.Header.Validate(Requirements{Module: "swiftfixture"}); err == nil {
		t.Error("Validate accepted an interface that states no compiler version")
	}

	// A file that states its version fires none of it.
	versioned := filepath.Join(t.TempDir(), "versioned.swiftinterface")
	if err := os.WriteFile(versioned, []byte(header64+body64), 0o644); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	f, err = ParseModuleFile(versioned, "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	if f.Grammar.Fallback != "" || buf.Len() != 0 {
		t.Errorf("a versioned interface fell back: %v, warning %q", f.Grammar, buf.String())
	}
}

// TestValidateRefusesAnUnmeasuredPrinter is the loudness the version gate buys
// over accepting both spellings. Accept-both has no opinion about 6.5 and
// cannot form one; this refuses to generate against a printer nobody measured.
func TestValidateRefusesAnUnmeasuredPrinter(t *testing.T) {
	base := Requirements{Architecture: "arm64", Platform: "macosx", Module: "swiftfixture"}
	for _, tt := range []struct {
		version string
		refuse  bool
	}{
		{"Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3)", false},
		{"Apple Swift version 6.4 (swiftlang-6.4.0.31.4)", false},
		{"Apple Swift version 6.5 (swiftlang-6.5.0.1.1)", true},
		{"Apple Swift version 7.0 (swiftlang-7.0.0.1.1)", true},
	} {
		src := "// swift-interface-format-version: 1.0\n" +
			"// swift-compiler-version: " + tt.version + "\n" +
			"// swift-module-flags: -target arm64-apple-macosx26.0 -enable-library-evolution -module-name swiftfixture\n"
		f, err := Parse(strings.NewReader(src), "swiftfixture")
		if err != nil {
			t.Fatal(err)
		}
		err = f.Header.Validate(base)
		if tt.refuse && err == nil {
			t.Errorf("%s: Validate accepted a printer swiftgo has not measured", tt.version)
		}
		if !tt.refuse && err != nil {
			t.Errorf("%s: Validate refused a measured printer: %v", tt.version, err)
		}
		if tt.refuse && err != nil && !strings.Contains(err.Error(), "printing grammar") {
			t.Errorf("%s: refusal %q does not name the grammar", tt.version, err)
		}
	}
}

// TestDottedGrammarDoesNotRepairDoubleColons is the half of the gate that says
// this is version selection and not accept-both. A file that states 6.3.3 and
// then prints 6.4's separator is contradicting itself, and the parser reads
// what the file said it would print rather than quietly fixing it.
func TestDottedGrammarDoesNotRepairDoubleColons(t *testing.T) {
	f, err := Parse(strings.NewReader(header63+body64), "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	if f.Grammar.Separator != "." {
		t.Fatalf("grammar = %v, want the dotted grammar the header states", f.Grammar)
	}
	for _, d := range f.Decls {
		if d.Name == "makeTwoTuple" {
			if strings.Join(d.Results, ",") == "(Swift.Int, Swift.Int)" {
				t.Error("the dotted grammar silently accepted '::'; nothing then fails when a printer changes")
			}
			return
		}
	}
	t.Fatal("makeTwoTuple was not parsed")
}
