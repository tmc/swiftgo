package swiftinterface

import (
	"strings"
	"testing"
)

// find returns the one declaration named name, or fails. Every test below
// names the declarations it checks, so a declaration Parse dropped fails here
// rather than passing as a zero value. An initializer carries no name — its
// identity is its labels — so "init" selects it by kind.
func find(t *testing.T, decls []Decl, name string) Decl {
	t.Helper()
	var out []Decl
	for _, d := range decls {
		if d.Name == name || (name == "init" && d.Kind == KindInit) {
			out = append(out, d)
		}
	}
	if len(out) != 1 {
		t.Fatalf("declarations named %q = %d, want 1", name, len(out))
	}
	return out[0]
}

// TestE1ExtensionSubjectAcceptsBothQualifiedSpellings reads the same extension
// header written the two ways the two compilers print it. The MacOSX27.0.sdk
// interfaces write "Module::Type" — 1,216 extension subjects of 1,216, none
// unqualified — and swiftc 6.3.3 prints the same header back as "Module.Type".
// Recognizing only the first spelling did not refuse the second: it read the
// subject as unqualified with the module glued onto the nominal, so
// "swiftfixture.E1xHost" became a nominal of that name that matches no
// declaration, and every extension of every locally compiled interface
// resolved to "extension target is not module-qualified".
func TestE1ExtensionSubjectAcceptsBothQualifiedSpellings(t *testing.T) {
	for _, spelling := range []string{"CoreAIRuntime::AIModel", "CoreAIRuntime.AIModel"} {
		src := "extension " + spelling + " {\n  public func loadFunction(named: Swift.String) -> Swift.Int\n}\n"
		parsed, err := Parse(strings.NewReader(src), "CoreAIDelegates")
		if err != nil {
			t.Fatal(err)
		}
		d := find(t, parsed.Decls, "loadFunction")
		if !d.ExtensionQualified || d.ExtensionModule != "CoreAIRuntime" || d.ExtensionNominal != "AIModel" {
			t.Errorf("extension %s: qualified=%v module=%q nominal=%q, want true CoreAIRuntime AIModel",
				spelling, d.ExtensionQualified, d.ExtensionModule, d.ExtensionNominal)
		}
	}
}

// TestE1ExtensionScopeNameAcceptsBothQualifiedSpellings holds the half of the
// same rule that splitExtensionSubject does not reach. ScopeName is read by
// headerName, straight off the header line, and it is what names the extension
// in a refusal reason. Reading only to the first ':' cut "Module::Type" down to
// "Module", so on an interface printed by Swift 6.4 every extension member of
// swiftfixture was refused as a "member of extension swiftfixture" — one label
// for six different extended types, and none of them the type extended.
//
// The conformance clause is varied because it is a second ':' on the same line:
// the subject must end at the clause's colon and run through the separator's.
func TestE1ExtensionScopeNameAcceptsBothQualifiedSpellings(t *testing.T) {
	for _, subject := range []string{
		"CoreAIRuntime::AIModel",
		"CoreAIRuntime.AIModel",
		"CoreAIRuntime::AIModel : CoreAIRuntime::Loadable",
		"CoreAIRuntime.AIModel : CoreAIRuntime.Loadable",
	} {
		src := "extension " + subject + " {\n  public func loadFunction(named: Swift.String) -> Swift.Int\n}\n"
		parsed, err := Parse(strings.NewReader(src), "CoreAIDelegates")
		if err != nil {
			t.Fatal(err)
		}
		d := find(t, parsed.Decls, "loadFunction")
		if d.ScopeName != "CoreAIRuntime.AIModel" {
			t.Errorf("extension %s: ScopeName = %q, want %q", subject, d.ScopeName, "CoreAIRuntime.AIModel")
		}
	}
}

// TestE1ExtensionSubjectSplitsAtTheFirstSeparator holds the rule that decides
// what a dotted subject means. A nested type is printed with its module first
// and its enclosing type after — "swiftfixture.Outer.Inner" — so the module is
// what stands before the first separator and the nominal is everything after
// it. Splitting at the last would name the module "swiftfixture.Outer".
func TestE1ExtensionSubjectSplitsAtTheFirstSeparator(t *testing.T) {
	for _, tt := range []struct {
		subject         string
		qualified       bool
		module, nominal string
	}{
		{"CoreAIRuntime::AIModel", true, "CoreAIRuntime", "AIModel"},
		{"CoreAIRuntime.AIModel", true, "CoreAIRuntime", "AIModel"},
		{"swiftfixture.Outer.Inner", true, "swiftfixture", "Outer.Inner"},
		{"AIModel", false, "", "AIModel"},
	} {
		qualified, module, nominal := splitExtensionSubject(tt.subject)
		if qualified != tt.qualified || module != tt.module || nominal != tt.nominal {
			t.Errorf("splitExtensionSubject(%q) = %v %q %q, want %v %q %q",
				tt.subject, qualified, module, nominal, tt.qualified, tt.module, tt.nominal)
		}
	}
}

