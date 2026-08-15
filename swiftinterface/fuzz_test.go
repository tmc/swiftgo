package swiftinterface

import (
	"strings"
	"testing"
)

// seeds are the declarations the fuzz targets start from: real lines from the
// corpus, plus shapes chosen to break the parser rather than to be valid Swift.
var seeds = []string{
	// Real lines, one per shape the corpus covers.
	"public func column(axis: Swift.Int, extremum: hvf.AxisExtremum) -> Swift.Int",
	"public func distance(from start: Swift.String.Index, to end: Swift.String.Index) -> Swift.Int",
	"public func contains(captureNamed name: Swift.String) -> Swift.Bool",
	"public func argumentCount(forFunction function: Swift.String? = nil) -> Swift.Int",
	"@nonobjc public func predictedLabelHypotheses(forTokens tokens: [Swift.String], maximumCount maxCount: Swift.Int) -> [[Swift.String : Swift.Double]]",
	"public func append(_ midiBytes: Swift.UInt8...)",
	"public func changePassword(from oldValue: Swift.String, to newValue: Swift.String) async throws",
	"@_Concurrency.MainActor @preconcurrency public var customPlaygroundQuickLook: Swift.PlaygroundQuickLook {",
	"public func withPlatformString<Result>(_ body: (Swift.UnsafePointer<System.CInterop.PlatformChar>) throws -> Result) rethrows -> Result",
	"@inlinable public func reshape(shape: [Swift.Int], source: MLCompute.MLCTensor) -> MLCompute.MLCTensor? {",
	"public func log(_ q: simd.simd_quatd) -> simd.simd_quatd",
	"public actor CLMonitor {",
	"extension System.FilePath {",

	// Shapes chosen to break the parser.
	"func f<T",
	"func f([[[[",
	"->",
	"@attr",
	"@escaping @autoclosure inout",
	"public func f(" + strings.Repeat("a: Swift.Int, ", 40) + "b: Swift.Int)",
	"public func f(a: Swift.Int) -> Swift.Int\r\npublic func g() -> Swift.Bool\r\n",
	"public func f(a: Swift.Int)\x00 -> Swift.String",
	"public func ƒ(π: Swift.Int) -> Swift.Int",
	"public func f(m: [K : [V : [W]]]) -> [A : [B : C]]",
	"public func f(x: Swift.Int = (1, 2)) -> ()",
	"public func f(cb: (Swift.Int) -> Swift.Void) -> (Swift.Int, Swift.Int)",
	"var struct class enum func init(",
	"public func f() -> Swift.Int where T : Swift.Sequence {",
	"public func (x: Swift.Int) -> Swift.Int",
	"public func f(_ v: [(a: Swift.Int, b: Swift.Int)]) -> Swift.Bool",
	"public func f(_ v: [Swift.Int : [Swift.Int]]) -> Swift.Bool",
	"public func f(:)",

	// Scope shapes: the tracker must come out of each of these either
	// right or unsure, never confidently wrong.
	"public actor CLMonitor {\npublic func add() -> Swift.Int\n}\npublic func free() -> Swift.Int",
	"extension System.FilePath {\npublic func length() -> Swift.Int\n}",
	"extension A {\nextension B {\npublic func f() -> Swift.Int\n}\n}",
	"public actor A {\n@available(*, message: \"} {\")\npublic func f() -> Swift.Int\n}",
	"}\npublic func f() -> Swift.Int",
	"public actor A {\npublic func f() -> Swift.Int",
	"public func f(_ x: Swift.Int = \"oops) -> Swift.Int",
	"public actor A {\n/* } */\npublic func f() -> Swift.Int\n}",
	"extension A { public struct S {\npublic func f() -> Swift.Int\n}\n}",
	"public actor A {\n@available(*, message: \"\"\"\n}\n\"\"\")\npublic func f() -> Swift.Int\n}",
	"{{{{{{{{",
	"}}}}}}}}",
	"#\"} \"#",
}

