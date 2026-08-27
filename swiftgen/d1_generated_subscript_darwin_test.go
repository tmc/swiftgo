//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

func TestGeneratedNonFinalSubscriptCall(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	g := Generator{Module: "swiftfixture", Library: fixtureLib, Header: fixtureHeader, MinimumMacOS: "26.0", Decls: fixtureDecls, Protocols: fixtureProtocols, Probe: fixtureProbe, SwiftFlags: []string{"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture", "-Xlinker", "-rpath", "-Xlinker", fixtureDir}, SwiftEnv: []string{"DYLD_LIBRARY_PATH=" + fixtureDir}}
	g.skipSoleMetrics = true
	g.measureClassReceiver = true
	decls := make([]swiftinterface.Decl, 0, len(g.Decls))
	for _, d := range g.Decls {
		if d.ParentType == "T3xOpenSub" || d.Name == "T3xOpenSub" {
			decls = append(decls, d)
		}
	}
	g.Decls = decls
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	outDir, err := os.MkdirTemp("testdata", "gentsub")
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

import "testing"

func TestGeneratedSubscript(t *testing.T) {
    h, err := Open(libraryPath)
    if err != nil { t.Fatal(err) }
    v, err := h.NewT3xOpenSub(10)
    if err != nil { t.Fatal(err) }
    got, err := v.At(3)
    if err != nil { t.Fatal(err) }
    if got != 25 { t.Fatalf("getter = %d, want 25", got) }
    if err := v.SetAt(3, 100); err != nil { t.Fatal(err) }
    got, err = v.At(3)
    if err != nil { t.Fatal(err) }
    if got != 100 { t.Fatalf("setter/getter = %d, want 100", got) }
}
`)
	if err := os.WriteFile(filepath.Join(outDir, "zz_generated_subscript_test.go"), test, 0o644); err != nil {
		t.Fatal(err)
	}
	const testName = "TestGeneratedSubscript"
	cmd := namedGoTestCommand(outDir, testName)
	cmd.Env = append(os.Environ(), "DYLD_LIBRARY_PATH="+fixtureDir)
	if out, err := runNamedGoTest(cmd, testName); err != nil {
		t.Fatalf("generated subscript call failed: %v\n%s", err, out)
	} else {
		t.Logf("required nested test %s ran and passed:\n%s", testName, out)
	}
}
