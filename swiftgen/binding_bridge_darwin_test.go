//go:build darwin && swiftgenmutation

package swiftgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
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
	fixture := filepath.Join("..", "example", "bindingbridge", "BindingBridge.swift")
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
	boxSIL, ok := silRegion(string(silSource), "// BindingBox.init(get:set:)", "// BindingBox.deinit")
	if !ok {
		t.Fatal("fixture SIL omitted BindingBox.init region")
	}
	for _, want := range []string{
		"enum $Optional<any Actor>, #Optional.none!enumelt",
		"partial_apply [callee_guaranteed] [isolated_any]",
		"Binding.init(get:set:)",
		"@out String",
	} {
		if !strings.Contains(boxSIL, want) {
			t.Fatalf("BindingBox.init SIL omitted %q", want)
		}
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
		VoidFuncs: []string{"installA", "installB", "installNull", "writeA", "writeB", "clearA", "clearB", "runTextField"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Decls) != 13 || len(res.Bound) != 11 || len(res.Refused) != 2 {
		t.Fatalf("decls=%d bound=%d refused=%+v", len(parsed.Decls), len(res.Bound), res.Refused)
	}
	for _, refused := range res.Refused {
		if refused.Name != "BindingBox" && refused.Name != "(unnamed deinit)" {
			t.Fatalf("unexpected refusal: %+v", refused)
		}
	}
	src := string(res.Files["bindingbridge.gen.go"])
	for _, want := range []string{"type CallbackString struct", "type CallbackStringVoid struct", "LendEscapingStringFunc", "LendEscapingStringArgFunc", "func (lib *Handle) RunTextField() error"} {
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
	case "retention": bindingRetention(t, h)
	default: bindingFull(t, h)
	}
}

func bindingFull(t *testing.T, h *Handle) {
	if mismatches := bindingWork(t, h, false, false); mismatches != 0 { t.Fatalf("fixed workload mismatches = %%d", mismatches) }
	fmt.Println("{\"arm\":\"binding-full\",\"status\":\"PASS\",\"fixed\":\"PASS\",\"generated\":\"PASS\",\"adapter\":\"Swift-owned-nil-isolation\",\"ownership\":\"PASS\",\"cleanup\":\"PASS\"}")
	fmt.Println("work: cases=6 contexts=2 cleanup=PASS")
}

// bindingWork runs the full A/B workload through generated methods. The
// semantic alternate keeps its setters live but deliberately makes them not
// update Go state; it still completes revocation and destruction before the
// caller reports the ordinary assertion failure.
func bindingWork(t *testing.T, h *Handle, discardSet, omitClear bool) int {
	a, b := "A:initial", "B:initial"
	ga, err := h.NewCallbackString(func() string { return a }); if err != nil { t.Fatal(err) }
	gb, err := h.NewCallbackString(func() string { return b }); if err != nil { t.Fatal(err) }
	sa, err := h.NewCallbackStringVoid(func(v string) { if !discardSet { a = v } }); if err != nil { t.Fatal(err) }
	sb, err := h.NewCallbackStringVoid(func(v string) { if !discardSet { b = v } }); if err != nil { t.Fatal(err) }
	if err := h.InstallA(ga, sa); err != nil { t.Fatal(err) }
	if err := h.InstallB(gb, sb); err != nil { t.Fatal(err) }
	if n, err := h.BindingBoxLiveCount(); err != nil || n != 2 { t.Fatalf("live after install = %%d, %%v", n, err) }
	mismatches := 0
	for _, v := range bindingCases {
		a, b = "A:"+v, "B:"+v
		got, err := h.ReadA(); if err != nil || got != a { t.Fatalf("read A = %%q, %%v; want %%q", got, err, a) }
		got, err = h.ReadB(); if err != nil || got != b { t.Fatalf("read B = %%q, %%v; want %%q", got, err, b) }
		if err := h.WriteA("write A:"+v); err != nil { t.Fatal(err) }
		if err := h.WriteB("write B:"+v); err != nil { t.Fatal(err) }
		if a != "write A:"+v { mismatches++ }
		if b != "write B:"+v { mismatches++ }
	}
	if err := ga.Close(); err != nil { t.Fatal(err) }
	if err := sa.Close(); err != nil { t.Fatal(err) }
	if got, err := h.ReadA(); err != nil || got != "" { t.Fatalf("revoked getter = %%q, %%v", got, err) }
	if !errors.Is(ga.Err(), ErrCallbackRevoked) { t.Fatalf("getter revoke error = %%v", ga.Err()) }
	if err := h.WriteA("revoked"); err != nil { t.Fatal(err) }
	if a == "revoked" || !errors.Is(sa.Err(), ErrCallbackRevoked) { t.Fatalf("setter revoke state=%%q err=%%v", a, sa.Err()) }
	if omitClear {
		if n, err := h.BindingBoxLiveCount(); err != nil || n != 2 { t.Fatalf("retained boxes = %%d, %%v", n, err) }
		if ga.Destroyed() || sa.Destroyed() || gb.Destroyed() || sb.Destroyed() { t.Fatal("retained binding destroyed a callback") }
		return mismatches
	}
	if err := h.ClearA(); err != nil { t.Fatal(err) }
	if n, err := h.BindingBoxLiveCount(); err != nil || n != 1 { t.Fatalf("live after ClearA = %%d, %%v", n, err) }
	if !ga.Destroyed() || !sa.Destroyed() || gb.Destroyed() || sb.Destroyed() { t.Fatalf("clear A destruction getterA=%%v setterA=%%v getterB=%%v setterB=%%v", ga.Destroyed(), sa.Destroyed(), gb.Destroyed(), sb.Destroyed()) }
	if err := gb.Close(); err != nil { t.Fatal(err) }; if err := sb.Close(); err != nil { t.Fatal(err) }
	if err := h.ClearB(); err != nil { t.Fatal(err) }
	if n, err := h.BindingBoxLiveCount(); err != nil || n != 0 { t.Fatalf("live after ClearB = %%d, %%v", n, err) }
	if !gb.Destroyed() || !sb.Destroyed() { t.Fatalf("clear B did not release both callbacks") }
	return mismatches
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
	fmt.Println("work: cases=6 contexts=2 cleanup=PASS")
}

