//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

const boolInOutSource = `
private enum Failure: Error { case failed }
public func flipBool(_ v: inout Bool, _ fail: Bool) throws { v.toggle(); if fail { throw Failure.failed } }
public func changeInt(_ v: inout Int, _ fail: Bool) throws { v += 7; if fail { throw Failure.failed } }
public func touchBool(_ v: inout Bool, _ newValue: Bool) { v = newValue }
`

func generateBoolInOut(t *testing.T, includeBool bool) string {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "boolinout.swift")
	iface := filepath.Join(dir, "boolinout.swiftinterface")
	library := filepath.Join(dir, "libboolinout.dylib")
	if err := os.WriteFile(source, []byte(boolInOutSource), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("swiftc", "-emit-library", "-enable-library-evolution", "-module-name", "boolinout", "-emit-module", "-emit-module-path", filepath.Join(dir, "boolinout.swiftmodule"), "-emit-module-interface-path", iface, "-o", library, source)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v\n%s", err, out)
	}
	if includeBool {
		ir, err := exec.Command("swiftc", "-emit-ir", "-O", "-enable-library-evolution", "-module-name", "boolinout", source).CombinedOutput()
		if err != nil {
			t.Fatalf("Bool IR: %v\n%s", err, ir)
		}
		found := false
		for _, line := range strings.Split(string(ir), "\n") {
			if strings.HasPrefix(line, "define ") && strings.Contains(line, "flipBool") && strings.Contains(line, "dereferenceable(1)") {
				found = true
			}
		}
		if !found || !strings.Contains(string(ir), "store i8") {
			t.Fatalf("Bool pointee lacks one-byte compiler witness:\n%s", ir)
		}
	}
	parsed, err := swiftinterface.ParseModuleFile(iface, "boolinout")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		if d.Kind != swiftinterface.KindFunc || !includeBool && d.Name != "changeInt" {
			continue
		}
		d.Module = "boolinout"
		swiftinterface.Classify(&d, 0)
		decls = append(decls, d)
	}
	g := &Generator{Module: "boolinout", MinimumMacOS: "26.0", Header: testHeader("boolinout"), Library: library, Decls: decls, Probe: resolveAll, SwiftFlags: []string{"-I", dir, "-L", dir, "-lboolinout", "-Xlinker", "-rpath", "-Xlinker", dir}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bound) != len(decls) {
		t.Fatalf("refused fixture calls: %+v", res.Refused)
	}
	files := map[string][]byte{}
	for n, b := range res.Files {
		files[n] = b
	}
	tests := scalarWritebackTest
	if includeBool {
		tests += boolWritebackTest
	}
	files["copyback_test.go"] = []byte(tests)
	return writeTempPackage(t, files)
}

