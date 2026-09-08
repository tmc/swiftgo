//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestS0StringFixtureInterfaceNames(t *testing.T) {
	dir := t.TempDir()
	iface := filepath.Join(dir, "stringprep.swiftinterface")
	lib := filepath.Join(dir, "libstringprep.dylib")
	src := filepath.Join("..", "swiftclosure", "testdata", "stringprep.swift")
	cmd := exec.Command("swiftc", "-emit-library", "-emit-module", "-emit-module-interface-path", iface, "-enable-library-evolution", "-module-name", "stringprep", "-swift-version", "5", "-Onone", "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v\n%s", err, out)
	}
	f, err := os.Open(iface)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	parsed, err := swiftinterface.Parse(f, "stringprep")
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Decls) != 6 {
		t.Fatalf("decls=%d, want 6", len(parsed.Decls))
	}
	for i, want := range []string{"installA", "installB", "readA", "readB", "clearA", "clearB"} {
		if got := parsed.Decls[i].Name; got != want {
			t.Errorf("decl %d name=%q, want %q; decl=%+v", i, got, want, parsed.Decls[i])
		}
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	g := Generator{Module: "stringprep", Header: parsed.Header, MinimumMacOS: "26.0", Library: lib, Decls: parsed.Decls, Probe: resolveAll, VoidFuncs: []string{"installA", "installB", "clearA", "clearB"}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bound) != 6 || len(res.Refused) != 0 {
		t.Fatalf("bound=%+v refused=%+v", res.Bound, res.Refused)
	}
	for i, want := range []string{"InstallA", "InstallB", "ReadA", "ReadB", "ClearA", "ClearB"} {
		if got := res.Bound[i].GoName; got != want {
			t.Errorf("binding %d GoName=%q, want %q", i, got, want)
		}
		if got := res.Bound[i].Symbol; got == "" {
			t.Errorf("binding %s has empty symbol", want)
		}
	}
	outDir := s0WriteGeneratedPackage(t, res.Files)
	cmd = exec.Command("go", "test", "-run", "^$", ".")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated package does not compile cgo-free: %v\n%s", err, out)
	}
}

func s0WriteGeneratedPackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := "module github.com/tmc/swiftgo/s0stringprep\n\ngo 1.25\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "mod", "tidy")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare generated module: %v\n%s", err, out)
	}
	return dir
}
