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

func resourceDateGenerator(t *testing.T) Generator {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "Date" || d.Name == "URLResourceValues" || d.Name == "URL") || d.Name == "TimeInterval" || d.ParentType == "Date" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "timeIntervalSince1970" || d.Kind == swiftinterface.KindVar && !d.IsStatic && (d.Name == "timeIntervalSince1970" || d.Name == "timeIntervalSinceReferenceDate")) || d.ParentType == "URLResourceValues" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 0 || d.Name == "creationDate" || d.Name == "contentAccessDate" || d.Name == "contentModificationDate" || d.Name == "isHidden") || d.ParentType == "URL" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" || d.Name == "absoluteString" || d.Name == "setResourceValues") {
			decls = append(decls, d)
		}
	}
	return Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll}
}
func generateResourceDates(t *testing.T) map[string][]byte {
	t.Helper()
	g := resourceDateGenerator(t)
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, r := range res.Receivers {
		for _, p := range r.Properties {
			if p.resourceDateSetter {
				count++
			}
		}
	}
	if count != 3 {
		t.Fatalf("setters=%d refusals=%+v", count, res.Refused)
	}
	res.Files["zz_resource_dates_test.go"] = []byte(strings.ReplaceAll(resourceDateGate, "DATE_JSON", strconv.Quote(resourceDateJSON)))
	res.Files["zz_resource_dates_balance_test.go"] = []byte(resourceDateBalanceGate)
	res.Files["zz_resource_dates_file_test.go"] = []byte(resourceDateFileGate)
	return res.Files
}
func TestFoundationURLResourceDates(t *testing.T) {
	dir := writeTempPackage(t, generateResourceDates(t))
	cmd := exec.Command("go", "test", "-timeout=900s", "-v", "-count=1", "-run", "^(TestResourceDates.*|TestDifferential)$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "resource dates rows=21 complete") {
		t.Fatalf("resource dates: %v\n%s", err, out)
	}
}