// FuzzParse feeds arbitrary bytes to Parse and checks the invariants a Decl
// carries no matter what produced it.
func FuzzParse(f *testing.F) {
	for _, s := range seeds {
		f.Add(s)
	}
	f.Add(strings.Join(seeds, "\n"))

	f.Fuzz(func(t *testing.T, src string) {
		parsed, err := Parse(strings.NewReader(src), "Fuzz")
		if err != nil {
			// A line longer than bufio.Scanner's buffer is the only
			// error Parse reports; it returns no decls to check.
			return
		}
		decls := parsed.Decls
		for i := range decls {
			d := &decls[i]
			if d.Module != "Fuzz" {
				t.Fatalf("Decl.Module = %q, want %q", d.Module, "Fuzz")
			}
			switch d.Kind {
			case KindStruct, KindClass, KindEnum, KindFunc, KindVar, KindInit:
			default:
				t.Fatalf("Decl.Kind = %q, not one of the declared kinds", d.Kind)
			}
			Classify(d, 0)
			// A func with no name has no symbol to mangle, so
			// calling it bindable is a claim about nothing. Parse
			// records no name for a var or an init at all, which
			// is a parser gap rather than a classification error.
			if d.Kind == KindFunc && d.Name == "" && isBindable(d.Verdict) {
				t.Fatalf("unnamed %s classified %q (%s), from %q", d.Kind, d.Verdict, d.Reason, src)
			}
			switch d.Scope {
			case ScopeTopLevel, ScopeType, ScopeActor, ScopeExtension, ScopeUnknown:
			default:
				t.Fatalf("Decl.Scope = %q, not one of the declared scopes", d.Scope)
			}
			// Input with none of the punctuation a scope is built
			// out of opens no scope. A tracker that reported one
			// anyway would refuse declarations for a reason that
			// is not in the file.
			if !strings.ContainsAny(src, "{}\"#/") && d.Scope != ScopeTopLevel {
				t.Fatalf("%s %q got scope %q %q from input with no braces: %q",
					d.Kind, d.Name, d.Scope, d.ScopeName, src)
			}
		}
	})
}

// FuzzScope states the gate the scope tracking exists for, over arbitrary
// input: whatever a .swiftinterface body contains, wrapping it in an actor or
// an extension must not leave a declaration inside claiming to be callable.
//
// It is stated by construction rather than by inspecting Parse's own answer, so
// agreeing with the tracker is evidence rather than a tautology. Input holding
// a closing brace is skipped, because such a body may close the wrapper and put
// what follows legitimately back at top level.
func FuzzScope(f *testing.F) {
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, src string) {
		if strings.Contains(src, "}") {
			return
		}
		for _, wrapper := range []string{"public actor A {\n", "extension Swift.FilePath {\n"} {
			parsed, err := Parse(strings.NewReader(wrapper+src), "Fuzz")
			if err != nil {
				continue
			}
			decls := parsed.Decls
			for i := range decls {
				d := &decls[i]
				Classify(d, 0)
				if isBindable(d.Verdict) {
					t.Fatalf("%s %q inside %q classified %q (%s), from %q",
						d.Kind, d.Name, strings.TrimSpace(wrapper), d.Verdict, d.Reason, src)
				}
			}
		}
	})
}

// FuzzClassify is the gate of TestCorpusNoUnreachableShapeIsBindable stated
// over arbitrary input: a declaration whose parameter or result types name a
// standard library type this project has never measured must not come out of
// Classify claiming to be callable.
func FuzzClassify(f *testing.F) {
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, src string) {
		parsed, err := Parse(strings.NewReader(src), "Fuzz")
		if err != nil {
			return
		}
		decls := parsed.Decls
		for i := range decls {
			d := &decls[i]
			Classify(d, 0)
			if !isBindable(d.Verdict) {
				continue
			}
			for _, p := range d.Params {
				// An unread type answers no to every check
				// below by naming nothing, so a bindable
				// verdict resting on one rests on silence.
				if strings.TrimSpace(p.Type) == "" {
					t.Fatalf("%q classified %q with an unread parameter type %+v, from %q",
						d.Name, d.Verdict, p, src)
				}
				if why := namesUnmeasured(p.Type); why != "" {
					t.Fatalf("param type %q names %s but %q classified %q, from %q",
						p.Type, why, d.Name, d.Verdict, src)
				}
			}
			for _, r := range d.Results {
				if why := namesUnmeasured(r); why != "" {
					t.Fatalf("result type %q names %s but %q classified %q, from %q",
						r, why, d.Name, d.Verdict, src)
				}
			}
			// async is decided from the declaration's own line
			// rather than from a type, so it can only be checked
			// against the input when the input is one line.
			if !strings.Contains(src, "\n") && strings.Contains(src, "async") && strings.Contains(src, "func ") {
				t.Fatalf("%q mentions async but %q classified %q, from %q", src, d.Name, d.Verdict, src)
			}
		}
	})
}

