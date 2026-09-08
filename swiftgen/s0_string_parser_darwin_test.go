//go:build darwin

package swiftgen

import (
	"fmt"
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
	if len(parsed.Decls) != 7 {
		t.Fatalf("decls=%d, want 7", len(parsed.Decls))
	}
	for i, want := range []string{"installA", "installB", "installNull", "readA", "readB", "clearA", "clearB"} {
		if got := parsed.Decls[i].Name; got != want {
			t.Errorf("decl %d name=%q, want %q; decl=%+v", i, got, want, parsed.Decls[i])
		}
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	g := Generator{Module: "stringprep", Header: parsed.Header, MinimumMacOS: "26.0", Library: lib, Decls: parsed.Decls, Probe: resolveAll, VoidFuncs: []string{"installA", "installB", "installNull", "clearA", "clearB"}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bound) != 7 || len(res.Refused) != 0 {
		t.Fatalf("bound=%+v refused=%+v", res.Bound, res.Refused)
	}
	for i, want := range []string{"InstallA", "InstallB", "InstallNull", "ReadA", "ReadB", "ClearA", "ClearB"} {
		if got := res.Bound[i].GoName; got != want {
			t.Errorf("binding %d GoName=%q, want %q", i, got, want)
		}
		if got := res.Bound[i].Symbol; got == "" {
			t.Errorf("binding %s has empty symbol", want)
		}
	}
	res.Files["s0_generated_consumer_test.go"] = []byte(fmt.Sprintf(`package stringprep

import (
	"errors"
	"fmt"
	"testing"
)

func TestS0GeneratedStringConsumer(t *testing.T) {
	h, err := Open(%q)
	if err != nil { t.Fatal(err) }
	defer h.Close()
	a := "initial A"
	b := "initial B"
	ca, err := h.NewCallbackString(func() string { return a })
	if err != nil { t.Fatal(err) }
	cb, err := h.NewCallbackString(func() string { return b })
	if err != nil { t.Fatal(err) }
	if err := h.InstallA(ca); err != nil { t.Fatal(err) }
	if err := h.InstallB(cb); err != nil { t.Fatal(err) }
	for _, v := range []string{"", "ascii", "héllø世界", "a\x00b", "a heap-backed String value that is long enough", "changed after install"} {
		a, b = v, "B:"+v
			gotA, err := h.ReadA(); if err != nil || gotA != a { t.Fatalf("A=%%q, %%v, want %%q", gotA, err, a) }
		gotB, err := h.ReadB(); if err != nil || gotB != b { t.Fatalf("B=%%q, %%v, want %%q", gotB, err, b) }
	}
	panicCallback, err := h.NewCallbackString(func() string { panic("S0 contained panic") })
	if err != nil { t.Fatal(err) }
	if err := h.InstallA(panicCallback); err != nil { t.Fatal(err) }
	got, err := h.ReadA(); if err != nil || got != "" { t.Fatalf("panic A=%%q, %%v", got, err) }
	if panicCallback.Err() == nil { t.Fatal("contained panic was not recorded") }
	if err := h.InstallA(ca); err != nil { t.Fatal(err) }
	if err := panicCallback.Close(); err != nil { t.Fatal(err) }
	if err := ca.Close(); err != nil { t.Fatal(err) }
	if ca.Destroyed() { t.Fatal("Close destroyed an A context still held by Swift") }
	got, err = h.ReadA(); if err != nil || got != "" { t.Fatalf("revoked A=%%q, %%v", got, err) }
	if !errors.Is(ca.Err(), ErrCallbackRevoked) { t.Fatalf("revoked error=%%v", ca.Err()) }
	got, err = h.ReadB(); if err != nil || got != b { t.Fatalf("B after A close=%%q, %%v", got, err) }
	if err := h.ClearA(); err != nil { t.Fatal(err) }
	if !ca.Destroyed() || cb.Destroyed() { t.Fatalf("after ClearA: A destroyed=%%v B destroyed=%%v", ca.Destroyed(), cb.Destroyed()) }
	if err := cb.Close(); err != nil { t.Fatal(err) }
	if cb.Destroyed() { t.Fatal("Close destroyed a B context still held by Swift") }
	if err := h.ClearB(); err != nil { t.Fatal(err) }
	if !cb.Destroyed() { t.Fatal("ClearB did not destroy B context") }
	fmt.Println("{\"arm\":\"generated-string-full\",\"status\":\"PASS\",\"fixed\":\"PASS\",\"contexts\":\"PASS\",\"panic\":\"PASS\",\"revocation\":\"PASS\",\"foreign-clear\":\"PASS\"}")
}

func TestS0GeneratedStringConsumerNull(t *testing.T) {
	h, err := Open(%q)
	if err != nil { t.Fatal(err) }
	defer h.Close()
	if err := h.InstallNull(); err != nil { t.Fatal(err) }
	for _, v := range []string{"", "ascii", "héllø世界", "a\\x00b", "a heap-backed String value that is long enough", "changed after install"} {
		gotA, err := h.ReadA(); if err != nil || gotA != "" { t.Fatalf("null A for %%q = %%q, %%v", v, gotA, err) }
		gotB, err := h.ReadB(); if err != nil || gotB != "" { t.Fatalf("null B for %%q = %%q, %%v", v, gotB, err) }
	}
	if err := h.ClearA(); err != nil { t.Fatal(err) }
	if err := h.ClearB(); err != nil { t.Fatal(err) }
	fmt.Println("{\"arm\":\"generated-string-null\",\"status\":\"PASS\",\"go-callbacks\":0}")
}

func TestS0GeneratedStringConsumerSemanticAlternate(t *testing.T) {
	h, err := Open(%q)
	if err != nil { t.Fatal(err) }
	defer h.Close()
	a, b := "A", "B"
	ca, err := h.NewCallbackString(func() string { return a }); if err != nil { t.Fatal(err) }
	cb, err := h.NewCallbackString(func() string { return b }); if err != nil { t.Fatal(err) }
	defer ca.Close(); defer cb.Close()
	if err := h.InstallA(cb); err != nil { t.Fatal(err) }
	if err := h.InstallB(ca); err != nil { t.Fatal(err) }
	got, err := h.ReadA(); if err != nil { t.Fatal(err) }
	fmt.Println("{\"arm\":\"generated-string-semantic-alternate\",\"status\":\"SEMANTIC-FAIL\"}")
	if got != a { t.Fatalf("semantic mismatch: ReadA=%%q, want %%q", got, a) }
	t.Fatal("semantic alternate did not fail")
}
`, lib, lib, lib))
	outDir := s0WriteGeneratedPackage(t, res.Files)
	cmd = exec.Command("go", "test", "-run", "^$", ".")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated package does not compile cgo-free: %v\n%s", err, out)
	}
	cmd = exec.Command("go", "test", "-count=1", "-v", "-run", "^TestS0GeneratedStringConsumer$", "-timeout=45s", ".")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated consumer: %v\n%s", err, out)
	} else if !strings.Contains(string(out), `"arm":"generated-string-full","status":"PASS"`) {
		t.Fatalf("generated consumer omitted JSON receipt:\n%s", out)
	} else {
		t.Logf("generated full child:\n%s", out)
	}
	cmd = exec.Command("go", "test", "-count=1", "-v", "-run", "^TestS0GeneratedStringConsumerNull$", "-timeout=45s", ".")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated null consumer: %v\n%s", err, out)
	} else if !strings.Contains(string(out), `"arm":"generated-string-null","status":"PASS","go-callbacks":0`) {
		t.Fatalf("generated null consumer omitted JSON receipt:\n%s", out)
	} else {
		t.Logf("generated null child:\n%s", out)
	}
	cmd = exec.Command("go", "test", "-count=1", "-v", "-run", "^TestS0GeneratedStringConsumerSemanticAlternate$", "-timeout=45s", ".")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), `"arm":"generated-string-semantic-alternate","status":"SEMANTIC-FAIL"`) || !strings.Contains(string(out), "semantic mismatch:") {
		t.Fatalf("generated semantic alternate did not fail semantically: %v\n%s", err, out)
	}
	t.Logf("generated semantic alternate child:\n%s", out)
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
