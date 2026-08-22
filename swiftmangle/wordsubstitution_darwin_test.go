package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// wordSubstitutionFixture is the controlled variation the substitution-index
// rule was derived from. Nothing here was taken from a specification: each
// declaration exists to make the compiler answer one question, and the answer
// is read from nm.
//
// The module is named WordSub rather than a lower-case abbreviation on purpose.
// A module of two words puts the first type name at word index 2, which is
// exactly where CoreAIDelegates puts OS, so the enum-case rows below reproduce
// the SDK ladder's first rung atom for atom under a module of this project's
// choosing. A module of one word would shift every index and prove less.
//
// The questions, in the order the declarations answer them:
//
//	alphaTest       do argument labels contribute words? (yes)
//	osThenIOS       is the match case sensitive, and is a one-character word
//	                recorded? (yes; no)
//	repeatWord      is a repeated whole identifier a word reference or an
//	                entity reference? (entity)
//	Model.*Closure  where does the throws marker sit, and is an optional
//	                closure escaping?
//	NDArray, Outer  how is a nested type's context written, and does the
//	                enclosing declaration take an entity index?
//	labelledTuple   does a tuple element's label precede or follow its type?
//	tupleParameter  is a lone tuple parameter bare under the wildcard label?
//	anyObj          does AnyObject take an entity index?
//	OS / Platform   the substituting case and its null control, one word apart
//	Kernel, Owned*  the densest ladder rung, reproduced locally
//
// -enable-library-evolution is required: a fragile build emits no enum case
// descriptor, so the WC symbols the first rung needs would not exist.
const wordSubstitutionFixture = `
public struct BravoCharlie { public init() {} }
public enum OS { case iOS, macOS }
public struct KernelBinding { public init() {} }
public struct KernelResolutionContext { public init() {} }
public struct Holder { public init() {} }

public func alphaTest(alphaBravo: Int, delta: BravoCharlie) -> Int { return 0 }
public func osThenIOS(_ v: OS, iOS: Int) -> Int { return iOS }
public func repeatWord(repeatWord: Int, repeatOther: Int) -> Int { return 0 }

public struct Model {
  public init() {}
  public func plainThrowingClosure(f: (KernelResolutionContext) throws -> KernelBinding?) throws -> Int { return 0 }
  public func escapingThrowingClosure(f: @escaping (KernelResolutionContext) throws -> KernelBinding?) throws -> Int { return 0 }
  public func optionalThrowingClosure(f: ((KernelResolutionContext) throws -> KernelBinding?)?) throws -> Int { return 0 }
  public func escapingClosure(f: @escaping (KernelResolutionContext) -> KernelBinding?) throws -> Int { return 0 }
  public func arrayAndOptional(deps: [Model], holder: Holder?) throws -> Int { return 0 }
}

public struct NDArray {
  public init() {}
  public struct RawView { public init(unownedView: UnownedView) {} }
  public struct UnownedView { public init() {} }
  public enum ScalarType { case f32 }
}
public struct Outer { public init() {}; public struct Mid { public init() {}; public struct Inner { public init() {} } } }

public struct TypeInferenceResult {
  public init() {}
  public func tensorShapeAndType(atInout: Int) -> (shape: [Int], scalarType: NDArray.ScalarType)? { return nil }
  public func labelledTuple() -> (a: Int, Int, c: Int) { return (0,0,0) }
  public func tupleParameter(_ t: (a: Int, b: Int)) {}
  public func anyObj(_ x: AnyObject?) -> AnyObject { return x! }
  public func nested(_ v: NDArray.RawView, w: Outer.Mid.Inner) -> NDArray.UnownedView { return NDArray.UnownedView() }
}
public struct RawView2 { public init(unownedView: NDArray.UnownedView) {} }

public enum Platform { case iOS, macOS }

public enum Kernel {
  case k
  public struct ProfilingContext { public init() {} }
  public struct DebuggingContext { public init() {} }
}
public struct OwnedKernelDescriptor { public init() {} }
public struct OwnedExecutionContext {
  public init(descriptor: OwnedKernelDescriptor, profilingContext: Kernel.ProfilingContext,
              debugContext: Kernel.DebuggingContext, kernelState: AnyObject?) {}
}
`

