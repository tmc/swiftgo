//go:build darwin

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

var foundationURLBoolSetters = []string{
	"isPackage",
	"isUserImmutable",
	"isHidden",
	"hasHiddenExtension",
	"isExcludedFromBackup",
	"ubiquitousItemIsExcludedFromSync",
}

func generateFoundationURLBoolSetters(t *testing.T) map[string][]byte {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	want := make(map[string]bool)
	for _, name := range foundationURLBoolSetters {
		want[name] = true
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Name == "URLResourceValues" && d.Kind == swiftinterface.KindStruct ||
			d.ParentType == "URLResourceValues" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 0 || d.Kind == swiftinterface.KindVar && want[d.Name]) {
			decls = append(decls, d)
		}
	}
	g := Generator{
		Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0",
		Library: "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:   decls, Probe: resolveAll, ConformingReceivers: []string{"URLResourceValues"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Receivers) != 1 || len(res.Receivers[0].Properties) != len(want) {
		t.Fatalf("incomplete URLResourceValues binding: receivers=%v refusals=%v", res.Receivers, res.Refused)
	}
	for _, p := range res.Receivers[0].Properties {
		if !want[p.Name] || p.Type != "OptionalBool" || !p.HasSetter || p.Setter == "" {
			t.Fatalf("unexpected property binding: %+v", p)
		}
		delete(want, p.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing setters: %v", want)
	}

	var oracle, entries strings.Builder
	oracle.WriteString("import Foundation\nvar v = URLResourceValues()\nlet inputs: [Bool?] = [nil, false, true, false, nil, true]\n")
	for _, name := range foundationURLBoolSetters {
		fmt.Fprintf(&oracle, "for x in inputs { v.%s = x; print(String(describing: v.%s)) }\n", name, name)
		goName := exportedName(name)
		fmt.Fprintf(&entries, "{%q, v.Set%s, v.%s},\n", name, goName, goName)
	}
	gate := strings.ReplaceAll(foundationURLBoolSetterGate, "SETTER_ENTRIES", entries.String())
	gate = strings.ReplaceAll(gate, "SWIFT_SOURCE", fmt.Sprintf("%q", oracle.String()))
	res.Files["zz_url_bool_setters_test.go"] = []byte(gate)
	return res.Files
}

func runFoundationURLBoolSetters(t *testing.T, files map[string][]byte) (bool, string) {
	t.Helper()
	dir := writeTempPackage(t, files)
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestURLBoolSetters$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

func TestFoundationURLBoolSetters(t *testing.T) {
	files := generateFoundationURLBoolSetters(t)
	ok, out := runFoundationURLBoolSetters(t, files)
	t.Log(out)
	if !ok || !strings.Contains(out, "--- PASS: TestURLBoolSetters") || !strings.Contains(out, "setter comparisons=36 closed guards=6") {
		t.Fatalf("URL Bool? setter witness did not complete: %s", out)
	}
}

// Keep the Swift source alongside the generated consumer so the compiler and
// the generated binding write the same six transitions through each setter.
const foundationURLBoolSetterGate = `package foundation

import (
    "errors"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "testing"

    "github.com/tmc/swiftgo/swiftcall"
)

func TestURLBoolSetters(t *testing.T) {
    requireImage(t)
    dir := t.TempDir()
    source, binary := filepath.Join(dir, "main.swift"), filepath.Join(dir, "oracle")
    if err := os.WriteFile(source, []byte(SWIFT_SOURCE), 0600); err != nil { t.Fatal(err) }
    if out, err := exec.Command("swiftc", source, "-o", binary).CombinedOutput(); err != nil { t.Fatalf("swiftc: %v\n%s", err, out) }
    out, err := exec.Command(binary).CombinedOutput()
    if err != nil { t.Fatalf("Swift oracle: %v\n%s", err, out) }
    want := strings.Fields(string(out))
    if len(want) != 36 { t.Fatalf("Swift rows=%d, want 36: %s", len(want), out) }
    v, err := lib.NewURLResourceValues()
    if err != nil { t.Fatal(err) }
    defer v.Close()
    methods := []struct {
        name string
        set func(OptionalBool) error
        get func() (OptionalBool, error)
    }{
        SETTER_ENTRIES
    }
    inputs := []OptionalBool{{}, {Some:true}, {Value:true, Some:true}, {Some:true}, {}, {Value:true, Some:true}}
    count := 0
    for _, m := range methods {
        for i, input := range inputs {
            if err := m.set(input); err != nil { t.Fatalf("%s[%d] set: %v", m.name, i, err) }
            got, err := m.get()
            if err != nil { t.Fatalf("%s[%d] get: %v", m.name, i, err) }
            if got.String() != want[count] { t.Errorf("setter mismatch %s[%d]: got %s, Swift %s", m.name, i, got, want[count]) }
            count++
        }
    }
    if err := v.Close(); err != nil { t.Fatal(err) }
    guards := 0
    for _, m := range methods {
        if err := m.set(OptionalBool{Value:true, Some:true}); !errors.Is(err, swiftcall.ErrClosed) { t.Errorf("%s after close: %v", m.name, err) }
        guards++
    }
    t.Logf("setter comparisons=%d closed guards=%d", count, guards)
}
`
