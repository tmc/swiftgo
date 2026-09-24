//go:build darwin && arm64

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func generateURLQueryItem(t *testing.T) map[string][]byte {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && d.Name == "URLQueryItem" || strings.TrimPrefix(d.ParentType, "Foundation.") == "URLQueryItem" {
			decls = append(decls, d)
		}
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Receivers) != 1 || res.Receivers[0].TypeName != "URLQueryItem" || len(res.Receivers[0].Initializers) != 1 {
		t.Fatalf("missing query item: receivers %+v; refused %+v", res.Receivers, res.Refused)
	}
	r := res.Receivers[0]
	var equality Binding
	for _, b := range res.Bound {
		if b.SwiftName == "==" {
			equality = b
		}
	}
	if equality.Symbol != "$s10Foundation12URLQueryItemV2eeoiySbAC_ACtFZ" || equality.GoName != "URLQueryItemEquals" {
		t.Fatalf("missing URLQueryItem equality: %+v; refused %+v", equality, res.Refused)
	}
	if got := r.Initializers[0].Params; len(got) != 2 || got[0] != "string" || got[1] != "OptionalString" {
		t.Fatalf("params=%v", got)
	}
	for i, p := range r.Initializers[0].Plan.Args {
		if p.Count != 2 || p.Reg != 2*i {
			t.Fatalf("argument %d plan %+v", i, p)
		}
	}
	for _, name := range []string{"name", "value"} {
		found := false
		for _, p := range r.Properties {
			if p.Name == name && p.HasSetter {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing %s setter", name)
		}
	}
	res.Files["zz_queryitem_test.go"] = []byte(urlQueryItemGate)
	res.Files["zz_queryitem_equality_test.go"] = []byte(urlQueryItemEqualityGate)
	res.Files["zz_queryitem_array_test.go"] = []byte(urlQueryItemArrayGate)
	return res.Files
}

func TestFoundationURLQueryItem(t *testing.T) {
	files := generateURLQueryItem(t)
	dir := writeTempPackage(t, files)
	cmd := exec.Command("go", "test", "-timeout=900s", "-v", "-count=1", "-run", "^(TestURLQueryItem.*|TestDifferential)$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "query item rows=7 setters=14 closed guards=3") {
		t.Fatalf("query-item consumer: %v\n%s", err, out)
	}
}

func TestFoundationURLQueryItemParameterType(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && d.Name == "URLQueryItem" || d.ParentType == "URLQueryItem" && (d.Kind == swiftinterface.KindInit || d.Kind == swiftinterface.KindVar && d.Name == "name") {
			decls = append(decls, d)
		}
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Receivers) != 1 || len(res.Receivers[0].Properties) != 1 || res.Receivers[0].Properties[0].Type != "string" {
		t.Fatalf("parameter-only OptionalString receivers=%+v", res.Receivers)
	}
	// Keep only the nonoptional name getter so the normal receiver gate has
	// an observable value, but no OptionalString property can declare the
	// constructor's parameter type for it.
	if !strings.Contains(string(res.Files["foundation.gen.go"]), "type OptionalString struct") {
		t.Fatal("missing optional parameter declaration")
	}
	res.Files["zz_constructor_test.go"] = []byte(`package foundation
import ("errors";"testing";"github.com/tmc/swiftgo/swiftcall")
func TestConstructorOnly(t *testing.T) {
 lib,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil {t.Fatal(err)};defer lib.Close()
 for _,x:=range []OptionalString{{},{Some:true},{Some:true,Value:"value 世界"}} {v,err:=lib.NewURLQueryItem("name",x);if err!=nil {t.Fatal(err)};if err:=v.Close();err!=nil {t.Fatal(err)}}
 h,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil {t.Fatal(err)}
 if err:=h.Close();err!=nil {t.Fatal(err)}
 if v,err:=h.NewURLQueryItem("closed",OptionalString{});v!=nil || !errors.Is(err,swiftcall.ErrClosed) {t.Fatalf("closed constructor value=%v error=%v",v,err)}
 t.Log("optional parameter cases=3 closed nil guard=1")
}
`)
	dir := writeTempPackage(t, res.Files)
	cmd := exec.Command("go", "test", "-timeout=900s", "-v", "-count=1", "-run", "^TestConstructorOnly$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "optional parameter cases=3 closed nil guard=1") {
		t.Fatalf("optional parameter declaration: %v\n%s", err, out)
	}
}

