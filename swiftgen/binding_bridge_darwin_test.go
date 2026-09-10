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

// TestBindingBridgeGeneratedConsumer qualifies a small Swift-owned adapter for
// Binding<String>. Go lends only the two already-qualified direct closure
// shapes. The adapter creates Binding's generic isolated/sendable closures,
// owns them, and releases them when Clear drops its BindingBox.
func TestBindingBridgeGeneratedConsumer(t *testing.T) {
	dir := t.TempDir()
	iface := filepath.Join(dir, "bindingbridge.swiftinterface")
	lib := filepath.Join(dir, "libbindingbridge.dylib")
	fixture := filepath.Join("..", "swiftclosure", "testdata", "bindingbridge.swift")
	cmd := exec.Command("swiftc", "-emit-library", "-emit-module", "-emit-module-interface-path", iface, "-enable-library-evolution", "-module-name", "bindingbridge", "-swift-version", "5", "-Onone", "-o", lib, fixture)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v\n%s", err, out)
	}
	sil := filepath.Join(dir, "bindingbridge.silgen")
	cmd = exec.Command("swiftc", "-parse-as-library", "-emit-silgen", "-module-name", "bindingbridge", "-swift-version", "5", "-o", sil, fixture)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("extract fixture SIL: %v\n%s", err, out)
	}
	silSource, err := os.ReadFile(sil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(silSource), "@isolated(any)") || !strings.Contains(string(silSource), "Binding.init(get:set:)") {
		t.Fatal("fixture SIL omitted Binding's isolated adapter contract")
	}
	f, err := os.Open(iface)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	parsed, err := swiftinterface.Parse(f, "bindingbridge")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	g := Generator{
		Module: "bindingbridge", Header: parsed.Header, MinimumMacOS: "26.0", Library: lib,
		Decls: parsed.Decls, Probe: resolveAll,
		VoidFuncs: []string{"installA", "installB", "installNull", "writeA", "writeB", "clearA", "clearB"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Decls) != 12 || len(res.Bound) != 10 || len(res.Refused) != 2 {
		t.Fatalf("decls=%d bound=%d refused=%+v", len(parsed.Decls), len(res.Bound), res.Refused)
	}
	for _, refused := range res.Refused {
		if refused.Name != "BindingBox" && refused.Name != "(unnamed deinit)" {
			t.Fatalf("unexpected refusal: %+v", refused)
		}
	}
	src := string(res.Files["bindingbridge.gen.go"])
	for _, want := range []string{"type CallbackString struct", "type CallbackStringVoid struct", "LendEscapingStringFunc", "LendEscapingStringArgFunc"} {
		if !strings.Contains(src, want) {
			t.Fatalf("generated Binding bridge is missing %q", want)
		}
	}
	res.Files["binding_bridge_consumer_test.go"] = []byte(fmt.Sprintf(`package bindingbridge

import (
	"errors"
	"fmt"
	"os"
	"testing"
)

var bindingCases = []string{"", "ascii", "héllø世界", "a\x00b", "a heap-backed String value that is long enough", "changed after install"}

func TestBindingBridge(t *testing.T) {
	h, err := Open(%q)
	if err != nil { t.Fatal(err) }
	defer h.Close()
	switch os.Getenv("BINDING_ARM") {
	case "null": bindingNull(t, h)
	case "semantic": bindingSemantic(t, h)
	default: bindingFull(t, h)
	}
}

func bindingFull(t *testing.T, h *Handle) {
	a, b := "A:initial", "B:initial"
	ga, err := h.NewCallbackString(func() string { return a }); if err != nil { t.Fatal(err) }
	gb, err := h.NewCallbackString(func() string { return b }); if err != nil { t.Fatal(err) }
	sa, err := h.NewCallbackStringVoid(func(v string) { a = v }); if err != nil { t.Fatal(err) }
	sb, err := h.NewCallbackStringVoid(func(v string) { b = v }); if err != nil { t.Fatal(err) }
	if err := h.InstallA(ga, sa); err != nil { t.Fatal(err) }
	if err := h.InstallB(gb, sb); err != nil { t.Fatal(err) }
	if n, err := h.BindingBoxLiveCount(); err != nil || n != 2 { t.Fatalf("live after install = %%d, %%v", n, err) }
	for _, v := range bindingCases {
		a, b = "A:"+v, "B:"+v
		got, err := h.ReadA(); if err != nil || got != a { t.Fatalf("read A = %%q, %%v; want %%q", got, err, a) }
		got, err = h.ReadB(); if err != nil || got != b { t.Fatalf("read B = %%q, %%v; want %%q", got, err, b) }
		if err := h.WriteA("write A:"+v); err != nil { t.Fatal(err) }
		if err := h.WriteB("write B:"+v); err != nil { t.Fatal(err) }
		if a != "write A:"+v || b != "write B:"+v { t.Fatalf("write state A=%%q B=%%q", a, b) }
	}
	if err := ga.Close(); err != nil { t.Fatal(err) }
	if err := sa.Close(); err != nil { t.Fatal(err) }
	if got, err := h.ReadA(); err != nil || got != "" { t.Fatalf("revoked getter = %%q, %%v", got, err) }
	if !errors.Is(ga.Err(), ErrCallbackRevoked) { t.Fatalf("getter revoke error = %%v", ga.Err()) }
	if err := h.WriteA("revoked"); err != nil { t.Fatal(err) }
	if a == "revoked" || !errors.Is(sa.Err(), ErrCallbackRevoked) { t.Fatalf("setter revoke state=%%q err=%%v", a, sa.Err()) }
	if err := h.ClearA(); err != nil { t.Fatal(err) }
	if n, err := h.BindingBoxLiveCount(); err != nil || n != 1 { t.Fatalf("live after ClearA = %%d, %%v", n, err) }
	if !ga.Destroyed() || !sa.Destroyed() || gb.Destroyed() || sb.Destroyed() { t.Fatalf("clear A destruction getterA=%%v setterA=%%v getterB=%%v setterB=%%v", ga.Destroyed(), sa.Destroyed(), gb.Destroyed(), sb.Destroyed()) }
	if err := gb.Close(); err != nil { t.Fatal(err) }; if err := sb.Close(); err != nil { t.Fatal(err) }
	if err := h.ClearB(); err != nil { t.Fatal(err) }
	if n, err := h.BindingBoxLiveCount(); err != nil || n != 0 { t.Fatalf("live after ClearB = %%d, %%v", n, err) }
	if !gb.Destroyed() || !sb.Destroyed() { t.Fatalf("clear B did not release both callbacks") }
	fmt.Println("{\"arm\":\"binding-full\",\"status\":\"PASS\",\"fixed\":\"PASS\",\"generated\":\"PASS\",\"adapter\":\"Swift-owned-nil-isolation\",\"ownership\":\"PASS\"}")
}

func bindingNull(t *testing.T, h *Handle) {
	if err := h.InstallNull(); err != nil { t.Fatal(err) }
	if n, err := h.BindingBoxLiveCount(); err != nil || n != 2 { t.Fatalf("live after null install = %%d, %%v", n, err) }
	for _, v := range bindingCases {
		if got, err := h.ReadA(); err != nil || got != "" { t.Fatalf("null read A = %%q, %%v", got, err) }
		if got, err := h.ReadB(); err != nil || got != "" { t.Fatalf("null read B = %%q, %%v", got, err) }
		if err := h.WriteA(v); err != nil { t.Fatal(err) }; if err := h.WriteB(v); err != nil { t.Fatal(err) }
	}
	if err := h.ClearA(); err != nil { t.Fatal(err) }; if err := h.ClearB(); err != nil { t.Fatal(err) }
	if n, err := h.BindingBoxLiveCount(); err != nil || n != 0 { t.Fatalf("live after null clear = %%d, %%v", n, err) }
	fmt.Println("{\"arm\":\"binding-null\",\"status\":\"PASS\",\"go-callback-entries\":0,\"state-changes\":0}")
}

func bindingSemantic(t *testing.T, h *Handle) {
	var a string
	ga, _ := h.NewCallbackString(func() string { return a }); sa, _ := h.NewCallbackStringVoid(func(string) {})
	defer ga.Close(); defer sa.Close()
	if err := h.InstallA(ga, sa); err != nil { t.Fatal(err) }
	if err := h.WriteA("wrong state"); err != nil { t.Fatal(err) }
	if err := h.ClearA(); err != nil { t.Fatal(err) }
	fmt.Println("{\"arm\":\"binding-semantic\",\"status\":\"SEMANTIC-FAIL\"}")
	if a != "wrong state" { t.Fatalf("binding setter state mismatch: %%q", a) }
	t.Fatal("semantic alternate did not fail")
}
`, lib))
	outDir := s0WriteGeneratedPackage(t, res.Files)
	cmd = exec.Command("go", "test", "-run", "^$", ".")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated package does not compile cgo-free: %v\n%s", err, out)
	}
	for _, arm := range []struct{ name, receipt, fail string }{
		{"", `"arm":"binding-full","status":"PASS"`, ""},
		{"null", `"arm":"binding-null","status":"PASS","go-callback-entries":0,"state-changes":0`, ""},
		{"semantic", `"arm":"binding-semantic","status":"SEMANTIC-FAIL"`, "binding setter state mismatch"},
	} {
		cmd = exec.Command("go", "test", "-count=1", "-v", "-run", "^TestBindingBridge$", "-timeout=45s", ".")
		cmd.Dir = outDir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "BINDING_ARM="+arm.name)
		out, err := cmd.CombinedOutput()
		if arm.fail == "" && err != nil {
			t.Fatalf("%s: %v\n%s", arm.name, err, out)
		}
		if arm.fail != "" && (err == nil || !strings.Contains(string(out), arm.fail)) {
			t.Fatalf("%s did not fail semantically:\n%s", arm.name, out)
		}
		if !strings.Contains(string(out), arm.receipt) {
			t.Fatalf("%s omitted receipt %s:\n%s", arm.name, arm.receipt, out)
		}
		t.Logf("%s:\n%s", arm.name, out)
	}
}
