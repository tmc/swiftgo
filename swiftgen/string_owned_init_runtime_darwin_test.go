//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestInitializerStringRuntime exercises both runtime behavior and ownership
// balance against the shipping Speech framework. The leaking loop is the
// calibration: the balanced loop is evidence only when the same run observes
// the deliberately omitted Close growing the live-block count.
func TestInitializerStringRuntime(t *testing.T) {
	g := sdkGenerator(t, "Speech")
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generate Speech: %v", err)
	}
	dir := writeStringRuntimePackage(t, res.Files)
	const names = "TestInitializerStringRoundTrip|TestInitializerStringBalance"
	cmd := exec.Command("go", "test", "-run", "^("+names+")$", "-count=1", "-timeout=20m", "-v", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated Speech runtime tests: %v\n%s", err, out)
	}
	text := string(out)
	if strings.Contains(text, "[no tests to run]") {
		t.Fatalf("generated Speech runtime tests matched nothing:\n%s", text)
	}
	for _, name := range strings.Split(names, "|") {
		if !strings.Contains(text, "=== RUN   "+name) || !strings.Contains(text, "--- PASS: "+name) {
			t.Fatalf("generated Speech runtime test %s did not run and pass:\n%s", name, text)
		}
	}
	t.Logf("generated Speech runtime ownership arms ran:\n%s", text)
}

func writeStringRuntimePackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := "module github.com/tmc/swiftgo/stringinitruntime\n\ngo 1.25\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => " + root + "\n"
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
	const runtimeTest = `package speech

import (
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

const probe = "swiftgo-nested-extension-probe-9137"

func TestInitializerStringRoundTrip(t *testing.T) {
	lib, err := Open("/System/Library/Frameworks/Speech.framework/Speech")
	if err != nil { t.Fatalf("open: %v", err) }
	defer lib.Close()
	for i := 0; i < 50; i++ {
		v, err := lib.NewSFCustomLanguageModelDataPhraseCount(probe, 7351)
		if err != nil { t.Fatalf("New iteration %d: %v", i, err) }
		got, err := v.Phrase()
		if err != nil { t.Fatalf("Phrase iteration %d: %v", i, err) }
		if got != probe { t.Fatalf("Phrase iteration %d = %q, want %q", i, got, probe) }
		if err := v.Close(); err != nil { t.Fatalf("Close iteration %d: %v", i, err) }
	}
}

func TestInitializerStringBalance(t *testing.T) {
	lib, err := Open("/System/Library/Frameworks/Speech.framework/Speech")
	if err != nil { t.Fatalf("open: %v", err) }
	defer lib.Close()
	balanced := func(n int) {
		for i := 0; i < n; i++ {
			v, err := lib.NewSFCustomLanguageModelDataPhraseCount(probe, 7351)
			if err != nil { t.Fatalf("balanced New iteration %d: %v", i, err) }
			if err := v.Close(); err != nil { t.Fatalf("balanced Close iteration %d: %v", i, err) }
		}
	}
	var leaked []*SFCustomLanguageModelDataPhraseCount
	leaking := func(n int) {
		for i := 0; i < n; i++ {
			v, err := lib.NewSFCustomLanguageModelDataPhraseCount(probe, 7351)
			if err != nil { t.Fatalf("leaking New iteration %d: %v", i, err) }
			leaked = append(leaked, v)
		}
	}
	swiftgen.Balance(t, 8000, balanced, leaking)
	if len(leaked) == 0 { t.Fatal("leak calibration constructed no values") }
}
`
	if err := os.WriteFile(filepath.Join(dir, "string_owned_init_runtime_test.go"), []byte(runtimeTest), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "mod", "tidy")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare generated Speech runtime module: %v\n%s", err, out)
	}
	return dir
}
