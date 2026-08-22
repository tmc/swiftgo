package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// manglingModuleFixture covers the axes @_originallyDefinedIn opens, which are
// two and not one: which module a declaration mangles in, and -- separately --
// whether the symbol carries an extension-context component after the extended
// type.
//
// The two retargeted extensions are the pair that falsifies the obvious rule.
// movedLocal extends a local type and is moved away, so its component is kept
// and holds the new module; mfixForeignMoved extends Foundation.UUID and is
// moved to Foundation, so its component disappears. Same attribute, opposite
// outcomes, one comparison explaining both.
//
// PSpec is here because a protocol extension keeps the component even when the
// two modules agree, and the three non-extension declarations -- MMovedStruct,
// its members and movedFree -- are here because 944 of the SDK's 2,160
// attribute blocks are not extensions at all.
//
// The attribute requires an explicit @available for the same platform, so every
// block below writes two attribute lines where the CoreAI brief's census counts
// one.
const manglingModuleFixture = `
import Foundation

public struct MHost { public var n: Int; public init(n: Int) { self.n = n } }

extension MHost {
	public func sameModule() -> Int { n }
}

@available(macOS 15.0, *)
@_originallyDefinedIn(module: "MMoved", macOS 15.0)
extension MHost {
	public func movedLocal() -> Int { n }
}

extension UUID {
	public func mfixForeignPlain() -> Int { 0 }
}

@available(macOS 15.0, *)
@_originallyDefinedIn(module: "Foundation", macOS 15.0)
extension UUID {
	public func mfixForeignMoved() -> Int { 0 }
}

public protocol PSpec {}
extension PSpec {
	public func plainDefault() -> Int { 1 }
}

@available(macOS 15.0, *)
@_originallyDefinedIn(module: "mfix", macOS 15.0)
extension PSpec {
	public func movedHome() -> Int { 2 }
}

@available(macOS 15.0, *)
@_originallyDefinedIn(module: "PMoved", macOS 15.0)
extension PSpec {
	public func movedAway() -> Int { 3 }
}

@available(macOS 15.0, *)
@_originallyDefinedIn(module: "MMoved", macOS 15.0)
public struct MMovedStruct {
	public var v: Int
	public init(v: Int) { self.v = v }
	public func member() -> Int { v }
}

@available(macOS 15.0, *)
@_originallyDefinedIn(module: "MMoved", macOS 15.0)
public func movedFree(_ a: Int) -> Int { a }

public struct Thrower { public init() {} }
extension Thrower {
	public func mayThrow(named: String) throws -> Int { 0 }
}
public func genThrow<T>(_ a: T) throws -> Int { 0 }
public func genThrowReq<T: Hashable>(_ a: T) throws -> Int { 0 }
`

