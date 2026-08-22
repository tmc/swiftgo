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

// TestA1AsyncAgainstTheCompiler gates the Ya marker against swiftc rather than
// against a table written here. Before A1 this package had no async field at
// all, so an async declaration mangled to the symbol of a SYNCHRONOUS
// declaration that does not exist — a well-formed name, no error, and nothing
// in the image to resolve. The negative half below is what says so.
func TestA1AsyncAgainstTheCompiler(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "a1mangle.swift")
	if err := os.WriteFile(src, []byte(`
public func amWrap(_ x: Swift.Int) async -> Swift.Int { return x &+ 1 }
public func amThrows(_ x: Swift.Int) async throws -> Swift.Int { return x &+ 1 }
public func amVoid(_ x: Swift.Int) async { _ = x }
public func amLabelled(count n: Swift.Int) async -> Swift.Int { return n }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "liba1mangle.dylib")
	cmd := exec.Command("swiftc", "-emit-library", "-enable-library-evolution",
		"-module-name", "a1mangle", "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command("nm", "-gU", lib).Output()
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

	for _, tc := range []struct {
		name string
		f    Func
	}{
		{"amWrap", Func{Module: "a1mangle", Name: "amWrap", Params: []string{"Swift.Int"}, Result: "Swift.Int", Async: true}},
		{"amThrows", Func{Module: "a1mangle", Name: "amThrows", Params: []string{"Swift.Int"}, Result: "Swift.Int", Async: true, Throws: true}},
		{"amVoid", Func{Module: "a1mangle", Name: "amVoid", Params: []string{"Swift.Int"}, Async: true}},
		{"amLabelled", Func{Module: "a1mangle", Name: "amLabelled", Params: []string{"Swift.Int"}, Labels: []string{"count"}, Result: "Swift.Int", Async: true}},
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
		if afp := AsyncFunctionPointer(sym); !exported[afp] {
			t.Errorf("%s: async function pointer %s is not exported", tc.name, afp)
		}

		// The negative half. The same declaration mangled without the
		// marker is a name the compiler did not emit, which is what the
		// missing field used to produce silently.
		sync := tc.f
		sync.Async = false
		bad, err := MangleFunc(sync)
		if err != nil {
			t.Errorf("%s: mangling without Async: %v", tc.name, err)
			continue
		}
		if bad == sym {
			t.Errorf("%s: Async changed nothing; the marker is not observable", tc.name)
		}
		if exported[bad] {
			t.Errorf("%s: the synchronous spelling %s is exported too, so this case cannot show the mistake", tc.name, bad)
		}
	}
}