// namesUnmeasured names the unmeasured standard library type a spelling
// clearly reaches, or "" if it clearly reaches none. It is written
// independently of unmeasuredStdlibType so that agreeing with it is evidence
// rather than a tautology, and it is deliberately the more conservative of the
// two: it answers only for the cases no reading disputes, so that every
// failure it reports is a real one.
//
// A stdlib name is recognised only as the last component of a dotted path, so
// Swift.String.Index — a trivial index struct — is not a String, and only as a
// whole identifier, so MyStringThing and Arrayish are not either. Array sugar
// is recognised only in its unambiguous form, a bracket pair holding a bare
// element spelling. Anything carrying further punctuation, from [K : [V]] to
// the unbalanced [(], is left to unmeasuredStdlibType, which reads nesting.
func namesUnmeasured(typ string) string {
	if elem, ok := strings.CutSuffix(strings.TrimSpace(typ), "..."); ok {
		// Swift passes a variadic as an Array, so the question the
		// oracle asks is the element's. Only the four element
		// spellings measured inside a buffer are let through, spelled
		// out here rather than derived, so that agreeing with
		// unmeasuredStdlibType stays evidence.
		if measuredArrayElement(elem) {
			return ""
		}
		return "a variadic parameter"
	}
	if strings.Contains(typ, "...") {
		return "a variadic parameter"
	}
	// A String on its own is measured: two integer words, +0 in and +1
	// out. Only the bare spelling; anything holding a String is still
	// unmeasured, and is left to the scan below.
	switch strings.TrimSpace(typ) {
	case "String", "Swift.String":
		return ""
	}
	for _, path := range strings.FieldsFunc(typ, func(r rune) bool {
		return !(r == '_' || r == '.' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) {
		last := path
		if i := strings.LastIndex(path, "."); i != -1 {
			last = path[i+1:]
		}
		switch last {
		case "String", "StaticString", "Substring":
			return "String"
		case "Array", "ContiguousArray", "ArraySlice":
			return "Array"
		}
	}
	for i := strings.IndexByte(typ, '['); i != -1; i = strings.IndexByte(typ, '[') {
		j := strings.IndexByte(typ[i:], ']')
		if j == -1 {
			break
		}
		inner := typ[i+1 : i+j]
		if inner != "" && !strings.ContainsAny(inner, ":[]()<>,") && !measuredArrayElement(inner) {
			return "Array sugar"
		}
		typ = typ[i+j+1:]
	}
	return ""
}

// measuredArrayElement reports whether a spelling is one of the four element
// types measured inside an Array buffer. Written out rather than derived from
// the classifier, for the reason namesUnmeasured is.
func measuredArrayElement(elem string) bool {
	switch strings.TrimSpace(elem) {
	case "Int", "Swift.Int", "Int64", "Swift.Int64",
		"Double", "Swift.Double", "Float", "Swift.Float":
		return true
	}
	return false
}

// TestNestedArraySugarIsRefused pins two spellings FuzzClassify found, both
// valid Swift and both classified as a direct call. In an Array of labelled
// tuples, hasArraySugar read a tuple label's colon as a Dictionary's key
// separator; in a Dictionary holding an Array, it resumed past the whole
// bracket pair and so never looked at the element. Neither spelling names an
// identifier the scan refuses, so nothing else caught them.
func TestNestedArraySugarIsRefused(t *testing.T) {
	const src = `public func f(_ v: [(a: Swift.Int, b: Swift.Int)]) -> Swift.Bool
public func g() -> [(x: Swift.Int, y: Swift.Int)]
public func h(_ v: [Swift.Int : [Swift.Int]]) -> Swift.Bool
public func i() -> [Swift.Int : [CoreMedia.CMTime]]
`
	parsed, err := Parse(strings.NewReader(src), "Corpus")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	decls := parsed.Decls
	if len(decls) != 4 {
		t.Fatalf("Parse produced %d decls, want 4", len(decls))
	}
	for i := range decls {
		d := &decls[i]
		Classify(d, 0)
		if d.Verdict != VerdictUnmeasured {
			t.Errorf("%q classified %q (%s), want %q", d.Name, d.Verdict, d.Reason, VerdictUnmeasured)
		}
	}
}

// TestNamesUnmeasured gives the fuzz invariant teeth: a check that answers ""
// for everything cannot fail, so the cases it must catch and the cases it must
// leave alone are stated here rather than assumed.
func TestNamesUnmeasured(t *testing.T) {
	tests := []struct {
		typ  string
		want string
	}{
		{"Swift.String?", "String"},
		{"Swift.Array<Swift.Int>", "Array"},
		// An Array of a measured element is bindable since B3c and a
		// variadic of one since B3e, so the oracle must not name
		// either; an unmeasured element in the same position must
		// still be named.
		{"[Swift.Int]", ""},
		{"[Swift.UInt8]", "Array sugar"},
		{"Swift.Int...", ""},
		{"Swift.Double...", ""},
		{"[[Swift.String : Swift.Double]]", "String"},
		{"Swift.UInt8...", "a variadic parameter"},

		{"Swift.Int", ""},
		// A bare String is measured, so the oracle must not report it.
		{"Swift.String", ""},
		{"String", ""},
		{"Swift.String.Index", ""},
		{"MyStringThing", ""},
		{"Arrayish", ""},
		{"Swift.Bool", ""},
		{"[Swift.String : Swift.Int]", "String"},
		{"CoreMedia.CMTime", ""},
	}
	for _, tt := range tests {
		if got := namesUnmeasured(tt.typ); got != tt.want {
			t.Errorf("namesUnmeasured(%q) = %q, want %q", tt.typ, got, tt.want)
		}
	}
}
