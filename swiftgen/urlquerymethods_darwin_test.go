//go:build darwin && arm64

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func urlQueryMethodsGenerator(t *testing.T) Generator {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "URLQueryItem") || strings.TrimPrefix(d.ParentType, "Foundation.") == "URLQueryItem" || strings.TrimPrefix(d.ParentType, "Foundation.") == "URL" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" || d.Kind == swiftinterface.KindVar && d.Name == "absoluteString" || d.Kind == swiftinterface.KindFunc && len(d.Params) == 1 && d.Params[0].Label == "queryItems") {
			decls = append(decls, d)
		}
	}
	return Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll}
}
func generateURLQueryMethods(t *testing.T) map[string][]byte {
	t.Helper()
	g := urlQueryMethodsGenerator(t)
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]string{}
	for _, r := range res.Receivers {
		if r.TypeName == "URL" {
			for _, m := range r.Methods {
				methods[m.SwiftName] = m.GoName
			}
		}
	}
	if len(methods) != 2 {
		t.Fatalf("methods=%v refusals=%+v", methods, res.Refused)
	}
	gate := strings.ReplaceAll(urlQueryMethodsGate, "QUERY_JSON", strconv.Quote(queryArrayJSON))
	gate = strings.ReplaceAll(gate, "APPENDING", methods["appending"])
	gate = strings.ReplaceAll(gate, "APPEND", methods["append"])
	res.Files["zz_querymethods_test.go"] = []byte(gate)
	balance := strings.ReplaceAll(urlQueryMethodsBalanceGate, "APPENDING", methods["appending"])
	balance = strings.ReplaceAll(balance, "APPEND", methods["append"])
	res.Files["zz_querymethods_balance_test.go"] = []byte(balance)
	return res.Files
}
func TestFoundationURLQueryMethods(t *testing.T) {
	dir := writeTempPackage(t, generateURLQueryMethods(t))
	cmd := exec.Command("go", "test", "-v", "-count=1", "-run", "^(TestURLQueryMethods.*|TestDifferential)$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if os.Getenv("SWIFTGO_QUERY_METHODS_RETAIN_RESULT") == "1" {
		if err == nil {
			t.Fatalf("retained-result mutation survived\n%s", out)
		}
		t.Logf("retained-result mutation caught: %v", err)
		return
	}
	if err != nil || !strings.Contains(string(out), "query methods rows=7 complete") {
		t.Fatalf("query methods: %v\n%s", err, out)
	}
}

