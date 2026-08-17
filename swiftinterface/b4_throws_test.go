package swiftinterface

import (
	"strings"
	"testing"
)

// TestB4DeclThrowsSeparatesTheDeclarationFromItsTypes is the gate over the
// read B4 had to fix before it could admit anything.
//
// A keyword scan cannot answer this question. Both of
//
//	public func f_paramThrows(_ g: (Swift.Int) throws -> Swift.Int)
//	public func f_selfThrows(_ g: (Swift.Int) -> Swift.Int) throws
//
// contain the token "throws" and only the second one throws. Measured with nm
// against a compiled fixture, they mangle yyS2iKXEF and yyS2iXEKF: the
// declaration's own K is the one in terminal position, and a K followed by the
// function-type sigil XE or c belongs to an operand. Each row below carries
// the mangled name that decides it.
//
// The direction that matters is different for the two halves. A false positive
// withholds a binding silently — that is what the three closure rows were
// doing before B4 — and a false negative binds a throwing call as though it
// could not throw, which drops and leaks every error it is handed.
func TestB4DeclThrowsSeparatesTheDeclarationFromItsTypes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		line    string
		mangled string // what nm reports for the same declaration
		throws  bool
		typed   string
	}{
		{
			name:    "plain throws",
			line:    "public func f1(_ a: Swift.Int) throws -> Swift.Int",
			mangled: "$s2mg2f1yS2iKF",
			throws:  true,
		},
		{
			name:    "void throws",
			line:    "public func swifterrorxVoid(_ code: Swift.Int) throws",
			mangled: "$s12swiftfixture15swifterrorxVoidyySiKF",
			throws:  true,
		},
		{
			// The over-match the comment at the old read site
			// disclosed. The outer function carries no K.
			name:    "a throwing closure parameter is not a throwing function",
			line:    "public func f_paramThrows(_ g: (Swift.Int) throws -> Swift.Int)",
			mangled: "$s2q413f_paramThrowsyyS2iKXEF",
			throws:  false,
		},
		{
			// The over-match the comment did not disclose: the
			// closure's own parameter is inout and its own effect is
			// a throw, and neither is the declaration's.
			name:    "an inout-taking throwing closure parameter",
			line:    "public func f_paramInoutThrows(_ g: (inout Swift.Int) throws -> Swift.Int)",
			mangled: "$s2q418f_paramInoutThrowsyyS2izKXEF",
			throws:  false,
		},
		{
			// The third: an inout parameter whose type is a throwing
			// function. K belongs to the closure and c says the
			// closure escapes.
			name:    "an inout of a throwing function type",
			line:    "public func f_inoutOfThrowingFunc(_ g: inout (Swift.Int) throws -> Swift.Int)",
			mangled: "$s2q421f_inoutOfThrowingFuncyyS2iKczF",
			throws:  false,
		},
		{
			// Both. Two K's in one symbol, told apart by position.
			name:    "a throwing function taking a throwing closure",
			line:    "public func f_bothThrow(_ g: (Swift.Int) throws -> Swift.Int) throws",
			mangled: "$s2q411f_bothThrowyyS2iKXEKF",
			throws:  true,
		},
		{
			// The declaration does not throw; its result type does.
			// The keyword is at bracket depth zero and still is not
			// this declaration's, because it is past the top-level
			// arrow.
			name:   "a throwing function type as the result",
			line:   "public func f(_ a: Swift.Int) -> (Swift.Int) throws -> Swift.Int",
			throws: false,
		},
		{
			// throws(Never) is not a throw. Measured:
			// nv.n1(Int) throws(Never) -> Int mangles $s2nv2n1yS2iF,
			// with no K, the same shape as a plain function.
			name:    "throws(Never) is not throwing",
			line:    "public func n1(_ a: Swift.Int) throws(Swift.Never) -> Swift.Int",
			mangled: "$s2nv2n1yS2iF",
			throws:  false,
		},
		{
			// throws(any Error) canonicalises to a bare K.
			name:    "throws(any Error) is an untyped throw",
			line:    "public func n2(_ a: Swift.Int) throws(any Swift.Error) -> Swift.Int",
			mangled: "$s2nv2n2yS2iKF",
			throws:  true,
			typed:   "",
		},
		{
			// A typed throw. Measured, this is a different ABI: x21
			// is a 0/1 flag and the thrown value comes back in the
			// ordinary result registers under ordinary ownership.
			// The mangling says so with YK and the error type.
			name:    "typed throws",
			line:    "public func tEnum(_ a: Swift.Int) throws(tt.TE) -> Swift.Int",
			mangled: "$s2tt5tEnumyS2iAA2TEOYKF",
			throws:  true,
			typed:   "tt.TE",
		},
		{
			name:   "rethrows is one effect with throws",
			line:   "public func withLock(_ body: () -> Swift.Int) rethrows -> Swift.Int",
			throws: true,
		},
		{
			name:   "a name containing the keyword is not the keyword",
			line:   "public func rethrowsCount() -> Swift.Int",
			throws: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			throws, typed := declThrows(tc.line)
			if throws != tc.throws {
				t.Errorf("declThrows = %v, want %v (nm: %s)", throws, tc.throws, tc.mangled)
			}
			if typed != tc.typed {
				t.Errorf("declThrows error type = %q, want %q", typed, tc.typed)
			}
		})
	}
}

