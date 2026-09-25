//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestFoundationURLResourceKeyLookup(t *testing.T) {
	f, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var ds []swiftinterface.Decl
	for _, d := range f.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "URLResourceValues") || d.ParentType == "URL" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" || d.Name == "resourceValues" && !d.IsStatic) || d.ParentType == "URLResourceValues" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 0 || d.Name == "isDirectory" || d.Name == "isRegularFile") {
			ds = append(ds, d)
		}
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: ds, Probe: resolveAll, ConformingReceivers: []string{"URL", "URLResourceValues"}}
	var control swiftinterface.Decl
	for _, d := range ds {
		if d.Name == "resourceValues" {
			control = d
		}
	}
	gr := &receiverGroup{name: "URL"}
	if _, ok := g.urlResourceValuesMethodBinding(&control, gr, "ResourceValues"); !ok {
		t.Fatal("control refused")
	}
	for _, tc := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"mutating", func(d *swiftinterface.Decl) { d.IsMutating = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"nonthrowing", func(d *swiftinterface.Decl) { d.IsThrows = false }},
		{"other-name", func(d *swiftinterface.Decl) { d.Name = "cachedResourceValues" }},
		{"foreign-module", func(d *swiftinterface.Decl) { d.ManglingModule = "Other" }},
		{"foreign-type", func(d *swiftinterface.Decl) { d.ParentType = "Other.URL" }},
		{"other-label", func(d *swiftinterface.Decl) { d.Params[0].Label = "keys" }},
		{"string-set", func(d *swiftinterface.Decl) { d.Params[0].Type = "Swift.Set<Swift.String>" }},
		{"optional-set", func(d *swiftinterface.Decl) { d.Params[0].Type = urlResourceKeySet + "?" }},
		{"inout", func(d *swiftinterface.Decl) { d.Params[0].InOut = true }},
		{"consuming", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "consuming" }},
		{"optional-result", func(d *swiftinterface.Decl) { d.Results[0] += "?" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := control
			d.Params = append([]swiftinterface.Param(nil), control.Params...)
			d.Results = append([]string(nil), control.Results...)
			tc.change(&d)
			if _, ok := g.urlResourceValuesMethodBinding(&d, gr, "ResourceValues"); ok {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
	// promisedItemResourceValues(forKeys:) was an arm of the list above
	// until its symbol was read from Foundation.tbd. Admitted, the risk is
	// no longer the shape but the symbol: the same signature under
	// resourceValues' mangling would call the wrong entry point and agree
	// with it.
	t.Run("promised-item", func(t *testing.T) {
		d := control
		d.Name = "promisedItemResourceValues"
		promised, ok := g.urlResourceValuesMethodBinding(&d, gr, "PromisedItemResourceValues")
		if !ok {
			t.Fatal("promisedItemResourceValues refused")
		}
		base, _ := g.urlResourceValuesMethodBinding(&control, gr, "ResourceValues")
		const want = "$s10Foundation3URLV26promisedItemResourceValues7forKeysAA011URLResourceF0VShySo16NSURLResourceKeyaG_tKF"
		if promised.Symbol != want || promised.Plan.Symbol != want || promised.Symbol == base.Symbol {
			t.Fatalf("promisedItemResourceValues symbol = %s (plan %s), want %s", promised.Symbol, promised.Plan.Symbol, want)
		}
	})

	r, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for _, receiver := range r.Receivers {
		for _, method := range receiver.Methods {
			if method.URLResourceKeys {
				seen = true
				if !method.Plan.Throws || !method.Plan.IndirectResult {
					t.Fatalf("plan=%+v", method.Plan)
				}
			}
		}
	}
	if !seen {
		t.Fatalf("resource lookup refused: %+v", r.Refused)
	}
	r.Files["resource_keys_test.go"] = []byte(resourceKeyGate)
	run := func(files map[string][]byte) (string, error) {
		dir := writeTempPackage(t, files)
		cmd := exec.Command("go", "test", "-count=1", "-timeout=360s", "-v", "-run", "^TestResourceKeys$", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run(r.Files)
	t.Log(out)
	if err != nil || !strings.Contains(out, "--- PASS: TestResourceKeys") || strings.Contains(out, "--- SKIP:") {
		t.Fatalf("native gate: %v", err)
	}
	t.Run("empty-key-set", func(t *testing.T) {
		files := make(map[string][]byte)
		for n, d := range r.Files {
			files[n] = append([]byte(nil), d...)
		}
		source := string(files["foundation.gen.go"])
		const from = "swifthashed.NewURLResourceKeySet(keys)"
		if strings.Count(source, from) != 1 {
			t.Fatal("missing unique mutation site")
		}
		files["foundation.gen.go"] = []byte(strings.Replace(source, from, "swifthashed.NewURLResourceKeySet(nil)", 1))
		out, err := run(files)
		t.Log(out)
		if err == nil || !strings.Contains(out, "Go = ") || !strings.Contains(out, "Swift = ") {
			t.Fatalf("no semantic disagreement: %v", err)
		}
	})
	for _, mutation := range []struct{ name, from, to, want string }{
		{"missing-autorelease-pool", "swiftruntime.WithAutoreleasePool", "withoutAutoreleasePool", "lookup ownership leak"},
		{"missing-error-release", "v.lib.runtime.ErrorRelease(result.Err)", "_ = result.Err", "lookup ownership leak"},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			files := make(map[string][]byte)
			for n, d := range r.Files {
				files[n] = append([]byte(nil), d...)
			}
			source := string(files["foundation.gen.go"])
			if strings.Count(source, mutation.from) != 1 {
				t.Fatal("missing unique ownership mutation site")
			}
			files["foundation.gen.go"] = []byte(strings.Replace(source, mutation.from, mutation.to, 1))
			out, err := run(files)
			t.Log(out)
			if err == nil || !strings.Contains(out, mutation.want) {
				t.Fatalf("ownership mutation not observed: %v", err)
			}
		})
	}

}

const resourceKeyGate = `package foundation
import (
 "fmt"
 "os"
 "path/filepath"
 "strconv"
 "testing"
 "github.com/tmc/swiftgo/swiftgen"
 "github.com/tmc/swiftgo/swifthashed"
)
func withoutAutoreleasePool(f func() error) error { return f() }
func TestResourceKeys(t *testing.T) {
 requireImage(t)
 dir,err:=os.MkdirTemp(os.Getenv("TMPDIR"),"url-resource-keys-");if err!=nil {t.Fatal(err)};defer os.RemoveAll(dir)
 file:=filepath.Join(dir,"file");if err:=os.WriteFile(file,[]byte("data"),0600);err!=nil {t.Fatal(err)}
 missing:=filepath.Join(dir,"missing")
 keys:=[][]string{nil,{"NSURLIsDirectoryKey"},{"NSURLIsRegularFileKey"},{"NSURLIsDirectoryKey","NSURLIsRegularFileKey"},{"SwiftgoUnknownResourceKey"},{"NSURLIsDirectoryKey","NSURLIsDirectoryKey"},{"unknown-世界-\x00-resource-key-long-string"}}
 render:=func(v OptionalBool)string {if !v.Some {return "nil"};return strconv.FormatBool(v.Value)}
 read:=func(path string,keys []string)string {
  u,err:=lib.NewURL(path);if err!=nil {panic(err)}
  v,err:=u.ResourceValues(keys);if e:=u.Close();e!=nil {panic(e)}
  if err!=nil {return "threw"};if v==nil {panic("nil result without error")}
  // The result remains usable after its source URL has closed.
  a,err:=v.IsDirectory();if err!=nil {panic(err)};b,err:=v.IsRegularFile();if err!=nil {panic(err)}
  if err:=v.Close();err!=nil {panic(err)}
  if _,err:=v.IsDirectory();err==nil {panic("closed value readable")}
  return render(a)+"|"+render(b)
 }
 var cases []swiftgen.Case
 for _,path:=range []string{dir,file,missing} {for i,key:=range keys {
  path,key:=path,key
  expr:="[]";if len(key)>0 {expr="[";for j,k:=range key {if j>0 {expr+=","};expr+=strconv.Quote(k)};expr+="]"}
  // Swift string literals use unicode scalar escapes for embedded NUL.
  if i==6 {expr="[\"unknown-世界-\\u{0}-resource-key-long-string\"]"}
  swift:="({ () -> String in do { let v = try URL(fileURLWithPath: "+strconv.Quote(path)+").resourceValues(forKeys: Set(("+expr+" as [String]).map { URLResourceKey(rawValue: $0) })); return (v.isDirectory.map { String($0) } ?? \"nil\") + \"|\" + (v.isRegularFile.map { String($0) } ?? \"nil\") } catch { return \"threw\" } })()"
  cases=append(cases,swiftgen.Case{Name:fmt.Sprintf("resourceKeys/%s/%d",filepath.Base(path),i),Swift:swift,Go:func()string{return read(path,key)}})
 }}
 swiftgen.Verify(t,swiftgen.Config{Module:"Foundation"},cases)
 const n=256
 for _,path:=range []string{file,missing} {
  // The floor over eight windows: one window against a fixed bound
  // measures the allocator's own chunked growth as often as a leak.
  failed:=t.Failed()
  floor,per:=swiftgen.Footprint(t,8*n,func(cycles int){for i:=0;i<cycles;i++ {_=read(path,keys[3])}})
  t.Logf("%s balanced floor: %d windows=%v",filepath.Base(path),floor,per)
  if !failed&&t.Failed() {t.Fatalf("lookup ownership leak: floor=%d windows=%v",floor,per)}
 }
 before,err:=swiftgen.LiveBlocks();if err!=nil {t.Fatal(err)}
 var held []swifthashed.Value
 for i:=0;i<n;i++ {v,err:=swifthashed.NewURLResourceKeySet(keys[3]);if err!=nil {t.Fatal(err)};held=append(held,v)}
 after,err:=swiftgen.LiveBlocks();if err!=nil {t.Fatal(err)}
 for i:=range held {if err:=held[i].Close();err!=nil {t.Fatal(err)}}
 recovered,err:=swiftgen.LiveBlocks();if err!=nil {t.Fatal(err)}
 t.Logf("set withheld-close grew %d, recovered %d",after-before,after-recovered)
 if after-before<n/2||after-recovered<n/2 {t.Fatal("ownership control insensitive")}
 u,err:=lib.NewURL(file);if err!=nil {t.Fatal(err)};u.Close();if v,err:=u.ResourceValues(keys[3]);err==nil||v!=nil {t.Fatal("closed receiver accepted")}
}
`