// TestManglingModuleAgainstCompiler is for the mangling module what
// TestMangleSubscriptAgainstCompiler is for a subscript's labels: the
// expectation is swiftc's own export table and the assertion is string
// equality. Nothing here demangles and compares, because two strings can
// demangle alike while only one of them resolves.
func TestManglingModuleAgainstCompiler(t *testing.T) {
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "m.swift")
	if err := os.WriteFile(src, []byte(manglingModuleFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "libmfix.dylib")
	cmd := exec.Command(swiftc, "-language-mode", "5", "-emit-library",
		"-enable-library-evolution", "-module-name", "mfix", "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}

	exported := exportedFunctions(t, lib)
	if len(exported) != len(measuredShapes) {
		t.Errorf("fixture exports %d function symbols but %d are asserted; "+
			"an unasserted export is a shape this gate is not measuring", len(exported), len(measuredShapes))
		for decl := range exported {
			found := false
			for _, tt := range measuredShapes {
				if tt.decl == decl {
					found = true
					break
				}
			}
			if !found {
				t.Logf("unasserted export: %s", decl)
			}
		}
	}

	for _, tt := range measuredShapes {
		t.Run(tt.name, func(t *testing.T) {
			want, ok := exported[tt.decl]
			if !ok {
				t.Fatalf("the fixture exported no symbol for %s; the fixture and the table disagree about what was compiled", tt.decl)
			}
			if want != tt.want {
				t.Errorf("the compiler now writes %q for %s, where the table says %q",
					want, tt.decl, tt.want)
			}
			got, err := MangleFunc(tt.fn)
			if err != nil {
				t.Fatalf("MangleFunc: %v", err)
			}
			if got != want {
				t.Errorf("MangleFunc = %q\n           want %q (from the export table)", got, want)
			}
		})
	}

	// The non-extension half, which no extension-member path reaches.
	for _, tt := range []struct {
		decl string
		got  func() (string, error)
	}{
		{"type metadata for MMoved.MMovedStruct", func() (string, error) { return MangleMetadataSymbol("MMoved", "MMovedStruct", Struct, nil) }},
		{"type metadata accessor for MMoved.MMovedStruct", func() (string, error) { return MangleMetadataAccessor("MMoved", "MMovedStruct", Struct, nil) }},
		{"MMoved.MMovedStruct.init(v: Swift.Int) -> MMoved.MMovedStruct", func() (string, error) {
			return MangleInitializer(Init{Module: "MMoved", Nominal: "MMovedStruct", NominalKind: Struct, Labels: []string{"v"}, Params: []string{"Swift.Int"}})
		}},
		{"MMoved.MMovedStruct.v.getter : Swift.Int", func() (string, error) {
			return MangleAccessor(Property{Module: "MMoved", Nominal: "MMovedStruct", NominalKind: Struct, Name: "v", Type: "Swift.Int"}, Get)
		}},
		{"MMoved.MMovedStruct.v.setter : Swift.Int", func() (string, error) {
			return MangleAccessor(Property{Module: "MMoved", Nominal: "MMovedStruct", NominalKind: Struct, Name: "v", Type: "Swift.Int"}, Set)
		}},
		{"protocol descriptor for mfix.PSpec", func() (string, error) { return MangleProtocolDescriptor("mfix", "PSpec") }},
	} {
		t.Run(tt.decl, func(t *testing.T) {
			want, ok := exportedByDecl(t, lib)[tt.decl]
			if !ok {
				t.Fatalf("the fixture exported no symbol for %s", tt.decl)
			}
			got, err := tt.got()
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("got %q\nwant %q (from the export table)", got, want)
			}
		})
	}
}

// coreAIRuntimeSource and coreAIDelegatesSource reproduce the shape of
// CoreAIRuntime.AIModel and the CoreAIDelegates extensions of it: one block
// retargeted to CoreAIRuntime and one left alone, over the same extended type
// in the same file. Two modules are required -- the whole point is that the
// declaring module and the mangling module differ -- and the retargeted block
// carries the overloaded loadFunction pair whose word substitutions differ.
const coreAIRuntimeSource = `
public struct AIModel { public init() {} }
public struct InferenceFunction { public init() {} }
public struct InferenceFunctionState { public init() {} }
`

const coreAIDelegatesSource = `
import CoreAIRuntime

@available(macOS 15.0, *)
@_originallyDefinedIn(module: "CoreAIRuntime", macOS 15.0)
extension AIModel {
	public func loadFunction(named: String) throws -> InferenceFunction? { nil }
	public func loadFunctionState(named: String) throws -> InferenceFunctionState? { nil }
}

extension AIModel {
	public func contentsOf(url: String, options: Int) -> Int { options }
	public static var deviceArchitectureName: String { "reproduction" }
	public static var deviceLaneCount: Int { 7 }
}
`

