//go:build darwin && swiftgenmutation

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

func TestS1StringSetterGeneratedConsumer(t *testing.T) {
	dir := t.TempDir()
	iface := filepath.Join(dir, "setterprep.swiftinterface")
	lib := filepath.Join(dir, "libsetterprep.dylib")
	src := filepath.Join("..", "swiftclosure", "testdata", "setterprep.swift")
	cmd := exec.Command("swiftc", "-emit-library", "-emit-module", "-emit-module-interface-path", iface, "-enable-library-evolution", "-module-name", "setterprep", "-swift-version", "5", "-Onone", "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v\\n%s", err, out)
	}
	f, err := os.Open(iface)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	parsed, err := swiftinterface.Parse(f, "setterprep")
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Decls) != 7 {
		t.Fatalf("decls=%d, want 7", len(parsed.Decls))
	}
	for i := range parsed.Decls {
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	g := Generator{
		Module: "setterprep", Header: parsed.Header, MinimumMacOS: "26.0", Library: lib,
		Decls: parsed.Decls, Probe: resolveAll,
		VoidFuncs: []string{"installA", "installB", "installNull", "writeA", "writeB", "clearA", "clearB"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bound) != 7 || len(res.Refused) != 0 {
		t.Fatalf("bound=%+v refused=%+v", res.Bound, res.Refused)
	}
	generated := string(res.Files["setterprep.gen.go"])
	for _, want := range []string{"type CallbackStringVoid struct", "esc    *swiftclosure.EscapingStringArg", "LendEscapingStringArgFunc", "func(v string)"} {
		if !strings.Contains(generated, want) {
			t.Errorf("generated String setter path is missing %q", want)
		}
	}
	// The Int spelling is taken from the emitter rather than written out
	// here. This assertion is an absence, and an absence passes when its
	// needle stops matching anything at all, so a copy of the spelling
	// would go quiet the moment callbackLiteral changed the Int arm while
	// leaving the String arm above it alone.
	intCallback := shape{callbackFunc: "func(int) int"}.callbackLiteral()
	if strings.Contains(generated, intCallback) {
		t.Fatalf("generated String setter path emitted an Int callback %q", intCallback)
	}
	res.Files["generated_consumer_test.go"] = []byte(fmt.Sprintf(`package setterprep

import (
	"errors"
	"fmt"
	"testing"
)

var setterCases = []string{"", "ascii", "héllø世界", "a\x00b", "a heap-backed String value that is long enough", "changed after install"}

func TestS1GeneratedStringSetterFull(t *testing.T) {
	h, err := Open(%q)
	if err != nil { t.Fatal(err) }
	defer h.Close()
	var gotA, gotB string
	ca, err := h.NewCallbackStringVoid(func(v string) { gotA = v })
	if err != nil { t.Fatal(err) }
	cb, err := h.NewCallbackStringVoid(func(v string) { gotB = v })
	if err != nil { t.Fatal(err) }
	if err := h.InstallA(ca); err != nil { t.Fatal(err) }
	if err := h.InstallB(cb); err != nil { t.Fatal(err) }
	for _, v := range setterCases {
		gotA, gotB = "", ""
		if err := h.WriteA(v); err != nil { t.Fatal(err) }
		if gotA != v { t.Fatalf("A=%%q, want %%q", gotA, v) }
		if err := h.WriteB("B:" + v); err != nil { t.Fatal(err) }
		if gotB != "B:"+v { t.Fatalf("B=%%q, want %%q", gotB, "B:"+v) }
	}
	if err := ca.Close(); err != nil { t.Fatal(err) }
	if ca.Destroyed() { t.Fatal("Close destroyed A context still held by Swift") }
	before := gotA
	if err := h.WriteA("revoked"); err != nil { t.Fatal(err) }
	if gotA != before { t.Fatalf("revoked A changed state: %%q", gotA) }
	if !errors.Is(ca.Err(), ErrCallbackRevoked) { t.Fatalf("revoked error=%%v", ca.Err()) }
	if err := h.WriteB("B survives A"); err != nil { t.Fatal(err) }
	if gotB != "B survives A" { t.Fatalf("B after A Close=%%q", gotB) }
	if err := h.ClearA(); err != nil { t.Fatal(err) }
	if !ca.Destroyed() || cb.Destroyed() { t.Fatalf("after ClearA: A=%%v B=%%v", ca.Destroyed(), cb.Destroyed()) }
	if err := cb.Close(); err != nil { t.Fatal(err) }
	if cb.Destroyed() { t.Fatal("Close destroyed B context still held by Swift") }
	if err := h.ClearB(); err != nil { t.Fatal(err) }
	if !cb.Destroyed() { t.Fatal("ClearB did not destroy B context") }
	fmt.Println("{\"arm\":\"generated-setter-full\",\"status\":\"PASS\",\"fixed\":\"PASS\",\"contexts\":\"PASS\",\"post-return-go-persistence\":\"PASS\",\"borrowed-input-owner\":\"UNMEASURED\"}")
}

func TestS1GeneratedStringSetterNull(t *testing.T) {
	h, err := Open(%q)
	if err != nil { t.Fatal(err) }
	defer h.Close()
	if err := h.InstallNull(); err != nil { t.Fatal(err) }
	var gotA, gotB string
	for _, v := range setterCases {
		if err := h.WriteA(v); err != nil { t.Fatal(err) }
		if err := h.WriteB("B:" + v); err != nil { t.Fatal(err) }
		if gotA != "" || gotB != "" { t.Fatalf("native null changed Go state: A=%%q B=%%q", gotA, gotB) }
	}
	if err := h.ClearA(); err != nil { t.Fatal(err) }
	if err := h.ClearB(); err != nil { t.Fatal(err) }
	fmt.Println("{\"arm\":\"generated-setter-null\",\"status\":\"PASS\",\"go-callback-copies\":0,\"state-changes\":0}")
}

func TestS1GeneratedStringSetterSemanticAlternate(t *testing.T) {
	h, err := Open(%q)
	if err != nil { t.Fatal(err) }
	defer h.Close()
	var gotA string
	ca, err := h.NewCallbackStringVoid(func(v string) {})
	if err != nil { t.Fatal(err) }
	cb, err := h.NewCallbackStringVoid(func(v string) { gotA = v })
	if err != nil { t.Fatal(err) }
	defer ca.Close()
	defer cb.Close()
	if err := h.InstallA(ca); err != nil { t.Fatal(err) }
	if err := h.InstallB(cb); err != nil { t.Fatal(err) }
	if err := h.WriteA("wrong state"); err != nil { t.Fatal(err) }
	if err := h.ClearA(); err != nil { t.Fatal(err) }
	if err := h.ClearB(); err != nil { t.Fatal(err) }
	fmt.Println("{\"arm\":\"generated-setter-semantic-alternate\",\"status\":\"SEMANTIC-FAIL\"}")
	if gotA != "wrong state" { t.Fatalf("setter state mismatch: A=%%q, want %%q", gotA, "wrong state") }
	t.Fatal("semantic alternate did not fail")
}
`, lib, lib, lib))
	outDir := s0WriteGeneratedPackage(t, res.Files)
	cmd = exec.Command("go", "test", "-run", "^$", ".")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated package does not compile cgo-free: %v\\n%s", err, out)
	}
	for _, arm := range []struct {
		name, receipt string
		wantOK        bool
	}{
		{"TestS1GeneratedStringSetterFull", `"arm":"generated-setter-full","status":"PASS"`, true},
		{"TestS1GeneratedStringSetterNull", `"arm":"generated-setter-null","status":"PASS","go-callback-copies":0,"state-changes":0`, true},
		{"TestS1GeneratedStringSetterSemanticAlternate", `"arm":"generated-setter-semantic-alternate","status":"SEMANTIC-FAIL"`, false},
	} {
		cmd = exec.Command("go", "test", "-count=1", "-v", "-run", "^"+arm.name+"$", "-timeout=45s", ".")
		cmd.Dir = outDir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		if arm.wantOK && err != nil {
			t.Fatalf("%s: %v\\n%s", arm.name, err, out)
		}
		if !arm.wantOK && err == nil {
			t.Fatalf("%s unexpectedly passed\\n%s", arm.name, out)
		}
		if !strings.Contains(string(out), arm.receipt) {
			t.Fatalf("%s omitted receipt %s\\n%s", arm.name, arm.receipt, out)
		}
		if !arm.wantOK && !strings.Contains(string(out), "setter state mismatch:") {
			t.Fatalf("semantic alternate did not fail through its assertion\\n%s", out)
		}
		t.Logf("%s:\\n%s", arm.name, out)
	}
}