func TestFoundationURLQueryItemHashes(t *testing.T) {
	files := generateURLQueryItem(t)
	if !strings.Contains(string(files["foundation.gen.go"]), "func (v *URLQueryItem) Hash()") {
		t.Fatal("missing hash(into:) binding")
	}
	dir := writeTempPackage(t, files)
	var base []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "SWIFT_DETERMINISTIC_HASHING=") {
			base = append(base, v)
		}
	}
	for _, seed := range []string{"1", "0"} {
		cmd := exec.Command("go", "test", "-timeout=900s", "-v", "-count=1", "-run", "^TestHashIntoDifferential$", ".")
		cmd.Dir = dir
		cmd.Env = append(append([]string(nil), base...), "CGO_ENABLED=0", "GOWORK=off")
		if seed == "1" {
			cmd.Env = append(cmd.Env, "SWIFT_DETERMINISTIC_HASHING=1")
		}
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		if err != nil || !strings.Contains(string(out), "--- PASS: TestHashIntoDifferential") {
			t.Fatalf("hash seed %s: %v\n%s", seed, err, out)
		}
		want := "must agree"
		if seed == "0" {
			want = "must disagree on every row"
		}
		if !strings.Contains(string(out), want) {
			t.Fatalf("seed %s did not execute %q", seed, want)
		}
	}
}

func TestFoundationURLQueryItemConventions(t *testing.T) {
	source := `import Foundation
@inline(never) public func item(_ name: String,_ value: String?) -> URLQueryItem { URLQueryItem(name:name,value:value) }
@inline(never) public func name(_ v: inout URLQueryItem,_ x: String) { v.name=x }
@inline(never) public func value(_ v: inout URLQueryItem,_ x: String?) { v.value=x }
`

	path := filepath.Join(t.TempDir(), "item.swift")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("swiftc", "-O", "-emit-sil", path).CombinedOutput()
	if err != nil {
		t.Fatalf("SIL: %v\n%s", err, out)
	}
	for _, want := range []string{
		"$@convention(method) (@guaranteed String, @guaranteed Optional<String>, @thin URLQueryItem.Type) -> @out URLQueryItem",
		"$@convention(method) (@owned String, @inout URLQueryItem) -> ()",
		"$@convention(method) (@owned Optional<String>, @inout URLQueryItem) -> ()",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing convention %s", want)
		}
	}
}

const urlQueryItemEqualityGate = `package foundation

import (
 "errors"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
)

func TestURLQueryItemEquality(t *testing.T) {
 requireImage(t)
 makeItem:=func(name string, value OptionalString)*URLQueryItem {v,err:=lib.NewURLQueryItem(name,value);if err!=nil||v==nil{t.Fatalf("constructor %q: %v",name,err)};return v}
 a:=makeItem("name",OptionalString{Value:"value",Some:true});defer a.Close()
 b:=makeItem("name",OptionalString{Value:"value",Some:true});defer b.Close()
 c:=makeItem("name",OptionalString{Value:"other",Some:true});defer c.Close()
 d:=makeItem("name",OptionalString{});defer d.Close()
 for _,tc:=range []struct{name string; x,y *URLQueryItem; want bool}{{"equal",a,b,true},{"different value",a,c,false},{"nil value",a,d,false},{"same",a,a,true}} {got,err:=lib.URLQueryItemEquals(tc.x,tc.y);if err!=nil||got!=tc.want{t.Fatalf("%s: got %v,%v want %v",tc.name,got,err,tc.want)}}
 for i:=0;i<256;i++ {if got,err:=lib.URLQueryItemEquals(a,b);err!=nil||!got{t.Fatalf("repeat %d: %v %v",i,got,err)}}
 closed:=makeItem("closed",OptionalString{});closed.Close();if _,err:=lib.URLQueryItemEquals(closed,a);!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed lhs: %v",err)}
 var nilItem *URLQueryItem;if _,err:=lib.URLQueryItemEquals(nilItem,a);!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("nil lhs: %v",err)}
 h2,err:=Open(libraryPath);if err!=nil{t.Fatal(err)};h2.Close();if _,err:=h2.URLQueryItemEquals(a,b);!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed library: %v",err)}
 t.Log("query item equality complete")
}
`

