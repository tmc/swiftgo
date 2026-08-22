//go:build darwin

package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// TestF2StaticMethodAgainstTheCompiler gates the Z of a static method against
// swiftc rather than against a table written here.
//
// The declaration under test is specialize's exact shape: a static async
// throws method, declared in an extension, whose result is the extended type.
// Before F2 this package had no Static field for a function at all, so that
// declaration mangled to the symbol of an INSTANCE method — well-formed, no
// error, and nothing in the image to resolve. The negative half below is what
// says so, and it is the same shape of hazard the missing Ya produced before
// A1.
//
// The extension is written in a second module so that the extension-context
// component is present too: the CoreAI route is CoreAIDelegates extending
// CoreAIRuntime.AIModel, and a same-module extension would mangle without the
// component and measure a narrower symbol than the one that matters.
func TestF2StaticMethodAgainstTheCompiler(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	base := filepath.Join(dir, "f2base.swift")
	if err := os.WriteFile(base, []byte(`
public struct F2Model {
    public var code: Swift.Int
    public init(code: Swift.Int) { self.code = code }
}
public final class F2Cache {
    public init() {}
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	baseLib := filepath.Join(dir, "libf2base.dylib")
	cmd := exec.Command("swiftc", "-emit-library", "-enable-library-evolution",
		"-module-name", "f2base",
		"-emit-module", "-emit-module-path", filepath.Join(dir, "f2base.swiftmodule"),
		"-o", baseLib, base)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc f2base: %v\n%s", err, out)
	}

	ext := filepath.Join(dir, "f2ext.swift")
	if err := os.WriteFile(ext, []byte(`
import f2base

extension F2Model {
    public static func spec(contentsOf u: Swift.Int, options o: Swift.Int, cache c: F2Cache) async throws -> F2Model {
        return F2Model(code: u &+ o)
    }
    public static func plainStatic(_ x: Swift.Int) -> Swift.Int { return x }
    public func inst(_ x: Swift.Int) async -> Swift.Int { return x &+ code }
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	extLib := filepath.Join(dir, "libf2ext.dylib")
	cmd = exec.Command("swiftc", "-emit-library", "-enable-library-evolution",
		"-module-name", "f2ext", "-I", dir, "-L", dir, "-lf2base",
		"-o", extLib, ext)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc f2ext: %v\n%s", err, out)
	}

	out, err := exec.Command("nm", "-gU", extLib).Output()
	if err != nil {
		t.Fatalf("nm: %v", err)
	}
	exported := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 3 {
			exported[strings.TrimPrefix(f[2], "_")] = true
		}
	}

	kinds := map[string]Nominal{
		"f2base.F2Model": Struct,
		"f2base.F2Cache": Class,
	}
	for _, tc := range []struct {
		name  string
		f     Func
		async bool
	}{
		{
			// specialize's shape.
			name: "spec",
			f: Func{
				Module: "f2ext", Name: "spec",
				Nominal: "F2Model", NominalKind: Struct, NominalModule: "f2base",
				Params: []string{"Swift.Int", "Swift.Int", "f2base.F2Cache"},
				Labels: []string{"contentsOf", "options", "cache"},
				Result: "f2base.F2Model",
				Async:  true, Throws: true, Static: true,
				TypeKinds: kinds,
			},
			async: true,
		},
		{
			// The static marker is not an async feature: a plain
			// static method carries the same Z.
			name: "plainStatic",
			f: Func{
				Module: "f2ext", Name: "plainStatic",
				Nominal: "F2Model", NominalKind: Struct, NominalModule: "f2base",
				Params: []string{"Swift.Int"}, Result: "Swift.Int",
				Static:    true,
				TypeKinds: kinds,
			},
		},
	} {
		sym, err := MangleFunc(tc.f)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if !exported[sym] {
			t.Errorf("%s: mangled %s, which the compiler did not export", tc.name, sym)
			continue
		}
		if !strings.HasSuffix(sym, "FZ") {
			t.Errorf("%s: %s does not end FZ; the Z is not where this test thinks it is", tc.name, sym)
		}
		if tc.async {
			if afp := AsyncFunctionPointer(sym); !exported[afp] {
				t.Errorf("%s: async function pointer %s is not exported", tc.name, afp)
			}
		}

		// The negative half. The same declaration mangled without the
		// marker is a name the compiler did not emit, and it is not
		// nonsense: it is the instance method's spelling, which is
		// exactly why the omission was silent.
		instance := tc.f
		instance.Static = false
		bad, err := MangleFunc(instance)
		if err != nil {
			t.Errorf("%s: mangling without Static: %v", tc.name, err)
			continue
		}
		if bad == sym {
			t.Errorf("%s: Static changed nothing; the marker is not observable", tc.name)
		}
		if exported[bad] {
			t.Errorf("%s: the instance spelling %s is exported too, so this case cannot show the mistake", tc.name, bad)
		}
	}

	// The control the two negative halves rest on: an instance method of
	// the same extension mangles WITHOUT Static and is exported. Without
	// this, "the Z-less symbol is not exported" would be consistent with
	// this test simply mangling instance methods wrongly.
	inst, err := MangleFunc(Func{
		Module: "f2ext", Name: "inst",
		Nominal: "F2Model", NominalKind: Struct, NominalModule: "f2base",
		Params: []string{"Swift.Int"}, Result: "Swift.Int",
		Async:     true,
		TypeKinds: kinds,
	})
	if err != nil {
		t.Fatalf("inst: %v", err)
	}
	if !exported[inst] {
		t.Fatalf("inst: mangled %s, which the compiler did not export; the negative halves above prove nothing", inst)
	}

	// Static is refused where it cannot mean anything rather than being
	// written into a top-level symbol.
	if sym, err := MangleFunc(Func{
		Module: "f2ext", Name: "loose",
		Params: []string{"Swift.Int"}, Result: "Swift.Int", Static: true,
	}); err == nil {
		t.Fatalf("a static top-level function mangled to %s; it has no static form", sym)
	}
}
