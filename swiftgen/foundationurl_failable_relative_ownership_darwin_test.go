//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestFoundationURLFailableRelativeToOwnership adds the retained-value gate
// to the existing symbol/mangler and differential controls for
// URL.init?(string:relativeTo:).
func TestFoundationURLFailableRelativeToOwnership(t *testing.T) {
	res, files := generateFoundationURLRelativeToPackage(t, failableRelativeToIdentity, []string{"string", "relativeTo"}, true)
	if len(res.Receivers) != 1 || len(res.Receivers[0].Initializers) != 1 {
		t.Fatalf("generated receivers=%d initializers=%d", len(res.Receivers), len(res.Receivers[0].Initializers))
	}
	init := res.Receivers[0].Initializers[0]
	const symbol = "$s10Foundation3URLV6string10relativeToACSgSSh_AFhtcfC"
	if init.Symbol != symbol || !init.Failable || init.Plan.Args[1].Reg != 2 {
		t.Fatalf("initializer=%+v, want symbol %s and relativeTo in x2", init, symbol)
	}
	files["zz_url_failable_relative_ownership_test.go"] = []byte(strings.ReplaceAll(urlFailableRelativeOwnershipGate, "@CTOR@", init.GoName))
	dir := writeTempPackage(t, files)
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^(TestDifferential|TestURLFailableRelativeOwnership)$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	t.Logf("relative failable child output:\n%s", out)
	if err != nil {
		t.Fatalf("relative failable child: %v", err)
	}
	for _, name := range []string{"TestDifferential", "TestURLFailableRelativeOwnership"} {
		if !strings.Contains(string(out), "--- PASS: "+name) {
			t.Fatalf("child did not pass %s:\n%s", name, out)
		}
	}
}

const urlFailableRelativeOwnershipGate = `package foundation

import (
 "errors"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
 "github.com/tmc/swiftgo/swiftgen"
)

func TestURLFailableRelativeOwnership(t *testing.T) {
 requireImage(t)
 const n=256
 base,err:=lib.@CTOR@( "/base/", nil);if err!=nil||base==nil{t.Fatal(err)}
 if got,err:=base.AbsoluteString();err!=nil||got!="/base/"{t.Fatalf("base=%q: %v",got,err)}
 for _,text:=range []string{"child","nested/path","https://example.com/a"} {v,err:=lib.@CTOR@(text,base);if err!=nil||v==nil{t.Fatal(err)};if _,err:=v.AbsoluteString();err!=nil{t.Fatal(err)};if err:=v.Close();err!=nil{t.Fatal(err)}}
 // The floor over eight windows, not one window against a fixed bound:
 // ambient allocator growth arrives in chunks larger than n/4. The control
 // leaks each value's Swift storage, not a pinned Go pointer.
 cycle:=func(leak bool){v,err:=lib.@CTOR@( "child",base);if err!=nil||v==nil{t.Fatal(err)};if leak{v.value.Discard();return};if err:=v.Close();err!=nil{t.Fatal(err)}}
 swiftgen.Balance(t,4096,func(n int){for range n {cycle(false)}},func(n int){for range n {cycle(true)}})
 for range n {v,err:=lib.@CTOR@( "child",nil);if err!=nil||v==nil{t.Fatal(err)};v.Close()}
 v,err:=lib.@CTOR@( "child",base);if err!=nil||v==nil{t.Fatal(err)};v.Close();if _,err:=v.AbsoluteString();!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed result: %v",err)}
 if err:=base.Close();err!=nil{t.Fatal(err)}
 if _,err:=lib.@CTOR@( "child",base);!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed base accepted: %v",err)}
 other,err:=Open(libraryPath);if err!=nil{t.Fatal(err)};defer other.Close();foreign,err:=other.@CTOR@( "/other/",nil);if err!=nil||foreign==nil{t.Fatal(err)};defer foreign.Close();if _,err:=lib.@CTOR@( "child",foreign);!errors.Is(err,swiftcall.ErrForeignHandle){t.Fatalf("foreign base accepted: %v",err)}
}
`
