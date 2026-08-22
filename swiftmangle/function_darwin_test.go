package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// fixtureSource is compiled with library evolution so that the symbols below
// are the ones a resilient framework would export. Every declaration here is a
// shape swiftinterface classifies as direct; nothing else belongs in this file,
// because a symbol MangleFunc is not meant to produce is not evidence about
// MangleFunc.
const fixtureSource = `
public func noArgsNoResult() {}
public func noArgsInt() -> Int { 7 }
public func oneInt(_ a: Int) -> Int { a }
public func twoInts(_ a: Int, _ b: Int) -> Int { a + b }
public func threeInts(_ a: Int, _ b: Int, _ c: Int) -> Int { a + b + c }
public func fourInts(_ a: Int, _ b: Int, _ c: Int, _ d: Int) -> Int { a + b + c + d }
public func labelled(first a: Int, second b: Int) -> Int { a + b }
public protocol Marked {}
public struct Marker: Marked { public var n: Int }
public func opaqueResult(_ a: Int) -> some Marked { Marker(n: a) }
public func mixed(_ a: Int, flag b: Bool) -> Int { b ? a : 0 }
public func boolResult(_ a: Int) -> Bool { a > 0 }
public func intVoid(_ a: Int) {}
public func boolsAndInts(_ a: Bool, _ b: Int, _ c: Bool) -> Bool { a }
public func oneLabelOnly(value a: Int) -> Int { a }
public func variadicInts(_ xs: Int...) -> Int { xs.count }
public func variadicLabelled(values xs: Int...) -> Int { xs.count }
public func variadicMixed(_ a: Int, _ xs: Int..., tail b: Int) -> Int { a + xs.count + b }
public func closureInt(_ f: (Int) -> Int, _ v: Int) -> Int { f(v) }
public func closureMixed(_ a: Int, _ f: (Int) -> Int, tail b: Int) -> Int { a + f(b) }
public func oneParam<T>(_ a: T) -> Int { MemoryLayout<T>.size }
public func twoParams<A, B>(_ a: A, _ b: B) -> Int { MemoryLayout<A>.size }
public func threeParams<A, B, C>(_ a: A, _ b: B, _ c: C) -> Int { MemoryLayout<C>.size }
public func genericResult<T>(_ a: T) -> T { a }
public func genericMixedFormal<T>(_ a: Int, _ b: T) -> Int { a }
public func genericLabelled<A, B>(first a: A, second b: B) -> Int { 0 }
`

