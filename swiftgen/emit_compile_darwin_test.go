//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// TestGeneratedSourceBuilds is the type-checking half of
// TestGeneratedSourceParses. Parsing cannot catch an omitted import or a field
// the emitter references but did not declare; building the generated package
// catches both.
func TestGeneratedSourceBuilds(t *testing.T) {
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
}

func buildGeneratedPackage(t *testing.T, files map[string][]byte) {
	t.Helper()
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("testdata", "compile")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for name, data := range files {
		if filepath.Ext(name) != ".go" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "build", ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated package does not compile: %v\n%s", err, out)
	}
	t.Logf("COMPILES: generated package %s", dir)
}