const urlQueryItemGate = `package foundation
import (
 "encoding/base64"
 "encoding/json"
 "errors"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
)
func TestURLQueryItem(t *testing.T) {
 requireImage(t)
 source:=` + "`" + `import Foundation
let rows: [(String,String?)] = [("dup",nil),("dup",""),("世界","héllø"),("a\u{0}b","v\u{0}x"),("heap",String(repeating:"long-世界",count:40)),("","empty-name"),("dup",nil)]
func encode(_ s: String?) -> String { guard let s else {return "none"};return "some:"+Data(s.utf8).base64EncodedString() }
var out:[[String]]=[]
for (name,value) in rows {var v=URLQueryItem(name:name,value:value);out.append([encode(v.name),encode(v.value)]);v.name="changed:"+name;v.value=value == nil ? "was-nil" : nil;out.append([encode(v.name),encode(v.value)])}
print(String(data:try! JSONSerialization.data(withJSONObject:out),encoding:.utf8)!)
` + "`" + `
 dir:=t.TempDir();path:=filepath.Join(dir,"main.swift");binary:=filepath.Join(dir,"oracle")
 if err:=os.WriteFile(path,[]byte(source),0600);err!=nil {t.Fatal(err)}
 if out,err:=exec.Command("swiftc",path,"-o",binary).CombinedOutput();err!=nil {t.Fatalf("swiftc: %v\n%s",err,out)}
 out,err:=exec.Command(binary).CombinedOutput();if err!=nil {t.Fatalf("oracle: %v\n%s",err,out)}
 var want [][]string;if err:=json.Unmarshal(out,&want);err!=nil {t.Fatal(err)}
 rows:=[]struct{name string;value OptionalString}{{"dup",OptionalString{}},{"dup",OptionalString{Some:true}},{"世界",OptionalString{Value:"héllø",Some:true}},{"a\x00b",OptionalString{Value:"v\x00x",Some:true}},{"heap",OptionalString{Value:strings.Repeat("long-世界",40),Some:true}},{"",OptionalString{Value:"empty-name",Some:true}},{"dup",OptionalString{}}}
 encode:=func(s string) string {return "some:"+base64.StdEncoding.EncodeToString([]byte(s))}
 index:=0
 read:=func(v *URLQueryItem) {name,err:=v.Name();if err!=nil {t.Fatal(err)};value,err:=v.Value();if err!=nil {t.Fatal(err)};vs:="none";if value.Some {vs=encode(value.Value)};if index>=len(want) {t.Fatal("extra row")};if encode(name)!=want[index][0] || vs!=want[index][1] {t.Errorf("semantic mismatch: row %d got %q/%q want %v",index,encode(name),vs,want[index])};index++}
 for _,r:=range rows {
  v,err:=lib.NewURLQueryItem(r.name,r.value);if err!=nil {t.Fatal(err)};read(v)
  if err:=v.SetName("changed:"+r.name);err!=nil {t.Fatal(err)}
  next:=OptionalString{};if !r.value.Some {next=OptionalString{Value:"was-nil",Some:true}}
  if err:=v.SetValue(next);err!=nil {t.Fatal(err)};read(v);if err:=v.Close();err!=nil {t.Fatal(err)}
 }
 v,err:=lib.NewURLQueryItem("closed",OptionalString{});if err!=nil {t.Fatal(err)};if err:=v.Close();err!=nil {t.Fatal(err)}
 if _,err:=v.Name();!errors.Is(err,swiftcall.ErrClosed) {t.Errorf("closed name: %v",err)}
 if err:=v.SetName("no");!errors.Is(err,swiftcall.ErrClosed) {t.Errorf("closed name setter: %v",err)}
 if err:=v.SetValue(OptionalString{});!errors.Is(err,swiftcall.ErrClosed) {t.Errorf("closed value setter: %v",err)}
 if index!=len(want) {t.Fatalf("rows=%d want=%d",index,len(want))}
 t.Log("query item rows=7 setters=14 closed guards=3")
}
`

