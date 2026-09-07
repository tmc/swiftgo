//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestFoundationDataSDKRoundTrip(t *testing.T) {
	sdk, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	iface := filepath.Join(strings.TrimSpace(string(sdk)), "System/Library/Frameworks/Foundation.framework/Modules/Foundation.swiftmodule/arm64e-apple-macos.swiftinterface")
	f, err := swiftinterface.ParseModuleFile(iface, "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	for i := range f.Decls {
		f.Decls[i].Module = "Foundation"
		swiftinterface.Classify(&f.Decls[i], 0)
	}
	probe, err := ProbeImage("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	req, _ := RequirementsFor("Foundation", "arm64e")
	g := Generator{Module: "Foundation", Package: "foundationdata", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Interface: iface, Header: f.Header, MinimumMacOS: "26.0", Decls: f.Decls, Typealiases: f.Typealiases, Protocols: f.Protocols, Probe: probe, Require: &req}
	for _, check := range []struct {
		name  string
		alter func(*Generator)
	}{
		{"module", func(x *Generator) { x.Module = "Other" }},
		{"architecture", func(x *Generator) { x.Header.Architecture = "x86_64" }},
		{"platform", func(x *Generator) { x.Header.Platform = "ios" }},
		{"index alias", func(x *Generator) { x.Typealiases = nil }},
		{"private member", func(x *Generator) {
			x.Decls = append([]swiftinterface.Decl(nil), x.Decls...)
			for i := range x.Decls {
				if x.Decls[i].ParentType == "Data" {
					x.Decls[i].IsPublic = false
				}
			}
		}},
		{"coroutine getter", func(x *Generator) {
			x.Decls = append([]swiftinterface.Decl(nil), x.Decls...)
			for i := range x.Decls {
				if x.Decls[i].ParentType == "Data" && x.Decls[i].Kind == swiftinterface.KindSubscript {
					x.Decls[i].Accessors = []string{"_read"}
				}
			}
		}},
		{"missing symbol", func(x *Generator) {
			x.Probe = func(s string) error {
				if s == "$s10Foundation4DataV6appendyyACF" {
					return fmt.Errorf("missing")
				}
				return probe(s)
			}
		}},
	} {
		other := g
		check.alter(&other)
		if _, ok := other.foundationDataBinding(); ok {
			t.Fatalf("recipe admitted %s", check.name)
		}
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range res.Receivers {
		if r.TypeName == "Data" {
			found = true
			if len(r.Initializers) != 2 || len(r.Properties) != 1 || len(r.Subscripts) != 1 || len(r.Methods) != 1 {
				t.Fatalf("incomplete Data binding: %+v", r)
			}
		}
	}
	if !found {
		t.Fatal("Data was not admitted")
	}
	for _, symbol := range []string{"$s10Foundation4DataV5countACSi_tcfC", "$s10Foundation4DataV9repeating5countACs5UInt8V_SitcfC", "$s10Foundation4DataV5countSivg", "$s10Foundation4DataVys5UInt8VSicig", "$s10Foundation4DataV6appendyyACF"} {
		plans, accepted := 0, 0
		for _, p := range res.Plans {
			if p.Symbol == symbol {
				plans++
			}
		}
		for _, a := range res.Accepted {
			for _, s := range a.Symbols {
				if s == symbol {
					accepted++
				}
			}
		}
		if plans != 1 || accepted == 0 {
			t.Fatalf("%s: plans=%d accepted=%d", symbol, plans, accepted)
		}
	}
	dir := t.TempDir()
	if base := os.Getenv("SWIFTGO_DATA_EVIDENCE_DIR"); base != "" {
		dir, err = os.MkdirTemp(base, "data-sdk-")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("retained evidence: %s", dir)
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range res.Files {
		write(name, body)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	write("go.mod", []byte(fmt.Sprintf("module foundationdata\n\ngo 1.25.0\n\nrequire github.com/tmc/swiftgo v0.0.0\nreplace github.com/tmc/swiftgo => %s\n", filepath.Dir(cwd))))
	// Compile current caller IR separately from optimized native oracle execution.
	write("caller.swift", []byte("import Foundation\n@inline(never) public func count(_ d: Data)->Int {d.count}\n@inline(never) public func byte(_ d: Data,_ i: Int)->UInt8 {d[i]}\n@inline(never) public func append(_ a: inout Data,_ b: Data) {a.append(b)}\n"))
	cmd := exec.Command("swiftc", "-Onone", "-emit-ir", "caller.swift", "-o", "caller.ll")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("caller: %v\n%s", err, out)
	}
	ir, err := os.ReadFile(filepath.Join(dir, "caller.ll"))
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range []string{`declare swiftcc i64 @"$s10Foundation4DataV5countSivg"(i64, i64)`, `declare swiftcc i8 @"$s10Foundation4DataVys5UInt8VSicig"(i64, i64, i64)`, `declare swiftcc void @"$s10Foundation4DataV6appendyyACF"(i64, i64, ptr swiftself captures(none) dereferenceable(16))`} {
		if !strings.Contains(string(ir), decl) {
			t.Fatalf("missing compiler fact %s", decl)
		}
	}
	orig := string(res.Files["foundationdata.gen.go"])
	originalTest := string(res.Files["foundationdata.gen_test.go"])
	for _, arm := range []struct{ name, want string }{{"fixed", "PASS"}, {"zero-byte", "SEMANTIC-FAIL"}, {"zero-count", "SEMANTIC-FAIL"}, {"zero-read-count", "SEMANTIC-FAIL"}, {"first-byte", "SEMANTIC-FAIL"}, {"omit-append", "SEMANTIC-FAIL"}, {"leak-close", "PASS"}, {"skip-balance-work", "PASS"}, {"null", "PASS"}} {
		source := orig
		testSource := originalTest
		if arm.name == "skip-balance-work" {
			testSource = strings.Replace(testSource, "before := blocks()\n\tfor i := 0; i < n; i++ {", "before := blocks()\n\tfor i := 0; i < 0; i++ {", 1)
			if testSource == originalTest {
				t.Fatal("no balanced-work mutation")
			}
		}
		write("foundationdata.gen_test.go", []byte(testSource))
		write(arm.name+".testsource.txt", []byte(testSource))
		if arm.name == "zero-byte" {
			at := strings.Index(source, "func (lib *Handle) NewDataWithRepeatingCount")
			if at < 0 {
				t.Fatal("no repeating constructor")
			}
			source = source[:at] + strings.Replace(source[at:], "swiftcall.Int(uintptr(a0))", "swiftcall.Int(0)", 1)
			if source == orig {
				t.Fatal("no mutant edit")
			}
		}
		if arm.name == "zero-count" {
			at := strings.Index(source, "func (lib *Handle) NewDataWithCount(")
			if at < 0 {
				t.Fatal("no count constructor")
			}
			source = source[:at] + strings.Replace(source[at:], "swiftcall.Int(uintptr(a0))", "swiftcall.Int(0)", 1)
			if source == orig {
				t.Fatal("no count argument mutation")
			}
		}
		if arm.name == "zero-read-count" {
			at := strings.Index(source, "func (v *Data) Count()")
			if at < 0 {
				t.Fatal("no Count getter")
			}
			source = source[:at] + strings.Replace(source[at:], "return int(result.R1), nil", "_ = result; return 0, nil", 1)
			if source == orig {
				t.Fatal("no count result mutation")
			}
		}
		if arm.name == "first-byte" {
			at := strings.Index(source, "func (v *Data) At(")
			if at < 0 {
				t.Fatal("no At method")
			}
			source = source[:at] + strings.Replace(source[at:], "swiftcall.Int(uintptr(a0))", "swiftcall.Int(0)", 1)
			if source == orig {
				t.Fatal("no index mutation")
			}
		}
		if arm.name == "omit-append" {
			source = strings.Replace(source, "_, err = planDataAppend.Execute(v.lib.symDataAppend, uintptr(v.value.Pointer()), 0, args)", "_ = args; err = nil", 1)
			if source == orig {
				t.Fatal("no append mutation")
			}
		}
		if arm.name == "leak-close" {
			at := strings.Index(source, "func (v *Data) Close() error {")
			if at < 0 {
				t.Fatal("missing Close")
			}
			source = source[:at] + strings.Replace(source[at:], "err := v.value.Destroy()", "retainedData = append(retainedData,v.value); var err error", 1) + "\nvar retainedData []*swiftruntime.ManagedValue\n"
			if !strings.Contains(source, "retainedData = append") {
				t.Fatal("missing leak mutation")
			}
		}
		write("foundationdata.gen.go", []byte(source))
		write(arm.name+".generated.txt", []byte(source))
		cmd := exec.Command("go", "test", "-mod=mod", "-c", "-o", arm.name+".test", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		write(arm.name+".build.log", out)
		if err != nil {
			t.Fatalf("build %s: %v\n%s", arm.name, err, out)
		}
		tests := []struct{ name, work, want string }{{"TestDataDifferential", "DATA-WORK comparisons=133", arm.want}, {"TestDataInputGuards", "DATA-GUARDS checks=28", "PASS"}}
		if arm.name == "fixed" || arm.name == "null" || arm.name == "leak-close" || arm.name == "skip-balance-work" {
			want := "PASS"
			if arm.name == "leak-close" {
				want = "SEMANTIC-FAIL"
			}
			if arm.name == "skip-balance-work" {
				want = "UNSCREENED"
			}
			tests = append(tests, struct{ name, work, want string }{"TestDataReleaseBalance", "DATA-RELEASE balanced=256 held=256 closed=256", want})
		}
		for _, test := range tests {
			cmd = exec.Command("go", "tool", "test2json", "-t", "-p", "foundationdata", "./"+arm.name+".test", "-test.v=test2json", "-test.count=1", "-test.timeout=2m", "-test.run=^"+test.name+"$")
			cmd.Dir = dir
			out, err = cmd.CombinedOutput()
			write(arm.name+"-"+test.name+".jsonl", out)
			write(arm.name+"-"+test.name+".exit", []byte(fmt.Sprintln(err)))
			got := mutationChildOutcome(out, err, test.name, test.work)
			t.Logf("%s %s: %s", arm.name, test.name, got)
			if got != test.want {
				t.Fatalf("want %s, got %s\n%s", test.want, got, out)
			}
		}
		if arm.name == "fixed" || arm.name == "null" {
			cmd = exec.Command("go", "tool", "test2json", "-t", "-p", "foundationdata", "./"+arm.name+".test", "-test.v=test2json", "-test.count=1", "-test.run=^Example(Data_|Handle_NewData)")
			cmd.Dir = dir
			out, err = cmd.CombinedOutput()
			write(arm.name+"-examples.jsonl", out)
			if err != nil {
				t.Fatalf("examples: %v\n%s", err, out)
			}
			passed := make(map[string]bool)
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				var event struct{ Action, Test string }
				if err := json.Unmarshal([]byte(line), &event); err != nil {
					t.Fatal(err)
				}
				if event.Action == "pass" {
					passed[event.Test] = true
				}
			}
			for _, name := range []string{"ExampleHandle_NewDataWithCount", "ExampleHandle_NewDataWithRepeatingCount", "ExampleData_Count", "ExampleData_At", "ExampleData_Append", "ExampleData_Close"} {
				if !passed[name] {
					t.Fatalf("example did not pass: %s\n%s", name, out)
				}
			}
			t.Logf("%s: six Data examples passed", arm.name)
		}
	}
	write("foundationdata.gen_test.go", []byte(originalTest))
	write("foundationdata.gen.go", []byte(orig))
}