// e1AIModelSrc is the CoreAIDelegates shape, reduced to its load-bearing part:
// three extension blocks on one extended type in one file, of which exactly one
// carries @_originallyDefinedIn. Both manglings ship side by side out of
// CoreAIDelegates, so an override resolved by extended type, or by file, gets
// one half of AIModel wrong in one direction and the other half wrong in the
// other. The two spellings of the subject are mixed deliberately: they name the
// same declaration and must not change the answer.
const e1AIModelSrc = `
extension CoreAIRuntime::AIModel {
  public init(contentsOf: Foundation.URL)
}
extension CoreAIRuntime.AIModel {
  public func plain() -> Swift.Int
}
@available(macOS 27.0, *)
@_originallyDefinedIn(module: "CoreAIRuntime", macOS 27.0)
extension CoreAIRuntime::AIModel {
  public func loadFunction(named: Swift.String) -> Swift.Int
}
public func afterTheBlock() -> Swift.Int
`

// TestE1OverrideBelongsToTheBlock is the sharpest of these. The declaring
// module and the mangling module are separate facts and the second is a
// property of the block: two members of the same extended type in the same
// file come out with different mangling modules, and the one carrying no
// attribute keeps the module the file was parsed as. A parser that carried the
// attribute on the (file, extended type) pair would report one value for both.
func TestE1OverrideBelongsToTheBlock(t *testing.T) {
	parsed, err := Parse(strings.NewReader(e1AIModelSrc), "CoreAIDelegates")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name                          string
		wantMangling, wantExtMangling string
		wantClauses                   int
	}{
		{"init", "CoreAIDelegates", "CoreAIDelegates", 0},
		{"plain", "CoreAIDelegates", "CoreAIDelegates", 0},
		{"loadFunction", "CoreAIRuntime", "CoreAIRuntime", 1},
		{"afterTheBlock", "CoreAIDelegates", "", 0},
	} {
		d := find(t, parsed.Decls, tt.name)
		if d.Module != "CoreAIDelegates" {
			t.Errorf("%s: declaring module = %q, want CoreAIDelegates", tt.name, d.Module)
		}
		if d.ManglingModule != tt.wantMangling {
			t.Errorf("%s: mangling module = %q, want %q", tt.name, d.ManglingModule, tt.wantMangling)
		}
		if d.ExtensionManglingModule != tt.wantExtMangling {
			t.Errorf("%s: extension mangling module = %q, want %q", tt.name, d.ExtensionManglingModule, tt.wantExtMangling)
		}
		if len(d.OriginallyDefinedIn) != tt.wantClauses {
			t.Errorf("%s: @_originallyDefinedIn clauses = %d, want %d", tt.name, len(d.OriginallyDefinedIn), tt.wantClauses)
		}
		if d.ManglingModuleUnread {
			t.Errorf("%s: mangling module reported unread", tt.name)
		}
	}
	// The same fact stated as the falsifiable form: an assertion that the
	// mangling module is not the parsed file's passes on the non-override
	// members too, because they are extensions of CoreAIRuntime either way.
	// What separates a correct parser from one that resolves the override by
	// extended type is that these two disagree.
	if a, b := find(t, parsed.Decls, "plain"), find(t, parsed.Decls, "loadFunction"); a.ManglingModule == b.ManglingModule {
		t.Errorf("two blocks on %s both mangle in %q; the override is a property of the block", a.ExtensionNominal, a.ManglingModule)
	}
}