// TestMangleFuncAgainstCompiler is the gate the specification's section 4.8
// requires and which no function mangler in this package has ever had. It
// compiles a fixture, reads the symbols swiftc actually exported, and requires
// MangleFunc to reproduce each one exactly.
//
// A round trip through the demangler is not sufficient on its own and is not
// what this does. Two different strings can demangle to the same declaration
// while only one of them resolves, and dlsym takes the string. So the assertion
// is string equality against the export table.
func TestMangleFuncAgainstCompiler(t *testing.T) {
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "f.swift")
	if err := os.WriteFile(src, []byte(fixtureSource), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "libmp.dylib")
	cmd := exec.Command(swiftc, "-emit-library", "-enable-library-evolution",
		"-module-name", "mp", "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}

	exported := exportedSymbols(t, lib)

	// Each case names the declaration as the fixture spells it. The want
	// field is deliberately absent: the compiler's own output is the
	// expectation, which is the point of the gate.
	tests := []struct {
		name string
		fn   Func
	}{
		{"noArgsNoResult", Func{Module: "mp", Name: "noArgsNoResult"}},
		{"noArgsInt", Func{Module: "mp", Name: "noArgsInt", Result: "Swift.Int"}},
		{"oneInt", Func{Module: "mp", Name: "oneInt",
			Params: []string{"Swift.Int"}, Result: "Swift.Int"}},
		{"twoInts", Func{Module: "mp", Name: "twoInts",
			Params: []string{"Swift.Int", "Swift.Int"}, Result: "Swift.Int"}},
		{"threeInts", Func{Module: "mp", Name: "threeInts",
			Params: []string{"Swift.Int", "Swift.Int", "Swift.Int"}, Result: "Swift.Int"}},
		{"fourInts", Func{Module: "mp", Name: "fourInts",
			Params: []string{"Swift.Int", "Swift.Int", "Swift.Int", "Swift.Int"}, Result: "Swift.Int"}},
		{"labelled", Func{Module: "mp", Name: "labelled",
			Params: []string{"Swift.Int", "Swift.Int"},
			Labels: []string{"first", "second"}, Result: "Swift.Int"}},
		{"mixed", Func{Module: "mp", Name: "mixed",
			Params: []string{"Swift.Int", "Swift.Bool"},
			Labels: []string{"", "flag"}, Result: "Swift.Int"}},
		// An opaque result. The signature carries Qr and names no type
		// at all; the underlying type lives in the descriptor beside
		// this symbol. The compiler's own export is the expectation.
		{"opaqueResult", Func{Module: "mp", Name: "opaqueResult",
			Params: []string{"Swift.Int"}, Result: "some mp.Marked"}},
		{"boolResult", Func{Module: "mp", Name: "boolResult",
			Params: []string{"Swift.Int"}, Result: "Swift.Bool"}},
		{"intVoid", Func{Module: "mp", Name: "intVoid",
			Params: []string{"Swift.Int"}}},
		{"boolsAndInts", Func{Module: "mp", Name: "boolsAndInts",
			Params: []string{"Swift.Bool", "Swift.Int", "Swift.Bool"}, Result: "Swift.Bool"}},
		{"oneLabelOnly", Func{Module: "mp", Name: "oneLabelOnly",
			Params: []string{"Swift.Int"},
			Labels: []string{"value"}, Result: "Swift.Int"}},
		// A variadic parameter. The element type is written and then
		// marked, so the symbol is not the one an Array of the same
		// element produces; see TestMangleVariadicIsNotArray.
		{"variadicInts", Func{Module: "mp", Name: "variadicInts",
			Params: []string{"Swift.Int..."}, Result: "Swift.Int"}},
		{"variadicLabelled", Func{Module: "mp", Name: "variadicLabelled",
			Params: []string{"Swift.Int..."},
			Labels: []string{"values"}, Result: "Swift.Int"}},
		{"variadicMixed", Func{Module: "mp", Name: "variadicMixed",
			Params: []string{"Swift.Int", "Swift.Int...", "Swift.Int"},
			Labels: []string{"", "", "tail"}, Result: "Swift.Int"}},
		// A nonescaping thick function parameter. XE is what makes it
		// nonescaping; an escaping one is c, which this package does
		// not write.
		{"closureInt", Func{Module: "mp", Name: "closureInt",
			Params: []string{"(Swift.Int) -> Swift.Int", "Swift.Int"}, Result: "Swift.Int"}},
		{"closureMixed", Func{Module: "mp", Name: "closureMixed",
			Params: []string{"Swift.Int", "(Swift.Int) -> Swift.Int", "Swift.Int"},
			Labels: []string{"", "", "tail"}, Result: "Swift.Int"}},
		// An unconstrained generic signature. One type parameter at
		// depth zero writes l with no r; two write r0_l and three
		// r1_l, which is Swift's INDEX of the count less one.
		{"oneParam", Func{Module: "mp", Name: "oneParam",
			Params: []string{"T"}, Result: "Swift.Int", GenericParams: []string{"T"}}},
		{"twoParams", Func{Module: "mp", Name: "twoParams",
			Params: []string{"A", "B"}, Result: "Swift.Int", GenericParams: []string{"A", "B"}}},
		{"threeParams", Func{Module: "mp", Name: "threeParams",
			Params: []string{"A", "B", "C"}, Result: "Swift.Int", GenericParams: []string{"A", "B", "C"}}},
		// A type parameter in result position, and the same parameter
		// twice: the compiler writes x both times rather than a
		// back-reference, so a type parameter takes no entity index.
		{"genericResult", Func{Module: "mp", Name: "genericResult",
			Params: []string{"T"}, Result: "T", GenericParams: []string{"T"}}},
		{"genericMixedFormal", Func{Module: "mp", Name: "genericMixedFormal",
			Params: []string{"Swift.Int", "T"}, Result: "Swift.Int", GenericParams: []string{"T"}}},
		{"genericLabelled", Func{Module: "mp", Name: "genericLabelled",
			Params: []string{"A", "B"}, Labels: []string{"first", "second"},
			Result: "Swift.Int", GenericParams: []string{"A", "B"}}},
	}

	if len(tests) != len(exported) {
		t.Errorf("fixture exports %d function symbols but %d are asserted; "+
			"an unasserted export is a shape this gate is not measuring",
			len(exported), len(tests))
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MangleFunc(tt.fn)
			if err != nil {
				t.Fatalf("MangleFunc: %v", err)
			}
			want, ok := exported[tt.name]
			if !ok {
				t.Fatalf("fixture exported no symbol for %s; the fixture and "+
					"the table disagree about what was compiled", tt.name)
			}
			if got != want {
				t.Errorf("MangleFunc = %q\n            want %q (from the export table)", got, want)
			}
		})
	}
}

// exportedSymbols reads the fixture's exported Swift function symbols, keyed by
// the declaration's base name. Only the F suffix is taken: a module also
// exports metadata, descriptors and witnesses, and none of those is what
// MangleFunc claims to produce.
func exportedSymbols(t *testing.T, lib string) map[string]string {
	t.Helper()
	out, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatalf("nm: %v", err)
	}
	syms := make(map[string]string)
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		s := strings.TrimPrefix(fields[2], "_")
		if !strings.HasPrefix(s, "$s") || !strings.HasSuffix(s, "F") {
			continue
		}
		name := declBaseName(s)
		if name == "" {
			continue
		}
		if prev, dup := syms[name]; dup {
			t.Fatalf("two exported symbols share the base name %q: %q and %q; "+
				"the fixture must not overload", name, prev, s)
		}
		syms[name] = s
	}
	if len(syms) == 0 {
		t.Fatal("no Swift function symbols in the fixture; nm or the build is wrong")
	}
	return syms
}

// declBaseName reads the declaration's base name out of a mangled symbol by
// taking the length-prefixed identifier that follows the module. It is a
// test-only convenience for keying the table and is not a demangler.
func declBaseName(sym string) string {
	rest := strings.TrimPrefix(sym, "$s")
	// Skip the module identifier, then read the declaration identifier.
	for i := 0; i < 2; i++ {
		j := 0
		for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
			j++
		}
		if j == 0 {
			return ""
		}
		n := 0
		for _, c := range rest[:j] {
			n = n*10 + int(c-'0')
		}
		if j+n > len(rest) {
			return ""
		}
		if i == 1 {
			return rest[j : j+n]
		}
		rest = rest[j+n:]
	}
	return ""
}
