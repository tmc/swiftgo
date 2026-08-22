//go:build darwin

package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
)

// punycodeDecls are the declarations the test dylib exports. Each name needs
// punycode: an accent, a leading non-ASCII scalar, an all-CJK name, and a
// name mixing ASCII with an astral-plane scalar.
var punycodeDecls = []struct {
	swift string // the declaration
	name  string
	kind  Nominal
}{
	{"public struct Café {}", "Café", Struct},
	{"public struct Ünicode {}", "Ünicode", Struct},
	{"public class 日本語 {}", "日本語", Class},
	{"public enum Emoji🚀 { case a }", "Emoji🚀", Enum},
}

const punycodeModule = "PunyMod"

// buildPunycodeDylib compiles punycodeDecls into a library-evolution dylib and
// returns its path. It skips the test if swiftc is unavailable.
func buildPunycodeDylib(t *testing.T) string {
	t.Helper()
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Skipf("swiftc unavailable: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "Puny.swift")
	var b strings.Builder
	for _, d := range punycodeDecls {
		b.WriteString(d.swift)
		b.WriteString("\n")
	}
	if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "lib"+punycodeModule+".dylib")
	cmd := exec.Command(swiftc, "-emit-library", "-enable-library-evolution",
		"-module-name", punycodeModule, "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("swiftc: %v\n%s", err, out)
	}
	return lib
}

// TestPunycodeDlsym is the check with teeth. The demangler drops information,
// so a round trip cannot show that a punycoded symbol is right; only resolving
// it against an image the Swift compiler produced can.
func TestPunycodeDlsym(t *testing.T) {
	lib := buildPunycodeDylib(t)
	h, err := dl.Dlopen(lib, dl.RTLD_LAZY)
	if err != nil {
		t.Skipf("dlopen: %v", err)
	}
	defer dl.Dlclose(h)

	for _, d := range punycodeDecls {
		t.Run(d.name, func(t *testing.T) {
			for _, kind := range []Nominal{Struct, Class, Enum} {
				sym, err := MangleMetadataAccessor(punycodeModule, d.name, kind, nil)
				if err != nil {
					t.Fatal(err)
				}
				_, err = dl.Dlsym(h, sym)
				if kind == d.kind {
					if err != nil {
						t.Errorf("%s: want resolved, got %v", sym, err)
					}
				} else if err == nil {
					t.Errorf("%s: resolved, want missing", sym)
				}
			}
		})
	}
}

// TestPunycodeAgainstSwiftc compares the mangled symbols byte for byte with
// the ones in the dylib's symbol table, which pins the encoding itself rather
// than just the fact that something resolves.
func TestPunycodeAgainstSwiftc(t *testing.T) {
	lib := buildPunycodeDylib(t)
	nm, err := exec.LookPath("nm")
	if err != nil {
		t.Skipf("nm unavailable: %v", err)
	}
	out, err := exec.Command(nm, "-gU", lib).Output()
	if err != nil {
		t.Skipf("nm: %v", err)
	}
	// Mach-O symbol names carry a leading underscore.
	have := make(map[string]bool)
	for _, line := range strings.Split(string(out), "\n") {
		if i := strings.LastIndex(line, " _"); i >= 0 {
			have[line[i+2:]] = true
		}
	}
	for _, d := range punycodeDecls {
		sym, err := MangleMetadataAccessor(punycodeModule, d.name, d.kind, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !have[sym] {
			t.Errorf("%s.%s: mangled %q, not in the compiler's symbol table", punycodeModule, d.name, sym)
		}
	}
}

// TestPunycodeSwiftDemangle cross-checks with the toolchain's demangler, which
// is a different implementation from the one that emitted the dylib.
func TestPunycodeSwiftDemangle(t *testing.T) {
	out, err := exec.Command("xcrun", "--find", "swift-demangle").Output()
	if err != nil {
		t.Skipf("swift-demangle unavailable: %v", err)
	}
	tool := strings.TrimSpace(string(out))

	for _, d := range punycodeDecls {
		sym, err := MangleMetadataAccessor(punycodeModule, d.name, d.kind, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := exec.Command(tool, "-compact", sym).Output()
		if err != nil {
			t.Fatalf("swift-demangle %s: %v", sym, err)
		}
		want := punycodeModule + "." + d.name
		if !strings.Contains(string(got), want) {
			t.Errorf("swift-demangle(%q) = %q, want it to name %s", sym, strings.TrimSpace(string(got)), want)
		}
	}
}
