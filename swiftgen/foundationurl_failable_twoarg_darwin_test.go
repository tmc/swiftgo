//go:build darwin && swiftgenmutation

package swiftgen

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestFoundationURLFailableTwoArgOwnership qualifies the exact two-argument
// URL initializer independently of URL.init?(string:). The constructor has a
// String and Bool argument, an indirect Optional<URL> result, and one native
// some/none ownership schedule.
func TestFoundationURLFailableTwoArgOwnership(t *testing.T) {
	path := foundationInterfacePath(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no Foundation interface at %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	t.Logf("interface %s sha256=%s", path, hex.EncodeToString(sum[:]))
	parsed, err := swiftinterface.ParseModuleFile(path, "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	const identity = "Foundation.URL.init?(string: Swift.String, encodingInvalidCharacters: Swift.Bool)"
	var decls []swiftinterface.Decl
	var found bool
	for i := range parsed.Decls {
		d := &parsed.Decls[i]
		d.Module = "Foundation"
		swiftinterface.Classify(d, 0)
		switch {
		case d.Kind == swiftinterface.KindStruct && d.Name == "URL":
			decls = append(decls, *d)
		case d.ParentType == "URL" && d.Kind == swiftinterface.KindInit && declIdentity(d) == identity:
			decls = append(decls, *d)
			found = true
		case d.ParentType == "URL" && d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name]:
			decls = append(decls, *d)
		}
	}
	if !found {
		t.Fatalf("Foundation interface declares no %s", identity)
	}
	g := &Generator{
		Module:               "Foundation",
		Header:               testHeader("Foundation"),
		MinimumMacOS:         "26.0",
		Library:              "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:                decls,
		Probe:                resolveAll,
		ConformingReceivers:  []string{"URL"},
		ReceiverInitializers: map[string][]string{"URL": {"string", "encodingInvalidCharacters"}},
		FailableInitializers: []string{identity},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Receivers) != 1 || len(res.Receivers[0].Initializers) != 1 {
		t.Fatalf("generated receivers=%d initializers=%d", len(res.Receivers), len(res.Receivers[0].Initializers))
	}
	init := res.Receivers[0].Initializers[0]
	const symbol = "$s10Foundation3URLV6string25encodingInvalidCharactersACSgSSh_SbtcfC"
	if init.Symbol != symbol || !init.Failable || len(init.Params) != 2 {
		t.Fatalf("initializer=%+v, want symbol %s and two-arg failable", init, symbol)
	}
	t.Logf("qualified %s as %s", identity, init.GoName)

	files := make(map[string][]byte, len(res.Files)+1)
	for name, content := range res.Files {
		files[name] = content
	}
	files["zz_url_failable_twoarg_test.go"] = []byte(strings.ReplaceAll(urlFailableTwoArgGate, "@CTOR@", init.GoName))
	dir := writeTempPackage(t, files)
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^(TestURLTwoArgDifferential|TestURLTwoArgOwnership)$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	t.Logf("two-arg child output:\n%s", out)
	if err != nil {
		t.Fatalf("two-arg child: %v", err)
	}
	for _, name := range []string{"TestURLTwoArgDifferential", "TestURLTwoArgOwnership"} {
		if !strings.Contains(string(out), "--- PASS: "+name) {
			t.Fatalf("child did not pass %s:\n%s", name, out)
		}
	}
}

const urlFailableTwoArgGate = `package foundation

import (
 "errors"
 "fmt"
 "strings"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
 "github.com/tmc/swiftgo/swiftgen"
)

func TestURLTwoArgDifferential(t *testing.T) {
 requireImage(t)
 var cases []swiftgen.Case
 for _, row := range []struct{text string; encode bool}{
  {"https://example.com/a",false},{"https://example.com/a b",false},{"https://example.com/a b",true},{"http://[",false},{"https://example.com/世界",true},
 } {row:=row; cases=append(cases,swiftgen.Case{Name:fmt.Sprintf("urlTwoArg/%q/%t",row.text,row.encode),Swift:"({ () -> String in guard let v = URL(string: "+fmt.Sprintf("%q",row.text)+", encodingInvalidCharacters: "+fmt.Sprintf("%t",row.encode)+") else { return \"none\" }; return v.absoluteString })()",Go:func()string{v,err:=lib.@CTOR@(row.text,row.encode);if err!=nil {panic(err)};if v==nil{return "none"};defer v.Close();s,err:=v.AbsoluteString();if err!=nil {panic(err)};return s}})}
 swiftgen.Verify(t,swiftgen.Config{Module:"Foundation"},cases)
}

func TestURLTwoArgOwnership(t *testing.T) {
 requireImage(t)
 const n=256
 text:="https://example.com/"+strings.Repeat("a b世界",50)
 // The floor over eight windows, not one window against a fixed bound:
 // ambient allocator growth arrives in chunks larger than n/4. The control
 // leaks each value's Swift storage, not a pinned Go pointer.
 cycle:=func(leak bool){v,err:=lib.@CTOR@(text,true);if err!=nil||v==nil{t.Fatal(err)};if leak{v.value.Discard();return};if err:=v.Close();err!=nil{t.Fatal(err)}}
 swiftgen.Balance(t,4096,func(n int){for range n {cycle(false)}},func(n int){for range n {cycle(true)}})
 for range n {v,err:=lib.@CTOR@("http://[",false);if err!=nil{t.Fatal(err)};if v!=nil{v.Close();t.Fatal("invalid URL returned some")}}
 if _,err:=lib.@CTOR@(text,true);err!=nil{t.Fatal(err)}
 var closed *URL
 v,err:=lib.@CTOR@(text,true);if err!=nil||v==nil{t.Fatal(err)};closed=v;v.Close();if _,err:=closed.AbsoluteString();!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed value: %v",err)}
 h2,err:=Open(libraryPath);if err!=nil{t.Fatal(err)};h2.Close();if _,err:=h2.@CTOR@(text,true);!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed handle: %v",err)}
}
`