const urlQueryMethodsGate = `package foundation
import (
 "encoding/json"
 "errors"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
)
func TestURLQueryMethods(t *testing.T) {
 requireImage(t)
 const input=QUERY_JSON
 source:=` + "`" + `import Foundation
struct Input:Decodable {let name:String;let value:String?}
let rows=try! JSONDecoder().decode([[Input]?].self,from:Data(` + "`" + `+strconv.Quote(input)+` + "`" + `.utf8))
var output:[String]=[]
for row in rows {let items=row?.map{URLQueryItem(name:$0.name,value:$0.value)} ?? [];var v=URL(fileURLWithPath:"/swiftgo-query");let result=v.appending(queryItems:items);output.append(result.absoluteString);output.append(v.absoluteString);v.append(queryItems:items);output.append(v.absoluteString);v.append(queryItems:items);output.append(v.absoluteString)}
print(String(data:try! JSONSerialization.data(withJSONObject:output),encoding:.utf8)!)
` + "`" + `
 dir:=t.TempDir();path:=filepath.Join(dir,"main.swift");binary:=filepath.Join(dir,"oracle");if err:=os.WriteFile(path,[]byte(source),0600);err!=nil {t.Fatal(err)}
 if out,err:=exec.Command("swiftc",path,"-o",binary).CombinedOutput();err!=nil {t.Fatalf("swiftc %v\n%s",err,out)}
 out,err:=exec.Command(binary).CombinedOutput();if err!=nil {t.Fatalf("oracle %v\n%s",err,out)}
 var want []string;if err:=json.Unmarshal(out,&want);err!=nil {t.Fatal(err)}
 var rows [][]struct{Name string;Value *string};if err:=json.Unmarshal([]byte(input),&rows);err!=nil {t.Fatal(err)}
 for row,input:=range rows {
  v,err:=lib.NewURL("/swiftgo-query");if err!=nil {t.Fatal(err)}
  var items []*URLQueryItem;if input!=nil {items=make([]*URLQueryItem,len(input))};for i,x:=range input {value:=OptionalString{};if x.Value!=nil {value=OptionalString{Value:*x.Value,Some:true}};items[i],err=lib.NewURLQueryItem(x.Name,value);if err!=nil {t.Fatal(err)}}
  result,err:=v.APPENDING(items);if err!=nil {t.Fatal(err)}
  observe:=func(v *URL,index int) {text,err:=v.AbsoluteString();if err!=nil {t.Fatal(err)};if text!=want[row*4+index] {t.Errorf("semantic mismatch: row%d state%d got%q want%q",row,index,text,want[row*4+index])}}
  observe(result,0);observe(v,1)
  if err:=v.APPEND(items);err!=nil {t.Fatal(err)};observe(v,2)
  if err:=v.APPEND(items);err!=nil {t.Fatal(err)};observe(v,3)
  for _,item:=range items {if err:=item.SetName("changed source");err!=nil {t.Fatal(err)};if err:=item.Close();err!=nil {t.Fatal(err)}}
  observe(v,3);if err:=v.Close();err!=nil {t.Fatal(err)};observe(result,0);if err:=result.Close();err!=nil {t.Fatal(err)}
 }
 v,err:=lib.NewURL("/swiftgo-query");if err!=nil {t.Fatal(err)};defer v.Close()
 good,err:=lib.NewURLQueryItem("good",OptionalString{});if err!=nil {t.Fatal(err)};defer good.Close()
 h,err:=Open(libraryPath);if err!=nil {t.Fatal(err)};defer h.Close();foreign,err:=h.NewURLQueryItem("foreign",OptionalString{});if err!=nil {t.Fatal(err)};defer foreign.Close()
 dead,err:=lib.NewURLQueryItem("dead",OptionalString{});if err!=nil {t.Fatal(err)};if err:=dead.Close();err!=nil {t.Fatal(err)}
 for _,bad:=range []struct{item *URLQueryItem;want error}{{nil,swiftcall.ErrClosed},{dead,swiftcall.ErrClosed},{foreign,swiftcall.ErrForeignHandle}} {
  items:=[]*URLQueryItem{good,bad.item}
  if result,err:=v.APPENDING(items);result!=nil || !errors.Is(err,bad.want) {t.Errorf("appending guard result=%v err=%v",result,err)}
  if err:=v.APPEND(items);!errors.Is(err,bad.want) {t.Errorf("append guard err=%v",err)}
  text,err:=v.AbsoluteString();if err!=nil || text!="file:///swiftgo-query" {t.Errorf("guard state=%q err=%v",text,err)}
 }
 if err:=v.Close();err!=nil {t.Fatal(err)}
 if result,err:=v.APPENDING(nil);result!=nil || !errors.Is(err,swiftcall.ErrClosed) {t.Errorf("closed appending result=%v err=%v",result,err)}
 if err:=v.APPEND(nil);!errors.Is(err,swiftcall.ErrClosed) {t.Errorf("closed append err=%v",err)}
 t.Log("query methods rows=7 complete")
}
`

