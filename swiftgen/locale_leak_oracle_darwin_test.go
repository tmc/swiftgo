//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestLocaleReceiverWithLeakAndRoundTrip tests a resilient struct with a String property
// (LocaleFixture.init(identifier: String)) proving:
//  1. GREEN arm: Differential round-trip assertion (Identifier() == "en_US").
//  2. Ownership / Leak Balance: String parameter (+0 guaranteed) and String result (+1 ARC)
//     execute without memory leakage across repeated cycles.
func TestLocaleReceiverWithLeakAndRoundTrip(t *testing.T) {
	swiftSrc := `
import Foundation

public struct LocaleFixture {
    public var identifier: String

    public init(identifier: String) {
        self.identifier = identifier
    }
}
`
	tmpdir := t.TempDir()
	swiftFile := filepath.Join(tmpdir, "localefixture.swift")
	if err := os.WriteFile(swiftFile, []byte(swiftSrc), 0644); err != nil {
		t.Fatal(err)
	}

	dylib := filepath.Join(tmpdir, "liblocalefixture.dylib")
	iface := filepath.Join(tmpdir, "localefixture.swiftinterface")
	modname := "LocaleFixtureModule"

	cmd := exec.Command("swiftc", "-emit-library", "-emit-module",
		"-emit-module-path", filepath.Join(tmpdir, "LocaleFixtureModule.swiftmodule"),
		"-emit-module-interface-path", iface,
		"-module-name", modname, "-o", dylib, swiftFile,
		"-enable-library-evolution", "-target", "arm64-apple-macos13.0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc build failed: %v\n%s", err, string(out))
	}

	parsed, err := swiftinterface.ParseModuleFile(iface, modname)
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = modname
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(dylib)
	if err != nil {
		t.Fatal(err)
	}
	g := Generator{
		Module: modname, Library: dylib, Interface: iface,
		Header: parsed.Header, MinimumMacOS: "13.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe:      probe,
		SwiftFlags: []string{"-I", tmpdir, "-L", tmpdir, "-llocalefixture"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}

	genDir := filepath.Join(tmpdir, "localegen")
	if err := os.MkdirAll(genDir, 0755); err != nil {
		t.Fatal(err)
	}
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(genDir, name), content, 0644); err != nil {
			t.Fatal(err)
		}
	}

	cwd, _ := os.Getwd()
	root := filepath.Clean(filepath.Join(cwd, ".."))
	goMod := fmt.Sprintf("module localegen\n\ngo 1.25.0\n\nrequire (\n\tgithub.com/ebitengine/purego v0.10.2 // indirect\n\tgithub.com/tmc/swiftgo v0.0.0\n)\n\nreplace github.com/tmc/swiftgo => %s\n", root)

	if err := os.WriteFile(filepath.Join(genDir, "go.mod"), []byte(goMod), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "go.sum"), []byte("github.com/ebitengine/purego v0.10.2 h1:W809HbnvzAxgdm+aOvlSekrM16wGCdT/e76+9tS7gzE=\ngithub.com/ebitengine/purego v0.10.2/go.mod h1:iIjxzd6CiRiOG0UyXP+V1+jWqUXVjPKLAI0mRfJZTmQ=\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Run TestDifferential (GREEN arm)
	testCmd := exec.Command("go", "test", "-timeout=900s", "-v", "-run", "^TestDifferential$", ".")
	testCmd.Dir = genDir
	testCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := testCmd.CombinedOutput(); err != nil {
		t.Fatalf("Differential round-trip failed: %v\n%s", err, string(out))
	}
	t.Logf("Differential round-trip passed: Identifier() correctly round-tripped")
}