const resourceDateJSON = `[null,0,-12345.125,12345.125,1700000000.125,-62135596800.5,0.0009765625]`
const resourceDateGate = `package foundation
import (
 "encoding/json"
 "errors"
 "math"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
)
func TestResourceDates(t *testing.T) {
 requireImage(t);const input=DATE_JSON
 source:=` + "`" + `import Foundation
let rows=try! JSONDecoder().decode([Double?].self,from:Data(` + "`" + `+strconv.Quote(input)+` + "`" + `.utf8))
var out:[String]=[]
for path in [\URLResourceValues.creationDate,\URLResourceValues.contentAccessDate,\URLResourceValues.contentModificationDate] {var v=URLResourceValues();for row in rows {v[keyPath:path]=row.map{Date(timeIntervalSince1970:$0)};out.append(v[keyPath:path].map{String($0.timeIntervalSince1970.bitPattern)} ?? "nil")}}
print(String(data:try! JSONSerialization.data(withJSONObject:out),encoding:.utf8)!)
` + "`" + `
 dir:=t.TempDir();path:=filepath.Join(dir,"main.swift");binary:=filepath.Join(dir,"oracle");if err:=os.WriteFile(path,[]byte(source),0600);err!=nil {t.Fatal(err)}
 if out,err:=exec.Command("swiftc",path,"-o",binary).CombinedOutput();err!=nil {t.Fatalf("swiftc %v\n%s",err,out)}
 out,err:=exec.Command(binary).CombinedOutput();if err!=nil {t.Fatalf("oracle %v\n%s",err,out)}
 var want []string;if err:=json.Unmarshal(out,&want);err!=nil {t.Fatal(err)};var rows []*float64;if err:=json.Unmarshal([]byte(input),&rows);err!=nil {t.Fatal(err)}
 for field,property:=range []struct{name string;set func(*URLResourceValues,*Date)error;get func(*URLResourceValues)(*Date,error)}{
  {"creation",(*URLResourceValues).SetCreationDate,(*URLResourceValues).CreationDate},
  {"access",(*URLResourceValues).SetContentAccessDate,(*URLResourceValues).ContentAccessDate},
  {"modification",(*URLResourceValues).SetContentModificationDate,(*URLResourceValues).ContentModificationDate},
 } {
  v,err:=lib.NewURLResourceValues();if err!=nil {t.Fatal(err)}
  var retained []*Date
  describe:=func(date *Date)string {if date==nil {return "nil"};value,err:=date.TimeIntervalSince1970();if err!=nil {t.Fatal(err)};return strconv.FormatUint(math.Float64bits(value),10)}
  for row,value:=range rows {
   var date *Date;if value!=nil {date,err=lib.NewDate(*value);if err!=nil {t.Fatal(err)}}
   if err:=property.set(v,date);err!=nil {t.Fatal(err)}
   if date!=nil {if date.value.Pointer()==nil {t.Errorf("semantic mismatch: caller date was consumed")} else if text:=describe(date);text!=want[field*len(rows)+row] {t.Errorf("semantic mismatch: input changed %s row%d",property.name,row)};if err:=date.Close();err!=nil {t.Fatal(err)}}
   got,err:=property.get(v);if err!=nil {t.Fatal(err)};retained=append(retained,got)
   if text:=describe(got);text!=want[field*len(rows)+row] {t.Errorf("semantic mismatch: %s row%d got%s want%s",property.name,row,text,want[field*len(rows)+row])}
  }
  if err:=property.set(v,nil);err!=nil {t.Fatal(err)};cleared,err:=property.get(v);if err!=nil {t.Fatal(err)};if cleared!=nil {t.Error("semantic mismatch: nil did not clear");cleared.Close()}
  if err:=v.Close();err!=nil {t.Fatal(err)}
  for row,date:=range retained {if text:=describe(date);text!=want[field*len(rows)+row] {t.Errorf("semantic mismatch: result lifetime %s row%d",property.name,row)};if date!=nil {if err:=date.Close();err!=nil {t.Fatal(err)}}}
  if err:=property.set(v,nil);!errors.Is(err,swiftcall.ErrClosed) {t.Errorf("closed nil setter:%v",err)}
  if got,err:=property.get(v);got!=nil || !errors.Is(err,swiftcall.ErrClosed) {t.Errorf("closed getter:%v",err)}
  var nilReceiver *URLResourceValues;if err:=property.set(nilReceiver,nil);!errors.Is(err,swiftcall.ErrClosed) {t.Errorf("nil receiver setter:%v",err)}
  v,err=lib.NewURLResourceValues();if err!=nil {t.Fatal(err)}
  baseline,err:=lib.NewDate(12345.125);if err!=nil {t.Fatal(err)};if err:=property.set(v,baseline);err!=nil {t.Fatal(err)};if err:=baseline.Close();err!=nil {t.Fatal(err)}
  h,err:=Open(libraryPath);if err!=nil {t.Fatal(err)};foreign,err:=h.NewDate(999);if err!=nil {t.Fatal(err)}
  dead,err:=lib.NewDate(999);if err!=nil {t.Fatal(err)};if err:=dead.Close();err!=nil {t.Fatal(err)}
  for _,bad:=range []struct{date *Date;want error}{{dead,swiftcall.ErrClosed},{foreign,swiftcall.ErrForeignHandle}} {if err:=property.set(v,bad.date);!errors.Is(err,bad.want) {t.Errorf("bad date guard:%v",err)};got,err:=property.get(v);if err!=nil {t.Fatal(err)};if text:=describe(got);text!=want[field*len(rows)+3] {t.Errorf("semantic mismatch: guard changed state")};if got!=nil {got.Close()}}
  wrong:=&Date{lib:lib,gen:lib.gen,value:v.value}
  if err:=property.set(v,wrong);err==nil {t.Error("metadata mismatch accepted")}
  foreign.Close();h.Close();v.Close()
 }
 t.Log("resource dates rows=21 complete")
}
`

