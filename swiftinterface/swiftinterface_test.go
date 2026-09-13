package swiftinterface

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestExtensionProvenance(t *testing.T) {
	const src = `
public final class Box {}
extension Demo::Box {
  public init(_ value: Swift.Int)
}
extension Other::Box {
  public init(_ value: Swift.Int)
}
extension Box {
  public init(_ value: Swift.Int)
}
extension Demo::Box : Demo::Marker {
  public init(_ value: Swift.Int)
}
extension Demo::Box where T == Swift.Int {
  public init(_ value: Swift.Int)
}
`
	parsed, err := Parse(strings.NewReader(src), "Demo")
	if err != nil {
		t.Fatal(err)
	}
	decls := parsed.Decls
	var found int
	var unresolved = map[string]string{}
	for _, d := range decls {
		if d.Kind != KindInit {
			continue
		}
		found++
		if d.ExtensionResolved {
			// The raw target is raw after the grammar has been
			// applied: Parse canonicalizes the module separator on
			// the way in, so one declaration has one spelling
			// whichever compiler printed the interface.
			if d.ExtensionRawTarget != "Demo.Box" || d.ExtensionModule != "Demo" || d.ExtensionNominal != "Box" || !d.ExtensionQualified {
				t.Fatalf("provenance = %+v", d)
			}
		} else {
			unresolved[d.ExtensionRawTarget] = d.ExtensionResolutionWhy
		}
	}
	if found != 5 {
		t.Fatalf("initializer declarations = %d, want 5", found)
	}
	for _, target := range []string{"Other.Box", "Box", "Demo.Box : Demo.Marker", "Demo.Box where T == Swift.Int"} {
		if unresolved[target] == "" {
			t.Errorf("%q was not refused with a reason: %v", target, unresolved)
		}
	}
}

// TestParseModuleFileResolvesExtension and TestCanonicalTypeSpelling were
// checked in on 2026-08-13 (aaad2fa, 77a52ac) INSIDE the raw string literal
// above, appended after the fixture's first closing brace rather than after the
// function. They compiled -- as string content -- and never ran: `go test -run`
// reported "no tests to run" for both names. A later mechanical rename swept
// ParseModuleFile's result through them and left `decls := parsed.Decls` below
// the closing brace of the function it belonged to, which no compiler would
// have accepted. That is the proof nobody had run them.
//
// They are restored here rather than deleted, and both pass unchanged.
func TestParseModuleFileResolvesExtension(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "fixture-*.swiftinterface")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("public final class Box {}\nextension Demo::Box {\n public init(_ value: Swift.Int)\n}\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseModuleFile(f.Name(), "Demo")
	if err != nil {
		t.Fatal(err)
	}
	decls := parsed.Decls
	if len(decls) != 2 || !decls[1].ExtensionResolved {
		t.Fatalf("decls = %+v", decls)
	}
}

func TestCanonicalTypeSpelling(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"Swift::Int", "Swift.Int"},
		{"Swift::Bool", "Swift.Bool"},
		{"Swift::Array<Swift::Int>", "Swift.Array<Swift.Int>"},
		{"Swift.Int", "Swift.Int"},
		{"Int", "Int"},
	} {
		if got := CanonicalTypeSpelling(tt.in); got != tt.want {
			t.Errorf("CanonicalTypeSpelling(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestParseSnippet(t *testing.T) {
	snippet := `
@inlinable public func inlineFunc()
public func asyncFunc() async
public func genericFunc<T>(val: T)
public func manyArgs(a: Int, b: Int, c: Int, d: Int, e: Int, f: Int, g: Int, h: Int)
public func normalFunc()
`
	parsed, err := Parse(strings.NewReader(snippet), "Test")
	if err != nil {
		t.Fatal(err)
	}
	decls := parsed.Decls

	if len(decls) != 5 {
		t.Fatalf("expected 5 decls, got %d", len(decls))
	}
}

// TestParseAnchorsParametersAfterTheName reads the signature of a declaration
// whose attribute carries parenthesized arguments of its own. Searching the
// line for its first parenthesis takes the attribute's argument for the whole
// parameter list, so "@inline(never) public func f(_ v: AccF2) -> Int" reports
// one parameter of type "never" and a result of ") -> Int". Both are types no
// Swift declaration has, and a declaration refused for having one is refused
// for a fabricated reason.
func TestParseAnchorsParametersAfterTheName(t *testing.T) {
	tests := []struct {
		name       string
		line       string
		wantName   string
		wantParams []string
		wantResult string
	}{
		{
			name:       "attribute with an argument",
			line:       "@inline(never) public func takeStruct(_ v: Test.AccF2) -> Swift.Int",
			wantName:   "takeStruct",
			wantParams: []string{"Test.AccF2"},
			wantResult: "Swift.Int",
		},
		{
			name:       "two attributes with arguments",
			line:       "@inline(never) @_effects(readnone) public func pair(_ a: Swift.Int, _ b: Swift.Int) -> Swift.Int",
			wantName:   "pair",
			wantParams: []string{"Swift.Int", "Swift.Int"},
			wantResult: "Swift.Int",
		},
		{
			name:       "no attribute is unaffected",
			line:       "public func plain(_ a: Swift.Int) -> Swift.Int",
			wantName:   "plain",
			wantParams: []string{"Swift.Int"},
			wantResult: "Swift.Int",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader(tt.line+"\n"), "Test")
			if err != nil {
				t.Fatal(err)
			}
			if len(parsed.Decls) != 1 {
				t.Fatalf("parsed %d declarations, want 1", len(parsed.Decls))
			}
			d := parsed.Decls[0]
			if d.Name != tt.wantName {
				t.Errorf("name = %q, want %q", d.Name, tt.wantName)
			}
			var got []string
			for _, p := range d.Params {
				got = append(got, p.Type)
			}
			if !slices.Equal(got, tt.wantParams) {
				t.Errorf("parameter types = %q, want %q", got, tt.wantParams)
			}
			if len(d.Results) != 1 || d.Results[0] != tt.wantResult {
				t.Errorf("results = %q, want [%q]", d.Results, tt.wantResult)
			}
		})
	}
}

