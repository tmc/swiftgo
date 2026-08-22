package swiftinterface_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// TestLibraryEvolutionIsInTheHeader compiles one source twice, once with
// library evolution and once without, and reads both interfaces. The flag is
// the only difference swiftgo can see between a module it may bind and one it
// may not, and the check that it is really recorded there — rather than
// inferred from the declarations, or assumed — has to be made against swiftc
// rather than against a hand-written header.
func TestLibraryEvolutionIsInTheHeader(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "EvoProbe.swift")
	if err := os.WriteFile(src, []byte("public func answer() -> Swift.Int { 42 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	build := func(name string, extra ...string) swiftinterface.Header {
		t.Helper()
		out := filepath.Join(dir, name)
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		iface := filepath.Join(out, "EvoProbe.swiftinterface")
		args := append([]string{
			"-language-mode", "5",
			"-emit-library", "-module-name", "EvoProbe",
			"-emit-module", "-emit-module-path", filepath.Join(out, "EvoProbe.swiftmodule"),
			"-emit-module-interface", "-emit-module-interface-path", iface,
			"-o", filepath.Join(out, "libEvoProbe.dylib"),
		}, extra...)
		cmd := exec.Command("swiftc", append(args, src)...)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("swiftc %s: %v\n%s", name, err, b)
		}
		f, err := swiftinterface.ParseModuleFile(iface, "EvoProbe")
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		if len(f.Decls) == 0 {
			t.Fatalf("%s interface declared nothing", name)
		}
		return f.Header
	}

	evo := build("evo", "-enable-library-evolution")
	plain := build("plain")

	if !evo.LibraryEvolution {
		t.Errorf("library-evolution build: LibraryEvolution = false, header %+v", evo)
	}
	if plain.LibraryEvolution {
		t.Errorf("plain build: LibraryEvolution = true, header %+v", plain)
	}
	// Everything else about the two builds is the same host and the same
	// source, so any other difference means the envelope is reading
	// something it should not.
	a, b := evo, plain
	a.LibraryEvolution, b.LibraryEvolution = false, false
	a.Flags, b.Flags = nil, nil
	if !reflect.DeepEqual(a, b) {
		t.Errorf("the two headers differ by more than the flag:\n%+v\n%+v", a, b)
	}

	req := swiftinterface.Requirements{Architecture: "arm64", Platform: "macosx", Module: "EvoProbe"}
	if err := evo.Validate(req); err != nil {
		t.Errorf("Validate on the library-evolution build: %v", err)
	}
	if err := plain.Validate(req); err == nil {
		t.Error("Validate accepted a module built without library evolution")
	}
}