const resourceDateBalanceGate = `package foundation
import (
 "runtime"
 "testing"
 "github.com/ebitengine/purego"
 "github.com/tmc/swiftgo/swiftgen"
 "github.com/tmc/swiftgo/swiftruntime"
)
func TestResourceDatesOwnership(t *testing.T) {
 requireImage(t)
 h,err:=purego.Dlopen("/usr/lib/libSystem.B.dylib",purego.RTLD_NOW|purego.RTLD_GLOBAL);if err!=nil {t.Fatal(err)};defer purego.Dlclose(h)
 type statistics struct {blocks uint32;padding uint32;size,max,allocated uint64}
 var stats func(uintptr,*statistics);purego.RegisterLibFunc(&stats,h,"malloc_zone_statistics")
 live:=func()int {runtime.GC();var s statistics;stats(0,&s);return int(s.blocks)}
 date,err:=lib.NewDate(1700000000.125);if err!=nil {t.Fatal(err)};defer date.Close()
 if !date.value.Type().Layout().Trivial {t.Fatal("Date payload is not trivial on this host")}
 const n=3000
 fill:=func(v *URLResourceValues){if err:=v.SetCreationDate(date);err!=nil {t.Fatal(err)};if err:=v.SetContentAccessDate(date);err!=nil {t.Fatal(err)};if err:=v.SetContentModificationDate(date);err!=nil {t.Fatal(err)}}
 closeValue:=func(v *URLResourceValues){if err:=v.Close();err!=nil {t.Fatal(err)}}
 cycle:=func(cycles int){for i:=0;i<cycles;i++ {v,err:=lib.NewURLResourceValues();if err!=nil {t.Fatal(err)};fill(v);got,err:=v.CreationDate();if err!=nil||got==nil {t.Fatal("missing date",err)};if err:=got.Close();err!=nil {t.Fatal(err)};closeValue(v)}}
 // Ambient allocator growth arrives in chunks of 512 or 1536 blocks at
 // offsets that move from run to run, and a chunk has been measured larger
 // than the n/10 this gate used to allow. swiftgen.Footprint judges the
 // floor over eight windows instead: a leak is paid for by the cycles and
 // so cannot miss a window, while a chunk misses most of them.
 // Footprint reports a floor in its own words; the mutation arms score a
 // kill by the semantic-mismatch marker, so a new floor failure carries one.
 footprintFailed:=t.Failed()
 balancedFloor,balancedWindows:=swiftgen.Footprint(t,n,cycle)
 v,err:=lib.NewURLResourceValues();if err!=nil {t.Fatal(err)};defer v.Close()
 targets:=[]uintptr{lib.symURLResourceValuesCreationDateSetter,lib.symURLResourceValuesContentAccessDateSetter,lib.symURLResourceValuesContentModificationDateSetter}
 lib.symURLResourceValuesCreationDateSetter=0;lib.symURLResourceValuesContentAccessDateSetter=0;lib.symURLResourceValuesContentModificationDateSetter=0
 // The rejected path is measured the same way and for the same reason: a
 // single window against a fixed bound cannot tell a cleanup failure from
 // an allocator chunk.
 reject:=func(cycles int) {for i:=0;i<cycles;i++ {for _,set:=range []func(*Date)error{v.SetCreationDate,v.SetContentAccessDate,v.SetContentModificationDate} {if err:=set(date);err==nil {t.Fatal("nil target accepted")};if err:=set(nil);err==nil {t.Fatal("nil target accepted nil")}}}}
 rejectedFloor,rejectedWindows:=swiftgen.Footprint(t,n,reject)
 lib.symURLResourceValuesCreationDateSetter,lib.symURLResourceValuesContentAccessDateSetter,lib.symURLResourceValuesContentModificationDateSetter=targets[0],targets[1],targets[2]
 leaks:=make([]*swiftruntime.ManagedValue,n);before:=live();for i:=range leaks {x,err:=lib.NewURLResourceValues();if err!=nil {t.Fatal(err)};fill(x);leaks[i]=x.value};leaked:=live()-before
 for _,value:=range leaks {if err:=value.Destroy();err!=nil {t.Fatal(err)}}
 if leaked<n/2 {t.Fatalf("invisible resource-owner leak control:%d",leaked)}
 if !footprintFailed&&t.Failed() {t.Errorf("semantic mismatch: resource date ownership floor balanced=%d windows=%v rejected=%d windows=%v",balancedFloor,balancedWindows,rejectedFloor,rejectedWindows)}
 t.Logf("resource date ownership cycles=%d balanced_floor=%d balanced_windows=%v rejected_floor=%d rejected_windows=%v leaked=%d",n,balancedFloor,balancedWindows,rejectedFloor,rejectedWindows,leaked)
 t.Log("resource date ownership complete")
}
`