// TestB4TypedThrowsIsRefusedByName requires a typed throw to carry its own
// verdict rather than the untyped one.
//
// They are not two spellings of one convention. Measured on
// tt.tClass(Int) throws(CE) -> Int: the callee sets w21 to the literal 1 and
// returns the CE instance in x0, and a cross-module Swift caller reads x0 and
// calls swift_release on it. Applying the untyped contract —
// swift_errorRelease(x21) — dereferences the flag 1 and segfaults, which is
// what makes a shared verdict a licence to crash rather than a coarse answer.
func TestB4TypedThrowsIsRefusedByName(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want Verdict
	}{
		{"untyped throws is direct", "public func f(_ a: Swift.Int) throws -> Swift.Int", VerdictDirect},
		{"throws(any Error) is direct", "public func f(_ a: Swift.Int) throws(any Swift.Error) -> Swift.Int", VerdictDirect},
		{"throws(Never) is direct", "public func f(_ a: Swift.Int) throws(Swift.Never) -> Swift.Int", VerdictDirect},
		{"a typed throw is refused", "public func f(_ a: Swift.Int) throws(mp.MyError) -> Swift.Int", VerdictTypedThrows},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader(tc.src), "mp")
			if err != nil {
				t.Fatal(err)
			}
			if len(parsed.Decls) != 1 {
				t.Fatalf("parsed %d declarations, want 1", len(parsed.Decls))
			}
			Classify(&parsed.Decls[0], 0)
			if got := parsed.Decls[0].Verdict; got != tc.want {
				t.Errorf("verdict = %s (%s), want %s", got, parsed.Decls[0].Reason, tc.want)
			}
		})
	}
}

// TestB4ThrowingAccessorIsRecorded requires a property whose getter throws to
// be read as throwing.
//
// The keyword is not on the var line: a .swiftinterface prints "get throws"
// inside the accessor block. And the symbol cannot answer either — measured,
// m2.G.p declared "var p: Int { get throws }" mangles $s2m21GV1pSivg, the same
// shape as a non-throwing getter, and the disassembly of that same symbol
// calls swift_allocError and writes x21. So the accessor line is the only
// place the fact appears, and a property read off its own line alone reads as
// non-throwing and could be bound as one.
func TestB4ThrowingAccessorIsRecorded(t *testing.T) {
	src := strings.Join([]string{
		"public struct G {",
		"  public var p: Swift.Int {",
		"    get throws",
		"  }",
		"  public var q: Swift.Int {",
		"    get",
		"  }",
		"}",
	}, "\n")
	parsed, err := Parse(strings.NewReader(src), "mp")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*Decl{}
	for i := range parsed.Decls {
		byName[parsed.Decls[i].Name] = &parsed.Decls[i]
	}
	p, ok := byName["p"]
	if !ok {
		t.Fatal("p was not parsed")
	}
	if !p.IsThrows {
		t.Error("a property whose getter throws was not recorded as throwing")
	}
	q, ok := byName["q"]
	if !ok {
		t.Fatal("q was not parsed")
	}
	if q.IsThrows {
		t.Error("a property whose getter does not throw was recorded as throwing")
	}
}