func bindingSemantic(t *testing.T, h *Handle) {
	mismatches := bindingWork(t, h, true, false)
	fmt.Printf("{\"arm\":\"binding-semantic\",\"status\":\"SEMANTIC-FAIL\",\"mismatches\":%%d,\"cleanup\":\"PASS\",\"callbacks\":\"DESTROYED\"}\n", mismatches)
	fmt.Println("work: cases=6 contexts=2 cleanup=PASS")
	if mismatches == 0 { t.Fatal("semantic alternate did not fail") }
	t.Fatalf("semantic mismatch: binding setter state mismatch count = %%d", mismatches)
}

// bindingRetention omits Clear as a deliberate mutant. The live-count and
// destroyed observers must distinguish it from the completed cleanup path.
func bindingRetention(t *testing.T, h *Handle) {
	if mismatches := bindingWork(t, h, false, true); mismatches != 0 { t.Fatalf("retention workload mismatches = %%d", mismatches) }
	fmt.Println("{\"arm\":\"binding-retention\",\"status\":\"RETENTION-FAIL\",\"live-boxes\":2,\"callbacks\":\"LIVE\"}")
	fmt.Println("work: cases=6 contexts=2 cleanup=OMITTED")
	t.Fatal("semantic mismatch: binding cleanup retention mutation active")
}
`, lib))
	outDir := s0WriteGeneratedPackage(t, res.Files)
	cmd = exec.Command("go", "test", "-run", "^$", ".")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated package does not compile cgo-free: %v\n%s", err, out)
	}
	for _, arm := range []struct{ name, receipt, work, want string }{
		{"", `"arm":"binding-full","status":"PASS"`, "work: cases=6 contexts=2 cleanup=PASS", "PASS"},
		{"null", `"arm":"binding-null","status":"PASS","go-callback-entries":0,"state-changes":0`, "work: cases=6 contexts=2 cleanup=PASS", "PASS"},
		{"semantic", `"arm":"binding-semantic","status":"SEMANTIC-FAIL"`, "work: cases=6 contexts=2 cleanup=PASS", "SEMANTIC-FAIL"},
		{"retention", `"arm":"binding-retention","status":"RETENTION-FAIL","live-boxes":2,"callbacks":"LIVE"`, "work: cases=6 contexts=2 cleanup=OMITTED", "SEMANTIC-FAIL"},
	} {
		cmd = exec.Command("go", "test", "-json", "-count=1", "-run", "^TestBindingBridge$", "-timeout=45s", ".")
		cmd.Dir = outDir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "BINDING_ARM="+arm.name)
		out, err := cmd.CombinedOutput()
		if got := mutationChildOutcome(out, err, "TestBindingBridge", arm.work); got != arm.want {
			t.Fatalf("%s outcome = %s, want %s: %v\n%s", arm.name, got, arm.want, err, out)
		}
		if !bindingBridgeReceipt(out, arm.receipt) {
			t.Fatalf("%s omitted receipt %s:\n%s", arm.name, arm.receipt, out)
		}
		t.Logf("%s:\n%s", arm.name, out)
	}
}

// bindingBridgeReceipt reads test output events rather than matching the JSON
// encoding. That keeps a quoted receipt distinguishable from an unrelated
// JSON field emitted by the test driver.
func bindingBridgeReceipt(out []byte, want string) bool {
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var event struct{ Output string }
		if err := dec.Decode(&event); err != nil {
			return err == io.EOF
		}
		if strings.Contains(event.Output, want) {
			return true
		}
	}
}

func silRegion(s, start, end string) (string, bool) {
	i := strings.Index(s, start)
	if i < 0 {
		return "", false
	}
	j := strings.Index(s[i+len(start):], end)
	if j < 0 {
		return "", false
	}
	return s[i : i+len(start)+j], true
}
