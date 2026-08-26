package swiftinterface

import (
	"strings"
	"testing"
)

// want states what one declaration a snippet produced must look like. Only the
// fields the scope work decides are stated; Name identifies the declaration,
// and is empty for the kinds Parse records no name for.
type want struct {
	name      string
	scope     ScopeKind
	scopeName string
	verdict   Verdict
}

// TestScope is the gate on the scope tracker. Every snippet is a shape a real
// .swiftinterface contains or a shape chosen to defeat a brace counter, and
// every expectation names the scope Parse must read and the verdict Classify
// must reach from it. The refusals are the point: a member of an actor read as
// top level is not a missing answer but a wrong one.
func TestScope(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []want
	}{
		{
			name: "actorMemberIsIsolated",
			src: `public actor CLMonitor {
public func add(_ x: Swift.Int) -> Swift.Int
}
public func free(_ x: Swift.Int) -> Swift.Int`,
			want: []want{
				{"add", ScopeActor, "CLMonitor", VerdictActorIsolated},
				{"free", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			// A type nested in an actor is not itself isolated. The
			// tracker reports it as isolated anyway, which over-refuses
			// in the safe direction; pinned here so the choice is not
			// mistaken for an accident.
			name: "typeNestedInActorIsRefusedToo",
			src: `public actor A {
public struct S {
public func f() -> Swift.Int
}
}`,
			want: []want{
				{"S", ScopeActor, "A", VerdictActorIsolated},
				{"f", ScopeActor, "A", VerdictActorIsolated},
			},
		},
		{
			name: "extensionMemberIsRefused",
			src: `extension System.FilePath {
public func length() -> Swift.Int
}
public func free() -> Swift.Int`,
			want: []want{
				{"length", ScopeExtension, "System.FilePath", VerdictUnsupportedShape},
				{"free", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			name: "extensionWithConformanceAndWhereClause",
			src: `extension Swift.BidirectionalCollection : Foo where Self.SubSequence == Swift.Substring {
public func at(_ i: Swift.Int) -> Swift.Int
}`,
			want: []want{
				{"at", ScopeExtension, "Swift.BidirectionalCollection", VerdictUnsupportedShape},
			},
		},
		{
			name: "extensionInsideExtension",
			src: `extension A {
extension B {
public func f() -> Swift.Int
}
public func g() -> Swift.Int
}
public func h() -> Swift.Int`,
			want: []want{
				{"f", ScopeExtension, "B", VerdictUnsupportedShape},
				{"g", ScopeExtension, "A", VerdictUnsupportedShape},
				{"h", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			name: "actorInsideExtensionStillIsolates",
			src: `extension A {
public actor Inner {
public func f() -> Swift.Int
}
}`,
			want: []want{
				{"f", ScopeActor, "Inner", VerdictActorIsolated},
			},
		},
		{
			// Found by FuzzScope: the innermost frame is a type body,
			// but the symbol still sits in an extension's context, so
			// the extension outranks it.
			name: "typeNestedInExtension",
			src: `extension A {
public struct S {
public func f() -> Swift.Int
}
}
public func g() -> Swift.Int`,
			want: []want{
				{"S", ScopeExtension, "A", VerdictUnsupportedShape},
				{"f", ScopeExtension, "A", VerdictUnsupportedShape},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			name: "typeBodyMemberIsUnchanged",
			src: `public struct S {
public func f() -> Swift.Int
}`,
			want: []want{
				{"S", ScopeTopLevel, "", VerdictDirect},
				{"f", ScopeType, "S", VerdictDirect},
			},
		},
		{
			// A brace inside a string literal opens nothing. Counting
			// it would put every following declaration one scope deep
			// and never let the actor close.
			name: "braceInStringLiteral",
			src: `public actor A {
@available(*, deprecated, message: "use } instead of {")
public func f() -> Swift.Int
}
public func g() -> Swift.Int`,
			want: []want{
				{"f", ScopeActor, "A", VerdictActorIsolated},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			name: "escapedQuoteDoesNotEndTheString",
			src: `extension A {
@available(*, message: "a \" } b")
public func f() -> Swift.Int
}
public func g() -> Swift.Int`,
			want: []want{
				{"f", ScopeExtension, "A", VerdictUnsupportedShape},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			name: "braceInBlockComment",
			src: `public actor A {
/* a } and a { */
public func f() -> Swift.Int
}
public func g() -> Swift.Int`,
			want: []want{
				{"f", ScopeActor, "A", VerdictActorIsolated},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			name: "multiLineBlockCommentHidesADeclaration",
			src: `public actor A {
/* public func hidden() -> Swift.Int
} */
public func f() -> Swift.Int
}
public func g() -> Swift.Int`,
			want: []want{
				{"f", ScopeActor, "A", VerdictActorIsolated},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			name: "braceInLineComment",
			src: `public actor A { // opens {
public func f() -> Swift.Int
}
public func g() -> Swift.Int`,
			want: []want{
				{"f", ScopeActor, "A", VerdictActorIsolated},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			// An inlinable body is printed into the interface. Its
			// contents are not declarations of the enclosing scope,
			// and reading them as such is how "var clone = self"
			// became a bindable top-level declaration.
			name: "functionBodyIsNotDeclarations",
			src: `@inlinable public func outer() -> Swift.Int {
var clone = self
return clone
}
public func g() -> Swift.Int`,
			// SUPERSEDED PREDICTION, kept beside its refutation:
			// this case originally wanted
			//   {"clone", ScopeUnknown, "", VerdictUnsupportedShape}
			// between the two real declarations — i.e. that the body
			// line becomes a declaration at unknown scope. That
			// expectation was WRONG and is what the brace-tracker fix
			// refuted: a statement inside a printed body is the
			// declaration's own text and is not a declaration at all,
			// at any scope. Reporting it as unknown-scope is what put
			// 306 invented decls in SwiftUI's parse. It is now dropped.
			want: []want{
				{"outer", ScopeTopLevel, "", VerdictInlinable},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			name: "computedPropertyBodyIsNotDeclarations",
			src: `public struct S {
public var x: Swift.Int {
var scratch = 0
get
}
public func f() -> Swift.Int
}`,
			// SUPERSEDED PREDICTION, kept beside its refutation:
			// this case originally wanted
			//   {"scratch", ScopeUnknown, "", VerdictUnsupportedShape}
			// between the two real declarations — i.e. that the body
			// line becomes a declaration at unknown scope. That
			// expectation was WRONG and is what the brace-tracker fix
			// refuted: a statement inside a printed body is the
			// declaration's own text and is not a declaration at all,
			// at any scope. Reporting it as unknown-scope is what put
			// 306 invented decls in SwiftUI's parse. It is now dropped.
			want: []want{
				{"S", ScopeTopLevel, "", VerdictDirect},
				{"x", ScopeType, "S", VerdictUnmeasured},
				{"f", ScopeType, "S", VerdictDirect},
			},
		},
		{
			// One line, balanced: the accessor block opens and closes
			// before the next declaration, so nothing after it moves.
			name: "singleLineAccessorBlock",
			src: `public actor A {
public var x: Swift.Int { get }
public func f() -> Swift.Int
}
public func g() -> Swift.Int`,
			want: []want{
				{"x", ScopeActor, "A", VerdictActorIsolated},
				{"f", ScopeActor, "A", VerdictActorIsolated},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			// A closing brace with nothing open means the counter and
			// the file disagree about the nesting. Every scope after it
			// is a guess, so the rest of the file is refused.
			name: "unbalancedCloseGivesUp",
			src: `}
public func f() -> Swift.Int
public actor A {
public func g() -> Swift.Int
}`,
			want: []want{
				{"f", ScopeUnknown, "", VerdictUnsupportedShape},
				{"g", ScopeUnknown, "", VerdictUnsupportedShape},
			},
		},
		{
			// A body that never closes leaves every later declaration
			// inside it, which is the truth about the text as given.
			name: "unclosedActorBody",
			src: `public actor A {
public func f() -> Swift.Int
public func g() -> Swift.Int`,
			want: []want{
				{"f", ScopeActor, "A", VerdictActorIsolated},
				{"g", ScopeActor, "A", VerdictActorIsolated},
			},
		},
		{
			// A single-quoted literal cannot span a line in Swift, so
			// one that does means the counter misread the text.
			name: "unterminatedStringGivesUp",
			src: `public func f(_ x: Swift.Int = "oops) -> Swift.Int
public func g() -> Swift.Int`,
			want: []want{
				{"f", ScopeUnknown, "", VerdictUnsupportedShape},
				{"g", ScopeUnknown, "", VerdictUnsupportedShape},
			},
		},
		{
			name: "multiLineStringSpansLines",
			src: `public actor A {
@available(*, message: """
} not a brace {
""")
public func f() -> Swift.Int
}
public func g() -> Swift.Int`,
			want: []want{
				{"f", ScopeActor, "A", VerdictActorIsolated},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			name: "rawStringDelimiters",
			src: `public actor A {
@available(*, message: #"a \" } b"#)
public func f() -> Swift.Int
}
public func g() -> Swift.Int`,
			want: []want{
				{"f", ScopeActor, "A", VerdictActorIsolated},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			// Two scopes opened on one line. S really is inside A,
			// but reading that would mean reading nesting through a
			// line rather than between lines. Both S, which stands
			// after the brace on its own line, and everything inside
			// the scope it opens come out unread and refused.
			name: "twoScopesOnOneLine",
			src: `extension A { public struct S {
public func f() -> Swift.Int
}
}
public func g() -> Swift.Int`,
			want: []want{
				{"S", ScopeUnknown, "", VerdictUnsupportedShape},
				{"f", ScopeUnknown, "", VerdictUnsupportedShape},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
		{
			// "AnyClass" is not the keyword "class", and the keyword
			// that opens the brace is the one that comes first: a
			// function body, not a class body.
			name: "keywordInsideAnIdentifier",
			src: `public func f(_ c: Swift.AnyClass) -> Swift.Int {
var x = 0
}
public func g() -> Swift.Int`,
			// SUPERSEDED PREDICTION, kept beside its refutation:
			// this case originally wanted
			//   {"x", ScopeUnknown, "", VerdictUnsupportedShape}
			// between the two real declarations — i.e. that the body
			// line becomes a declaration at unknown scope. That
			// expectation was WRONG and is what the brace-tracker fix
			// refuted: a statement inside a printed body is the
			// declaration's own text and is not a declaration at all,
			// at any scope. Reporting it as unknown-scope is what put
			// 306 invented decls in SwiftUI's parse. It is now dropped.
			want: []want{
				{"f", ScopeTopLevel, "", VerdictDirect},
				{"g", ScopeTopLevel, "", VerdictDirect},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader(tt.src+"\n"), "Test")
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			decls := parsed.Decls
			if len(decls) != len(tt.want) {
				for _, d := range decls {
					t.Logf("got %s %q scope %q %q", d.Kind, d.Name, d.Scope, d.ScopeName)
				}
				t.Fatalf("Parse produced %d decls, want %d", len(decls), len(tt.want))
			}
			for i := range decls {
				d := &decls[i]
				Classify(d, 0)
				w := tt.want[i]
				if d.Name != w.name {
					t.Errorf("decl %d name = %q, want %q", i, d.Name, w.name)
				}
				if d.Scope != w.scope || d.ScopeName != w.scopeName {
					t.Errorf("decl %d (%q) scope = %q %q, want %q %q",
						i, d.Name, d.Scope, d.ScopeName, w.scope, w.scopeName)
				}
				if d.Verdict != w.verdict {
					t.Errorf("decl %d (%q) verdict = %q (%s), want %q",
						i, d.Name, d.Verdict, d.Reason, w.verdict)
				}
			}
		})
	}
}

// TestHeaderFrame states what a line's first opening brace opens. The tracker
// is only as honest as this: a line read as opening a type body when it opens a
// function body puts every declaration inside it at the wrong scope.
func TestHeaderFrame(t *testing.T) {
	tests := []struct {
		line string
		kind ScopeKind
		name string
	}{
		{"public actor CLMonitor {", ScopeActor, "CLMonitor"},
		{"extension System.FilePath {", ScopeExtension, "System.FilePath"},
		{"extension Foo : Bar {", ScopeExtension, "Foo"},
		{"extension Foo where T == Swift.Int {", ScopeExtension, "Foo"},
		{"public struct S {", ScopeType, "S"},
		{"final public class C : NSObject {", ScopeType, "C"},
		{"public enum E {", ScopeType, "E"},
		{"public protocol P {", ScopeType, "P"},
		// An extension of an actor is an extension, not an actor: the
		// first keyword on the line wins.
		{"extension MyActor {", ScopeExtension, "MyActor"},
		// A function body, not a class body.
		{"public func f(_ c: Swift.AnyClass) -> Swift.Int {", ScopeUnknown, ""},
		{"public func makeStruct() -> S {", ScopeUnknown, ""},
		{"public var x: Swift.Int {", ScopeUnknown, ""},
		{"public subscript(i: Swift.Int) -> Swift.Float {", ScopeUnknown, ""},
		{"if x > 0 {", ScopeUnknown, ""},
		{"{", ScopeUnknown, ""},
	}
	for _, tt := range tests {
		f := headerFrame(tt.line)
		if f.kind != tt.kind || f.name != tt.name {
			t.Errorf("headerFrame(%q) = %q %q, want %q %q", tt.line, f.kind, f.name, tt.kind, tt.name)
		}
	}
}

func TestParsePropertyMetadata(t *testing.T) {
	parsed, err := Parse(strings.NewReader(`public struct S {
public final var value: Swift.Int { get set }
}
`), "Test")
	if err != nil {
		t.Fatal(err)
	}
	decls := parsed.Decls
	if len(decls) != 2 {
		t.Fatalf("Parse returned %d declarations, want 2", len(decls))
	}
	d := decls[1]
	if d.Kind != KindVar || d.Name != "value" || len(d.Results) != 1 || d.Results[0] != "Swift.Int" {
		t.Fatalf("property = %+v", d)
	}
	if !d.IsFinal || d.ParentType != "S" || d.ParentKind != KindStruct {
		t.Fatalf("property parent/finality = %+v", d)
	}
	if strings.Join(d.Accessors, ",") != "get,set" {
		t.Fatalf("accessors = %v, want get,set", d.Accessors)
	}
}

// TestSkipString states where a string literal ends, since a brace counter that
// reads a literal's end wrongly counts the braces inside it.
func TestSkipString(t *testing.T) {
	tests := []struct {
		in string
		// end is the index just past the literal starting at 0, or -1
		// to mean the tracker must give up on the file.
		end int
		// delim is the closing delimiter left open for the next line.
		delim string
	}{
		{`"ab"cd`, 4, ""},
		{`""x`, 2, ""},
		{`"a\"b"z`, 6, ""},
		{`"a\\"z`, 5, ""},
		{`#"a " b"#z`, 9, ""},
		{`##"a "# b"##z`, 12, ""},
		{`"""a"""z`, 7, ""},
		{`"unterminated`, -1, ""},
		{`#"unterminated"`, -1, ""},
		{`"""opens`, 8, `"""`},
		{`#"""opens`, 9, `"""#`},
		// Not a literal at all: a compilation directive.
		{`#if compiler(>=5.3)`, 0, ""},
	}
	for _, tt := range tests {
		var tr scopeTracker
		got := tr.skipString(tt.in, 0)
		if tt.end == -1 {
			if !tr.lost {
				t.Errorf("skipString(%q) = %d, want the tracker to give up", tt.in, got)
			}
			continue
		}
		if tr.lost {
			t.Errorf("skipString(%q) gave up, want %d", tt.in, tt.end)
			continue
		}
		if got != tt.end || tr.strDelim != tt.delim {
			t.Errorf("skipString(%q) = %d, delim %q; want %d, delim %q",
				tt.in, got, tr.strDelim, tt.end, tt.delim)
		}
	}
}

// TestInOutParameterRefused covers a hazard that is invisible in the recorded
// type. Parse trims the inout spelling, so the parameter reads as Swift.Int and
// passes every type check below it; without the modifier recorded, an inout
// function reaches the direct verdict and a generator binds it as though the
// value travelled in a register. The callee dereferences whatever integer it is
// handed.
//
// B4 changed what the answer to that hazard is, not whether there is one. The
// first two rows wanted VerdictUnsupportedShape until B4 measured the caller's
// storage; they want VerdictDirect now, and what keeps the hazard closed is
// that Param.InOut is still recorded and the generated binding still passes an
// address — gated by the "inout argument passed as the value instead of its
// address" mutation, which faults. The rows are kept rather than replaced
// because the parse fact they rest on is the same one: if Parse stopped
// recording the modifier, the last two rows below would go green while naming
// pointees whose storage nothing measured. See "## Changed expectations" in the
// B4 record.
func TestInOutParameterRefused(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want Verdict
	}{
		{
			name: "inout parameter, value result",
			src:  "public func bump(_ v: inout Swift.Int) -> Swift.Int",
			want: VerdictDirect,
		},
		{
			name: "inout parameter, void result",
			src:  "public func bump(_ v: inout Swift.Int)",
			want: VerdictDirect,
		},
		{
			// A narrower integer is refused by name. The callee
			// writes only its own bytes, so what the rest of the
			// word holds after the call is whatever the caller left
			// there, and no fixture answered that.
			name: "inout parameter of a sub-word integer",
			src:  "public func bump(_ v: inout Swift.Int32)",
			want: VerdictUnsupportedShape,
		},
		{
			// This wanted VerdictUnsupportedShape until B4, on the
			// reasoning that assigning through the address destroys
			// the old value and that destroy has to happen exactly
			// once. The reasoning held; the conclusion did not. The
			// destroy happens exactly once precisely BECAUSE this
			// layer stops refusing: a nominal type of the module is
			// passed to the generator, which hands the callee the
			// handle's own storage rather than a copy, so there is
			// one value at one address with one owner.
			//
			// This layer cannot answer the question anyway. Whether
			// the type is resilient, and whether its initializer is
			// bound, are facts about the built image that a printed
			// interface line does not carry. Refusing here was
			// answering a question this package cannot see.
			name: "inout parameter of a nominal type",
			src:  "public func bump(_ v: inout mp.Holder)",
			want: VerdictDirect,
		},
		{
			name: "ordinary parameter stays direct",
			src:  "public func bump(_ v: Swift.Int) -> Swift.Int",
			want: VerdictDirect,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader(tt.src), "mp")
			if err != nil {
				t.Fatal(err)
			}
			decls := parsed.Decls
			if len(decls) != 1 {
				t.Fatalf("parsed %d declarations, want 1", len(decls))
			}
			Classify(&decls[0], 0)
			if got := decls[0].Verdict; got != tt.want {
				t.Errorf("verdict = %s (%s), want %s", got, decls[0].Reason, tt.want)
			}
		})
	}
}

func TestParseNestedNominalAndInheritanceKind(t *testing.T) {
	parsed, err := Parse(strings.NewReader(`public struct Outer {
public struct Value : Sendable {
public func get() -> Swift.Int
}
}
public class Base : NSObject {
public func get() -> Swift.Int
}
`), "Test")
	if err != nil {
		t.Fatal(err)
	}
	var value, base *Decl
	for i := range parsed.Decls {
		d := &parsed.Decls[i]
		if d.Name == "get" && d.ParentType == "Outer.Value" {
			value = d
		}
		if d.Name == "get" && d.ParentType == "Base" {
			base = d
		}
	}
	if value == nil || !value.ParentHasInheritance || value.ParentHasClassInheritance {
		t.Fatalf("nested conformance member = %+v", value)
	}
	if base == nil || !base.ParentHasInheritance || !base.ParentHasClassInheritance {
		t.Fatalf("class superclass member = %+v", base)
	}
}