func TestClassify(t *testing.T) {
	snippet := `
@inlinable public func inlineFunc()
public func asyncFunc() async
public func genericFunc<T>(val: T)
public func inoutArg(a: inout Int)
public func manyArgs(a: Int, b: Int, c: Int, d: Int, e: Int, f: Int, g: Int, h: Int, i: Int)
public func normalFunc()
`
	parsed, err := Parse(strings.NewReader(snippet), "Test")
	if err != nil {
		t.Fatal(err)
	}
	decls := parsed.Decls
	for i := range decls {
		Classify(&decls[i], 0)
	}

	// manyArgs spills its ninth argument to the stack, which is a
	// placement rather than a shape: where each value travels is decided
	// from the parameter types by whoever builds the call plan, so the
	// classifier has nothing to refuse.
	want := []Verdict{
		VerdictInlinable,
		VerdictAsync,
		VerdictGeneric,
		VerdictUnsupportedShape,
		VerdictDirect,
		VerdictDirect,
	}
	if len(decls) != len(want) {
		t.Fatalf("parsed %d declarations, want %d", len(decls), len(want))
	}
	for i, w := range want {
		if decls[i].Verdict != w {
			t.Errorf("%s: verdict = %q (%s), want %q", decls[i].Name, decls[i].Verdict, decls[i].Reason, w)
		}
	}
}

// TestP4GateSDK was here. It walked the SDK, counted .swiftinterface files,
// parsed exactly ONE of them exactly ONCE, discarded that parse's error
// (`parsed, _ := ParseFile(path)`), classified its declarations, asserted
// nothing, and ended with t.Logf. It could not fail except by the walk
// erroring, and it never parsed anything twice, so it stood in for G1's
// "selected SDK inputs parse deterministically" while measuring neither
// selection nor determinism.
//
// It is replaced, not deleted: swiftgen/sdkdeterminism_darwin_test.go
// parses each interface the checked-in selection manifest names, twice, and
// compares the two runs fact by fact with the parse error as a verdict. It
// lives in swiftgen because that is where the selection manifest and the
// build-pinned SDK search already are.

