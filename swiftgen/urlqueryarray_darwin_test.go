//go:build darwin && arm64

package swiftgen

import (
	"github.com/tmc/swiftgo/swiftinterface"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func urlQueryArrayGenerator(t *testing.T) Generator {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URLQueryItem" || d.Name == "URLComponents") || strings.TrimPrefix(d.ParentType, "Foundation.") == "URLQueryItem" || d.ParentType == "URLComponents" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 0 || d.Kind == swiftinterface.KindVar && (d.Name == "queryItems" || d.Name == "percentEncodedQueryItems" || d.Name == "query")) {
			decls = append(decls, d)
		}
	}
	return Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll}
}

func generateURLQueryArray(t *testing.T) map[string][]byte {
	t.Helper()
	g := urlQueryArrayGenerator(t)
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range res.Receivers {
		if r.TypeName == "URLComponents" {
			for _, p := range r.Properties {
				if p.Name == "queryItems" && p.HasSetter && p.queryItems {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatalf("missing queryItems binding; refusals %+v", res.Refused)
	}
	res.Files["zz_queryarray_test.go"] = []byte(strings.ReplaceAll(urlQueryArrayGate, "QUERY_JSON", strconv.Quote(queryArrayJSON)))
	res.Files["zz_queryarray_balance_test.go"] = []byte(urlQueryArrayBalanceGate)
	encoded := strings.ReplaceAll(urlQueryArrayGate, "QUERY_JSON", strconv.Quote(encodedQueryArrayJSON))
	encoded = strings.ReplaceAll(encoded, "TestURLQueryArray", "TestURLQueryArrayEncoded")
	encoded = strings.ReplaceAll(encoded, "QueryItems", "PercentEncodedQueryItems")
	encoded = strings.ReplaceAll(encoded, "queryItems", "percentEncodedQueryItems")
	encoded = strings.ReplaceAll(encoded, "const queryJSON=", "const encodedQueryJSON=")
	encoded = strings.ReplaceAll(encoded, "queryJSON", "encodedQueryJSON")
	res.Files["zz_queryarray_encoded_test.go"] = []byte(encoded)
	balance := strings.ReplaceAll(urlQueryArrayBalanceGate, "TestURLQueryArrayOwnership", "TestURLQueryArrayEncodedOwnership")
	balance = strings.ReplaceAll(balance, "QueryItems", "PercentEncodedQueryItems")
	balance = strings.ReplaceAll(balance, "makePercentEncodedQueryItems", "makeQueryItems")
	balance = strings.ReplaceAll(balance, "heap-name-世界", "heap-name-percent-encoded")
	balance = strings.ReplaceAll(balance, "heap-value-世界", "heap-value-percent-encoded")
	res.Files["zz_queryarray_encoded_balance_test.go"] = []byte(balance)
	return res.Files
}

func TestFoundationURLQueryArray(t *testing.T) {
	dir := writeTempPackage(t, generateURLQueryArray(t))
	cmd := exec.Command("go", "test", "-timeout=900s", "-v", "-count=1", "-run", "^(TestURLQueryArray.*|TestDifferential)$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "query array rows=7 independent results=7 guards=6") {
		t.Fatalf("query array: %v\n%s", err, out)
	}
}

const queryArrayJSON = `[null,[],[{"name":"dup","value":null},{"name":"dup","value":""}],[{"name":"世界","value":"héllø"},{"name":"a\u0000b","value":"v\u0000x"}],[{"name":"heap backed query item name longer than inline storage","value":"heap backed query item value longer than inline storage"}],[],null]`

const urlQueryArrayGate = `package foundation
import (
 "encoding/base64"
 "encoding/json"
 "errors"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "strings"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
)
const queryJSON=QUERY_JSON
func TestURLQueryArray(t *testing.T) {
 requireImage(t)
 source:=` + "`" + `import Foundation
struct Input: Decodable {let name:String;let value:String?}
func encode(_ v:String?) -> String {guard let v else {return "nil"};return "some:"+Data(v.utf8).base64EncodedString()}
func describe(_ items:[URLQueryItem]?) -> String {guard let items else {return "nil"};return String(items.count)+":"+items.map{encode($0.name)+"/"+encode($0.value)}.joined(separator:"|")}
let rows=try! JSONDecoder().decode([[Input]?].self,from:Data(` + "`" + `+strconv.Quote(queryJSON)+` + "`" + `.utf8))
var out:[String]=[]
for row in rows {var v=URLComponents();v.queryItems=row?.map{URLQueryItem(name:$0.name,value:$0.value)};out.append(describe(v.queryItems));out.append(encode(v.query))}
print(String(data:try! JSONSerialization.data(withJSONObject:out),encoding:.utf8)!)
` + "`" + `
 dir:=t.TempDir();path:=filepath.Join(dir,"main.swift");binary:=filepath.Join(dir,"oracle")
 if err:=os.WriteFile(path,[]byte(source),0600);err!=nil {t.Fatal(err)}
 if out,err:=exec.Command("swiftc",path,"-o",binary).CombinedOutput();err!=nil {t.Fatalf("swiftc: %v\n%s",err,out)}
 out,err:=exec.Command(binary).CombinedOutput();if err!=nil {t.Fatalf("oracle: %v\n%s",err,out)}
 var want []string;if err:=json.Unmarshal(out,&want);err!=nil {t.Fatal(err)}
 var rows [][]struct{Name string;Value *string};if err:=json.Unmarshal([]byte(queryJSON),&rows);err!=nil {t.Fatal(err)}
 encode:=func(v OptionalString) string {if !v.Some {return "nil"};return "some:"+base64.StdEncoding.EncodeToString([]byte(v.Value))}
 describe:=func(items []*URLQueryItem) string {if items==nil {return "nil"};var parts []string;for _,item:=range items {name,err:=item.Name();if err!=nil {t.Fatal(err)};value,err:=item.Value();if err!=nil {t.Fatal(err)};parts=append(parts,encode(OptionalString{Value:name,Some:true})+"/"+encode(value))};return strconv.Itoa(len(items))+":"+strings.Join(parts,"|")}
 for row,input:=range rows {
  v,err:=lib.NewURLComponents();if err!=nil {t.Fatal(err)}
  var items []*URLQueryItem;if input!=nil {items=make([]*URLQueryItem,len(input))}
  for i,x:=range input {value:=OptionalString{};if x.Value!=nil {value=OptionalString{Value:*x.Value,Some:true}};items[i],err=lib.NewURLQueryItem(x.Name,value);if err!=nil {t.Fatal(err)}}
  if err:=v.SetQueryItems(items);err!=nil {t.Fatal(err)}
  for _,item:=range items {if err:=item.SetName("source changed");err!=nil {t.Fatal(err)};if err:=item.Close();err!=nil {t.Fatal(err)}}
  got,err:=v.QueryItems();if err!=nil {t.Fatal(err)}
  if text:=describe(got);text!=want[row*2] {t.Errorf("semantic mismatch: array row %d got %q want %q",row,text,want[row*2])}
  query,err:=v.Query();if err!=nil {t.Fatal(err)};if encode(query)!=want[row*2+1] {t.Errorf("semantic mismatch: query row %d got %q want %q",row,encode(query),want[row*2+1])}
  if err:=v.SetQueryItems(nil);err!=nil {t.Fatal(err)};cleared,err:=v.QueryItems();if err!=nil {t.Fatal(err)};if cleared!=nil {t.Errorf("semantic mismatch: nil setter retained query");for _,item:=range cleared {item.Close()}};if err:=v.Close();err!=nil {t.Fatal(err)}
  if text:=describe(got);text!=want[row*2] {t.Errorf("semantic mismatch: result lifetime row %d got %q want %q",row,text,want[row*2])}
  for _,item:=range got {if err:=item.Close();err!=nil {t.Fatal(err)}}
 }
 v,err:=lib.NewURLComponents();if err!=nil {t.Fatal(err)};defer v.Close()
 good,err:=lib.NewURLQueryItem("original",OptionalString{});if err!=nil {t.Fatal(err)};defer good.Close()
 if err:=v.SetQueryItems([]*URLQueryItem{good});err!=nil {t.Fatal(err)}
 h,err:=Open(libraryPath);if err!=nil {t.Fatal(err)};defer h.Close()
 foreign,err:=h.NewURLQueryItem("foreign",OptionalString{});if err!=nil {t.Fatal(err)};defer foreign.Close()
 dead,err:=lib.NewURLQueryItem("dead",OptionalString{});if err!=nil {t.Fatal(err)};if err:=dead.Close();err!=nil {t.Fatal(err)}
 for _,bad:=range []struct{item *URLQueryItem;want error}{{nil,swiftcall.ErrClosed},{dead,swiftcall.ErrClosed},{foreign,swiftcall.ErrForeignHandle}} {
  if err:=v.SetQueryItems([]*URLQueryItem{good,bad.item});!errors.Is(err,bad.want) {t.Errorf("element guard got %v want %v",err,bad.want)}
  got,err:=v.QueryItems();if err!=nil {t.Fatal(err)};if len(got)!=1 {t.Fatal("invalid input changed receiver")};name,err:=got[0].Name();if err!=nil || name!="original" {t.Fatalf("guard state name=%q err=%v",name,err)};if err:=got[0].Close();err!=nil {t.Fatal(err)}
 }
 if err:=v.Close();err!=nil {t.Fatal(err)}
 if _,err:=v.QueryItems();!errors.Is(err,swiftcall.ErrClosed) {t.Errorf("closed getter: %v",err)}
 if err:=v.SetQueryItems(nil);!errors.Is(err,swiftcall.ErrClosed) {t.Errorf("closed nil setter: %v",err)}
 var nilReceiver *URLComponents;if err:=nilReceiver.SetQueryItems(nil);!errors.Is(err,swiftcall.ErrClosed) {t.Errorf("nil receiver setter: %v",err)}
 t.Log("query array rows=7 independent results=7 guards=6")
}
`

const urlQueryArrayBalanceGate = `package foundation
import (
 "runtime"
 "strings"
 "testing"
 "github.com/ebitengine/purego"
 "github.com/tmc/swiftgo/swiftarray"
 "github.com/tmc/swiftgo/swiftgen"
)
func TestURLQueryArrayOwnership(t *testing.T) {
 requireImage(t)
 h,err:=purego.Dlopen("/usr/lib/libSystem.B.dylib",purego.RTLD_NOW|purego.RTLD_GLOBAL);if err!=nil {t.Fatal(err)};defer purego.Dlclose(h)
 type statistics struct {blocks uint32; padding uint32;size,max,allocated uint64}
 var stats func(uintptr,*statistics);purego.RegisterLibFunc(&stats,h,"malloc_zone_statistics")
 live:=func() int {runtime.GC();var s statistics;stats(0,&s);return int(s.blocks)}
 v,err:=lib.NewURLComponents();if err!=nil {t.Fatal(err)};defer v.Close()
 name:=strings.Repeat("heap-name-世界",20);value:=strings.Repeat("heap-value-世界",20)
 item,err:=lib.NewURLQueryItem(name,OptionalString{Value:value,Some:true});if err!=nil {t.Fatal(err)};defer item.Close()
 const n=3000
 cycle:=func(cycles int) {for i:=0;i<cycles;i++ {
  if err:=v.SetQueryItems([]*URLQueryItem{item});err!=nil {t.Fatal(err)}
  got,err:=v.QueryItems();if err!=nil {t.Fatal(err)};if len(got)!=1 {t.Fatal("missing item")}
  text,err:=got[0].Name();if err!=nil || text!=name {t.Fatalf("name=%q err=%v",text,err)}
  if err:=got[0].Close();err!=nil {t.Fatal(err)};if err:=v.SetQueryItems(nil);err!=nil {t.Fatal(err)}
 }}
 // Ambient allocator growth arrives in chunks of 512 or 1536 blocks at
 // offsets that move from run to run, and a chunk has been measured larger
 // than the n/10 this gate used to allow. swiftgen.Footprint judges the
 // floor over eight windows instead: a leak is paid for by the cycles and
 // so cannot miss a window, while a chunk misses most of them.
 // Footprint reports a floor in its own words; the mutation arms score a
 // kill by the semantic-mismatch marker, so a new floor failure carries one.
 footprintFailed:=t.Failed()
 balancedFloor,balancedWindows:=swiftgen.Footprint(t,n,cycle)
 target:=lib.symURLComponentsQueryItemsSetter;lib.symURLComponentsQueryItemsSetter=0
 // The rejected path is measured the same way and for the same reason: a
 // single window against a fixed bound cannot tell a cleanup failure from
 // an allocator chunk.
 reject:=func(cycles int) {for i:=0;i<cycles;i++ {if err:=v.SetQueryItems([]*URLQueryItem{item});err==nil {t.Fatal("nil target accepted")}}}
 rejectedFloor,rejectedWindows:=swiftgen.Footprint(t,n,reject)
 lib.symURLComponentsQueryItemsSetter=target
 leaks:=make([]swiftarray.Value,n);before:=live();for i:=range leaks {leaks[i],err=lib.makeQueryItems([]*URLQueryItem{item});if err!=nil {t.Fatal(err)}};leaked:=live()-before
 for _,array:=range leaks {if err:=array.Release();err!=nil {t.Fatal(err)}}
 if leaked<n/2 {t.Fatalf("invisible array leak control: %d",leaked)}
 if !footprintFailed&&t.Failed() {t.Errorf("semantic mismatch: query array ownership floor balanced=%d windows=%v rejected=%d windows=%v",balancedFloor,balancedWindows,rejectedFloor,rejectedWindows)}
 t.Logf("query array ownership cycles=%d balanced_floor=%d balanced_windows=%v rejected_floor=%d rejected_windows=%v leaked=%d",n,balancedFloor,balancedWindows,rejectedFloor,rejectedWindows,leaked)
 t.Log("query array ownership complete")
}
`

func TestFoundationURLQueryArrayAdmission(t *testing.T) {
	base := urlQueryArrayGenerator(t)
	var property swiftinterface.Decl
	for _, d := range base.Decls {
		if d.ParentType == "URLComponents" && d.Name == "queryItems" {
			property = d
		}
	}
	if _, ok := base.queryItemsProperty(&property); !ok {
		t.Fatal("control refused")
	}
	for _, tt := range []struct {
		name   string
		change func(*Generator, *swiftinterface.Decl)
	}{
		{"unsupported verdict", func(g *Generator, d *swiftinterface.Decl) { d.Verdict = swiftinterface.VerdictUnsupportedShape }},
		{"getter only", func(g *Generator, d *swiftinterface.Decl) { d.Accessors = []string{"get"} }},
		{"coroutine", func(g *Generator, d *swiftinterface.Decl) { d.Accessors = []string{"_read", "set"} }},
		{"foreign module", func(g *Generator, d *swiftinterface.Decl) { g.Module = "Other" }},
		{"foreign mangling", func(g *Generator, d *swiftinterface.Decl) { d.ManglingModule = "Other" }},
		{"other property", func(g *Generator, d *swiftinterface.Decl) { d.Name = "otherItems" }},
		{"other element", func(g *Generator, d *swiftinterface.Decl) { d.Results = []string{"[Other.Value]?"} }},
		{"nonoptional", func(g *Generator, d *swiftinterface.Decl) { d.Results = []string{"[Foundation.URLQueryItem]"} }},
		{"nested optional", func(g *Generator, d *swiftinterface.Decl) { d.Results = []string{"[Foundation.URLQueryItem]??"} }},
		{"frozen", func(g *Generator, d *swiftinterface.Decl) { d.ParentFrozen = true }},
		{"generic", func(g *Generator, d *swiftinterface.Decl) { d.ParentGeneric = true }},
		{"static", func(g *Generator, d *swiftinterface.Decl) { d.IsStatic = true }},
		{"throwing", func(g *Generator, d *swiftinterface.Decl) { d.IsThrows = true }},
		{"async", func(g *Generator, d *swiftinterface.Decl) { d.IsAsync = true }},
		{"selection", func(g *Generator, d *swiftinterface.Decl) { g.Selection = &Selection{} }},
		{"different components constructor", func(g *Generator, d *swiftinterface.Decl) {
			g.ReceiverInitializers = map[string][]string{"URLComponents": {"string"}}
		}},
		{"different item constructor", func(g *Generator, d *swiftinterface.Decl) {
			g.ReceiverInitializers = map[string][]string{"URLQueryItem": {"other"}}
		}},
		{"missing item metadata", func(g *Generator, d *swiftinterface.Decl) {
			g.Probe = func(s string) error {
				if strings.Contains(s, "URLQueryItemVMa") {
					return os.ErrNotExist
				}
				return nil
			}
		}},
		{"missing item getter", func(g *Generator, d *swiftinterface.Decl) {
			g.Probe = func(s string) error {
				if strings.Contains(s, "URLQueryItemV5value") {
					return os.ErrNotExist
				}
				return nil
			}
		}},
		{"missing array setter", func(g *Generator, d *swiftinterface.Decl) {
			g.Probe = func(s string) error {
				if strings.Contains(s, "queryItems") && strings.HasSuffix(s, "vs") {
					return os.ErrNotExist
				}
				return nil
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := base
			d := property
			tt.change(&g, &d)
			if _, ok := g.queryItemsProperty(&d); ok {
				t.Fatal("negative admitted")
			}
		})
	}
	for _, name := range []string{"name", "value", "item constructor", "components constructor", "nominal"} {
		t.Run("missing "+name, func(t *testing.T) {
			g := base
			g.Decls = nil
			for _, d := range base.Decls {
				remove := d.ParentType == "URLQueryItem" && d.Kind == swiftinterface.KindVar && d.Name == name || name == "item constructor" && d.ParentType == "URLQueryItem" && d.Kind == swiftinterface.KindInit || name == "components constructor" && d.ParentType == "URLComponents" && d.Kind == swiftinterface.KindInit || name == "nominal" && d.Kind == swiftinterface.KindStruct && d.Name == "URLQueryItem"
				if !remove {
					g.Decls = append(g.Decls, d)
				}
			}
			if _, ok := g.queryItemsProperty(&property); ok {
				t.Fatal("missing prerequisite admitted")
			}
		})
	}
}

const encodedQueryArrayJSON = `[null,[],[{"name":"dup","value":null},{"name":"dup","value":""}],[{"name":"%E4%B8%96%E7%95%8C","value":"h%C3%A9ll%C3%B8"},{"name":"a%00b","value":"v%00x"}],[{"name":"heap%20backed%20query%20item%20name%20longer%20than%20inline%20storage","value":"heap%20backed%20query%20item%20value%20longer%20than%20inline%20storage"}],[],null]`

func TestFoundationURLQueryArrayConventions(t *testing.T) {
	source := `import Foundation
@inline(never) public func read(_ v:URLComponents) -> [URLQueryItem]? {v.queryItems}
@inline(never) public func write(_ v:inout URLComponents,_ x:[URLQueryItem]?) {v.queryItems=x}
@inline(never) public func encodedRead(_ v:URLComponents) -> [URLQueryItem]? {v.percentEncodedQueryItems}
@inline(never) public func encodedWrite(_ v:inout URLComponents,_ x:[URLQueryItem]?) {v.percentEncodedQueryItems=x}
`
	path := filepath.Join(t.TempDir(), "query.swift")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("swiftc", "-O", "-emit-sil", path).CombinedOutput()
	if err != nil {
		t.Fatalf("SIL: %v\n%s", err, out)
	}
	for _, name := range []string{"10queryItems", "24percentEncodedQueryItems"} {
		for _, suffix := range []string{"vg", "vs"} {
			symbol := "$s10Foundation13URLComponentsV" + name + "SayAA12URLQueryItemVGSg" + suffix
			convention := "$@convention(method) (@in_guaranteed URLComponents) -> @owned Optional<Array<URLQueryItem>>"
			if suffix == "vs" {
				convention = "$@convention(method) (@owned Optional<Array<URLQueryItem>>, @inout URLComponents) -> ()"
			}
			found := false
			for _, line := range strings.Split(string(out), "\n") {
				if strings.Contains(line, symbol) && strings.Contains(line, convention) {
					found = true
				}
			}
			if !found {
				t.Errorf("missing convention %s %s", symbol, convention)
			}
		}
	}
}
