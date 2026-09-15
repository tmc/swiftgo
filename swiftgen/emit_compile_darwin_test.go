//go:build darwin && swiftgenmutation

package swiftgen

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// TestGeneratedSourceBuilds is the type-checking half of
// TestGeneratedSourceParses. Parsing cannot catch an omitted import or a field
// the emitter references but did not declare; building the generated package
// catches both.
func TestGeneratedSourceBuilds(t *testing.T) {
	t.Run("nonthrowing scalar async", func(t *testing.T) {
		decl := directFunc("value", nil, "Swift.Int")
		decl.IsAsync = true
		g := Generator{
			Module: "mp", Header: testHeader("mp"), MinimumMacOS: "26.0",
			Library: "libmp.dylib", Decls: []swiftinterface.Decl{decl},
			Probe: resolveAll, AsyncFuncs: []string{"value"},
		}
		res, err := g.Generate()
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Bound) != 1 || len(res.Refused) != 0 {
			t.Fatalf("bound=%d refused=%v", len(res.Bound), res.Refused)
		}
		buildGeneratedPackage(t, res.Files)
	})

	t.Run("direct symbols without runtime", func(t *testing.T) {
		g := Generator{
			Module:       "mp",
			Header:       testHeader("mp"),
			MinimumMacOS: "26.0",
			Library:      "libmp.dylib",
			Decls: []swiftinterface.Decl{
				directFunc("noArgs", nil, "Swift.Int"),
				directFunc("add", []swiftinterface.Param{p("", "Swift.Int"), p("", "Swift.Int")}, "Swift.Int"),
			},
			Probe: resolveAll,
		}
		res, err := g.Generate()
		if err != nil {
			t.Fatal(err)
		}
		buildGeneratedPackage(t, res.Files)
	})

	t.Run("runtime symbols without receivers", func(t *testing.T) {
		g := Generator{Module: "mp", MinimumMacOS: "26.0", Library: "libmp.dylib"}
		res := &Result{
			Metadata: []MetadataBinding{{
				Type: "mp.Value", GoName: "Value", Symbol: "$s2mp5ValueVMa",
				Plan: swiftcall.Plan{Symbol: "$s2mp5ValueVMa"},
			}},
			OwnedValues: []OwnedValue{{
				TypeName: "Value", GoName: "Value", Metadata: "$s2mp5ValueVMa",
				MetadataPlan: swiftcall.Plan{Symbol: "$s2mp5ValueVMa"},
			}},
		}
		src, err := g.emitPackage("mp", res)
		if err != nil {
			t.Fatal(err)
		}
		buildGeneratedPackage(t, map[string][]byte{"mp.gen.go": src})
	})

	t.Run("owned value supplied by receiver", func(t *testing.T) {
		g := Generator{Module: "mp", MinimumMacOS: "26.0", Library: "libmp.dylib"}
		res := &Result{
			Bound: []Binding{{
				GoName: "MakeValue", SwiftName: "makeValue", Symbol: "$s2mp9makeValueAA0D0VyF",
				Result: "*Value", ValueResult: "Value", ValueResultGo: "Value",
				Plan: swiftcall.Plan{Symbol: "$s2mp9makeValueAA0D0VyF", IndirectResult: true},
			}},
			Receivers: []ReceiverBinding{accS1Shaped("Value")},
			OwnedValues: []OwnedValue{{
				TypeName: "Value", GoName: "Value", Metadata: "$s2mp5ValueVMa",
				MetadataPlan: swiftcall.Plan{Symbol: "$s2mp5ValueVMa"},
			}},
		}
		src, err := g.emitPackage("mp", res)
		if err != nil {
			t.Fatal(err)
		}
		buildGeneratedPackage(t, map[string][]byte{"mp.gen.go": src})
	})

	t.Run("leading underscore module", func(t *testing.T) {
		g := Generator{
			Module:       "_Planted",
			Header:       testHeader("_Planted"),
			MinimumMacOS: "26.0",
			Library:      "libPlanted.dylib",
			Probe:        resolveAll,
		}
		res, err := g.Generate()
		if err != nil {
			t.Fatal(err)
		}
		buildGeneratedPackageFresh(t, res.Files)
	})

	t.Run("foreign host negative tests abstain", func(t *testing.T) {
		g := Generator{
			Module:       "mp",
			Header:       testHeader("mp"),
			MinimumMacOS: "99.0",
			Library:      "libmp.dylib",
			Decls: []swiftinterface.Decl{
				directFunc("noArgs", nil, "Swift.Int"),
			},
			Probe: resolveAll,
		}
		res, err := g.Generate()
		if err != nil {
			t.Fatal(err)
		}
		dir := writeGeneratedPackage(t, res.Files)
		cmd := exec.Command("go", "test", "-timeout=900s", "-run", "TestOpenRefusesAHostBelowTheDeploymentTarget|TestOpenMissingSymbol", "-count=1", "-v", ".")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("generated foreign-host tests failed: %v\n%s", err, out)
		}
		for _, name := range []string{"TestOpenRefusesAHostBelowTheDeploymentTarget", "TestOpenMissingSymbol"} {
			if !strings.Contains(string(out), "--- SKIP: "+name) {
				t.Fatalf("generated foreign-host test %s did not abstain:\n%s", name, out)
			}
		}
		t.Logf("FOREIGN: generated negative tests named their unavailable host target\n%s", out)
	})

	t.Run("receiver with float parameters test compiles", func(t *testing.T) {
		g := Generator{Module: "mp", MinimumMacOS: "26.0", Library: "libmp.dylib"}
		recv := accS1Shaped("FloatValue")
		recv.InitParams = []string{"float64"}
		recv.InitLabels = []string{"val"}
		recv.Methods = []MethodBinding{{
			GoName:    "Scale",
			SwiftName: "scale",
			Params:    []string{"float64"},
			Labels:    []string{""},
			Result:    "float64",
		}}
		res := &Result{
			Receivers: []ReceiverBinding{recv},
			OwnedValues: []OwnedValue{{
				TypeName: "FloatValue", GoName: "FloatValue", Metadata: "$s2mp10FloatValueVMa",
				MetadataPlan: swiftcall.Plan{Symbol: "$s2mp10FloatValueVMa"},
			}},
		}
		pkgSrc, err := g.emitPackage("mp", res)
		if err != nil {
			t.Fatal(err)
		}
		testSrc, err := g.emitVerify("mp", res.Bound, res.Receivers)
		if err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{
			"mp.gen.go":      pkgSrc,
			"mp.gen_test.go": testSrc,
		}
		buildGeneratedTestPackage(t, files)

		// Polarity tooth: removing "math" import from generated test file
		// when receiver methods use float must cause go test -c to fail.
		tampered := strings.Replace(string(testSrc), "\t\"math\"\n", "", 1)
		if tampered == string(testSrc) {
			t.Fatal("expected testSrc to import math, but import not found")
		}
		files["mp.gen_test.go"] = []byte(tampered)
		dir := writeGeneratedPackage(t, files)
		cmd := exec.Command("go", "test", "-c", "-o", "/dev/null", ".")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("expected build failure when math import is omitted, but build succeeded:\n%s", out)
		}
	})
}