const urlQueryMethodsBalanceGate = `package foundation
import (
 "os"
 "runtime"
 "strings"
 "testing"
 "github.com/ebitengine/purego"
 "github.com/tmc/swiftgo/swiftarray"
)
func absInt(v int) int {if v<0{return -v};return v}
func TestURLQueryMethodsOwnership(t *testing.T) {
 requireImage(t)
 h,err:=purego.Dlopen("/usr/lib/libSystem.B.dylib",purego.RTLD_NOW|purego.RTLD_GLOBAL);if err!=nil {t.Fatal(err)};defer purego.Dlclose(h)
 type statistics struct {blocks uint32;padding uint32;size,max,allocated uint64}
 var stats func(uintptr,*statistics);purego.RegisterLibFunc(&stats,h,"malloc_zone_statistics")
 live:=func() int {runtime.GC();var s statistics;stats(0,&s);return int(s.blocks)}
 item,err:=lib.NewURLQueryItem(strings.Repeat("heap name世界",15),OptionalString{Value:strings.Repeat("heap value世界",15),Some:true});if err!=nil {t.Fatal(err)};defer item.Close()
 const n=3000
 cycle:=func() {for i:=0;i<n;i++ {
  v,err:=lib.NewURL("/swiftgo-query");if err!=nil {t.Fatal(err)}
  result,err:=v.APPENDING([]*URLQueryItem{item});if err!=nil {t.Fatal(err)};if err:=result.Close();err!=nil {t.Fatal(err)}
  if err:=v.APPEND([]*URLQueryItem{item});err!=nil {t.Fatal(err)};if err:=v.Close();err!=nil {t.Fatal(err)}
 }}
 // Warm the allocator before taking a baseline. Compare successive deltas:
 // a retained result adds storage on every cycle, while arena growth decays.
 const warmLimit=8; const warmTolerance=8
 cycle();prev:=live();baseline:=prev;settled:=false
 for i:=0;i<warmLimit;i++ {cycle();last:=live();if absInt(last-prev)<=warmTolerance {baseline=last;settled=true;break};prev=last}
 if !settled {t.Fatalf("allocator did not settle")}
 retained:=make([]*URL,0,2*n)
 measure:=func(){for i:=0;i<n;i++ {v,err:=lib.NewURL("/swiftgo-query");if err!=nil {t.Fatal(err)};result,err:=v.APPENDING([]*URLQueryItem{item});if err!=nil {t.Fatal(err)};if err:=v.Close();err!=nil {t.Fatal(err)};if os.Getenv("SWIFTGO_QUERY_METHODS_RETAIN_RESULT")=="1" {retained=append(retained,result)} else if err:=result.Close();err!=nil {t.Fatal(err)}}}
 if os.Getenv("SWIFTGO_QUERY_METHODS_RETAIN_RESULT")=="1" {measure()} else {cycle()};first:=live()-baseline
 if os.Getenv("SWIFTGO_QUERY_METHODS_RETAIN_RESULT")=="1" {measure()} else {cycle()};second:=live()-baseline-first
 for _,result:=range retained {_=result.Close()}
 v,err:=lib.NewURL("/swiftgo-query");if err!=nil {t.Fatal(err)};defer v.Close()
 appending,appendTarget:=lib.symURLAPPENDING,lib.symURLAPPEND;lib.symURLAPPENDING=0;lib.symURLAPPEND=0
 before:=live();for i:=0;i<n;i++ {if result,err:=v.APPENDING([]*URLQueryItem{item});result!=nil || err==nil {t.Fatal("nil appending target accepted")};if err:=v.APPEND([]*URLQueryItem{item});err==nil {t.Fatal("nil append target accepted")}};rejected:=live()-before
 lib.symURLAPPENDING,lib.symURLAPPEND=appending,appendTarget
 leakBefore:=live();leaks:=make([]swiftarray.Value,n);for i:=range leaks {leaks[i],err=lib.makeQueryItems([]*URLQueryItem{item});if err!=nil {t.Fatal(err)}};leakPeak:=live();leaked:=leakPeak-leakBefore
 for _,array:=range leaks {if err:=array.Release();err!=nil {t.Fatal(err)}}
 recovered:=live()-leakBefore
 if leaked<n/2 {t.Fatalf("invisible leak control:%d",leaked)}
 if recovered>n/10 {t.Fatalf("leak control did not recover: peak=%d recovered=%d",leaked,recovered)}
 if second>=first && second>0 {t.Errorf("semantic mismatch: retained derivative=%d,%d rejected=%d leaked=%d",first,second,rejected,leaked)}
 if rejected>n/10 {t.Errorf("semantic mismatch: rejected=%d leaked=%d",rejected,leaked)}
 t.Logf("query methods ownership cycles=%d settle_deltas=%d,%d rejected=%d leaked=%d recovered=%d",n,first,second,rejected,leaked,recovered)
 t.Log("query methods ownership complete")
}
`

// TestFoundationURLQueryMethodsDerivativeMutation is a retained-result tooth.
func TestFoundationURLQueryMethodsDerivativeMutation(t *testing.T) {
	if os.Getenv("SWIFTGO_MUTATION") != "1" {
		t.Skip("set SWIFTGO_MUTATION=1 to run")
	}
	t.Setenv("SWIFTGO_QUERY_METHODS_RETAIN_RESULT", "1")
	TestFoundationURLQueryMethods(t)
}