func TestClassifyFloatShapes(t *testing.T) {
	// Double and Float are the measured floating-point scalars: each
	// travels in the low bits of a v register, and SIMD4<Float> is the
	// measured vector, filling one whole v register. Every other
	// floating-point or vector shape is refused rather than bound, because
	// a bound one would read a stale register and return a plausible wrong
	// number.
	tests := []struct {
		name string
		decl Decl
		want Verdict
	}{
		{"doubleParam", Decl{Params: []Param{{Type: "Double"}}}, VerdictDirect},
		{"floatParam", Decl{Params: []Param{{Type: "Float"}}}, VerdictDirect},
		{"float16Param", Decl{Params: []Param{{Type: "Float16"}}}, VerdictUnsupportedType},
		{"cgFloatParam", Decl{Params: []Param{{Type: "CoreGraphics.CGFloat"}}}, VerdictUnsupportedType},
		{"optionalDouble", Decl{Params: []Param{{Type: "Double?"}}}, VerdictUnsupportedType},
		{"simdParam", Decl{Params: []Param{{Type: "SIMD4<Float>"}}}, VerdictDirect},
		{"simdDoubleParam", Decl{Params: []Param{{Type: "Swift.SIMD4<Swift.Double>"}}}, VerdictUnsupportedType},
		{"simdNarrowParam", Decl{Params: []Param{{Type: "Swift.SIMD2<Swift.Float>"}}}, VerdictUnsupportedType},
		{"mixedParams", Decl{Params: []Param{{Type: "Int"}, {Type: "Double"}}}, VerdictDirect},
		{"doubleResult", Decl{Results: []string{"Double"}}, VerdictDirect},
		{"intOnly", Decl{Params: []Param{{Type: "Int"}}, Results: []string{"Int"}}, VerdictDirect},
		// Not a float, and bindable: a bare String is measured.
		{"stringOnly", Decl{Params: []Param{{Type: "String"}}}, VerdictDirect},
		// Still refused, because what is measured is the String and
		// not the optional or the container holding one.
		{"optionalString", Decl{Params: []Param{{Type: "Swift.String?"}}}, VerdictUnmeasured},
		{"stringArray", Decl{Params: []Param{{Type: "[Swift.String]"}}}, VerdictUnmeasured},
		{"substring", Decl{Params: []Param{{Type: "Swift.Substring"}}}, VerdictUnmeasured},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := tt.decl
			Classify(&d, 0)
			if d.Verdict != tt.want {
				t.Errorf("Verdict = %q (%s), want %q", d.Verdict, d.Reason, tt.want)
			}
		})
	}
}

func TestParseRecordsTypes(t *testing.T) {
	// Real .swiftinterface spellings. Until these carried types, Classify
	// saw empty strings and called every one of them directly bindable.
	const src = `// swift-interface-format-version: 1.0
public func add(_ a: Swift.Int, _ b: Swift.Int) -> Swift.Int
public func returnDouble(_ a: Swift.Double, _ b: Swift.Double) -> Swift.Double
public func processSIMD(_ v: Swift.SIMD4<Swift.Float>) -> Swift.SIMD4<Swift.Float>
public func mixIntDoubleFloat(_ a: Swift.Int, _ b: Swift.Double, _ c: Swift.Float) -> Swift.Double
public func pairs(_ m: Swift.Dictionary<Swift.String, Swift.Int>) -> Swift.Int
public func makeTwoTuple(_ a: Swift.Int, _ b: Swift.Int) -> (Swift.Int, Swift.Int)
public func withDefault(_ a: Swift.Int = 0) -> Swift.Int
public func mutate(_ val: inout Swift.Int)
public func optDouble(_ a: Swift.Optional<Swift.Double>) -> Swift.Int
`
	parsed, err := Parse(strings.NewReader(src), "Fixture")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	decls := parsed.Decls
	byName := make(map[string]Decl)
	for _, d := range decls {
		byName[d.Name] = d
	}

	t.Run("types", func(t *testing.T) {
		tests := []struct {
			fn      string
			params  []string
			results []string
		}{
			{"add", []string{"Swift.Int", "Swift.Int"}, []string{"Swift.Int"}},
			{"returnDouble", []string{"Swift.Double", "Swift.Double"}, []string{"Swift.Double"}},
			{"processSIMD", []string{"Swift.SIMD4<Swift.Float>"}, []string{"Swift.SIMD4<Swift.Float>"}},
			// One generic argument, not two: the comma is nested.
			{"pairs", []string{"Swift.Dictionary<Swift.String, Swift.Int>"}, []string{"Swift.Int"}},
			// A tuple result is one type per register-carried element.
			{"makeTwoTuple", []string{"Swift.Int", "Swift.Int"}, []string{"Swift.Int", "Swift.Int"}},
			{"withDefault", []string{"Swift.Int"}, []string{"Swift.Int"}},
			{"mutate", []string{"Swift.Int"}, nil},
		}
		for _, tt := range tests {
			d, ok := byName[tt.fn]
			if !ok {
				t.Errorf("%s: not parsed", tt.fn)
				continue
			}
			var got []string
			for _, p := range d.Params {
				got = append(got, p.Type)
			}
			if !slices.Equal(got, tt.params) {
				t.Errorf("%s params = %q, want %q", tt.fn, got, tt.params)
			}
			if !slices.Equal(d.Results, tt.results) {
				t.Errorf("%s results = %q, want %q", tt.fn, d.Results, tt.results)
			}
		}
	})

	t.Run("classify", func(t *testing.T) {
		want := map[string]Verdict{
			"add":          VerdictDirect,
			"makeTwoTuple": VerdictDirect,
			// A Dictionary keyed by String is no more constructible
			// than a String is.
			"pairs":             VerdictUnmeasured,
			"returnDouble":      VerdictDirect,
			"processSIMD":       VerdictDirect,
			"mixIntDoubleFloat": VerdictDirect,
			"optDouble":         VerdictUnsupportedType,
		}
		for fn, verdict := range want {
			d, ok := byName[fn]
			if !ok {
				t.Errorf("%s: not parsed", fn)
				continue
			}
			Classify(&d, 0)
			if d.Verdict != verdict {
				t.Errorf("%s verdict = %q (%s), want %q", fn, d.Verdict, d.Reason, verdict)
			}
		}
	})
}