// buildGeneratedTestPackage asserts that both the generated implementation
// and generated test file compile and type-check.
//
// This is distinct from the drift gate (TestCommittedOutputIsCurrent), which
// checks currency against committed interfaces; buildGeneratedTestPackage
// asserts that freshly-emitted test code forms a valid Go test package.
func buildGeneratedTestPackage(t *testing.T, files map[string][]byte) {
	t.Helper()
	dir := writeGeneratedPackage(t, files)
	cmd := exec.Command("go", "test", "-c", "-o", "/dev/null", ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated test package does not compile: %v\n%s", err, out)
	}
	t.Logf("COMPILES TEST: generated package %s", dir)
}

func buildGeneratedPackage(t *testing.T, files map[string][]byte) {
	t.Helper()
	dir := writeGeneratedPackage(t, files)
	cmd := exec.Command("go", "build", ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated package does not compile: %v\n%s", err, out)
	}
	t.Logf("COMPILES: generated package %s", dir)
}

func buildGeneratedPackageFresh(t *testing.T, files map[string][]byte) {
	t.Helper()
	dir := writeGeneratedPackage(t, files)
	list := exec.Command("go", "list", "-json", ".")
	list.Dir = dir
	out, err := list.CombinedOutput()
	if err != nil {
		t.Fatalf("generated package has no compilable Go source: %v\n%s", err, out)
	}
	var pkg struct {
		ImportPath string
		GoFiles    []string
	}
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode generated package: %v", err)
	}
	if len(pkg.GoFiles) == 0 {
		t.Fatal("generated package has no compilable Go source: the go tool ignored every emitted file")
	}
	cmd := exec.Command("go", "build", "-a", "-x", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOCACHE="+t.TempDir())
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated package does not compile: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "/compile ") || !strings.Contains(string(out), "-p "+pkg.ImportPath) {
		t.Fatalf("go build exited without compiling %s:\n%s", pkg.ImportPath, out)
	}
	t.Logf("COMPILES FRESH: %s with %d Go file(s)", pkg.ImportPath, len(pkg.GoFiles))
}

func writeGeneratedPackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := "module github.com/tmc/swiftgo/swiftgencompile\n\ngo 1.25\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if filepath.Ext(name) != ".go" {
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
		t.Fatalf("prepare generated package module: %v\n%s", err, out)
	}
	return dir
}