func runCopybackPackage(t *testing.T, dir string) (string, error) {
	t.Helper()
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^(TestDifferential|TestScalarWriteback|TestBoolWriteback)$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestScalarInOutThrowWriteback(t *testing.T) {
	dir := generateBoolInOut(t, false)
	out, err := runCopybackPackage(t, dir)
	if err != nil || !strings.Contains(out, "--- PASS: TestScalarWriteback") || !strings.Contains(out, "--- PASS: TestDifferential") || strings.Contains(out, "--- SKIP:") {
		t.Fatalf("scalar writeback gates: %v\n%s", err, out)
	}
	t.Log(out)
}

const scalarWritebackTest = `package boolinout
import "testing"
func TestScalarWriteback(t *testing.T) {
 for _,fail:=range []bool{false,true} {
  n:=3
  err:=lib.ChangeInt(&n,fail)
  if (err!=nil)!=fail || n!=10 {t.Fatalf("int writeback after throw=%v: value=%d, err=%v",fail,n,err)}
 }
}
`
const boolWritebackTest = `
func TestBoolWriteback(t *testing.T) {
 for _,start:=range []bool{false,true} {for _,fail:=range []bool{false,true} {
  v:=struct{before, flag, after bool}{true,start,true}
  err:=lib.FlipBool(&v.flag,fail)
  if (err!=nil)!=fail || v.flag==start || !v.before || !v.after {t.Fatalf("bool copyback start=%v throw=%v: %+v, %v",start,fail,v,err)}
 }}
 for _,start:=range []bool{false,true} {for _,want:=range []bool{false,true} {
  v:=start
  if err:=lib.TouchBool(&v,want);err!=nil || v!=want {t.Fatalf("bool assignment: %v, %v; want %v",v,err,want)}
 }}
 if err:=lib.FlipBool(nil,false);err==nil{t.Fatal("nil Bool storage accepted")}
 if err:=lib.TouchBool(nil,true);err==nil{t.Fatal("nil Bool storage accepted")}
}
`

func TestBoolInOutCopyback(t *testing.T) {
	dir := generateBoolInOut(t, true)
	out, err := runCopybackPackage(t, dir)
	for _, gate := range []string{"TestDifferential", "TestScalarWriteback", "TestBoolWriteback"} {
		if err != nil || !strings.Contains(out, "--- PASS: "+gate) || strings.Contains(out, "--- SKIP:") {
			t.Fatalf("native Bool gate %s: %v\n%s", gate, err, out)
		}
	}
	t.Log(out)
	path := filepath.Join(dir, "boolinout.gen.go")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(original), "func (lib *Handle) FlipBool(")
	if start < 0 {
		t.Fatal("missing FlipBool implementation")
	}
	end := start + strings.Index(string(original[start:]), "\n}") + 2
	body := string(original[start:end])
	const writeback = "\t*a = p0io[0]&1 != 0"
	if strings.Count(body, writeback) != 1 {
		t.Fatalf("expected one Bool copyback in %s", body)
	}
	for _, arm := range []struct{ name, old, new, want string }{
		{"copyback omitted", writeback, "\t// intentionally omitted Bool copyback", "bool copyback start=false throw=false"},
		{"copyback only on success", writeback, "\tif result.Err == 0 { *a = p0io[0]&1 != 0 }", "bool copyback start=false throw=true"},
		{"copyin omitted", "\tif *a {\n\t\tp0io[0] = 1\n\t}", "\t// intentionally zeroed input", "bool copyback start=true throw=false"},
	} {
		t.Run(arm.name, func(t *testing.T) {
			if strings.Count(body, arm.old) != 1 {
				t.Fatalf("mutation anchor missing: %q", arm.old)
			}
			changed := string(original[:start]) + strings.Replace(body, arm.old, arm.new, 1) + string(original[end:])
			if err := os.WriteFile(path, []byte(changed), 0644); err != nil {
				t.Fatal(err)
			}
			out, err := runCopybackPackage(t, dir)
			if err == nil || !strings.Contains(out, arm.want) || !strings.Contains(out, "--- FAIL: TestBoolWriteback") {
				t.Fatalf("Bool mutant did not fail semantically: %v\n%s", err, out)
			}
		})
	}
	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatal(err)
	}
}

func TestStaticBoolInOutRemainsRefused(t *testing.T) {
	parsed, err := swiftinterface.Parse(strings.NewReader("public struct Sample {\n public static func change(_ value: inout Swift.Int)\n}\n"), "Fixture")
	if err != nil {
		t.Fatal(err)
	}
	g := &Generator{Module: "Fixture", Decls: parsed.Decls}
	found := false
	for _, d := range parsed.Decls {
		if d.Kind != swiftinterface.KindFunc {
			continue
		}
		found = true
		swiftinterface.Classify(&d, 0)
		if !g.staticMethodOwned(&d) {
			t.Fatalf("positive static Int control was refused: %+v", d)
		}
		d.Params[0].Type = "Swift.Bool"
		if g.staticMethodOwned(&d) {
			t.Fatal("unqualified static Bool inout admitted")
		}
	}
	if !found {
		t.Fatal("missing static control declaration")
	}
}

func TestBoolInOutBindingScope(t *testing.T) {
	for _, tt := range []struct {
		name, result string
		want         bool
	}{
		{"void", "", true},
		{"scalar result", " -> Swift.Int", false},
		{"Bool result", " -> Swift.Bool", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := swiftinterface.Parse(strings.NewReader("public func change(_ value: inout Swift.Bool)"+tt.result+"\n"), "Fixture")
			if err != nil {
				t.Fatal(err)
			}
			g := &Generator{Module: "Fixture", Decls: parsed.Decls, Typealiases: parsed.Typealiases, Probe: resolveAll}
			found := false
			for _, d := range parsed.Decls {
				if d.Kind != swiftinterface.KindFunc {
					continue
				}
				found = true
				swiftinterface.Classify(&d, 0)
				// Exercise the binder independently of classifier admission.
				d.Verdict = swiftinterface.VerdictDirect
				_, why := g.bind(&d)
				if (why == "") != tt.want {
					t.Fatalf("bound=%v, want %v: %s", why == "", tt.want, why)
				}
			}
			if !found {
				t.Fatal("missing function")
			}
		})
	}
}