// TestE1ExtendedTypeModuleIsNotTheExtensionManglingModule keeps the two module
// facts an extension member carries apart. ExtensionModule is the module the
// extended type is declared in and ExtensionManglingModule is the module the
// block is mangled in; whether the member's symbol carries an extension-context
// component at all is decided by comparing them, and collapsing them into one
// field makes that comparison unwritable.
func TestE1ExtendedTypeModuleIsNotTheExtensionManglingModule(t *testing.T) {
	const src = `
@available(macOS 15.0, *)
@_originallyDefinedIn(module: "E1xMoved", macOS 15.0)
extension swiftfixture.E1xHost {
  public func e1xMovedMember() -> Swift.Int
}
@available(macOS 15.0, *)
@_originallyDefinedIn(module: "Foundation", macOS 15.0)
extension Foundation.UUID {
  public func e1xForeignMoved() -> Swift.Int
}
extension Foundation.UUID {
  public func e1xForeignPlain() -> Swift.Int
}
`
	parsed, err := Parse(strings.NewReader(src), "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name                       string
		wantExtended, wantMangling string
		wantDiffer                 bool
	}{
		// Measured: $s12swiftfixture7E1xHostV0B5MovedE03e1xD6MemberSiyF
		// carries the component and holds E1xMoved in it.
		{"e1xMovedMember", "swiftfixture", "E1xMoved", true},
		// Measured: $s10Foundation4UUIDV15e1xForeignMovedSiyF has no
		// component at all, and the substituted form
		// $s10Foundation4UUIDV10FoundationE15e1xForeignMovedSiyF does not
		// exist.
		{"e1xForeignMoved", "Foundation", "Foundation", false},
		// Measured: $s10Foundation4UUIDV12swiftfixtureE15e1xForeignPlainSiyF.
		{"e1xForeignPlain", "Foundation", "swiftfixture", true},
	} {
		d := find(t, parsed.Decls, tt.name)
		if d.ExtensionModule != tt.wantExtended {
			t.Errorf("%s: extended type module = %q, want %q", tt.name, d.ExtensionModule, tt.wantExtended)
		}
		if d.ExtensionManglingModule != tt.wantMangling {
			t.Errorf("%s: extension mangling module = %q, want %q", tt.name, d.ExtensionManglingModule, tt.wantMangling)
		}
		if differ := d.ExtensionModule != d.ExtensionManglingModule; differ != tt.wantDiffer {
			t.Errorf("%s: extended module and mangling module differ = %v, want %v", tt.name, differ, tt.wantDiffer)
		}
	}
}

