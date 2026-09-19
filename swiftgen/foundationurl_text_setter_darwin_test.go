//go:build darwin && arm64

package swiftgen

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

type urlSetterCase struct {
	receiver, name, typ string
	strings             []string
}

func urlTextSetterCases() []urlSetterCase {
	var cases []urlSetterCase
	plain := []string{"", "ascii", "héllø世界", "a\x00b", strings.Repeat("heap-世界", 40)}
	encoded := []string{"", "ascii", "h%C3%A9", "a%00b", strings.Repeat("heap-", 80)}
	for _, name := range []string{"scheme", "user", "password", "host", "query", "fragment", "percentEncodedUser", "percentEncodedPassword", "percentEncodedHost", "encodedHost", "percentEncodedQuery", "percentEncodedFragment"} {
		inputs := plain
		if strings.HasPrefix(name, "percentEncoded") {
			inputs = encoded
		}
		if name == "scheme" {
			inputs = []string{"http", "https", "git+ssh"}
		}
		if name == "host" {
			inputs = []string{"", "example.com", "bücher.example"}
		}
		if name == "percentEncodedHost" || name == "encodedHost" {
			inputs = []string{"", "example.com", "xn--bcher-kva.example"}
		}
		cases = append(cases, urlSetterCase{"URLComponents", name, "OptionalString", inputs})
	}
	cases = append(cases,
		urlSetterCase{"URLComponents", "path", "string", plain},
		urlSetterCase{"URLComponents", "percentEncodedPath", "string", encoded},
		urlSetterCase{"URLComponents", "port", "OptionalInt", nil},
		urlSetterCase{"URLResourceValues", "name", "OptionalString", plain},
		urlSetterCase{"URLResourceValues", "volumeName", "OptionalString", plain},
		urlSetterCase{"URLResourceValues", "labelNumber", "OptionalInt", nil})
	return cases
}

