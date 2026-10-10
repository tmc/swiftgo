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

// TestURLBookmarkResolution compares ten filesystem/error cases with live Swift.
// Data and stale mutations fail semantically; options forwarding and error
// release have separate Swift ABI/ownership fixtures. The relative-base mutant
// fails the foreign-handle guard, not Foundation semantics: replacing a valid
// optional-Some base with None survived these fixtures, a known coverage limit.
func TestURLBookmarkResolution(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	var original swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "Data" || d.Name == "URL") || d.ParentType == "Data" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name] || d.Kind == swiftinterface.KindFunc && d.Name == "bookmarkData" && d.IsStatic || d.Kind == swiftinterface.KindInit && (len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" || len(d.Params) == 4 && d.Params[0].Label == "resolvingBookmarkData" && d.InitFailability == swiftinterface.FailableNone)) {
			decls = append(decls, d)
			if d.Kind == swiftinterface.KindInit && len(d.Params) == 4 {
				original = d
				t.Logf("resolution declaration %+v", d)
			}
		}
	}
	probe, err := ProbeImage("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	g := &Generator{Module: "Foundation", Header: parsed.Header, MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Typealiases: parsed.Typealiases, Probe: probe, ConformingReceivers: []string{"URL"}}
	require, err := RequirementsFor("Foundation", "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	g.Require = &require
	if !g.urlBookmarkResolutionInitializer(&original) {
		t.Fatalf("exact declaration not admitted: %+v", original)
	}
	for _, arm := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"private", func(d *swiftinterface.Decl) { d.IsPublic = false }},
		{"failable", func(d *swiftinterface.Decl) { d.InitFailability = swiftinterface.FailableOptional }},
		{"stale by value", func(d *swiftinterface.Decl) { d.Params[3].InOut = false }},
		{"wrong options", func(d *swiftinterface.Decl) { d.Params[1].Type = "Swift.UInt" }},
		{"consuming Data", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "consuming" }},
	} {
		t.Run(arm.name, func(t *testing.T) {
			d := original
			d.Params = append([]swiftinterface.Param(nil), original.Params...)
			arm.change(&d)
			if g.urlBookmarkResolutionInitializer(&d) {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
	g.Selection = &Selection{Module: "Foundation"}
	if g.urlBookmarkResolutionInitializer(&original) {
		t.Fatal("selection escaped")
	}
	g.Selection = nil
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	credited := 0
	for _, a := range res.Accepted {
		if a.Identity == declIdentity(&original) {
			credited++
			if len(a.Symbols) != 1 || a.Symbols[0] != urlBookmarkResolutionSymbol {
				t.Fatalf("initializer symbol credit: %+v", a)
			}
		}
	}
	if credited != 1 {
		t.Fatalf("initializer acceptance credit count=%d", credited)
	}
	found := false
	for _, r := range res.Receivers {
		for _, in := range r.initializers() {
			if in.bookmarkResolution {
				found = true
				if in.Symbol != urlBookmarkResolutionSymbol || len(in.Plan.Args) != 4 || in.Plan.Args[3].Reg != 4 || !in.Plan.IndirectResult || !in.Throws {
					t.Fatalf("bad ABI: %+v", in)
				}
			}
		}
	}
	if !found {
		t.Fatalf("constructor missing: %+v", res.Refused)
	}
	files := map[string][]byte{}
	for n, b := range res.Files {
		files[n] = b
	}
	files["zz_resolution_test.go"] = []byte(bookmarkResolutionGate)
	run := func(files map[string][]byte) (string, error) {
		dir := writeTempDir(t, "bookmarkresolution")
		for n, b := range files {
			if err := os.WriteFile(filepath.Join(dir, n), b, 0644); err != nil {
				t.Fatal(err)
			}
		}
		cmd := namedGoTestCommand(dir, "TestBookmarkResolutionOracle")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, e := runNamedGoTest(cmd, "TestBookmarkResolutionOracle")
		return string(out), e
	}
	out, err := run(files)
	t.Log(out)
	if err != nil {
		t.Fatalf("native control: %v", err)
	}
	for _, arm := range []struct{ name, from, to, want string }{
		{"drop bookmark Data", "args = append(args, swiftcall.Int(uintptr(a1)))", "args[0] = swiftcall.Arg{Kind: swiftcall.KindInt}\nargs=append(args,swiftcall.Int(uintptr(a1)))", "absolute/stale-false"},
		{"drop relative base guard", "base0 := a2", "base0 := (*URL)(nil)", "foreign base:"},
		{"drop options ABI", "args = append(args, swiftcall.Int(uintptr(a1)))", "args = append(args, swiftcall.Int(0))", "synthetic error:"},
		{"drop error release", "lib.runtime.ErrorRelease(result.Err)", "_ = result.Err", "error-owner/release"},
		{"drop stale copyback", "*a3 = stale != 0", "_ = stale", "absolute/stale-true"},
	} {
		t.Run(arm.name, func(t *testing.T) {
			mutated := map[string][]byte{}
			found := false
			for n, b := range files {
				s := string(b)
				start := strings.Index(s, "func (lib *Handle) resolveBookmarkData(")
				if start >= 0 {
					end := strings.Index(s[start:], "\n}") + start
					if end < start || strings.Count(s[start:end], arm.from) != 1 {
						t.Fatal("mutation site ambiguous")
					}
					s = s[:start] + strings.Replace(s[start:end], arm.from, arm.to, 1) + s[end:]
					found = true
				}
				mutated[n] = []byte(s)
			}
			if !found {
				t.Fatal("mutation did not fire")
			}
			out, err := run(mutated)
			t.Log(out)
			if err == nil || !strings.Contains(out, arm.want) || !strings.Contains(out, "FAIL") {
				t.Fatalf("mutant did not fail by name: %v", err)
			}
		})
	}
}

func TestURLBookmarkResolutionABI(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "probe.swift")
	if err := os.WriteFile(source, []byte(`import Foundation
@inline(never) public func resolve(_ data: Data, _ options: URL.BookmarkResolutionOptions, _ base: URL?, _ stale: inout Bool) throws -> URL { try URL(resolvingBookmarkData:data,options:options,relativeTo:base,bookmarkDataIsStale:&stale) }
`), 0644); err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct{ flag, want string }{
		{"-emit-sil", "(@guaranteed Data, NSURL.BookmarkResolutionOptions, @in_guaranteed Optional<URL>, @inout Bool, @thin URL.Type) -> (@out URL, @error any Error)"},
		{"-emit-ir", `(ptr noalias sret(%swift.opaque), i64, i64, i64, ptr noalias, ptr captures(none) dereferenceable(1), ptr swiftself, ptr noalias swifterror`},
	} {
		out, err := exec.Command("swiftc", "-O", arm.flag, source).CombinedOutput()
		if err != nil || !strings.Contains(string(out), urlBookmarkResolutionSymbol) || !strings.Contains(string(out), arm.want) {
			t.Fatalf("ABI %s: %v\n%s", arm.flag, err, out)
		}
	}
}

const bookmarkResolutionGate = `package foundation
import (
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "os/exec"
 "path/filepath"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
 "github.com/tmc/swiftgo/swiftruntime"
 "github.com/tmc/swiftgo/swiftmangle"
)
type resolutionRow struct { Name,File,Base,URL string; Options uint64; Initial,Stale,Threw bool }
func TestBookmarkResolutionOracle(t *testing.T){
 dir:=t.TempDir()
 source:=filepath.Join(dir,"oracle.swift")
 script:=` + "`" + `import Foundation
let root=URL(fileURLWithPath:CommandLine.arguments[1],isDirectory:true)
let base=root.appendingPathComponent("base",isDirectory:true)
try FileManager.default.createDirectory(at:base,withIntermediateDirectories:true)
let target=base.appendingPathComponent("file with spaces.txt")
try Data("owned fixture".utf8).write(to:target)
let alias=root.appendingPathComponent("alias",isDirectory:true)
try FileManager.default.createSymbolicLink(at:alias,withDestinationURL:base)
var rows:[[String:Any]]=[]
for relative in [false,true] {
 let relativeBase=relative ? alias : base
 let relativeTarget=relative ? alias.appendingPathComponent("file with spaces.txt") : target
 let bookmark=try relativeTarget.bookmarkData(options:.suitableForBookmarkFile,includingResourceValuesForKeys:nil,relativeTo:relative ? relativeBase : nil)
 let file=root.appendingPathComponent(relative ? "relative.bookmark" : "absolute.bookmark")
 try URL.writeBookmarkData(bookmark,to:file)
 for initial in [false,true] {
  for options:URL.BookmarkResolutionOptions in [[],[.withoutUI,.withoutMounting]] {
   var stale=initial
   let url=try URL(resolvingBookmarkData:bookmark,options:options,relativeTo:relative ? relativeBase : nil,bookmarkDataIsStale:&stale)
   rows.append(["Name":"\(relative ? "relative" : "absolute")/stale-\(initial)/options-\(options.rawValue)","File":file.path,"Base":relative ? relativeBase.path : "","URL":url.absoluteString,"Options":options.rawValue,"Initial":initial,"Stale":stale,"Threw":false])
  }
 }
}
for initial in [false,true] {
 var stale=initial
 var threw=false
 do { _=try URL(resolvingBookmarkData:Data(),options:[],relativeTo:nil,bookmarkDataIsStale:&stale) } catch { threw=true }
 rows.append(["Name":"invalid/stale-\(initial)","File":"","Base":"","URL":"","Options":0,"Initial":initial,"Stale":stale,"Threw":threw])
}
let json=try JSONSerialization.data(withJSONObject:rows,options:[.sortedKeys])
print(String(decoding:json,as:UTF8.self))
` + "`" + `
 if err:=os.WriteFile(source,[]byte(script),0600);err!=nil{t.Fatal(err)}
 out,err:=exec.Command("swift",source,dir).CombinedOutput();if err!=nil{t.Fatalf("live Swift fixture: %v\n%s",err,out)}
 var rows []resolutionRow;if err:=json.Unmarshal(out,&rows);err!=nil{t.Fatalf("Swift rows: %v %s",err,out)}
 lib,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil{t.Fatal(err)};defer lib.Close()
 other,e:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if e!=nil{t.Fatal(e)};defer other.Close()
 foreignData,e:=other.NewDataWithCount(0);if e!=nil{t.Fatal(e)};defer foreignData.Close()
 foreignBase,e:=other.NewURLWithFileURLWithPath(dir);if e!=nil{t.Fatal(e)};defer foreignBase.Close()
 for _,row:=range rows {t.Run(row.Name,func(t *testing.T){
  var data *Data
  if row.File=="" {data,err=lib.NewDataWithCount(0)} else {file,e:=lib.NewURLWithFileURLWithPath(row.File);if e!=nil{t.Fatal(e)};defer file.Close();data,err=lib.URLBookmarkDataWithContentsOf(file)}
  if err!=nil{t.Fatal(err)};defer data.Close()
  var base *URL;if row.Base!="" {base,err=lib.NewURLWithFileURLWithPath(row.Base);if err!=nil{t.Fatal(err)};defer base.Close()}
  stale:=row.Initial
  if _,e:=lib.NewURLWithResolvingBookmarkDataOptionsRelativeToBookmarkDataIsStale(foreignData,0,base,&stale);!errors.Is(e,swiftcall.ErrForeignHandle){t.Fatalf("foreign Data: %v",e)}
  if _,e:=lib.NewURLWithResolvingBookmarkDataOptionsRelativeToBookmarkDataIsStale(data,0,foreignBase,&stale);!errors.Is(e,swiftcall.ErrForeignHandle){t.Fatalf("foreign base: %v",e)}
  got,e:=lib.NewURLWithResolvingBookmarkDataOptionsRelativeToBookmarkDataIsStale(data,row.Options,base,&stale)
  if row.Threw {var thrown *swiftruntime.SwiftError;if got!=nil||!errors.As(e,&thrown){t.Fatalf("resolution throw got=%v err=%v",got,e)}} else {
   if e!=nil||got==nil{t.Fatalf("resolution failed: %v",e)};defer got.Close()
   text,e:=got.AbsoluteString();if e!=nil||text!=row.URL{t.Fatalf("resolution URL got=%q want=%q err=%v",text,row.URL,e)}
   if e:=got.Close();e!=nil{t.Fatal(e)};if e:=got.Close();e!=nil{t.Fatal(e)};if _,e:=got.AbsoluteString();!errors.Is(e,swiftcall.ErrClosed){t.Fatalf("closed result: %v",e)}
  }
  if stale!=row.Stale{t.Fatalf("stale copyback got=%v want=%v",stale,row.Stale)}
  if _,e:=lib.NewURLWithResolvingBookmarkDataOptionsRelativeToBookmarkDataIsStale(data,0,base,nil);e==nil{t.Fatal("nil stale accepted")}
  if e:=data.Close();e!=nil{t.Fatal(e)}
  if _,e:=lib.NewURLWithResolvingBookmarkDataOptionsRelativeToBookmarkDataIsStale(data,0,base,&stale);!errors.Is(e,swiftcall.ErrClosed){t.Fatalf("closed Data: %v",e)}
  t.Logf("oracle URL=%s stale=%v threw=%v",row.URL,row.Stale,row.Threw)
 })}
 if len(rows)<10{t.Fatalf("case floor: %d",len(rows))}
 t.Run("error-owner/release",func(t *testing.T){
 fixture:=filepath.Join(dir,"resolutionfixture.swift")
 library:=filepath.Join(dir,"libresolutionfixture.dylib")
 code:="import Foundation\nprivate var gone = 0\npublic func goneCount() -> Int { gone }\nfinal class TrackedError: Error { deinit { gone += 1 } }\npublic func fail(_ data: borrowing Data, _ options: UInt64, _ base: borrowing URL?, _ stale: inout Bool) throws -> URL { if options != 0x1000000000000300 { return URL(fileURLWithPath: \"/wrong-options\") }; stale.toggle(); throw TrackedError() }\n"
 if e:=os.WriteFile(fixture,[]byte(code),0600);e!=nil{t.Fatal(e)}
 if out,e:=exec.Command("swiftc","-emit-library","-enable-library-evolution","-module-name","resolutionfixture","-o",library,fixture).CombinedOutput();e!=nil{t.Fatalf("error ownership fixture: %v %s",e,out)}
 if e:=lib.runtime.Load(library);e!=nil{t.Fatal(e)}
 symbol,e:=swiftmangle.MangleFunc(swiftmangle.Func{Module:"resolutionfixture",Name:"fail",Params:[]string{"borrowing Foundation.Data","Swift.UInt64","borrowing Foundation.URL?","inout Swift.Bool"},Result:"Foundation.URL",Throws:true,TypeKinds:map[string]swiftmangle.Nominal{"Foundation.Data":swiftmangle.Struct,"Foundation.URL":swiftmangle.Struct}});if e!=nil{t.Fatal(e)}
 address,e:=lib.runtime.Symbol(symbol);if e!=nil{t.Fatalf("fixture symbol %s: %v",symbol,e)}
 countSymbol,e:=swiftmangle.MangleFunc(swiftmangle.Func{Module:"resolutionfixture",Name:"goneCount",Result:"Swift.Int"});if e!=nil{t.Fatal(e)}
 countAddress,e:=lib.runtime.Symbol(countSymbol);if e!=nil{t.Fatal(e)}
 original:=lib.symNewURLWithResolvingBookmarkDataOptionsRelativeToBookmarkDataIsStale
 lib.symNewURLWithResolvingBookmarkDataOptionsRelativeToBookmarkDataIsStale=address
 defer func(){lib.symNewURLWithResolvingBookmarkDataOptionsRelativeToBookmarkDataIsStale=original}()
 data,e:=lib.NewDataWithCount(0);if e!=nil{t.Fatal(e)};defer data.Close()
 for i:=0;i<32;i++{stale:=i%2==0;initial:=stale;v,e:=lib.NewURLWithResolvingBookmarkDataOptionsRelativeToBookmarkDataIsStale(data,0x1000000000000300,nil,&stale);var thrown *swiftruntime.SwiftError;if v!=nil||!errors.As(e,&thrown){t.Fatalf("synthetic error: v=%v err=%v",v,e)};if stale==initial{t.Fatal("throw stale copyback lost")}}
 plan:=swiftcall.Plan{Symbol:countSymbol,Result:swiftcall.ResultSpec{Kind:swiftcall.ResultInt}}
 count,e:=plan.Execute(countAddress,0,0,nil);if e!=nil||count.R1!=32{t.Fatalf("error release count got=%d want=32 err=%v",count.R1,e)}
 t.Log("counted thrown error owners released=32; throw stale copyback=32")
 })
 fmt.Printf("COUNT bookmark resolution cases=%d\n",len(rows))
}
`