func TestFoundationURLQueryMethodsConventions(t *testing.T) {
	source := `import Foundation
@inline(never) public func appended(_ v:URL,_ x:[URLQueryItem])->URL {v.appending(queryItems:x)}
@inline(never) public func append(_ v:inout URL,_ x:[URLQueryItem]) {v.append(queryItems:x)}
`
	path := filepath.Join(t.TempDir(), "query.swift")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("swiftc", "-O", "-emit-sil", path).CombinedOutput()
	if err != nil {
		t.Fatalf("SIL %v\n%s", err, out)
	}
	for _, want := range []string{
		"$@convention(method) (@guaranteed Array<URLQueryItem>, @in_guaranteed URL) -> @out URL",
		"$@convention(method) (@guaranteed Array<URLQueryItem>, @inout URL) -> ()",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing convention %s", want)
		}
	}
}
func TestFoundationURLQueryMethodsAdmission(t *testing.T) {
	g := urlQueryMethodsGenerator(t)
	if _, err := g.Generate(); err != nil {
		t.Fatal(err)
	}
	var base swiftinterface.Decl
	for _, d := range g.Decls {
		if d.Name == "appending" && len(d.Params) == 1 && d.Params[0].Label == "queryItems" {
			base = d
		}
	}
	if !g.urlQueryMethod(&base) {
		t.Fatalf("control refused %+v", base)
	}
	for _, tt := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"foreign nominal", func(d *swiftinterface.Decl) { d.ExtensionNominal = "Other" }},
		{"foreign mangling module", func(d *swiftinterface.Decl) { d.ExtensionManglingModule = "Other" }},
		{"foreign module", func(d *swiftinterface.Decl) { d.ExtensionModule = "Other" }},
		{"unresolved extension", func(d *swiftinterface.Decl) { d.ExtensionResolved = false }},
		{"class", func(d *swiftinterface.Decl) { d.ExtensionNominalKind = swiftinterface.KindClass }},
		{"extension conformance", func(d *swiftinterface.Decl) { d.ExtensionConformance = true }},
		{"extension where", func(d *swiftinterface.Decl) { d.ExtensionWhere = true }},
		{"extension generic", func(d *swiftinterface.Decl) { d.ExtensionGeneric = true }},
		{"extension nested", func(d *swiftinterface.Decl) { d.ExtensionNested = true }},
		{"type scope", func(d *swiftinterface.Decl) { d.Scope = swiftinterface.ScopeType }},
		{"other method", func(d *swiftinterface.Decl) { d.Name = "other" }},
		{"wrong result", func(d *swiftinterface.Decl) { d.Results = []string{"Foundation.URL?"} }},
		{"mutation and result", func(d *swiftinterface.Decl) { d.IsMutating = true }},
		{"throwing", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"frozen", func(d *swiftinterface.Decl) { d.ParentFrozen = true }},
		{"generic", func(d *swiftinterface.Decl) { d.ParentGeneric = true }},
		{"unsupported verdict", func(d *swiftinterface.Decl) { d.Verdict = swiftinterface.VerdictUnsupportedShape }},
		{"optional array", func(d *swiftinterface.Decl) { d.Params[0].Type = "[Foundation.URLQueryItem]?" }},
		{"wrong element", func(d *swiftinterface.Decl) { d.Params[0].Type = "[Foundation.URL]" }},
		{"owned", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "__owned" }},
		{"explicit shared", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "__shared" }},
		{"inout", func(d *swiftinterface.Decl) { d.Params[0].InOut = true }},
		{"escaping", func(d *swiftinterface.Decl) { d.Params[0].Escaping = true }},
		{"wrong label", func(d *swiftinterface.Decl) { d.Params[0].Label = "other" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := base
			d.Params = append([]swiftinterface.Param(nil), base.Params...)
			tt.change(&d)
			if g.urlQueryMethod(&d) {
				t.Fatal("negative admitted")
			}
		})
	}
	for _, ownership := range []string{"__owned", "__shared", "consuming", "unknown"} {
		p := base.Params[0]
		p.Ownership = ownership
		if receiverParamsMatch([]swiftinterface.Param{p}, []string{"[]*URLQueryItem"}, []string{"queryItems"}, "", "Foundation") {
			t.Fatalf("ownership sibling %q credited", ownership)
		}
	}
	g.Selection = &Selection{}
	if g.urlQueryMethod(&base) {
		t.Fatal("selected recipe admitted")
	}
	g.Selection = nil
	g.Probe = func(string) error { return os.ErrNotExist }
	if g.urlQueryMethod(&base) {
		t.Fatal("unprobeable prerequisite admitted")
	}
}