const urlQueryItemArrayGate = `package foundation
import (
 "runtime"
 "strings"
 "testing"
 "unsafe"
 "github.com/ebitengine/purego"
 "github.com/tmc/swiftgo/swiftarray"
 "github.com/tmc/swiftgo/swiftgen"
 "github.com/tmc/swiftgo/swiftruntime"
 "github.com/tmc/swiftgo/swiftstring"
)
func TestURLQueryItemArrayCopies(t *testing.T) {
 requireImage(t)
 builder,err:=swiftarray.NewBuilder("10Foundation12URLQueryItemV");if err!=nil {t.Fatal(err)}
 names:=[]string{"dup","dup","世界","a\x00b"}
 values:=[]OptionalString{{},{Some:true},{Value:strings.Repeat("heap-世界",30),Some:true},{Value:"v\x00x",Some:true}}
 items:=make([]*URLQueryItem,len(names))
 for i:=range items {items[i],err=lib.NewURLQueryItem(names[i],values[i]);if err!=nil {t.Fatal(err)}}
 typ:=items[0].value.Type()
 if builder.Stride()!=typ.Layout().Stride {t.Fatalf("builder stride=%d, metadata stride=%d",builder.Stride(),typ.Layout().Stride)}
 vwt,ok:=typ.VWT();if !ok || vwt.InitializeWithCopy==0 {t.Fatal("copy witness unavailable")}
 array,err:=builder.Build(len(items),func(p unsafe.Pointer) {
  for i,item:=range items {if err:=typ.Copy(swiftarray.ElementPointer(p,i,builder.Stride()),item.value.Pointer());err!=nil {t.Fatal(err)};runtime.KeepAlive(item)}
 });if err!=nil {t.Fatal(err)}
 for _,item:=range items {if err:=item.SetName("changed after array copy");err!=nil {t.Fatal(err)};if err:=item.Close();err!=nil {t.Fatal(err)}}
 copied,err:=array.Copy();if err!=nil {t.Fatal(err)};if err:=array.Release();err!=nil {t.Fatal(err)}
 count,err:=copied.Count();if err!=nil || count!=len(items) {t.Fatalf("count=%d err=%v",count,err)}
 readers:=make([]*URLQueryItem,count)
 for i:=range readers {
  p,err:=copied.Element(i);if err!=nil {t.Fatal(err)}
  value,err:=swiftruntime.NewManagedValue(typ);if err!=nil {t.Fatal(err)}
  if err:=value.InitializeCopy(p);err!=nil {t.Fatal(err)}
  readers[i]=&URLQueryItem{lib:lib,gen:lib.gen,value:value}
 }
 if err:=copied.Release();err!=nil {t.Fatal(err)}
 for i,item:=range readers {
  name,err:=item.Name();if err!=nil {t.Fatal(err)};value,err:=item.Value();if err!=nil {t.Fatal(err)}
  if name!=names[i] || value!=values[i] {t.Errorf("semantic mismatch: array row %d got %q/%v, want %q/%v",i,name,value,names[i],values[i])}
  if err:=item.Close();err!=nil {t.Fatal(err)}
 }
 empty,err:=builder.Build(0,nil);if err!=nil {t.Fatal(err)}
 count,err=empty.Count();if err!=nil || count!=0 || empty.Word()==0 {t.Errorf("empty array count=%d word=%x err=%v",count,empty.Word(),err)}
 if err:=empty.Release();err!=nil {t.Fatal(err)}
 t.Logf("query item array copies=4 metadata stride=%d",builder.Stride())
 t.Log("query item array complete")
}

func TestURLQueryItemOwnership(t *testing.T) {
 requireImage(t)
 h,err:=purego.Dlopen("/usr/lib/libSystem.B.dylib",purego.RTLD_NOW|purego.RTLD_GLOBAL);if err!=nil {t.Fatal(err)};defer purego.Dlclose(h)
 type statistics struct {blocks uint32; padding uint32;size,max,allocated uint64}
 var stats func(uintptr,*statistics);purego.RegisterLibFunc(&stats,h,"malloc_zone_statistics")
 live:=func() int {runtime.GC();var s statistics;stats(0,&s);return int(s.blocks)}
 const n=10000
 name:=strings.Repeat("name-世界",30);text:=strings.Repeat("value-世界",30)
 build:=func(cycles int) {for i:=0;i<cycles;i++ {v,err:=lib.NewURLQueryItem(name,OptionalString{Value:text,Some:true});if err!=nil {t.Fatal(err)};if err:=v.Close();err!=nil {t.Fatal(err)}}}
 // Ambient allocator growth arrives in chunks of 512 or 1536 blocks at
 // offsets that move from run to run, and a chunk has been measured larger
 // than the n/10 this gate used to allow. swiftgen.Footprint judges the
 // floor over eight windows instead: a leak is paid for by the cycles and
 // so cannot miss a window, while a chunk misses most of them.
 // Footprint reports a floor in its own words; the mutation arms score a
 // kill by the semantic-mismatch marker, so a new floor failure carries one.
 footprintFailed:=t.Failed()
 balancedFloor,balancedWindows:=swiftgen.Footprint(t,n,build)
 // The second parameter fails UTF-8 validation after the first was built.
 // The rejected path is measured the same way and for the same reason: a
 // single window against a fixed bound cannot tell a cleanup failure from
 // an allocator chunk.
 reject:=func(cycles int) {for i:=0;i<cycles;i++ {if _,err:=lib.NewURLQueryItem(name,OptionalString{Value:string([]byte{255}),Some:true});err==nil {t.Fatal("invalid UTF-8 accepted")}}}
 rejectedFloor,rejectedWindows:=swiftgen.Footprint(t,n,reject)
 leaks:=make([]swiftstring.String,n);before:=live();for i:=range leaks {leaks[i],err=swiftstring.FromUTF8(text);if err!=nil {t.Fatal(err)}};leaked:=live()-before
 for _,s:=range leaks {if err:=s.Release();err!=nil {t.Fatal(err)}}
 if leaked<n/2 {t.Fatalf("invisible leak control balanced=%d leaked=%d",balancedFloor,leaked)}
 if !footprintFailed&&t.Failed() {t.Errorf("semantic mismatch: query item ownership floor balanced=%d windows=%v rejected=%d windows=%v",balancedFloor,balancedWindows,rejectedFloor,rejectedWindows)}
 t.Logf("query item ownership cycles=%d balanced_floor=%d balanced_windows=%v rejected_floor=%d rejected_windows=%v leaked=%d",n,balancedFloor,balancedWindows,rejectedFloor,rejectedWindows,leaked)
 t.Log("query item ownership complete")
}
`