// TestE1OverrideOnNonExtensionSubjects is the 44% the extension path does not
// cover. Of the 2,160 declarations carrying @_originallyDefinedIn in the
// MacOSX27.0.sdk interfaces, 1,216 are extensions and the rest are public
// structs, vars, classes, enums, protocols and individual members. An
// implementation that read the attribute inside the extension path alone is
// green on the block above and silent here.
func TestE1OverrideOnNonExtensionSubjects(t *testing.T) {
	const src = `
@available(macOS 15.0, iOS 18.0, tvOS 18.0, *)
@_originallyDefinedIn(module: "E1xMoved", macOS 15.0)
@_originallyDefinedIn(module: "E1xMoved", iOS 18.0)
@_originallyDefinedIn(module: "E1xMoved", tvOS 18.0)
public struct E1xMovedStruct {
  public var v: Swift.Int
  public init(v: Swift.Int)
  public func e1xMovedTwice() -> Swift.Int
}
@available(macOS 15.0, *)
@_originallyDefinedIn(module: "E1xMoved", macOS 15.0)
public func e1xMovedFree(_ x: Swift.Int) -> Swift.Int
public func e1xStays(_ x: Swift.Int) -> Swift.Int
`
	parsed, err := Parse(strings.NewReader(src), "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	// The nominal itself, and the members it takes with it: the metadata
	// $s8E1xMoved0aB6StructVN, the initializer
	// $s8E1xMoved0aB6StructV1vACSi_tcfC and the method
	// $s8E1xMoved0aB6StructV03e1xB5TwiceSiyF all name E1xMoved, and no
	// symbol of the parsed module's name exists for any of them.
	for _, name := range []string{"E1xMovedStruct", "v", "init", "e1xMovedTwice", "e1xMovedFree"} {
		d := find(t, parsed.Decls, name)
		if d.ManglingModule != "E1xMoved" {
			t.Errorf("%s: mangling module = %q, want E1xMoved", name, d.ManglingModule)
		}
		if d.Module != "swiftfixture" {
			t.Errorf("%s: declaring module = %q, want swiftfixture", name, d.Module)
		}
	}
	// A declaration after the run is not moved by it.
	if d := find(t, parsed.Decls, "e1xStays"); d.ManglingModule != "swiftfixture" || len(d.OriginallyDefinedIn) != 0 {
		t.Errorf("e1xStays: mangling module = %q with %d clauses, want swiftfixture with none",
			d.ManglingModule, len(d.OriginallyDefinedIn))
	}
}

// TestE1AttributeRunLengthIsVariable holds the rule that the run is consumed
// until the first line that is not an attribute. Measured over the same 2,160
// declarations the run is 1 attribute 39 times, 2 twelve times, 3 four hundred
// and ninety-three, 4 one thousand five hundred and twelve, and 5 one hundred
// and four: a reader expecting the five-line CoreAI shape misreads all but 104
// of them, and one expecting any other fixed count misreads the rest.
func TestE1AttributeRunLengthIsVariable(t *testing.T) {
	platforms := []string{"macOS 15.0", "iOS 18.0", "tvOS 18.0", "watchOS 11.0", "visionOS 2.0"}
	for n := 1; n <= 5; n++ {
		var b strings.Builder
		b.WriteString("@available(macOS 15.0, iOS 18.0, tvOS 18.0, watchOS 11.0, visionOS 2.0, *)\n")
		for _, p := range platforms[:n] {
			b.WriteString(`@_originallyDefinedIn(module: "E1xMoved", ` + p + ")\n")
		}
		b.WriteString("public func moved() -> Swift.Int\n")
		parsed, err := Parse(strings.NewReader(b.String()), "swiftfixture")
		if err != nil {
			t.Fatal(err)
		}
		d := find(t, parsed.Decls, "moved")
		if d.ManglingModule != "E1xMoved" {
			t.Errorf("run of %d: mangling module = %q, want E1xMoved", n, d.ManglingModule)
		}
		if len(d.OriginallyDefinedIn) != n {
			t.Fatalf("run of %d: clauses = %d", n, len(d.OriginallyDefinedIn))
		}
		for i, c := range d.OriginallyDefinedIn {
			platform, version, _ := strings.Cut(platforms[i], " ")
			if c.Module != "E1xMoved" || c.Platform != platform || c.Version != version {
				t.Errorf("run of %d, clause %d = %+v, want E1xMoved %s %s", n, i, c, platform, version)
			}
		}
	}
}

// TestE1DisagreeingClausesAreUnreadNotGuessed keeps "the override was not
// read" apart from "there is no override". A symbol names exactly one module,
// so a run naming two is a run this package cannot resolve; taking the first is
// how a wrong module reaches a mangler and resolves to a null address with no
// error, and reporting no override at all would be the same silent wrong answer
// with the declaring module in it.
func TestE1DisagreeingClausesAreUnreadNotGuessed(t *testing.T) {
	const src = `
@available(macOS 15.0, iOS 18.0, *)
@_originallyDefinedIn(module: "E1xMoved", macOS 15.0)
@_originallyDefinedIn(module: "E1xElsewhere", iOS 18.0)
public struct Split {
  public func member() -> Swift.Int
}
`
	parsed, err := Parse(strings.NewReader(src), "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Split", "member"} {
		d := find(t, parsed.Decls, name)
		if !d.ManglingModuleUnread {
			t.Errorf("%s: two clauses naming two modules were read as one answer: %q", name, d.ManglingModule)
		}
	}
}

// TestE1AttributesAloneCannotNameTheModule records why the clauses are a field
// of their own. Attributes splits a line on whitespace, so the module — a
// separate field of the clause — is dropped and every clause in a run collapses
// to the same token. The field is left as it is; this test states what it can
// and cannot answer, so that a later reader does not take it for the fact.
func TestE1AttributesAloneCannotNameTheModule(t *testing.T) {
	const src = `
@available(macOS 15.0, iOS 18.0, *)
@_originallyDefinedIn(module: "E1xMoved", macOS 15.0)
@_originallyDefinedIn(module: "E1xMoved", iOS 18.0)
public func moved() -> Swift.Int
`
	parsed, err := Parse(strings.NewReader(src), "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	d := find(t, parsed.Decls, "moved")
	for _, a := range d.Attributes {
		if strings.Contains(a, "E1xMoved") {
			t.Fatalf("Attributes = %q; this test is stale, the tokens now carry the module", d.Attributes)
		}
	}
	if got := d.ManglingModule; got != "E1xMoved" {
		t.Errorf("mangling module = %q, want E1xMoved", got)
	}
}

// TestE1ReadOriginallyDefinedIn reads the clause spellings directly, including
// the two on one line that no compiler prints but a hand-written interface may
// hold, and a clause naming no module, which is dropped rather than recorded
// with an empty one.
func TestE1ReadOriginallyDefinedIn(t *testing.T) {
	for _, tt := range []struct {
		line string
		want []OriginallyDefinedIn
	}{
		{`@_originallyDefinedIn(module: "CoreAIRuntime", macOS 27.0)`,
			[]OriginallyDefinedIn{{"CoreAIRuntime", "macOS", "27.0"}}},
		{`@_originallyDefinedIn(module: "A", macOS 15.0) @_originallyDefinedIn(module: "A", iOS 18.0)`,
			[]OriginallyDefinedIn{{"A", "macOS", "15.0"}, {"A", "iOS", "18.0"}}},
		{`@_originallyDefinedInSomethingElse(module: "A", macOS 15.0)`, nil},
		{`@_originallyDefinedIn(macOS 15.0)`, nil},
		{`@available(macOS 15.0, *)`, nil},
	} {
		got := readOriginallyDefinedIn(tt.line)
		if len(got) != len(tt.want) {
			t.Errorf("readOriginallyDefinedIn(%q) = %+v, want %+v", tt.line, got, tt.want)
			continue
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("readOriginallyDefinedIn(%q)[%d] = %+v, want %+v", tt.line, i, got[i], tt.want[i])
			}
		}
	}
}
