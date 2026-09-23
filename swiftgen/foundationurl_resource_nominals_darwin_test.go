//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestFoundationURLResourceNominalGetters(t *testing.T) {
	f, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{"fileResourceType": true, "fileProtection": true, "ubiquitousItemDownloadingStatus": true, "ubiquitousSharedItemCurrentUserRole": true, "ubiquitousSharedItemCurrentUserPermissions": true, "ubiquitousItemIsSyncPaused": true}
	var ds []swiftinterface.Decl
	for _, d := range f.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Name == "ubiquitousItemIsSyncPaused" {
			d.ExtensionResolved = true
			d.ExtensionModule = "Foundation"
			d.ExtensionNominal = "URLResourceValues"
			d.ManglingModule = "Foundation"
		}
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "URLResourceValues") || d.ParentType == "URL" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" || d.Name == "resourceValues" && !d.IsStatic) || d.ParentType == "URLResourceValues" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 0 || names[d.Name]) || d.Name == "ubiquitousItemIsSyncPaused" {
			ds = append(ds, d)
		}
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: ds, Probe: resolveAll, ConformingReceivers: []string{"URL", "URLResourceValues"}}
	var control swiftinterface.Decl
	for _, d := range ds {
		if d.Name == "fileResourceType" {
			control = d
		}
	}
	if _, ok := g.urlResourceNominalProperty(&control); !ok {
		t.Fatal("control refused")
	}
	for _, tc := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"throwing", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"class", func(d *swiftinterface.Decl) { d.ParentKind = swiftinterface.KindClass }},
		{"frozen", func(d *swiftinterface.Decl) { d.ParentFrozen = true }},
		{"generic", func(d *swiftinterface.Decl) { d.ParentGeneric = true }},
		{"setter", func(d *swiftinterface.Decl) { d.Accessors = []string{"get", "set"} }},
		{"addressor", func(d *swiftinterface.Decl) { d.Accessors = []string{"_read"} }},
		{"extension", func(d *swiftinterface.Decl) { d.Scope = swiftinterface.ScopeExtension }},
		{"foreign-module", func(d *swiftinterface.Decl) { d.ManglingModule = "Other" }},
		{"unknown-module", func(d *swiftinterface.Decl) { d.ManglingModuleUnread = true }},
		{"foreign-type", func(d *swiftinterface.Decl) { d.ParentType = "Other.URLResourceValues" }},
		{"other-property", func(d *swiftinterface.Decl) { d.Name = "anotherProperty" }},
		{"other-result", func(d *swiftinterface.Decl) { d.Results[0] = "Foundation.URLFileProtection?" }},
		{"plain-result", func(d *swiftinterface.Decl) { d.Results[0] = "Foundation.URLFileResourceType" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := control
			d.Results = append([]string(nil), control.Results...)
			tc.change(&d)
			if _, ok := g.urlResourceNominalProperty(&d); ok {
				t.Fatal("unmeasured getter admitted")
			}
		})
	}

	r, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, receiver := range r.Receivers {
		for _, p := range receiver.Properties {
			if p.ImportedRawType != "" {
				seen[p.Name] = true
				if p.Type != "OptionalString" || p.HasSetter || p.GetterPlan.IndirectResult {
					t.Fatalf("property=%+v", p)
				}
			} else if p.Name == "ubiquitousItemIsSyncPaused" {
				seen[p.Name] = true
				if p.Type != "OptionalBool" || p.HasSetter || p.GetterPlan.IndirectResult || p.Getter == "" {
					t.Fatalf("optional bool property=%+v", p)
				}
			}
		}
	}
	if len(seen) != 6 || !seen["fileResourceType"] || !seen["fileProtection"] || !seen["ubiquitousItemDownloadingStatus"] || !seen["ubiquitousSharedItemCurrentUserRole"] || !seen["ubiquitousSharedItemCurrentUserPermissions"] || !seen["ubiquitousItemIsSyncPaused"] {
		t.Fatalf("properties=%v refused=%+v", seen, r.Refused)
	}
	r.Files["resource_nominals_test.go"] = []byte(resourceNominalGate)
	run := func(files map[string][]byte) (string, error) {
		dir := writeTempPackage(t, files)
		cmd := exec.Command("go", "test", "-count=1", "-timeout=360s", "-v", "-run", "^(TestDifferential|TestResourceNominals|ExampleURLResourceValues_.*)$", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run(r.Files)
	t.Log(out)
	if err != nil || !strings.Contains(out, "--- PASS: TestResourceNominals") || !strings.Contains(out, "--- PASS: TestDifferential") || strings.Contains(out, "--- SKIP:") {
		t.Fatalf("native nominal gate: %v", err)
	}
	for _, mutation := range []struct{ name, from, to, want string }{
		{"always-none", "if word == 0 {", "if true {", "Go = "},
		{"omit-imported-release", "defer typ.Destroy(unsafe.Pointer(&word))", "defer func() { _ = unsafe.Pointer(&word) }()", "imported getter ownership leak"},
		{"omit-string-release", "defer s.Release()", "// intentionally omit Swift String release", "imported getter ownership leak"},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			files := make(map[string][]byte)
			for n, d := range r.Files {
				files[n] = append([]byte(nil), d...)
			}
			source := string(files["foundation.gen.go"])
			if strings.Count(source, mutation.from) != 5 {
				t.Fatalf("mutation sites=%d, want 5", strings.Count(source, mutation.from))
			}
			files["foundation.gen.go"] = []byte(strings.ReplaceAll(source, mutation.from, mutation.to))
			out, err := run(files)
			t.Log(out)
			if err == nil || !strings.Contains(out, mutation.want) {
				t.Fatalf("mutant unobserved: %v", err)
			}
		})
	}
}

