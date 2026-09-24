//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

func TestURLFormatted(t *testing.T) {
	probe := filepath.Join(t.TempDir(), "formatted.swift")
	if err := os.WriteFile(probe, []byte("import Foundation\n@inline(never) public func render(_ u: URL) -> String { u.formatted() }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	sil, err := exec.Command("swiftc", "-emit-sil", "-O", "-enable-library-evolution", probe).CombinedOutput()
	if err != nil || !strings.Contains(string(sil), "$s10Foundation3URLV9formattedSSyF : $@convention(method) (@in_guaranteed URL) -> @owned String") {
		t.Fatalf("unmeasured convention: %v\n%s", err, sil)
	}

	helperSource := filepath.Join(t.TempDir(), "control.swift")
	if err := os.WriteFile(helperSource, []byte(urlFormattedNativeControl), 0644); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(t.TempDir(), "libcontrol.dylib")
	if out, err := exec.Command("swiftc", "-emit-library", "-O", "-enable-library-evolution", helperSource, "-o", helper).CombinedOutput(); err != nil {
		t.Fatalf("compile native control: %v\n%s", err, out)
	}
	f, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var ds []swiftinterface.Decl
	var original swiftinterface.Decl
	for _, d := range f.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && d.Name == "URL" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindInit && declIdentity(&d) == "Foundation.URL.init?(string: Swift.String)" || d.Kind == swiftinterface.KindVar && d.Name == "absoluteString") || d.Scope == swiftinterface.ScopeExtension && d.ExtensionNominal == "URL" && d.Name == "formatted" {
			ds = append(ds, d)
			if declIdentity(&d) == "Foundation.ext:URL.formatted->Swift.String" {
				original = d
			}
		}
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: ds, Probe: resolveAll, ConformingReceivers: []string{"URL"}, FailableInitializers: []string{"Foundation.URL.init?(string: Swift.String)"}}
	if !g.urlFormattedStringMethod(&original) {
		t.Fatalf("real formatted declaration refused: %+v", original)
	}
	for _, tt := range []struct {
		name   string
		mutate func(*swiftinterface.Decl)
	}{
		{"foreign extension", func(d *swiftinterface.Decl) { d.ExtensionManglingModule = "Other" }},
		{"unknown extension", func(d *swiftinterface.Decl) { d.ManglingModuleUnread = true }},
		{"foreign nominal", func(d *swiftinterface.Decl) { d.ExtensionModule = "Other" }},
		{"unresolved", func(d *swiftinterface.Decl) { d.ExtensionResolved = false }},
		{"mutating", func(d *swiftinterface.Decl) { d.IsMutating = true }},
		{"throwing", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"params", func(d *swiftinterface.Decl) { d.Params = []swiftinterface.Param{{Type: "Swift.Int"}} }},
		{"generic", func(d *swiftinterface.Decl) { d.ExtensionGeneric = true }},
		{"conformance", func(d *swiftinterface.Decl) { d.ExtensionConformance = true }},
		{"where", func(d *swiftinterface.Decl) { d.ExtensionWhere = true }},
		{"other result", func(d *swiftinterface.Decl) { d.Results = []string{"Swift.String?"} }},
		{"other name", func(d *swiftinterface.Decl) { d.Name = "description" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := original
			tt.mutate(&d)
			if g.urlFormattedStringMethod(&d) {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
	r, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Receivers) != 1 || len(r.Receivers[0].Methods) != 1 {
		t.Fatalf("receivers=%+v refused=%+v", r.Receivers, r.Refused)
	}
	m := r.Receivers[0].Methods[0]
	if m.Symbol != "$s10Foundation3URLV9formattedSSyF" || m.Result != "string" || m.Plan.Self != swiftcall.SelfPointer || m.Plan.Result.Count != 2 || len(m.Plan.Args) != 0 || !m.FromExtension || m.ManglingModule != "Foundation" {
		t.Fatalf("method=%+v", m)
	}
	genericRefused := false
	for _, ref := range r.Refused {
		if strings.Contains(ref.Identity, "URL.formatted:=F#") {
			genericRefused = true
		}
	}
	if !genericRefused {
		t.Fatalf("generic formatted refusal missing: %+v", r.Refused)
	}
	files := map[string][]byte{}
	for name, data := range r.Files {
		files[name] = data
	}
	files["formatted_test.go"] = []byte(strings.ReplaceAll(urlFormattedFixture, "NATIVE_CONTROL_LIBRARY", helper))
	run := func(files map[string][]byte) (string, error) {
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^(TestFormatted|ExampleURL_Formatted)$", ".")
		cmd.Dir = writeTempPackage(t, files)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		b, e := cmd.CombinedOutput()
		return string(b), e
	}
	out, err := run(files)
	if err != nil || strings.Contains(out, "--- SKIP") || !strings.Contains(out, "--- PASS: TestFormatted") {
		t.Fatalf("native formatted: %v\n%s", err, out)
	}
	t.Log(out)
	source := string(files["foundation.gen.go"])
	start := strings.Index(source, "func (v *URL) swiftFormatted(")
	if start < 0 {
		t.Fatal("formatted method missing")
	}
	end := strings.Index(source[start:], "\n}") + start + 2
	body := source[start:end]
	for _, tt := range []struct{ name, old, new, want string }{
		{"semantic", "return text, nil", "return text + \"!\", nil", "Go ="},
		{"omit release", "if err := ret.Release(); err != nil {\n\t\treturn \"\", err\n\t}", "", "formatted excess retention"},
	} {
		if !strings.Contains(body, tt.old) {
			t.Fatalf("mutation target %q absent:\n%s", tt.old, body)
		}
		files["foundation.gen.go"] = []byte(source[:start] + strings.Replace(body, tt.old, tt.new, 1) + source[end:])
		out, err := run(files)
		if err == nil || !strings.Contains(out, tt.want) {
			t.Logf("mutated body: %s", strings.Replace(body, tt.old, tt.new, 1))
			t.Fatalf("%s mutant not semantically rejected: %v\n%s", tt.name, err, out)
		}
		t.Log(tt.name + " mutant rejected: " + out)
	}
}

const urlFormattedFixture = `package foundation
import("testing";"strings";"strconv";"fmt";"github.com/tmc/swiftgo/swiftgen";"github.com/tmc/swiftgo/swiftruntime";"github.com/ebitengine/purego";"runtime";"github.com/tmc/swiftgo/swiftcall";"github.com/tmc/swiftgo/swiftstring")
func TestFormatted(t *testing.T){
 runtime.LockOSThread();defer runtime.UnlockOSThread()
 h,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil {t.Fatal(err)};defer h.Close()
 makeURL:=func(s string)*URL {u,err:=h.NewURL(s);if err!=nil||u==nil {t.Fatalf("new URL %q: %v",s,err)};return u}
 var cases []swiftgen.Case
 for _,s:=range []string{"file:///Users/example/a%20b.txt","relative/path","https://example.com/a%20b?q=%E4%B8%96%E7%95%8C#part","https://example.com/"+strings.Repeat("abcdefgh",100)} {s:=s;cases=append(cases,swiftgen.Case{Name:s,Swift:"URL(string: "+strconv.Quote(s)+")!.formatted()",Go:func()string{u:=makeURL(s);defer u.Close();v,e:=u.Formatted();if e!=nil {panic(e)};return v}})}
 swiftgen.Verify(t,swiftgen.Config{Module:"Foundation"},cases)
 u:=makeURL("https://example.com/"+strings.Repeat("abcdefgh",100));defer u.Close()
 exercise:=func(){for i:=0;i<256;i++ {v,e:=u.Formatted();if e!=nil {t.Fatal(e)};if len(v)<100 {t.Fatal("short formatted result")}}}

 helper,err:=purego.Dlopen("NATIVE_CONTROL_LIBRARY",purego.RTLD_NOW|purego.RTLD_LOCAL);if err!=nil {t.Fatal(err)};defer purego.Dlclose(helper)
 var nativeLoop func(uintptr);purego.RegisterLibFunc(&nativeLoop,helper,"swiftgoFormattedLoop")
 var nativeURLLoop func();purego.RegisterLibFunc(&nativeURLLoop,helper,"swiftgoNativeURLFormattedLoop")
 // Every loop is judged on its floor over eight windows of 256 calls. One
 // window measures the allocator's own chunked growth as often as it
 // measures a leak; a leak is paid for in every window. The native loops
 // run 256 calls each, so a window is one of them.
 const cycles=2048
 per256:=func(f func())func(int){return func(n int){for i:=0;i<n/256;i++ {f()}}}
 wrapper,err:=purego.Dlsym(helper,"swiftgoFormattedWrapper");if err!=nil {t.Fatal(err)}
 wrapperLoop:=func(release bool){for i:=0;i<256;i++{err:=swiftruntime.WithAutoreleasePool(func()error{args:=[7]uintptr{uintptr(u.value.Pointer())};a,b,_,_,err:=swiftcall.Call(wrapper,0,&args,1);if err!=nil{return err};ret:=swiftstring.String{CountAndFlags:uint64(a),Object:b};text,err:=ret.GoString();if err!=nil{return err};if len(text)<100{return fmt.Errorf("short wrapper result")};if release{return ret.Release()};return nil});if err!=nil {t.Fatal(err)}}}
 failed:=t.Failed()
 baseline,baselinePer:=swiftgen.Footprint(t,cycles,per256(func(){nativeLoop(uintptr(u.value.Pointer()))}))
 nativeURL,nativeURLPer:=swiftgen.Footprint(t,cycles,per256(nativeURLLoop))
 wrapperGrowth,wrapperPer:=swiftgen.Footprint(t,cycles,per256(func(){wrapperLoop(true)}))
 if !failed&&t.Failed() {t.Fatalf("native controls disagree: floors native borrowed URL=%d %v; native constructed URL=%d %v; wrapper released=%d %v",baseline,baselinePer,nativeURL,nativeURLPer,wrapperGrowth,wrapperPer)}
 omittedGrowth,omittedPer:=swiftgen.Footprint(expectedLeak{t},cycles,per256(func(){wrapperLoop(false)}))
 directGrowth,directPer:=swiftgen.Footprint(t,cycles,per256(exercise))
 t.Logf("floor blocks/256 calls: native borrowed URL=%d %v; native constructed URL=%d %v; wrapper released=%d %v; wrapper omitted release=%d %v; direct=%d %v",baseline,baselinePer,nativeURL,nativeURLPer,wrapperGrowth,wrapperPer,omittedGrowth,omittedPer,directGrowth,directPer)
 if omittedGrowth-wrapperGrowth<224||omittedGrowth-wrapperGrowth>288 {t.Fatal("omitted-release control insensitive")}
 if !failed&&t.Failed() {t.Fatalf("formatted excess retention: direct floor %d windows %v, native floor %d",directGrowth,directPer,baseline)}

 saved,err:=u.Formatted();if err!=nil {t.Fatal(err)};u.Close();if len(saved)<100 {t.Fatal("copied String lost after receiver close")}
 for _,v:=range []*URL{nil,{},u}{if _,err:=v.Formatted();err==nil {t.Fatal("invalid receiver accepted")}}
 v:=makeURL("https://example.com/");defer v.Close();h.Close();if _,err:=v.Formatted();err==nil {t.Fatal("closed handle accepted")}
}
func ExampleURL_Formatted(){h,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil {fmt.Println(err);return};defer h.Close();u,err:=h.NewURL("https://example.com/");if err!=nil||u==nil {fmt.Println(err);return};defer u.Close();s,err:=u.Formatted();if err!=nil {fmt.Println(err);return};fmt.Println(s)
// Output: https://example.com
}
// expectedLeak reports to t except for the floor judgment, which a
// deliberately leaking control is expected to fail.
type expectedLeak struct{*testing.T}
func (expectedLeak) Errorf(string, ...any) {}
`

const urlFormattedNativeControl = `import Foundation
@_cdecl("swiftgoFormattedLoop")
public func loop(_ raw: UnsafeRawPointer) {
 let u = raw.assumingMemoryBound(to: URL.self).pointee
 for _ in 0..<256 { autoreleasepool { let text = u.formatted(); precondition(text.count > 100) } }
}
@_cdecl("swiftgoNativeURLFormattedLoop")
public func nativeLoop() {
 let u = URL(string: "https://example.com/" + String(repeating: "abcdefgh", count: 100))!
 for _ in 0..<256 { autoreleasepool { let text = u.formatted(); precondition(text.count > 100) } }
}
@_silgen_name("swiftgoFormattedWrapper")
public func wrapped(_ u: URL) -> String { u.formatted() }
`