// TestCoreAILoadFunctionAgainstCompiler compiles a two-module reproduction of
// the CoreAI pair and requires the symbols this package writes to be the ones
// swiftc emits, including coreAILoadFunction -- the string read from
// CoreAIDelegates.tbd on macOS 27.0, which is not built here.
//
// That the local build reproduces the SDK's string exactly is what lets a host
// without CoreAI test the CoreAI case. It also pins the contentsOf shape, whose
// leading atoms through 10contentsOf are the SDK symbol's byte for byte; the
// arguments differ because the shipped one is an initializer, which
// MangleInitializer cannot yet place in an extension.
func TestCoreAILoadFunctionAgainstCompiler(t *testing.T) {
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	runtimeSrc := filepath.Join(dir, "runtime.swift")
	delegatesSrc := filepath.Join(dir, "delegates.swift")
	if err := os.WriteFile(runtimeSrc, []byte(coreAIRuntimeSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(delegatesSrc, []byte(coreAIDelegatesSource), 0o644); err != nil {
		t.Fatal(err)
	}
	build := func(args ...string) {
		t.Helper()
		cmd := exec.Command(swiftc, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("swiftc %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	build("-language-mode", "5", "-emit-library", "-enable-library-evolution",
		"-module-name", "CoreAIRuntime", "-emit-module",
		"-emit-module-path", "CoreAIRuntime.swiftmodule",
		"-o", "libCoreAIRuntime.dylib", "runtime.swift")
	build("-language-mode", "5", "-emit-library", "-enable-library-evolution",
		"-module-name", "CoreAIDelegates", "-I", ".", "-L", ".", "-lCoreAIRuntime",
		"-o", "libCoreAIDelegates.dylib", "delegates.swift")

	lib := filepath.Join(dir, "libCoreAIDelegates.dylib")
	exported := exportedFunctions(t, lib)

	cases := []struct {
		decl string
		fn   Func
		want string
	}{
		{
			decl: "CoreAIRuntime.AIModel.loadFunction(named: Swift.String) throws -> CoreAIRuntime.InferenceFunction?",
			fn:   coreAIModel("loadFunction", "CoreAIRuntime.InferenceFunction?"),
			want: coreAILoadFunction,
		},
		{
			decl: "CoreAIRuntime.AIModel.loadFunctionState(named: Swift.String) throws -> CoreAIRuntime.InferenceFunctionState?",
			fn:   coreAIModel("loadFunctionState", "CoreAIRuntime.InferenceFunctionState?"),
			want: coreAILoadFunctionState,
		},
		{
			decl: "(extension in CoreAIDelegates):CoreAIRuntime.AIModel.contentsOf(url: Swift.String, options: Swift.Int) -> Swift.Int",
			fn: Func{Module: "CoreAIDelegates", Nominal: "AIModel", NominalKind: Struct,
				NominalModule: "CoreAIRuntime", Name: "contentsOf",
				Labels: []string{"url", "options"},
				Params: []string{"Swift.String", "Swift.Int"}, Result: "Swift.Int"},
			want: "$s13CoreAIRuntime7AIModelV0A11AIDelegatesE10contentsOf3url7optionsSiSS_SitF",
		},
	}
	if len(exported) != len(cases) {
		t.Errorf("the reproduction exports %d function symbols but %d are asserted", len(exported), len(cases))
		for decl := range exported {
			t.Logf("export: %s", decl)
		}
	}
	for _, tt := range cases {
		t.Run(tt.decl, func(t *testing.T) {
			want, ok := exported[tt.decl]
			if !ok {
				t.Fatalf("the reproduction exported no symbol for %s", tt.decl)
			}
			if want != tt.want {
				t.Errorf("the compiler writes %q where the constant says %q", want, tt.want)
			}
			got, err := MangleFunc(tt.fn)
			if err != nil {
				t.Fatalf("MangleFunc: %v", err)
			}
			if got != want {
				t.Errorf("MangleFunc = %q\n           want %q (from the export table)", got, want)
			}
		})
	}

	// The static property getters, which are the F0 target's own shape and
	// are the reason this reproduction is worth more than a fixture with an
	// invented name: the first want below is, byte for byte, the symbol
	// that resolves in the shipped CoreAIDelegates on macOS 27. A DEV host
	// with no CoreAI on it can therefore hold the mangling to the
	// compiler's own answer for the exact declaration the gate calls.
	//
	// Two of them, because a Swift.String and a Swift.Int must not share a
	// suffix: SSvgZ and SivgZ differ in the type and agree in the vgZ, and
	// asserting only one would let a type-shaped mistake pass.
	byDecl := exportedByDecl(t, lib)
	for _, tt := range []struct {
		decl string
		p    Property
		want string
	}{
		{
			decl: "static (extension in CoreAIDelegates):CoreAIRuntime.AIModel.deviceArchitectureName.getter : Swift.String",
			p: Property{Module: "CoreAIDelegates", Nominal: "AIModel", NominalKind: Struct,
				NominalModule: "CoreAIRuntime", Name: "deviceArchitectureName", Type: "Swift.String", Static: true},
			want: "$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ",
		},
		{
			decl: "static (extension in CoreAIDelegates):CoreAIRuntime.AIModel.deviceLaneCount.getter : Swift.Int",
			p: Property{Module: "CoreAIDelegates", Nominal: "AIModel", NominalKind: Struct,
				NominalModule: "CoreAIRuntime", Name: "deviceLaneCount", Type: "Swift.Int", Static: true},
			want: "$s13CoreAIRuntime7AIModelV0A11AIDelegatesE15deviceLaneCountSivgZ",
		},
	} {
		t.Run(tt.decl, func(t *testing.T) {
			want, ok := byDecl[tt.decl]
			if !ok {
				t.Fatalf("the reproduction exported no symbol for %s", tt.decl)
			}
			if want != tt.want {
				t.Errorf("the compiler writes %q where the table says %q", want, tt.want)
			}
			got, err := MangleAccessor(tt.p, Get)
			if err != nil {
				t.Fatalf("MangleAccessor: %v", err)
			}
			if got != want {
				t.Errorf("MangleAccessor = %q\n              want %q (from the export table)", got, want)
			}
			// The two components the extension-context rule and the
			// static rule each contribute, named so that dropping
			// either is a failure that says which one went.
			if !strings.Contains(got, "0A11AIDelegatesE") {
				t.Errorf("%q carries no extension-context component; the extension's module differs from the type's", got)
			}
			if !strings.HasSuffix(got, "Z") {
				t.Errorf("%q does not end in Z; the declaration is static", got)
			}
		})
	}
}

// exportedFunctions reads the fixture's exported function entry points, keyed
// by the declaration `swift demangle` says each one names. A function symbol
// ends in F; an initializer ends cfC, an accessor in the accessor letter and
// metadata in its own suffix, so none of those is here.
func exportedFunctions(t *testing.T, lib string) map[string]string {
	t.Helper()
	all := exportedByDecl(t, lib)
	fns := make(map[string]string)
	for decl, sym := range all {
		if strings.HasSuffix(sym, "F") && !strings.Contains(sym, "Tj") && !strings.Contains(sym, "Tq") {
			fns[decl] = sym
		}
	}
	if len(fns) == 0 {
		t.Fatal("no Swift function symbols in the fixture; nm or the build is wrong")
	}
	return fns
}

// exportedByDecl reads every exported Swift symbol, keyed by the declaration
// `swift demangle` says it names.
func exportedByDecl(t *testing.T, lib string) map[string]string {
	t.Helper()
	out, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatalf("nm: %v", err)
	}
	var syms []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		s := strings.TrimPrefix(fields[2], "_")
		if strings.HasPrefix(s, "$s") {
			syms = append(syms, s)
		}
	}
	if len(syms) == 0 {
		t.Fatal("no Swift symbols in the fixture")
	}
	dem := exec.Command("swift", "demangle", "--compact")
	dem.Stdin = strings.NewReader(strings.Join(syms, "\n"))
	demOut, err := dem.Output()
	if err != nil {
		t.Fatalf("swift demangle: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(demOut), "\n"), "\n")
	if len(lines) != len(syms) {
		t.Fatalf("swift demangle returned %d lines for %d symbols", len(lines), len(syms))
	}
	byDecl := make(map[string]string, len(lines))
	for i, decl := range lines {
		decl = strings.TrimSpace(decl)
		if prev, dup := byDecl[decl]; dup {
			t.Fatalf("two exported symbols demangle to %q: %q and %q", decl, prev, syms[i])
		}
		byDecl[decl] = syms[i]
	}
	return byDecl
}

// f1ClassStaticSource is a reproduction of the CoreAIDelegates declaration F1
// binds: a static stored constant of a final class, declared in the class's own
// body rather than in an extension.
//
// The module and the type are named as the shipped ones are, because the symbol
// is built from those names and the point of the reproduction is that the
// string it produces is the shipped string. The neighbours are the controls
// that keep the assertion from being about one lucky spelling: a static var of
// the same class, which exports the same vgZ shape, and a class var, which
// exports no concrete getter at all.
const f1ClassStaticSource = `
final public class AIModelCache {
	public static let ` + "`default`" + `: AIModelCache = AIModelCache()
	public static var alternate: AIModelCache { AIModelCache() }
	public class var overridable: Int { 7 }
}
public class OpenCache {
	public class var overridable: Int { 7 }
}
`

// TestF1ClassStaticAgainstCompiler holds the class-static mangling to the
// compiler's own answer, on a host with no CoreAI on it.
//
// The first want below is, byte for byte, the symbol that resolves in the
// shipped CoreAIDelegates on macOS 27 and that the F1 gate calls. The third
// case is the one that is not about spelling: a class var exports a dispatch
// thunk and a method descriptor and no concrete getter, which is the mechanism
// behind the refusal swiftinterface keeps for that shape.
func TestF1ClassStaticAgainstCompiler(t *testing.T) {
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "cache.swift")
	if err := os.WriteFile(src, []byte(f1ClassStaticSource), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(swiftc, "-language-mode", "5", "-emit-library", "-enable-library-evolution",
		"-module-name", "CoreAIDelegates", "-o", "libCoreAIDelegates.dylib", "cache.swift")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	lib := filepath.Join(dir, "libCoreAIDelegates.dylib")
	byDecl := exportedByDecl(t, lib)

	for _, tt := range []struct {
		decl string
		p    Property
		want string
	}{
		{
			decl: "static CoreAIDelegates.AIModelCache.default.getter : CoreAIDelegates.AIModelCache",
			p: Property{Module: "CoreAIDelegates", Nominal: "AIModelCache", NominalKind: Class,
				NominalModule: "CoreAIDelegates", Name: "default", Type: "CoreAIDelegates.AIModelCache", Static: true},
			want: "$s15CoreAIDelegates12AIModelCacheC7defaultACvgZ",
		},
		{
			decl: "static CoreAIDelegates.AIModelCache.alternate.getter : CoreAIDelegates.AIModelCache",
			p: Property{Module: "CoreAIDelegates", Nominal: "AIModelCache", NominalKind: Class,
				NominalModule: "CoreAIDelegates", Name: "alternate", Type: "CoreAIDelegates.AIModelCache", Static: true},
			want: "$s15CoreAIDelegates12AIModelCacheC9alternateACvgZ",
		},
	} {
		t.Run(tt.decl, func(t *testing.T) {
			want, ok := byDecl[tt.decl]
			if !ok {
				t.Fatalf("the reproduction exported no symbol for %s", tt.decl)
			}
			if want != tt.want {
				t.Errorf("the compiler writes %q where the constant says %q", want, tt.want)
			}
			got, err := MangleAccessor(tt.p, Get)
			if err != nil {
				t.Fatalf("MangleAccessor: %v", err)
			}
			if got != want {
				t.Errorf("MangleAccessor = %q\n              want %q (from the export table)", got, want)
			}
		})
	}

	// The class var, under the controlled variation that decides what the
	// refusal for it may say. F1 set out to assert that a class var exports
	// only a dispatch thunk, which is what D1 measured, and found that the
	// statement is about overridability and not about the keyword: in a
	// FINAL class a class var cannot be overridden, so the compiler exports
	// a concrete getter for it and no thunk at all, exactly as it does for a
	// static var. In a non-final class it exports the thunk and no concrete
	// getter. Both halves are asserted here so that neither can be quoted
	// without the other.
	if _, ok := byDecl["static CoreAIDelegates.AIModelCache.overridable.getter : Swift.Int"]; !ok {
		var decls []string
		for decl := range byDecl {
			if strings.Contains(decl, "AIModelCache.overridable") {
				decls = append(decls, decl)
			}
		}
		t.Errorf("a class var of a FINAL class exported no concrete getter; what it exported is %q", decls)
	}
	for decl := range byDecl {
		if strings.Contains(decl, "AIModelCache.overridable") && strings.Contains(decl, "dispatch thunk") {
			t.Errorf("a class var of a FINAL class exported a dispatch thunk %q; there is nothing to dispatch", decl)
		}
	}
	if sym, ok := byDecl["static CoreAIDelegates.OpenCache.overridable.getter : Swift.Int"]; ok {
		t.Errorf("a class var of a NON-FINAL class exported a concrete getter %q; the refusal for that shape "+
			"rests on there being none", sym)
	}
	var openThunk string
	var openDecls []string
	for decl, sym := range byDecl {
		if strings.Contains(decl, "OpenCache.overridable") {
			openDecls = append(openDecls, decl)
			if strings.Contains(decl, "dispatch thunk") {
				openThunk = sym
			}
		}
	}
	if openThunk == "" {
		t.Errorf("a class var of a NON-FINAL class exported no dispatch thunk, so the mechanism D1 measured was not "+
			"reproduced; what it exported is %q", openDecls)
	} else {
		t.Logf("a class var of a non-final class exports %s, a dispatch thunk, and no concrete getter; "+
			"the same declaration in a final class exports a concrete getter and no thunk", openThunk)
	}
}