func generateURLTextSetters(t *testing.T) map[string][]byte {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	selected := map[string]bool{}
	for _, c := range urlTextSetterCases() {
		selected[c.receiver+"."+c.name] = true
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		nominal := strings.TrimPrefix(d.ParentType, "Foundation.")
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URLComponents" || d.Name == "URLResourceValues") ||
			(nominal == "URLComponents" || nominal == "URLResourceValues") && (d.Kind == swiftinterface.KindInit && len(d.Params) == 0 || d.Kind == swiftinterface.KindVar && selected[nominal+"."+d.Name]) {
			decls = append(decls, d)
		}
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll, ConformingReceivers: []string{"URLComponents", "URLResourceValues"}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res.Receivers {
		for _, p := range r.Properties {
			key := r.TypeName + "." + p.Name
			if !selected[key] || !p.HasSetter || len(p.SetterPlan.Args) != 1 || p.SetterPlan.Args[0].Count != 2 {
				t.Fatalf("unexpected setter %s: %+v", key, p)
			}
			delete(selected, key)
		}
	}
	if len(selected) != 0 {
		t.Fatalf("missing setters %v; refusals %+v", selected, res.Refused)
	}
	var oracle, consumer strings.Builder
	oracle.WriteString("import Foundation\nvar results: [String] = []\nfunc text(_ s: String?) -> String { guard let s else { return \"none\" }; return \"some:\" + Data(s.utf8).base64EncodedString() }\n")
	for i, c := range urlTextSetterCases() {
		name := exportedName(c.name)
		fmt.Fprintf(&oracle, "do { var v = %s()\n", c.receiver)
		fmt.Fprintf(&consumer, "t.Run(%q, func(t *testing.T) {\nv, err := lib.New%s(); if err != nil { t.Fatal(err) }; defer v.Close()\n", c.receiver+"."+c.name, c.receiver)
		if c.typ == "OptionalInt" {
			oracle.WriteString("let inputs: [Int?] = [nil, 0, 3, 7, nil]\n")
			fmt.Fprintf(&oracle, "for x in inputs { v.%s = x; results.append(String(describing: v.%s)) }\n", c.name, c.name)
			fmt.Fprintf(&consumer, "for _, x := range []OptionalInt{{}, {Some:true}, {Value:3, Some:true}, {Value:7, Some:true}, {}} { if err := v.Set%s(x); err != nil { t.Fatal(err) }; got, err := v.%s(); if err != nil { t.Fatal(err) }; check(t, got.String()) }\n", name, name)
		} else {
			optional := c.typ == "OptionalString"
			var swiftInputs, goInputs []string
			if optional {
				swiftInputs = append(swiftInputs, "nil")
				goInputs = append(goInputs, "{}")
			}
			for _, v := range c.strings {
				swiftInputs = append(swiftInputs, strings.ReplaceAll(strconv.Quote(v), `\x00`, `\u{0}`))
				if optional {
					goInputs = append(goInputs, fmt.Sprintf("{Value:%q, Some:true}", v))
				} else {
					goInputs = append(goInputs, strconv.Quote(v))
				}
			}
			if optional {
				swiftInputs = append(swiftInputs, "nil")
				goInputs = append(goInputs, "{}")
			}
			swiftType := "String"
			if optional {
				swiftType = "String?"
			}
			fmt.Fprintf(&oracle, "let inputs: [%s] = [%s]\nfor x in inputs { v.%s = x; results.append(text(v.%s)) }\n", swiftType, strings.Join(swiftInputs, ","), c.name, c.name)
			fmt.Fprintf(&consumer, "for _, x := range []%s{%s} { if err := v.Set%s(x); err != nil { t.Fatal(err) }; got, err := v.%s(); if err != nil { t.Fatal(err) };", c.typ, strings.Join(goInputs, ","), name, name)
			if optional {
				consumer.WriteString("s := \"none\"; if got.Some { s = encode(got.Value) }; check(t,s) }\n")
			} else {
				consumer.WriteString("check(t,encode(got)) }\n")
			}
		}
		oracle.WriteString("}\n")
		value := "OptionalInt{}"
		if c.typ == "string" {
			value = `"closed"`
		}
		if c.typ == "OptionalString" {
			value = `OptionalString{Value:"closed",Some:true}`
		}
		fmt.Fprintf(&consumer, "if err := v.Close(); err != nil { t.Fatal(err) }; if err := v.Set%s(%s); !errors.Is(err, swiftcall.ErrClosed) { t.Fatalf(\"closed setter: %%v\",err) }; guards++\n}) // %d\n", name, value, i)
	}
	oracle.WriteString("let data = try! JSONSerialization.data(withJSONObject: results); print(String(data:data, encoding:.utf8)!)\n")
	gate := strings.ReplaceAll(urlTextSetterGate, "SWIFT_SOURCE", strconv.Quote(oracle.String()))
	gate = strings.ReplaceAll(gate, "CONSUMER", consumer.String())
	res.Files["zz_url_text_setters_test.go"] = []byte(gate)
	res.Files["zz_url_text_setter_balance_test.go"] = []byte(urlTextSetterBalanceGate)
	return res.Files
}

// Inspect caller-side SIL as well as reading values through the native ABI.
// Getter comparisons cannot establish whether the setter consumes its input.
func TestFoundationURLTextSetterConventions(t *testing.T) {
	var source strings.Builder
	source.WriteString("import Foundation\n")
	for i, c := range urlTextSetterCases() {
		typ := map[string]string{"string": "String", "OptionalString": "String?", "OptionalInt": "Int?"}[c.typ]
		fmt.Fprintf(&source, "@inline(never) public func probe%d(_ v: inout %s, _ x: %s) { v.%s = x }\n", i, c.receiver, typ, c.name)
	}
	path := filepath.Join(t.TempDir(), "setters.swift")
	if err := os.WriteFile(path, []byte(source.String()), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("swiftc", "-O", "-emit-sil", path).CombinedOutput()
	if err != nil {
		t.Fatalf("setter SIL: %v\n%s", err, out)
	}
	for _, c := range urlTextSetterCases() {
		marker := "// function_ref " + c.receiver + "." + c.name + ".setter\n"
		_, after, ok := strings.Cut(string(out), marker)
		if !ok {
			t.Fatalf("missing SIL setter %s.%s", c.receiver, c.name)
		}
		line, _, _ := strings.Cut(after, "\n")
		arg := map[string]string{"string": "@owned String", "OptionalString": "@owned Optional<String>", "OptionalInt": "Optional<Int>"}[c.typ]
		want := "$@convention(method) (" + arg + ", @inout " + c.receiver + ") -> ()"
		if !strings.Contains(line, want) {
			t.Errorf("%s.%s convention: %s; want %s", c.receiver, c.name, line, want)
		}
	}
}

func TestFoundationURLTextSetters(t *testing.T) {
	files := generateURLTextSetters(t)
	dir := writeTempPackage(t, files)
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestURLTextSetter", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "closed guards=18") {
		t.Fatalf("setter consumer: %v\n%s", err, out)
	}
	// Retain the admission identities in machine-readable form when requested.
	if path := os.Getenv("SWIFTGO_URL_SETTER_IDENTITIES"); path != "" {
		var ids []string
		for _, c := range urlTextSetterCases() {
			ids = append(ids, "Foundation."+c.receiver+"."+c.name+".getter,setter")
		}
		data, _ := json.MarshalIndent(ids, "", "  ")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

const urlTextSetterGate = `package foundation
import (
 "encoding/base64"
 "encoding/json"
 "errors"
 "os"
 "os/exec"
 "path/filepath"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
)
func TestURLTextSetters(t *testing.T) {
 requireImage(t)
 dir:=t.TempDir(); source:=filepath.Join(dir,"main.swift"); binary:=filepath.Join(dir,"oracle")
 if err:=os.WriteFile(source,[]byte(SWIFT_SOURCE),0600);err!=nil { t.Fatal(err) }
 if out,err:=exec.Command("swiftc",source,"-o",binary).CombinedOutput();err!=nil { t.Fatalf("swiftc: %v\n%s",err,out) }
 out,err:=exec.Command(binary).CombinedOutput();if err!=nil { t.Fatalf("oracle: %v\n%s",err,out) }
 var want []string;if err:=json.Unmarshal(out,&want);err!=nil { t.Fatal(err) }
 count,guards:=0,0
 encode:=func(s string) string { return "some:"+base64.StdEncoding.EncodeToString([]byte(s)) }
 check:=func(sub *testing.T,got string) { t.Helper(); if count>=len(want) { t.Fatal("extra result") }; if got!=want[count] { t.Errorf("semantic mismatch: setter row %d: got %q, Swift %q",count,got,want[count]) };count++ }
 CONSUMER
 if count!=len(want) { t.Fatalf("comparisons=%d, want=%d",count,len(want)) }
 t.Logf("setter comparisons=%d closed guards=%d",count,guards)
}
`

const urlTextSetterBalanceGate = `package foundation
import (
 "runtime"
 "strings"
 "testing"
 "github.com/ebitengine/purego"
 "github.com/tmc/swiftgo/swiftgen"
 "github.com/tmc/swiftgo/swiftstring"
)
func TestURLTextSetterBalance(t *testing.T) {
 requireImage(t)
 h,err:=purego.Dlopen("/usr/lib/libSystem.B.dylib",purego.RTLD_NOW|purego.RTLD_GLOBAL);if err!=nil { t.Fatal(err) };defer purego.Dlclose(h)
 type statistics struct { blocks uint32; padding uint32; size,max,allocated uint64 }
 var stats func(uintptr,*statistics)
 purego.RegisterLibFunc(&stats,h,"malloc_zone_statistics")
 live:=func() int { runtime.GC();var s statistics;stats(0,&s);return int(s.blocks) }
 v,err:=lib.NewURLComponents();if err!=nil { t.Fatal(err) };defer v.Close()
 r,err:=lib.NewURLResourceValues();if err!=nil { t.Fatal(err) };defer r.Close()
 const n=20000
 text:=strings.Repeat("heap-backed-世界",20)
 write:=func(cycles int) {
  for i:=0;i<cycles;i++ {
   if err:=v.SetPath(text);err!=nil { t.Fatal(err) }
   if err:=v.SetQuery(OptionalString{Value:text,Some:true});err!=nil { t.Fatal(err) }
   if err:=r.SetName(OptionalString{Value:text,Some:true});err!=nil { t.Fatal(err) }
  }
 }
 // Ambient allocator growth arrives in chunks of 512 or 1536 blocks at
 // offsets that move from run to run, and a chunk has been measured larger
 // than the n/10 this gate used to allow. swiftgen.Footprint judges the
 // floor over eight windows instead: a leak is paid for by the cycles and
 // so cannot miss a window, while a chunk misses most of them.
 balancedFloor,balancedWindows:=swiftgen.Footprint(t,n,write)
 leaks:=make([]swiftstring.String,n)
 before:=live()
 for i:=range leaks { leaks[i],err=swiftstring.FromUTF8(text);if err!=nil { t.Fatal(err) } }
 leaked:=live()-before
 for _,s:=range leaks { if err:=s.Release();err!=nil { t.Fatal(err) } }
 if leaked-balancedFloor<n/2 { t.Fatalf("leak control invisible: balanced=%d leaked=%d",balancedFloor,leaked) }
 // A rejected plan never invokes Swift, so the newly built String is still
 // ours. Both nonoptional and optional setters must release that temporary.
 pathTarget,queryTarget:=lib.symURLComponentsPathSetter,lib.symURLComponentsQuerySetter
 lib.symURLComponentsPathSetter,lib.symURLComponentsQuerySetter=0,0
 // The rejected path is measured the same way and for the same reason: a
 // single window against a fixed bound cannot tell a cleanup failure from
 // an allocator chunk.
 reject:=func(cycles int) {
  for i:=0;i<cycles;i++ {
   if err:=v.SetPath(text);err==nil { t.Fatal("nil path target accepted") }
   if err:=v.SetQuery(OptionalString{Value:text,Some:true});err==nil { t.Fatal("nil query target accepted") }
   if err:=v.SetQuery(OptionalString{});err==nil { t.Fatal("nil optional target accepted") }
  }
 }
 rejectedFloor,rejectedWindows:=swiftgen.Footprint(t,n,reject)
 lib.symURLComponentsPathSetter,lib.symURLComponentsQuerySetter=pathTarget,queryTarget
 // The receiver still owns the final String after all temporary Go values died.
 path,err:=v.Path();if err!=nil || path!=text { t.Errorf("final path=%q err=%v",path,err) }
 query,err:=v.Query();if err!=nil || !query.Some || query.Value!=text { t.Errorf("final query=%v err=%v",query,err) }
 name,err:=r.Name();if err!=nil || !name.Some || name.Value!=text { t.Errorf("final name=%v err=%v",name,err) }
 for _,set:=range []func(OptionalString) error{v.SetQuery,r.SetName} {
  if err:=set(OptionalString{Value:string([]byte{255}),Some:true});err==nil { t.Error("invalid UTF-8 accepted") }
  if err:=set(OptionalString{});err!=nil { t.Fatal(err) }
 }
 if err:=v.SetPath(string([]byte{255}));err==nil { t.Error("invalid UTF-8 path accepted") }
 t.Logf("ownership cycles=%d balanced floor=%d balanced windows=%v rejected floor=%d rejected windows=%v leaked control blocks=%d",n*3,balancedFloor,balancedWindows,rejectedFloor,rejectedWindows,leaked)
}
`