// TestWordSubstitutionAgainstCompiler is the gate with teeth. For each row of
// wordSubstitutionShapes it asserts twice: that swiftc still writes the
// recorded string, and that this package writes the same one. Nothing here
// demangles and compares, because two strings can demangle alike while only one
// of them resolves -- the whole reason word substitution has to be reproduced
// rather than approximated.
func TestWordSubstitutionAgainstCompiler(t *testing.T) {
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "w.swift")
	if err := os.WriteFile(src, []byte(wordSubstitutionFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "libWordSub.dylib")
	cmd := exec.Command(swiftc, "-language-mode", "5", "-emit-library",
		"-enable-library-evolution", "-module-name", "WordSub", "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	exported := exportedByDecl(t, lib)

	for _, tt := range wordSubstitutionShapes {
		t.Run(tt.name, func(t *testing.T) {
			want, ok := exported[tt.decl]
			if !ok {
				t.Fatalf("the fixture exported no symbol for %s; the fixture and the table disagree about what was compiled", tt.decl)
			}
			if want != tt.want {
				t.Errorf("the compiler now writes %q for %s, where the table says %q",
					want, tt.decl, tt.want)
			}
			got, err := tt.got()
			if err != nil {
				t.Fatalf("mangle: %v", err)
			}
			if got != want {
				t.Errorf("this package writes %q\n            want %q (from the export table)", got, want)
			}
		})
	}

	// An export the table does not assert is a shape this gate is not
	// measuring. The compiler's own derivations -- the memberwise and
	// default initializers, Equatable and Hashable -- are not this slice's
	// subject and are named here rather than silently dropped.
	for decl, sym := range exported {
		switch {
		case !strings.HasSuffix(sym, "F") && !strings.HasSuffix(sym, "cfC") && !strings.HasSuffix(sym, "WC"):
			continue
		case strings.Contains(sym, "Tj"), strings.Contains(sym, "Tq"), strings.Contains(sym, "TW"):
			continue
		case strings.Contains(decl, ".init() ->"),
			strings.Contains(decl, "hash(into:"),
			strings.Contains(decl, "hashValue"),
			strings.Contains(decl, "== infix"):
			continue
		case decl == nestedEnumCaseDecl:
			// Refused, not missed: MangleEnumCase takes a module
			// and a top-level enum name and has nowhere to put the
			// enclosing declarations' nominal kinds.
			// TestMangleEnumCaseRefusesNestedEnum holds the refusal.
			continue
		}
		found := false
		for _, tt := range wordSubstitutionShapes {
			if tt.decl == decl {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("unasserted export: %s\n  %s", decl, sym)
		}
	}
}

// TestWordSubstitutionLadderAgainstCompiler requires the four SDK ladder
// symbols to be reproducible locally rather than only reproducible from the
// strings this project read out of a tbd.
//
// It asserts a substring rather than the whole symbol, and the substring is the
// part after the module: the SDK modules are CoreAIDelegates and CoreAIRuntime
// and the fixture's is WordSub, so the leading component cannot match and
// everything after it must. That is the strongest statement available on a host
// without CoreAI, and it is a real one -- every substituted word in all four
// rungs lands at the same index under the fixture's module, which is what
// "derived from the compiler" has to mean here.
func TestWordSubstitutionLadderAgainstCompiler(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	for _, tt := range []struct {
		name  string
		sdk   string
		local string
	}{
		{"1 substitution, 37 bytes", ladder1, "$s7WordSub2OSO01iC0yA2CmFWC"},
		{"2 substitutions, 67 bytes", ladder2, "$s7WordSub7NDArrayV7RawViewV07unownedE0AeC07UnownedE0V_tcfC"},
		{"3 substitutions, 120 bytes", ladder3, "$s7WordSub19TypeInferenceResultV014tensorShapeAndC07atInoutSaySiG5shape_AA7NDArrayV06ScalarC0O06scalarC0tSgSi_tF"},
		{"4 substitutions, 159 bytes", ladder4, "$s7WordSub21OwnedExecutionContextV10descriptor09profilingE005debugE011kernelStateAcA0C16KernelDescriptorV_AA0K0O09ProfilingE0VAK09DebuggingE0VyXlSgtcfC"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// The tail is everything after the module component,
			// which for the local symbol is 7WordSub.
			tail := strings.TrimPrefix(tt.local, "$s7WordSub")
			if tail == tt.local {
				t.Fatalf("local symbol %q does not open with the fixture's module", tt.local)
			}
			if !strings.HasSuffix(tt.sdk, tail) {
				t.Errorf("the SDK symbol\n  %s\ndoes not end with the tail the fixture produces\n  %s",
					tt.sdk, tail)
			}
			// The fixture row that produces the local symbol is in
			// wordSubstitutionShapes and is compiled there; this
			// test only relates the two strings.
			found := false
			for _, s := range wordSubstitutionShapes {
				if s.want == tt.local {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("no compiled row produces %q, so this rung has no local witness", tt.local)
			}
		})
	}
}
