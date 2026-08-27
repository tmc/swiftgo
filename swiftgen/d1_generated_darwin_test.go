//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// TestGeneratedD1ThunkCall is the generated-package falsifier for class
// dispatch. The two Swift implementations deliberately return different
// answers; a base answer here proves that the generated binding called the
// direct body instead of the Tj thunk.
func TestGeneratedD1ThunkCall(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	g := Generator{
		Module: "swiftfixture", Library: fixtureLib, Header: fixtureHeader,
		MinimumMacOS: "26.0", Decls: fixtureDecls, Protocols: fixtureProtocols,
		Probe: fixtureProbe, SwiftFlags: []string{"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture", "-Xlinker", "-rpath", "-Xlinker", fixtureDir},
		SwiftEnv: []string{"DYLD_LIBRARY_PATH=" + fixtureDir}, AsyncFuncs: fixtureAsyncFuncs,
	}
	decls := make([]swiftinterface.Decl, 0, len(g.Decls))
	for _, d := range g.Decls {
		if d.ParentType == "D1xThunkSub" {
			continue
		}
		decls = append(decls, d)
	}
	g.Decls = decls
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	outDir, err := os.MkdirTemp("testdata", "gend1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(outDir) })
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(outDir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	test := []byte(`package swiftfixture

import (
    "testing"
    "github.com/tmc/swiftgo/swiftcall"
    "github.com/tmc/swiftgo/swiftdispatch"
    "github.com/tmc/swiftgo/swiftruntime"
)

func TestGeneratedD1(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil { t.Fatal(err) }
	rt, err := swiftruntime.Open()
	if err != nil { t.Fatal(err) }
	typ, err := rt.TypeByMangledName("12swiftfixture11D1xThunkSubC")
	if err != nil { t.Fatal(err) }
	baseType, err := rt.TypeByMangledName("12swiftfixture12D1xThunkBaseC")
	if err != nil { t.Fatal(err) }
	entry, err := swiftdispatch.Resolve(rt, "$s12swiftfixture11D1xThunkSubC4seedACSi_tcfC", swiftcall.SelfMetatype)
	if err != nil { t.Fatal(err) }
	obj, err := swiftdispatch.Call(entry, typ.Pointer(), []swiftcall.Arg{swiftcall.Int(7)})
	if err != nil { t.Fatal(err) }
	base := &D1xThunkBase{lib: h, gen: h.gen, object: obj.R1}
	gotSub, err := base.Code(3)
	if err != nil { t.Fatal(err) }
	seed, err := base.Seed()
	if err != nil { t.Fatal(err) }
	if seed != 7 { t.Fatalf("generated non-final property getter = %d, want 7", seed) }
	entryBase, err := swiftdispatch.Resolve(rt, "$s12swiftfixture12D1xThunkBaseC4seedACSi_tcfC", swiftcall.SelfMetatype)
	if err != nil { t.Fatal(err) }
	baseObj, err := swiftdispatch.Call(entryBase, baseType.Pointer(), []swiftcall.Arg{swiftcall.Int(7)})
	if err != nil { t.Fatal(err) }
	baseValue := &D1xThunkBase{lib: h, gen: h.gen, object: baseObj.R1}
	gotBase, err := baseValue.Code(3)
	if err != nil { t.Fatal(err) }
	if gotBase == gotSub { t.Fatalf("base and subclass answers are equal: %d", gotBase) }
	if gotSub != 100307 { t.Fatalf("subclass thunk answer = %d, want 100307", gotSub) }
}
`)
	name := filepath.Join(outDir, "zz_d1_generated_test.go")
	if err := os.WriteFile(name, test, 0o644); err != nil {
		t.Fatal(err)
	}
	const testName = "TestGeneratedD1"
	cmd := namedGoTestCommand(outDir, testName)
	cmd.Env = append(os.Environ(), "DYLD_LIBRARY_PATH="+fixtureDir)
	if out, err := runNamedGoTest(cmd, testName); err != nil {
		t.Fatalf("generated D1 thunk call failed: %v\n%s", err, out)
	} else {
		t.Logf("required nested test %s ran and passed:\n%s", testName, out)
	}
}