func TestGenericSignatureVersusGenericType(t *testing.T) {
	// A type parameter on the declaration makes it generic. A concrete
	// generic type in a parameter does not, and reading it as one hid the
	// real reason SIMD declarations were refused before their register
	// placement was measured.
	const src = `public func genericIdentity<T>(_ val: T) -> T
public func processSIMD(_ v: Swift.SIMD4<Swift.Float>) -> Swift.SIMD4<Swift.Float>
public func pairs(_ m: Swift.Dictionary<Swift.String, Swift.Int>) -> Swift.Int
`
	parsed, err := Parse(strings.NewReader(src), "Fixture")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	decls := parsed.Decls
	want := map[string]Verdict{
		"genericIdentity": VerdictGeneric,
		"processSIMD":     VerdictDirect,
		"pairs":           VerdictUnmeasured,
	}
	for _, d := range decls {
		w, ok := want[d.Name]
		if !ok {
			t.Errorf("unexpected decl %q", d.Name)
			continue
		}
		Classify(&d, 0)
		if d.Verdict != w {
			t.Errorf("%s verdict = %q (%s), want %q", d.Name, d.Verdict, d.Reason, w)
		}
		delete(want, d.Name)
	}
	for name := range want {
		t.Errorf("%s: not parsed", name)
	}
}

