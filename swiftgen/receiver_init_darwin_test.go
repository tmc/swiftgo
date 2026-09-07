//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// This is an emission gate, not SDK declaration admission. The binding below
// supplies the compiler-measured plans explicitly; Generate must still learn
// to select these declarations before the Data API is complete.
func TestDirectReceiverInitializer(t *testing.T) {
	dir := t.TempDir()
	if base := os.Getenv("SWIFTGO_DATA_EVIDENCE_DIR"); base != "" {
		var err error
		dir, err = os.MkdirTemp(base, "data-init-")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("retained evidence: %s", dir)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("oracle.swift", dataInitOracle)
	cmd := exec.Command("swiftc", "-Onone", "-emit-ir", "oracle.swift", "-o", "oracle.ll")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("caller IR: %v\n%s", err, out)
	}
	ir, err := os.ReadFile(filepath.Join(dir, "oracle.ll"))
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range []string{
		`declare swiftcc { i64, i64 } @"$s10Foundation4DataV5countACSi_tcfC"(i64)`,
		`declare swiftcc { i64, i64 } @"$s10Foundation4DataV9repeating5countACs5UInt8V_SitcfC"(i8, i64)`,
	} {
		if !strings.Contains(string(ir), decl) {
			t.Fatalf("unmeasured constructor convention: missing %s", decl)
		}
	}
	cmd = exec.Command("swiftc", "-O", "-emit-library", "oracle.swift", "-o", "liboracle.dylib")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}

	word := func(reg, width int) swiftcall.ArgSpec {
		return swiftcall.ArgSpec{Kind: swiftcall.KindInt, Reg: reg, Stack: -1, Width: width, Align: width}
	}
	count := InitializerBinding{GoName: "NewDataWithCount", PlanName: "DataCountInit", Params: []string{"int"}, Symbol: "$s10Foundation4DataV5countACSi_tcfC"}
	count.Plan = swiftcall.Plan{Symbol: count.Symbol, Args: []swiftcall.ArgSpec{word(0, 8)}, Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Count: 2}}
	repeat := InitializerBinding{GoName: "NewDataWithRepeatingCount", PlanName: "DataRepeatInit", Params: []string{"uint8", "int"}, Symbol: "$s10Foundation4DataV9repeating5countACs5UInt8V_SitcfC"}
	repeat.Plan = swiftcall.Plan{Symbol: repeat.Symbol, Args: []swiftcall.ArgSpec{word(0, 1), word(1, 8)}, Result: count.Plan.Result}
	r := ReceiverBinding{TypeName: "Data", GoName: "Data", Metadata: "$s10Foundation4DataVMa", Initializers: []InitializerBinding{count, repeat}}
	r.MetadataPlan = swiftcall.Plan{Symbol: r.Metadata, Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt}}
	g := Generator{Module: "Foundation", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", MinimumMacOS: "26.0"}
	generated, err := g.emitPackage("datainit", &Result{Receivers: []ReceiverBinding{r}})
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	write("go.mod", fmt.Sprintf("module datainit\n\ngo 1.25.0\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => %s\n", filepath.Dir(cwd)))
	write("data_test.go", dataInitChild)
	for _, arm := range []struct{ name, source, want string }{
		{"fixed", string(generated), "PASS"},
		// A different UInt8 operand has exactly the same call and ownership
		// convention, but must change every nonzero repeated-byte case.
		{"zero-byte", string(generated), "SEMANTIC-FAIL"},
		{"null", string(generated), "PASS"},
	} {
		if arm.name == "zero-byte" {
			at := strings.Index(arm.source, "func (lib *Handle) NewDataWithRepeatingCount")
			if at < 0 {
				t.Fatal("missing repeating constructor")
			}
			arm.source = arm.source[:at] + strings.Replace(arm.source[at:], "swiftcall.Int(uintptr(a0))", "swiftcall.Int(0)", 1)
			if arm.source == string(generated) {
				t.Fatal("mutation matched no argument")
			}
		}
		write("data.gen.go", arm.source)
		write(arm.name+".generated.txt", arm.source)
		cmd := exec.Command("go", "test", "-mod=mod", "-c", "-o", arm.name+".test", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		write(arm.name+".build.log", string(out))
		if err != nil {
			t.Fatalf("%s build: %v\n%s", arm.name, err, out)
		}
		cmd = exec.Command("go", "tool", "test2json", "-t", "-p", "datainit", "./"+arm.name+".test", "-test.v=test2json", "-test.count=1", "-test.timeout=2m", "-test.run=^TestDataInit$")
		cmd.Dir = dir
		out, err = cmd.CombinedOutput()
		write(arm.name+".jsonl", string(out))
		write(arm.name+".exit", fmt.Sprintln(err))
		got := mutationChildOutcome(out, err, "TestDataInit", "DATA-INIT-WORK comparisons=28 closes=28")
		t.Logf("%s: %s", arm.name, got)
		if got != arm.want {
			t.Fatalf("%s: got %s, want %s\n%s", arm.name, got, arm.want, out)
		}
	}
	write("data.gen.go", string(generated))
}

const dataInitOracle = `import Foundation
@inline(never) public func countData(_ count: Int) -> Data { Data(count: count) }
@inline(never) public func repeatData(_ value: UInt8, _ count: Int) -> Data { Data(repeating: value, count: count) }
@_cdecl("inspect_data")
public func inspectData(_ p: UnsafeRawPointer, _ count: Int, _ value: UInt8) -> Int {
    let data = p.assumingMemoryBound(to: Data.self).pointee
    if data.count != count { return -1 }
    var mismatches = 0
    for byte in data { if byte != value { mismatches += 1 } }
    return mismatches
}
`

const dataInitChild = `package datainit
import (
    "runtime"
    "testing"
    "github.com/ebitengine/purego"
)
func TestDataInit(t *testing.T) {
    oracle, err := purego.Dlopen("./liboracle.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
    if err != nil { t.Fatal(err) }
    defer purego.Dlclose(oracle)
    var inspect func(uintptr, int, uint8) int
    purego.RegisterLibFunc(&inspect, oracle, "inspect_data")
    lib, err := Open(libraryPath)
    if err != nil { t.Fatal(err) }
    defer lib.Close()
    comparisons, closes := 0, 0
    check := func(v *Data, n int, value uint8) {
        got := inspect(uintptr(v.value.Pointer()), n, value)
        runtime.KeepAlive(v)
        comparisons++
        if got != 0 { t.Errorf("semantic mismatch: count=%d byte=%d: oracle mismatches=%d", n, value, got) }
        if err := v.Close(); err != nil { t.Fatal(err) }
        closes++
    }
    for _, n := range []int{0,1,14,15,16,31,256} {
        v, err := lib.NewDataWithCount(n)
        if err != nil { t.Fatal(err) }
        check(v,n,0)
        for _, value := range []uint8{0,7,255} {
            v, err := lib.NewDataWithRepeatingCount(value,n)
            if err != nil { t.Fatal(err) }
            check(v,n,value)
        }
    }
    t.Logf("DATA-INIT-WORK comparisons=%d closes=%d", comparisons,closes)
}
`