const resourceNominalGate = `package foundation
import (
 "fmt"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "strings"
 "testing"
 "github.com/tmc/swiftgo/internal/dl"
 "github.com/tmc/swiftgo/swiftgen"
)
func TestResourceNominals(t *testing.T) {
 requireImage(t)
 dir,err:=os.MkdirTemp(os.Getenv("TMPDIR"),"url-resource-nominal-");if err!=nil {t.Fatal(err)};defer os.RemoveAll(dir)
 file:=filepath.Join(dir,"file");if err:=os.WriteFile(file,[]byte("data"),0600);err!=nil {t.Fatal(err)}
 read:=func(path string)string {
  u,err:=lib.NewURL(path);if err!=nil {panic(err)}
  v,err:=u.ResourceValues([]string{"NSURLFileResourceTypeKey","NSURLFileProtectionKey","NSURLUbiquitousItemIsSyncPausedKey"});u.Close();if err!=nil {panic(err)}
  a,err:=v.FileResourceType();if err!=nil {panic(err)};b,err:=v.FileProtection();if err!=nil {panic(err)};c,err:=v.UbiquitousItemIsSyncPaused();if err!=nil {panic(err)}
  if !a.Some {t.Error("fileResourceType has no some witness")};if path==file&&!b.Some {t.Error("fileProtection has no some witness")}
  if err:=v.Close();err!=nil {panic(err)}
  if _,err:=v.FileResourceType();err==nil {t.Error("closed resource values accepted")}
  if !a.Some {a.Value="nil"};if !b.Some {b.Value="nil"};pause:="nil";if c.Some {if c.Value {pause="true"} else {pause="false"}};return a.Value+"|"+b.Value+"|"+pause
 }
 var cases []swiftgen.Case
 for _,path:=range []string{dir,file} {path:=path;expr:="({ () -> String in let v = try! URL(fileURLWithPath: "+strconv.Quote(path)+").resourceValues(forKeys: [.fileResourceTypeKey,.fileProtectionKey,.ubiquitousItemIsSyncPausedKey]); return (v.fileResourceType?.rawValue ?? \"nil\") + \"|\" + (v.fileProtection?.rawValue ?? \"nil\") + \"|\" + (v.ubiquitousItemIsSyncPaused.map { $0 ? \"true\" : \"false\" } ?? \"nil\") })()";cases=append(cases,swiftgen.Case{Name:"resourceNominals/"+filepath.Base(path),Swift:expr,Go:func()string{return read(path)}})}
 swiftgen.Verify(t,swiftgen.Config{Module:"Foundation"},cases)
 v,err:=lib.NewURLResourceValues();if err!=nil {t.Fatal(err)};defer v.Close()
 for _,get:=range []func()(OptionalString,error){v.FileResourceType,v.FileProtection,v.UbiquitousItemDownloadingStatus,v.UbiquitousSharedItemCurrentUserRole,v.UbiquitousSharedItemCurrentUserPermissions} {got,err:=get();if err!=nil||got.Some {t.Fatalf("empty resource values: %v %v",got,err)}};if got,err:=v.UbiquitousItemIsSyncPaused();err!=nil||got.Some {t.Fatalf("empty sync-paused value: %v %v",got,err)}
 // These direct Swift factories provide heap-backed +1 imported results.
 // They qualify the common decoder's ownership; filesystem calls above
 // independently qualify the actual Foundation getter symbols and self.
 const source="import Foundation\npublic func fileTypeSome() -> URLFileResourceType? { URLFileResourceType(rawValue: String(repeating: \"type-世界-\\u{0}-\", count: 4)) }\npublic func protectionSome() -> URLFileProtection? { URLFileProtection(rawValue: String(repeating: \"protection-世界-\\u{0}-\", count: 4)) }\npublic func statusSome() -> URLUbiquitousItemDownloadingStatus? { .current }\npublic func roleSome() -> URLUbiquitousSharedItemRole? { .owner }\npublic func permsSome() -> URLUbiquitousSharedItemPermissions? { .readWrite }\npublic func pausedSome(_ v: URLResourceValues) -> Bool? { true }\n"
 src:=filepath.Join(dir,"factory.swift");if err:=os.WriteFile(src,[]byte(source),0600);err!=nil {t.Fatal(err)}
 dylib:=filepath.Join(dir,"libnominalprobe.dylib");cmd:=exec.Command("swiftc","-emit-library","-module-name","nominalprobe",src,"-o",dylib);if out,err:=cmd.CombinedOutput();err!=nil {t.Fatalf("factory compile: %v\n%s",err,out)}
 h,err:=dl.Dlopen(dylib,dl.RTLD_NOW|dl.RTLD_GLOBAL);if err!=nil {t.Fatal(err)}
 nm:=exec.Command("nm","-g",dylib);symbols,err:=nm.CombinedOutput();if err!=nil {t.Fatal(err)}
 find:=func(name string)uintptr {for _,line:=range strings.Split(string(symbols),"\n") {fields:=strings.Fields(line);if len(fields)==3&&strings.Contains(fields[2],name){p,err:=dl.Dlsym(h,strings.TrimPrefix(fields[2],"_"));if err!=nil {t.Fatal(err)};return p}};t.Fatalf("missing factory %s",name);return 0}
 oldType,oldProtection:=lib.symURLResourceValuesFileResourceTypeGetter,lib.symURLResourceValuesFileProtectionGetter
 oldStatus,oldRole,oldPerms:=lib.symURLResourceValuesUbiquitousItemDownloadingStatusGetter,lib.symURLResourceValuesUbiquitousSharedItemCurrentUserRoleGetter,lib.symURLResourceValuesUbiquitousSharedItemCurrentUserPermissionsGetter
 oldPaused:=lib.symURLResourceValuesUbiquitousItemIsSyncPausedGetter
 lib.symURLResourceValuesFileResourceTypeGetter=find("12fileTypeSome")
 lib.symURLResourceValuesFileProtectionGetter=find("14protectionSome")
 lib.symURLResourceValuesUbiquitousItemDownloadingStatusGetter=find("10statusSome")
 lib.symURLResourceValuesUbiquitousSharedItemCurrentUserRoleGetter=find("8roleSome")
 lib.symURLResourceValuesUbiquitousSharedItemCurrentUserPermissionsGetter=find("9permsSome")
 lib.symURLResourceValuesUbiquitousItemIsSyncPausedGetter=find("10pausedSome")
 defer func(){lib.symURLResourceValuesFileResourceTypeGetter=oldType;lib.symURLResourceValuesFileProtectionGetter=oldProtection;lib.symURLResourceValuesUbiquitousItemDownloadingStatusGetter=oldStatus;lib.symURLResourceValuesUbiquitousSharedItemCurrentUserRoleGetter=oldRole;lib.symURLResourceValuesUbiquitousSharedItemCurrentUserPermissionsGetter=oldPerms;lib.symURLResourceValuesUbiquitousItemIsSyncPausedGetter=oldPaused}()
 for _,tc:=range []struct{name,want string;get func()(OptionalString,error)}{
  {"fileResourceType",strings.Repeat("type-世界-\x00-",4),v.FileResourceType},
  {"fileProtection",strings.Repeat("protection-世界-\x00-",4),v.FileProtection},
  {"ubiquitousItemDownloadingStatus","NSURLUbiquitousItemDownloadingStatusCurrent",v.UbiquitousItemDownloadingStatus},
  {"ubiquitousSharedItemCurrentUserRole","NSURLUbiquitousSharedItemRoleOwner",v.UbiquitousSharedItemCurrentUserRole},
  {"ubiquitousSharedItemCurrentUserPermissions","NSURLUbiquitousSharedItemPermissionsReadWrite",v.UbiquitousSharedItemCurrentUserPermissions},
 } {
  for i:=0;i<8;i++ {got,err:=tc.get();if err!=nil||!got.Some||got.Value!=tc.want {t.Fatalf("factory %s=%q %v, want %q",tc.name,got.Value,err,tc.want)}}
  // The floor over eight windows: one window against a fixed bound
  // measures the allocator's own chunked growth as often as a leak.
  failed:=t.Failed()
  floor,per:=swiftgen.Footprint(t,2048,func(n int){for i:=0;i<n;i++ {got,err:=tc.get();if err!=nil||got.Value!=tc.want {t.Fatal("factory lifetime mismatch")}}})
  t.Logf("%s imported getter balanced floor: %d windows=%v",tc.name,floor,per)
  if !failed&&t.Failed() {t.Fatalf("imported getter ownership leak: floor=%d windows=%v",floor,per)}
 }
 for i:=0;i<8;i++ {got,err:=v.UbiquitousItemIsSyncPaused();if err!=nil||!got.Some||!got.Value {t.Fatalf("factory paused=%v %v",got,err)}}
 failed:=t.Failed()
 floor,per:=swiftgen.Footprint(t,2048,func(n int){for i:=0;i<n;i++ {got,err:=v.UbiquitousItemIsSyncPaused();if err!=nil||!got.Some||!got.Value {t.Fatal("factory paused lifetime mismatch")}}})
 t.Logf("ubiquitousItemIsSyncPaused balanced floor: %d windows=%v",floor,per)
 if !failed&&t.Failed() {t.Fatalf("optional bool getter ownership leak: floor=%d windows=%v",floor,per)}
}
func ExampleURLResourceValues_FileResourceType() {
 v,err:=lib.NewURLResourceValues();if err!=nil {panic(err)};defer v.Close()
 raw,err:=v.FileResourceType();if err!=nil {panic(err)}
 fmt.Println(raw)
 // Output: nil
}
func ExampleURLResourceValues_FileProtection() {
 v,err:=lib.NewURLResourceValues();if err!=nil {panic(err)};defer v.Close()
 raw,err:=v.FileProtection();if err!=nil {panic(err)}
 fmt.Println(raw)
 // Output: nil
}

`