// TestParseEnumCases checks that an enum's cases are read off the lines inside
// its braces, in declaration order, and that a case with an associated value
// keeps its payload. The order is the ABI order, so a reordering here would be
// a different calling convention rather than a cosmetic change.
func TestParseEnumCases(t *testing.T) {
	const src = `// swift-interface-format-version: 1.0
@frozen public enum Tri : Swift.Int {
  case alpha, beta, gamma
  public init?(rawValue: Swift.Int)
}
public enum Choice {
  case one
  case pair(Swift.Int, Swift.Int)
}
@frozen public enum Empty {
}
public struct NotAnEnum {
  public var a: Swift.Int
}
`
	parsed, err := Parse(strings.NewReader(src), "Fixture")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	cases := make(map[string][]string)
	for _, d := range parsed.Decls {
		if d.Kind == KindEnum {
			cases[d.Name] = d.Cases
		}
	}
	tests := []struct {
		name string
		want []string
	}{
		{"Tri", []string{"alpha", "beta", "gamma"}},
		{"Choice", []string{"one", "pair(Swift.Int, Swift.Int)"}},
		{"Empty", nil},
	}
	for _, tt := range tests {
		got, ok := cases[tt.name]
		if !ok {
			t.Errorf("enum %s was not parsed", tt.name)
			continue
		}
		if strings.Join(got, "|") != strings.Join(tt.want, "|") {
			t.Errorf("enum %s cases = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestParseEnumIndirect is the tooth for Decl.Indirect.
//
// The two enums here are what the fixture's B3fList and B3aPayload are, and
// before this field existed they parsed to the SAME thing: kind enum, one
// payload case, attributes [@frozen]. A reader could not tell a payload whose
// layout depends on spare bits from one that is behind a box, so swiftgen gave
// both the same refusal -- correctly, on a model that had thrown the
// difference away.
//
// Both directions are asserted. A field hardcoded to true would satisfy the
// first case alone, and that mutation is the one worth catching: it would make
// every payload enum look boxed.
func TestParseEnumIndirect(t *testing.T) {
	const src = `// swift-interface-format-version: 1.0
@frozen indirect public enum Boxed {
  case end
  case node(Swift.Int, Fixture.Boxed)
}
@frozen public enum Direct {
  case empty
  case value(Swift.Int)
}
public enum NoPayload {
  case one
  case two
}
public struct Indirection {
  public var a: Swift.Int
}
`
	parsed, err := Parse(strings.NewReader(src), "Fixture")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	got := make(map[string]bool)
	kinds := make(map[string]DeclKind)
	for _, d := range parsed.Decls {
		if d.Scope == ScopeTopLevel {
			got[d.Name] = d.Indirect
			kinds[d.Name] = d.Kind
		}
	}

	// The control, asserted first: a parser that read none of these
	// declarations would satisfy every "want false" below by never
	// recording them at all.
	for _, name := range []string{"Boxed", "Direct", "NoPayload", "Indirection"} {
		if _, ok := kinds[name]; !ok {
			t.Fatalf("control: %s was not parsed at all, so this test cannot say anything "+
				"about the indirect modifier: %v", name, kinds)
		}
	}

	for _, tt := range []struct {
		name string
		want bool
		why  string
	}{
		{"Boxed", true, "declared indirect, so its payload is boxed"},
		{"Direct", false, "a payload case, but not indirect: its layout depends on spare bits"},
		{"NoPayload", false, "no payload at all"},
		// A struct whose NAME contains the word. Indirect is read as a
		// keyword rather than as a substring, and this is the case that
		// separates the two.
		{"Indirection", false, "a struct whose name merely begins with the word"},
	} {
		if got[tt.name] != tt.want {
			t.Errorf("%s.Indirect = %v, want %v: %s", tt.name, got[tt.name], tt.want, tt.why)
		}
	}
}

func TestNonClientVisibleParentRefusal(t *testing.T) {
	const src = `
final internal class __DataStorage : @unchecked Swift.Sendable {
  public static var maxSize: Swift.Int { get }
}
public final class VisibleClass {
  public static var count: Swift.Int { get }
}
internal struct InternalStruct {
  public static var v: Swift.Int { get }
}
`
	parsed, err := Parse(strings.NewReader(src), "Foundation")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	for _, d := range parsed.Decls {
		if d.Kind != KindVar || !d.IsStatic {
			continue
		}
		Classify(&d, 0)
		switch d.ParentType {
		case "__DataStorage":
			if d.ParentPublic {
				t.Errorf("__DataStorage ParentPublic = true, want false")
			}
			if d.Verdict != VerdictUnsupportedShape {
				t.Errorf("__DataStorage.maxSize Verdict = %v, want %v", d.Verdict, VerdictUnsupportedShape)
			}
			wantReason := "parent type __DataStorage is not client-visible"
			if d.Reason != wantReason {
				t.Errorf("__DataStorage.maxSize Reason = %q, want %q", d.Reason, wantReason)
			}
		case "InternalStruct":
			if d.ParentPublic {
				t.Errorf("InternalStruct ParentPublic = true, want false")
			}
			if d.Verdict != VerdictUnsupportedShape {
				t.Errorf("InternalStruct.v Verdict = %v, want %v", d.Verdict, VerdictUnsupportedShape)
			}
		case "VisibleClass":
			if !d.ParentPublic {
				t.Errorf("VisibleClass ParentPublic = false, want true")
			}
			if d.Verdict != VerdictDirect {
				t.Errorf("VisibleClass.count Verdict = %v, want %v (reason: %s)", d.Verdict, VerdictDirect, d.Reason)
			}
		}
	}
}

func TestBoolInOutClassification(t *testing.T) {
	for _, tt := range []struct {
		typ  string
		want Verdict
	}{
		{"Swift.Bool", VerdictDirect},
		{"Swift.Int", VerdictDirect},
		{"Swift.Int8", VerdictUnsupportedShape},
		{"Swift.Double", VerdictUnsupportedShape},
		{"Swift.Bool?", VerdictUnsupportedShape},
	} {
		t.Run(tt.typ, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader("public func edit(_ value: inout "+tt.typ+")"), "Fixture")
			if err != nil || len(parsed.Decls) != 1 {
				t.Fatalf("parse: %v, %#v", err, parsed)
			}
			d := parsed.Decls[0]
			Classify(&d, 0)
			if d.Verdict != tt.want {
				t.Fatalf("%s: %s (%s), want %s", tt.typ, d.Verdict, d.Reason, tt.want)
			}
		})
	}
}

func TestBoolInOutResultRemainsRefused(t *testing.T) {
	parsed, err := Parse(strings.NewReader("public func answer(_ value: inout Swift.Bool) -> Swift.Int"), "Fixture")
	if err != nil || len(parsed.Decls) != 1 {
		t.Fatalf("parse: %v", err)
	}
	d := parsed.Decls[0]
	Classify(&d, 0)
	if d.Verdict != VerdictUnsupportedShape {
		t.Fatalf("unqualified Bool result composition admitted: %s (%s)", d.Verdict, d.Reason)
	}
}