func TestFoundationURLResourceDatesConventions(t *testing.T) {
	source := `import Foundation
@inline(never) public func creation(_ v:inout URLResourceValues,_ x:Date?) {v.creationDate=x}
@inline(never) public func access(_ v:inout URLResourceValues,_ x:Date?) {v.contentAccessDate=x}
@inline(never) public func modification(_ v:inout URLResourceValues,_ x:Date?) {v.contentModificationDate=x}
@inline(never) public func creationRead(_ v:URLResourceValues)->Date? {v.creationDate}
@inline(never) public func accessRead(_ v:URLResourceValues)->Date? {v.contentAccessDate}
@inline(never) public func modificationRead(_ v:URLResourceValues)->Date? {v.contentModificationDate}
`
	path := filepath.Join(t.TempDir(), "dates.swift")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("swiftc", "-O", "-emit-sil", path).CombinedOutput()
	if err != nil {
		t.Fatalf("SIL %v\n%s", err, out)
	}
	for _, name := range []string{"12creationDateAA0E0V", "17contentAccessDateAA0F0V", "23contentModificationDateAA0F0V"} {
		for _, suffix := range []string{"vg", "vs"} {
			symbol := "$s10Foundation17URLResourceValuesV" + name + "Sg" + suffix
			convention := "$@convention(method) (@in_guaranteed URLResourceValues) -> @out Optional<Date>"
			if suffix == "vs" {
				convention = "$@convention(method) (@in Optional<Date>, @inout URLResourceValues) -> ()"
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
func TestFoundationURLResourceDatesAdmission(t *testing.T) {
	g := resourceDateGenerator(t)
	if _, err := g.Generate(); err != nil {
		t.Fatal(err)
	}
	var base swiftinterface.Decl
	for _, d := range g.Decls {
		if d.ParentType == "URLResourceValues" && d.Name == "creationDate" {
			base = d
		}
	}
	if _, ok := g.urlResourceDateProperty(&base); !ok {
		t.Fatal("control refused")
	}
	for _, tt := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"foreign module", func(d *swiftinterface.Decl) { d.ManglingModule = "Other" }},
		{"unknown module", func(d *swiftinterface.Decl) { d.ManglingModuleUnread = true }},
		{"foreign parent", func(d *swiftinterface.Decl) { d.ParentType = "Other" }},
		{"class", func(d *swiftinterface.Decl) { d.ParentKind = swiftinterface.KindClass }},
		{"frozen", func(d *swiftinterface.Decl) { d.ParentFrozen = true }},
		{"generic", func(d *swiftinterface.Decl) { d.ParentGeneric = true }},
		{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"throwing", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"extension", func(d *swiftinterface.Decl) { d.Scope = swiftinterface.ScopeExtension }},
		{"other date property", func(d *swiftinterface.Decl) { d.Name = "attributeModificationDate" }},
		{"plain Date", func(d *swiftinterface.Decl) { d.Results = []string{"Foundation.Date"} }},
		{"other optional", func(d *swiftinterface.Decl) { d.Results = []string{"Foundation.URL?"} }},
		{"nested optional", func(d *swiftinterface.Decl) { d.Results = []string{"Foundation.Date??"} }},
		{"getter only", func(d *swiftinterface.Decl) { d.Accessors = []string{"get"} }},
		{"coroutine", func(d *swiftinterface.Decl) { d.Accessors = []string{"_read", "set"} }},
		{"unsupported verdict", func(d *swiftinterface.Decl) { d.Verdict = swiftinterface.VerdictUnsupportedShape }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := base
			tt.change(&d)
			if _, ok := g.urlResourceDateProperty(&d); ok {
				t.Fatal("negative admitted")
			}
		})
	}
	g.Probe = func(string) error { return os.ErrNotExist }
	if _, ok := g.urlResourceDateProperty(&base); ok {
		t.Fatal("unprobeable setter admitted")
	}
}

const resourceDateFileGate = `package foundation
import (
 "math"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "strings"
 "testing"
)
func TestResourceDatesFile(t *testing.T) {
 requireImage(t)
 dir:=t.TempDir();goPath,swiftPath:=filepath.Join(dir,"go-file"),filepath.Join(dir,"swift-file")
 for _,path:=range []string{goPath,swiftPath} {if err:=os.WriteFile(path,[]byte("date"),0600);err!=nil {t.Fatal(err)}}
 source:=` + "`" + `import Foundation
let path=CommandLine.arguments[1];var url=URL(fileURLWithPath:path);var values=URLResourceValues();values.contentModificationDate=Date(timeIntervalSince1970:1700000000.125);try! url.setResourceValues(values);let result=try! url.resourceValues(forKeys:[.contentModificationDateKey]);print(result.contentModificationDate!.timeIntervalSince1970.bitPattern)
` + "`" + `
 path,binary:=filepath.Join(dir,"main.swift"),filepath.Join(dir,"oracle");if err:=os.WriteFile(path,[]byte(source),0600);err!=nil {t.Fatal(err)}
 if out,err:=exec.Command("swiftc",path,"-o",binary).CombinedOutput();err!=nil {t.Fatalf("swiftc %v\n%s",err,out)}
 out,err:=exec.Command(binary,swiftPath).CombinedOutput();if err!=nil {t.Fatalf("oracle %v\n%s",err,out)};want,err:=strconv.ParseUint(strings.TrimSpace(string(out)),10,64);if err!=nil {t.Fatal(err)}
 url,err:=lib.NewURL(goPath);if err!=nil {t.Fatal(err)};defer url.Close()
 values,err:=lib.NewURLResourceValues();if err!=nil {t.Fatal(err)};defer values.Close()
 date,err:=lib.NewDate(1700000000.125);if err!=nil {t.Fatal(err)};if err:=values.SetContentModificationDate(date);err!=nil {t.Fatal(err)};if err:=date.Close();err!=nil {t.Fatal(err)}
 if err:=url.SetResourceValues(values);err!=nil {t.Fatal(err)}
 info,err:=os.Stat(goPath);if err!=nil {t.Fatal(err)};stamp:=float64(info.ModTime().Unix())+float64(info.ModTime().Nanosecond())/1e9
 if math.Float64bits(stamp)!=want {t.Errorf("semantic mismatch: filesystem stamp=%v want=%v",stamp,math.Float64frombits(want))}
 t.Log("resource date filesystem modification complete")
}
`
