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
		"@out τ_0_0 for <String>",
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
		VoidFuncs: []string{"installA", "installB", "installNull", "writeA", "writeB", "clearA", "clearB", "showTextField", "runTextField", "closeTextField", "scheduleA", "scheduleCloseTextField", "holdNextTextFieldActions", "releaseHeldTextFieldActions", "writeRetiredTextField", "dropRetiredTextField", "setCallbackRetirementEnabled", "repairRetiredTextFieldCallbacks"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	for _, refused := range res.Refused {
		if refused.Name != "BindingBox" && refused.Name != "(unnamed deinit)" {
			t.Fatalf("unexpected refusal: %+v", refused)
		}
	}
	src := string(res.Files["bindingbridge.gen.go"])
	for _, want := range []string{"type CallbackString struct", "type CallbackStringVoid struct", "LendEscapingStringFunc", "LendEscapingStringArgFunc", "func (lib *Handle) ShowTextField() error", "func (lib *Handle) ReadRetiredTextField() (string, error)", "func (lib *Handle) TextFieldStaleActionCount() (int, error)", "func (lib *Handle) HoldNextTextFieldActions(a int) error", "func (lib *Handle) ReleaseHeldTextFieldActions() error", "func (lib *Handle) SetCallbackRetirementEnabled(a bool) error", "func (lib *Handle) RepairRetiredTextFieldCallbacks() error", "func (lib *Handle) IsMainThread() (bool, error)"} {
		if !strings.Contains(src, want) {
			t.Fatalf("generated Binding bridge is missing %q", want)
		}
	}
	gates := string(res.Files["bindingbridge.gen_test.go"])
	if strings.Count(gates, "\tcode := m.Run()\n") != 1 {
		t.Fatal("generated Binding bridge TestMain changed; cannot install main-thread harness")
	}
	gates = strings.Replace(gates, "\tcode := m.Run()\n", "\tcode := bindingRunOnMain(m)\n", 1)
	res.Files["bindingbridge.gen_test.go"] = []byte(gates)
	res.Files["binding_bridge_consumer_test.go"] = []byte(fmt.Sprintf(`package bindingbridge

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"testing"
)

var bindingCases = []string{"", "ascii", "héllø世界", "a\x00b", "a heap-backed String value that is long enough", "changed after install"}

// The initial goroutine is the process main thread. Keep it pinned and use it
// as a pump while Go's test runner uses a worker goroutine.
func init() { runtime.LockOSThread() }

var bindingMain = make(chan func())

type bindingT interface {
	Fatal(...any)
	Fatalf(string, ...any)
}

type bindingAbort struct{ text string }

type bindingMainT struct{}

func (bindingMainT) Fatal(args ...any) { panic(bindingAbort{text: fmt.Sprint(args...)}) }
func (bindingMainT) Fatalf(format string, args ...any) { panic(bindingAbort{text: fmt.Sprintf(format, args...)}) }

func bindingRunOnMain(m *testing.M) int {
	result := make(chan int, 1)
	go func() { result <- m.Run() }()
	for {
		select {
		case f := <-bindingMain:
			f()
		case code := <-result:
			return code
		}
	}
}

func bindingOnMain(t *testing.T, f func(bindingT)) {
	t.Helper()
	done := make(chan string, 1)
	bindingMain <- func() {
		defer func() {
			if r := recover(); r != nil {
				abort, ok := r.(bindingAbort)
				if !ok { panic(r) }
				done <- abort.text
				return
			}
			done <- ""
		}()
		f(bindingMainT{})
	}
	if failure := <-done; failure != "" { t.Fatal(failure) }
}

func TestBindingBridge(t *testing.T) {
	library := os.Getenv("BINDING_LIBRARY")
	if library == "" { library = %q }
	switch os.Getenv("BINDING_ARM") {
	case "ui", "ui-null", "ui-retention", "ui-holder-mutant":
		bindingOnMain(t, func(t bindingT) {
			h, err := Open(library)
			if err != nil { t.Fatal(err) }
			defer func() { if err := h.Close(); err != nil { t.Fatal(err) } }()
			switch os.Getenv("BINDING_ARM") {
			case "ui": bindingUICycle(t, h, false, false)
			case "ui-null": bindingUINull(t, h)
			case "ui-retention": bindingUICycle(t, h, true, false)
			case "ui-holder-mutant": bindingUICycle(t, h, false, true)
			}
		})
		return
	}
	h, err := Open(library)
	if err != nil { t.Fatal(err) }
	defer h.Close()
	switch os.Getenv("BINDING_ARM") {
	case "null": bindingNull(t, h)
	case "semantic": bindingSemantic(t, h)
	case "retention": bindingRetention(t, h)
	case "ui": bindingUICycle(t, h, false, false)
	case "ui-null": bindingUINull(t, h)
	case "ui-retention": bindingUICycle(t, h, true, false)
	case "ui-holder-mutant": bindingUICycle(t, h, false, true)
	case "ui-wrong-thread": bindingWrongThread(t, h)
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

func bindingRequireMain(t bindingT, h *Handle, point string) {
	main, err := h.IsMainThread()
	if err != nil || !main { t.Fatalf("%%s native main thread = %%v, %%v", point, main, err) }
}

func bindingWrongThread(t *testing.T, h *Handle) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	main, err := h.IsMainThread()
	if err != nil { t.Fatal(err) }
	if main { t.Fatal("wrong-thread control ran on the process main thread") }
	fmt.Println("work: thread=worker cleanup=PASS")
	t.Fatal("semantic mismatch: UI call was not routed to the process main thread")
}

func bindingUICycle(t bindingT, h *Handle, omitClear, holderMutation bool) {
	bindingRequireMain(t, h, "UI startup")
	for _, round := range []int{1, 2} {
		if holderMutation { if err := h.SetCallbackRetirementEnabled(false); err != nil { t.Fatal(err) } }
		value := fmt.Sprintf("round %%d initial", round)
		getCalls, setCalls := 0, 0
		get, err := h.NewCallbackString(func() string { getCalls++; return value }); if err != nil { t.Fatal(err) }
		set, err := h.NewCallbackStringVoid(func(s string) { setCalls++; value = s }); if err != nil { t.Fatal(err) }
		if err := h.InstallA(get, set); err != nil { t.Fatal(err) }
		if err := h.ShowTextField(); err != nil { t.Fatal(err) }
		visible, err := h.TextFieldVisible(); if err != nil || !visible { t.Fatalf("round %%d visible=%%v err=%%v", round, visible, err) }
		want := fmt.Sprintf("round %%d Go update", round)
		if err := h.ScheduleA(want, 1); err != nil { t.Fatal(err) }
		if round == 1 && !omitClear && !holderMutation {
			if err := h.HoldNextTextFieldActions(2); err != nil { t.Fatal(err) }
			if err := h.ScheduleA("stale update", 1); err != nil { t.Fatal(err) }
			if err := h.ScheduleCloseTextField(1); err != nil { t.Fatal(err) }
		}
		if round == 2 && !omitClear && !holderMutation {
			if err := h.ReleaseHeldTextFieldActions(); err != nil { t.Fatal(err) }
		}
		if err := h.ScheduleCloseTextField(10); err != nil { t.Fatal(err) }
		if err := h.RunTextField(); err != nil { t.Fatal(err) }
		bindingRequireMain(t, h, fmt.Sprintf("UI round %%d after run", round))
		updates, err := h.TextFieldUpdateCount(); if err != nil || updates != 1 { t.Fatalf("round %%d updates=%%d err=%%v", round, updates, err) }
		if value != want { t.Fatalf("round %%d Go update value=%%q, want %%q", round, value, want) }
		if !holderMutation {
			if err := get.Close(); err != nil { t.Fatal(err) }
			if err := set.Close(); err != nil { t.Fatal(err) }
		}
		if omitClear {
			if get.Destroyed() || set.Destroyed() { t.Fatal("omitted Clear destroyed callbacks") }
			if n, err := h.BindingBoxLiveCount(); err != nil || n != 1 { t.Fatalf("omitted Clear boxes=%%d err=%%v", n, err) }
			if err := h.ClearA(); err != nil { t.Fatal(err) }
			if !get.Destroyed() || !set.Destroyed() { t.Fatal("repair did not destroy callbacks") }
			if err := h.DropRetiredTextField(); err != nil { t.Fatal(err) }
			continue
		}
		if err := h.ClearA(); err != nil { t.Fatal(err) }
		if holderMutation {
			if get.Destroyed() || set.Destroyed() { t.Fatal("holder-retirement mutation destroyed callbacks") }
			if n, err := h.BindingBoxLiveCount(); err != nil || n != 0 { t.Fatalf("holder-retirement boxes=%%d err=%%v", n, err) }
			got, err := h.ReadRetiredTextField(); if err != nil || got != value { t.Fatalf("holder-retirement cached Binding read=%%q err=%%v, want %%q", got, err, value) }
			if err := h.WriteRetiredTextField("holder mutation write"); err != nil { t.Fatal(err) }
			if value != "holder mutation write" { t.Fatal("holder-retirement cached Binding did not reach setter") }
			if err := get.Close(); err != nil { t.Fatal(err) }
			if err := set.Close(); err != nil { t.Fatal(err) }
			if err := h.SetCallbackRetirementEnabled(true); err != nil { t.Fatal(err) }
			if err := h.RepairRetiredTextFieldCallbacks(); err != nil { t.Fatal(err) }
			if !get.Destroyed() || !set.Destroyed() { t.Fatal("holder-retirement repair did not destroy callbacks") }
			if err := h.DropRetiredTextField(); err != nil { t.Fatal(err) }
			continue
		}
		if !get.Destroyed() || !set.Destroyed() { t.Fatalf("round %%d callbacks survived explicit retirement", round) }
		beforeGet, beforeSet := getCalls, setCalls
		got, err := h.ReadRetiredTextField(); if err != nil || got != "" { t.Fatalf("round %%d retired read=%%q err=%%v", round, got, err) }
		if err := h.WriteRetiredTextField("must not call revoked setter"); err != nil { t.Fatal(err) }
		if getCalls != beforeGet || setCalls != beforeSet { t.Fatalf("round %%d retired Binding entered Go callbacks get=%%d/%%d set=%%d/%%d", round, getCalls, beforeGet, setCalls, beforeSet) }
		if n, err := h.BindingBoxLiveCount(); err != nil || n != 0 { t.Fatalf("round %%d boxes=%%d err=%%v", round, n, err) }
		if err := h.DropRetiredTextField(); err != nil { t.Fatal(err) }
	}
	if omitClear {
		fmt.Println("work: cases=2 contexts=2 cleanup=REPAIRED")
		t.Fatal("semantic mismatch: omitted Clear retained callback owners")
	}
	if holderMutation {
		fmt.Println("work: cases=2 contexts=2 cleanup=REPAIRED")
		t.Fatal("semantic mismatch: omitted CallbackHolder.retire retained callback owners")
	}
	stale, err := h.TextFieldStaleActionCount(); if err != nil || stale != 2 { t.Fatalf("stale old-window actions = %%d, %%v; want 2 deliberate rejections", stale, err) }
	fmt.Println("{\"arm\":\"binding-ui\",\"status\":\"PASS\",\"windows\":2,\"go-update\":\"PASS\",\"retirement\":\"PASS\",\"retained-binding\":\"SAFE\",\"ui-input\":\"UNMEASURED\"}")
	fmt.Println("work: cases=2 contexts=2 cleanup=PASS")
}

func bindingUINull(t bindingT, h *Handle) {
	bindingRequireMain(t, h, "native-null UI startup")
	for _, round := range []int{1, 2} {
		if err := h.InstallNull(); err != nil { t.Fatal(err) }
		if err := h.ShowTextField(); err != nil { t.Fatal(err) }
		for _, value := range bindingCases {
			if got, err := h.ReadA(); err != nil || got != "" { t.Fatalf("null round %%d read A=%%q err=%%v", round, got, err) }
			if got, err := h.ReadB(); err != nil || got != "" { t.Fatalf("null round %%d read B=%%q err=%%v", round, got, err) }
			if err := h.WriteA(value); err != nil { t.Fatal(err) }; if err := h.WriteB(value); err != nil { t.Fatal(err) }
		}
		if err := h.ScheduleA(fmt.Sprintf("native null %%d", round), 1); err != nil { t.Fatal(err) }
		if err := h.ScheduleCloseTextField(10); err != nil { t.Fatal(err) }
		if err := h.RunTextField(); err != nil { t.Fatal(err) }
		bindingRequireMain(t, h, fmt.Sprintf("native-null UI round %%d after run", round))
		if updates, err := h.TextFieldUpdateCount(); err != nil || updates != 1 { t.Fatalf("native null round %%d updates=%%d err=%%v", round, updates, err) }
		if err := h.ClearA(); err != nil { t.Fatal(err) }; if err := h.ClearB(); err != nil { t.Fatal(err) }
		if n, err := h.BindingBoxLiveCount(); err != nil || n != 0 { t.Fatalf("native null round %%d boxes=%%d err=%%v", round, n, err) }
		if got, err := h.ReadRetiredTextField(); err != nil || got != "" { t.Fatalf("native null round %%d retired read=%%q err=%%v", round, got, err) }
		if err := h.WriteRetiredTextField("ignored"); err != nil { t.Fatal(err) }
		if err := h.DropRetiredTextField(); err != nil { t.Fatal(err) }
	}
	fmt.Println("{\"arm\":\"binding-ui-null\",\"status\":\"PASS\",\"windows\":2,\"go-callback-entries\":0,\"state-changes\":0,\"native-update\":\"PASS\"}")
	fmt.Println("work: cases=12 contexts=4 cleanup=PASS")
}
`, lib))
	outDir := s0WriteGeneratedPackage(t, res.Files)
	cmd = exec.Command("go", "test", "-run", "^$", ".")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated package does not compile cgo-free: %v\n%s", err, out)
	}
	// bindingBridgeChildTimeout bounds each arm's child run. The whole test
	// takes 17-21s on an idle host across six runs, so nine arms leave this
	// budget about twenty times the work it bounds. It has still been
	// exhausted once, on a host running a parallel agent workflow, where the
	// arm that waits on the process main thread starved while unrelated
	// timings on the same host inflated 3.5x.
	//
	// It is left where it is. One load-induced red is not a measurement of the
	// distribution, and raising the budget trades a red that names the wrong
	// cause for a hang that takes proportionally longer to surface. What was
	// missing was not headroom but the failure message below, which now says
	// the budget was hit instead of leaving the reader to find "test timed
	// out" inside the child's output.
	const bindingBridgeChildTimeout = "45s"

	for _, arm := range []struct{ name, receipt, work, want string }{
		{"", `"arm":"binding-full","status":"PASS"`, "work: cases=6 contexts=2 cleanup=PASS", "PASS"},
		{"null", `"arm":"binding-null","status":"PASS","go-callback-entries":0,"state-changes":0`, "work: cases=6 contexts=2 cleanup=PASS", "PASS"},
		{"semantic", `"arm":"binding-semantic","status":"SEMANTIC-FAIL"`, "work: cases=6 contexts=2 cleanup=PASS", "SEMANTIC-FAIL"},
		{"retention", `"arm":"binding-retention","status":"RETENTION-FAIL","live-boxes":2,"callbacks":"LIVE"`, "work: cases=6 contexts=2 cleanup=OMITTED", "SEMANTIC-FAIL"},
		{"ui", `"arm":"binding-ui","status":"PASS","windows":2,"go-update":"PASS","retirement":"PASS","retained-binding":"SAFE","ui-input":"UNMEASURED"`, "work: cases=2 contexts=2 cleanup=PASS", "PASS"},
		{"ui-null", `"arm":"binding-ui-null","status":"PASS","windows":2,"go-callback-entries":0,"state-changes":0,"native-update":"PASS"`, "work: cases=12 contexts=4 cleanup=PASS", "PASS"},
		{"ui-retention", "semantic mismatch: omitted Clear retained callback owners", "work: cases=2 contexts=2 cleanup=REPAIRED", "SEMANTIC-FAIL"},
		{"ui-holder-mutant", "semantic mismatch: omitted CallbackHolder.retire retained callback owners", "work: cases=2 contexts=2 cleanup=REPAIRED", "SEMANTIC-FAIL"},
		{"ui-wrong-thread", "semantic mismatch: UI call was not routed to the process main thread", "work: thread=worker cleanup=PASS", "SEMANTIC-FAIL"},
	} {
		cmd = exec.Command("go", "test", "-json", "-count=1", "-run", "^TestBindingBridge$", "-timeout="+bindingBridgeChildTimeout, ".")
		cmd.Dir = outDir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "BINDING_ARM="+arm.name, "BINDING_LIBRARY="+lib)
		out, err := cmd.CombinedOutput()
		if got := mutationChildOutcome(out, err, "TestBindingBridge", arm.work); got != arm.want {
			if mutationChildTimedOut(out) {
				t.Fatalf("%s outcome = %s, want %s: the child did not reach a verdict, it was killed by the %s budget above. That budget is wall clock and this arm waits on the process main thread, so a loaded host can exhaust it without anything being wrong with the generated code; re-run on an idle host before reading this as a regression: %v\n%s", arm.name, got, arm.want, bindingBridgeChildTimeout, err, out)
			}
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
