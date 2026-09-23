//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestFoundationURLMutatingDirectGate is a focused consumer for the two URL
// mutators whose broader value-chain gate also exercises them. It asserts the
// exact plans here so a passing filesystem differential cannot accidentally
// cover a sibling method.
func TestFoundationURLMutatingDirectGate(t *testing.T) {
	path := foundationInterfacePath(t)
	parsed, err := swiftinterface.ParseModuleFile(path, "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	all := parsed.Decls
	for i := range all {
		all[i].Module = "Foundation"
		swiftinterface.Classify(&all[i], 0)
	}
	var decls []swiftinterface.Decl
	sawStruct, sawInit, sawDelete, sawResolve, sawPath := false, false, false, false, false
	for i := range all {
		d := all[i]
		if d.Kind == swiftinterface.KindStruct && d.Name == "URL" {
			decls = append(decls, d)
			sawStruct = true
			continue
		}
		if d.ParentType != "URL" {
			continue
		}
		switch {
		case d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath":
			decls = append(decls, d)
			sawInit = true
		case d.Kind == swiftinterface.KindFunc && d.Name == "deletePathExtension":
			decls = append(decls, d)
			sawDelete = true
		case d.Kind == swiftinterface.KindFunc && d.Name == "resolveSymlinksInPath":
			decls = append(decls, d)
			sawResolve = true
		case d.Kind == swiftinterface.KindVar && d.Name == "path":
			decls = append(decls, d)
			sawPath = true
		}
	}
	if !sawStruct || !sawInit || !sawDelete || !sawResolve || !sawPath {
		t.Fatalf("selected struct=%v init=%v delete=%v resolve=%v path=%v", sawStruct, sawInit, sawDelete, sawResolve, sawPath)
	}
	g := &Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll, ConformingReceivers: []string{"URL"}, ReceiverInitializers: map[string][]string{"URL": {"fileURLWithPath"}}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Receivers) != 1 {
		t.Fatalf("receivers=%d, want URL", len(res.Receivers))
	}
	r := res.Receivers[0]
	t.Logf("receiver=%s initializer=%+v", r.TypeName, r.Initializers)
	want := map[string]string{"DeletePathExtension": "$s10Foundation3URLV19deletePathExtensionyyF", "ResolveSymlinksInPath": "$s10Foundation3URLV21resolveSymlinksInPathyyF"}
	for name, symbol := range want {
		var found bool
		for _, m := range r.Methods {
			if m.GoName == name {
				found = true
				if m.Symbol != symbol || !m.Mutating {
					t.Fatalf("%s binding=%+v", name, m)
				}
			}
		}
		if !found {
			t.Fatalf("missing %s method in %+v", name, r.Methods)
		}
	}
	files := clonePackageFiles(res.Files)
	files["zz_url_mutating_direct_test.go"] = []byte(urlMutatingDirectChild)
	run := func(fs map[string][]byte) (string, error) {
		dir := writeTempPackage(t, fs)
		cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestURLMutatingDirect$", "-timeout=120s", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run(files)
	t.Log(out)
	if err != nil || !strings.Contains(out, "--- PASS: TestURLMutatingDirect") || strings.Contains(out, "--- SKIP:") {
		t.Fatalf("direct gate: %v\n%s", err, out)
	}
	mut := clonePackageFiles(files)
	src := string(mut["foundation.gen.go"])
	old := "\terr := v.value.Destroy()\n\tv.value = nil\n\treturn err\n}"
	// Discard unpins and drops the Go buffer without running the value
	// witness: the Swift storage leaks, and nothing is left pinned for a
	// finalizer to trip over before the footprint is read.
	new := "\tv.value.Discard()\n\tv.value = nil\n\treturn nil\n}"
	if strings.Count(src, old) != 1 {
		t.Fatalf("Close destroy span count=%d", strings.Count(src, old))
	}
	mut["foundation.gen.go"] = []byte(strings.Replace(src, old, new, 1))
	out, err = run(mut)
	t.Log(out)
	if err == nil || !strings.Contains(out, "close ownership delta") {
		t.Fatalf("release omission was not caught: %v\n%s", err, out)
	}
}

const urlMutatingDirectChild = `package foundation
import (
 "errors"
 "os"
 "path/filepath"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
 "github.com/tmc/swiftgo/swiftgen"
)
func TestURLMutatingDirect(t *testing.T) {
 root:=t.TempDir(); real:=filepath.Join(root,"real"); if err:=os.Mkdir(real,0755);err!=nil{t.Fatal(err)}
 target:=filepath.Join(real,"name.txt"); if err:=os.WriteFile(target,[]byte("x"),0600);err!=nil{t.Fatal(err)}
 link:=filepath.Join(root,"link.txt");if err:=os.Symlink(filepath.Join("real","name.txt"),link);err!=nil{t.Fatal(err)}
 lib,err:=Open(libraryPath);if err!=nil{t.Fatal(err)};defer lib.Close()
 u,err:=lib.NewURL(target);if err!=nil{t.Fatal(err)}
 if err:=u.DeletePathExtension();err!=nil{t.Fatal(err)}
 got,err:=u.Path();if err!=nil{t.Fatal(err)};if got!=filepath.Join(real,"name"){t.Fatalf("delete path=%q",got)}
 if err:=u.Close();err!=nil{t.Fatal(err)}
 u,err=lib.NewURL(link);if err!=nil{t.Fatal(err)}
 if err:=u.ResolveSymlinksInPath();err!=nil{t.Fatal(err)}
 got,err=u.Path();if err!=nil{t.Fatal(err)};if got!=target{t.Fatalf("resolve path=%q want %q",got,target)}
 if err:=u.Close();err!=nil{t.Fatal(err)}
 closed,err:=lib.NewURL(target);if err!=nil{t.Fatal(err)};if err:=closed.Close();err!=nil{t.Fatal(err)}
 if err:=closed.DeletePathExtension();!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed delete=%v",err)}
 if err:=closed.ResolveSymlinksInPath();!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed resolve=%v",err)}
 // The floor over eight windows: one window against zero measures the
 // allocator's own chunked growth as often as it measures a leak.
 failed:=t.Failed()
 floor,per:=swiftgen.Footprint(t,2048,func(n int){for i:=0;i<n;i++ {v,err:=lib.NewURL(target);if err!=nil{t.Fatal(err)};if err:=v.DeletePathExtension();err!=nil{t.Fatal(err)};if err:=v.ResolveSymlinksInPath();err!=nil{t.Fatal(err)};if err:=v.Close();err!=nil{t.Fatal(err)}}})
 if !failed&&t.Failed(){t.Fatalf("close ownership delta: floor=%d windows=%v",floor,per)}
 t.Logf("direct mutating gate: filesystem effects, closed guards, and 2048 ownership cycles pass, floor=%d windows=%v",floor,per)
}
`
