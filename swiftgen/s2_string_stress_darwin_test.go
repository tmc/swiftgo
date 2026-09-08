//go:build darwin && swiftgenmutation

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestS2GeneratedStringStress(t *testing.T) {
	dir := t.TempDir()
	iface := filepath.Join(dir, "stringstress.swiftinterface")
	lib := filepath.Join(dir, "libstringstress.dylib")
	cmd := exec.Command("swiftc", "-O", "-emit-library", "-emit-module", "-emit-module-interface-path", iface, "-enable-library-evolution", "-module-name", "stringstress", "-swift-version", "5", "-o", lib, filepath.Join("..", "swiftclosure", "testdata", "stringstress.swift"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v\n%s", err, out)
	}
	for _, sym := range []string{"_$s12stringstress14getterPressureySiSS_SSS7itF", "_$s12stringstress14setterPressureySiSS_SSS7itF"} {
		out, err := exec.Command("objdump", "-d", "--disassemble-symbols="+sym, lib).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "x27") {
			t.Fatalf("pressure %s: %v\n%s", sym, err, out)
		}
	}
	f, err := os.Open(iface)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	parsed, err := swiftinterface.Parse(f, "stringstress")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	g := Generator{Module: "stringstress", Header: parsed.Header, MinimumMacOS: "26.0", Library: lib, Decls: parsed.Decls, Probe: resolveAll, VoidFuncs: []string{"installGetterA", "installGetterB", "installGetterNull", "installSetterA", "installSetterB", "installSetterNull", "clearGetterA", "clearGetterB", "clearSetterA", "clearSetterB", "foreignSetA", "foreignSetB"}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Decls) != 18 || len(res.Bound) != 18 || len(res.Refused) != 0 {
		t.Fatalf("decls=%d bound=%d refused=%v", len(parsed.Decls), len(res.Bound), res.Refused)
	}
	src := string(res.Files["stringstress.gen.go"])
	for _, want := range []string{"*swiftclosure.EscapingString", "*swiftclosure.EscapingStringArg", "LendEscapingStringFunc", "LendEscapingStringArgFunc"} {
		if !strings.Contains(src, want) {
			t.Fatalf("generated package missing %s", want)
		}
	}
	res.Files["s2_test.go"] = []byte(fmt.Sprintf(`package stringstress
import ("errors";"fmt";"os";"testing")
var cases=[]string{"","ascii","héllø世界","a\x00b","a heap-backed String value that is long enough","changed after install"}
func sum(s string)(n int){for _,b:=range []byte(s){n+=int(b)};return}
func scalar()int{return 2*2+4*3+6*5+8*7+10*11+12*13+14*17}
func th(t *testing.T,h *Handle)int{v,e:=h.SelfThread();if e!=nil{t.Fatal(e)};return v}
func ok(t *testing.T,h *Handle){v,e:=h.ThreadStatus();if e!=nil||v!=0{t.Fatalf("thread status %%d %%v",v,e)}}
func TestS2(t *testing.T){h,e:=Open(%q);if e!=nil{t.Fatal(e)};defer h.Close();arm:=os.Getenv("S2_ARM");if arm=="null"{null(t,h);return};if arm=="getter-mutant"{getterMutant(t,h);return};if arm=="setter-mutant"{setterMutant(t,h);return};full(t,h)}
func full(t *testing.T,h *Handle){home:=th(t,h);ga,gb:="","";var gt int
 a,e:=h.NewCallbackString(func()string{gt=th(t,h);return ga});if e!=nil{t.Fatal(e)};b,e:=h.NewCallbackString(func()string{return gb});if e!=nil{t.Fatal(e)};if e=h.InstallGetterA(a);e!=nil{t.Fatal(e)};if e=h.InstallGetterB(b);e!=nil{t.Fatal(e)}
 for _,v:=range cases{ga,gb=v,"B:"+v;x,e:=h.ForeignGetA();if e!=nil||x!=ga{t.Fatalf("getter A %%q %%v",x,e)};x,e=h.ForeignGetB();if e!=nil||x!=gb{t.Fatalf("getter B %%q %%v",x,e)};ok(t,h)};if gt==0||gt==home{t.Fatalf("getter foreign thread home=%%#x callback=%%#x",home,gt)}
 ga,gb="getter pressure native storage long","getter pressure second native storage long";x,e:=h.GetterPressure("pressure v native storage beyond fifteen","pressure w native storage beyond fifteen",2,4,6,8,10,12,14);want:=2*(sum("pressure v native storage beyond fifteen")+sum("pressure w native storage beyond fifteen"))+sum(ga)+sum(gb)+scalar();if e!=nil||x!=want{t.Fatalf("getter pressure %%d %%v want %%d",x,e,want)}
 before:=ga;if e=a.Close();e!=nil{t.Fatal(e)};rev,e:=h.ForeignGetA();if e!=nil||rev!=""||ga!=before||!errors.Is(a.Err(),ErrCallbackRevoked){t.Fatalf("getter revoked %%q %%v %%q %%v",rev,e,ga,a.Err())};if e=h.ClearGetterA();e!=nil||!a.Destroyed()||b.Destroyed(){t.Fatal("getter clear A")};b.Close();if e=h.ClearGetterB();e!=nil||!b.Destroyed(){t.Fatal("getter clear B")}
 sa,sb:="","";var st int; c,e:=h.NewCallbackStringVoid(func(v string){st=th(t,h);sa=v});if e!=nil{t.Fatal(e)};d,e:=h.NewCallbackStringVoid(func(v string){sb=v});if e!=nil{t.Fatal(e)};h.InstallSetterA(c);h.InstallSetterB(d)
 for _,v:=range cases{sa,sb="","";h.ForeignSetA(v);h.ForeignSetB("B:"+v);if sa!=v||sb!="B:"+v{t.Fatalf("setter %%q %%q",sa,sb)};ok(t,h)};if st==0||st==home{t.Fatalf("setter foreign thread home=%%#x callback=%%#x",home,st)}
 v,w:="setter pressure v native storage beyond fifteen","setter pressure w native storage beyond fifteen";x,e=h.SetterPressure(v,w,2,4,6,8,10,12,14);want=2*(sum(v)+sum(w))+scalar();if e!=nil||x!=want||sa!=v||sb!=w{t.Fatalf("setter pressure %%d %%v %%q %%q",x,e,sa,sb)}
 before=sa;c.Close();h.ForeignSetA("revoked");if sa!=before||!errors.Is(c.Err(),ErrCallbackRevoked){t.Fatalf("setter revoked %%q %%v",sa,c.Err())};if e=h.ClearSetterA();e!=nil||!c.Destroyed()||d.Destroyed(){t.Fatal("setter clear A")};d.Close();if e=h.ClearSetterB();e!=nil||!d.Destroyed(){t.Fatal("setter clear B")}
 fmt.Println("{\"arm\":\"s2-full\",\"status\":\"PASS\",\"foreign\":\"PASS\",\"reentry\":\"PASS\",\"pressure\":\"PASS\",\"setter-owner\":\"UNMEASURED\"}")}
func null(t *testing.T,h *Handle){h.InstallGetterNull();h.InstallSetterNull();for _,v:=range cases{gx,e:=h.ForeignGetA();if e!=nil||gx!=""{t.Fatal("null getter A")};gx,e=h.ForeignGetB();if e!=nil||gx!=""{t.Fatal("null getter B")};if e:=h.ForeignSetA(v);e!=nil{t.Fatal(e)};if e:=h.ForeignSetB("B:"+v);e!=nil{t.Fatal(e)};ok(t,h)};v,w:="pressure v native storage beyond fifteen","pressure w needs native storage beyond fifteen";x,e:=h.GetterPressure(v,w,2,4,6,8,10,12,14);if e!=nil||x!=2*(sum(v)+sum(w))+scalar(){t.Fatal("null getter pressure")};x,e=h.SetterPressure(v,w,2,4,6,8,10,12,14);if e!=nil||x!=2*(sum(v)+sum(w))+scalar(){t.Fatal("null setter pressure")};h.ClearGetterA();h.ClearGetterB();h.ClearSetterA();h.ClearSetterB();fmt.Println("{\"arm\":\"s2-null\",\"status\":\"PASS\",\"go-callbacks\":0,\"foreign-directions\":\"A+B\"}")}
func getterMutant(t *testing.T,h *Handle){a,b:="A","B";ca,_:=h.NewCallbackString(func()string{return a});cb,_:=h.NewCallbackString(func()string{return b});defer ca.Close();defer cb.Close();h.InstallGetterA(cb);h.InstallGetterB(ca);x,_:=h.ForeignGetA();h.ClearGetterA();h.ClearGetterB();fmt.Println("{\"arm\":\"s2-getter-mutant\",\"status\":\"SEMANTIC-FAIL\"}");if x!=a{t.Fatalf("getter mismatch %%q",x)}}
func setterMutant(t *testing.T,h *Handle){var a string;ca,_:=h.NewCallbackStringVoid(func(v string){a=v});cb,_:=h.NewCallbackStringVoid(func(string){});defer ca.Close();defer cb.Close();h.InstallSetterA(cb);h.InstallSetterB(ca);h.ForeignSetA("wrong");h.ClearSetterA();h.ClearSetterB();fmt.Println("{\"arm\":\"s2-setter-mutant\",\"status\":\"SEMANTIC-FAIL\"}");if a!="wrong"{t.Fatalf("setter mismatch %%q",a)}}
`, lib))
	outDir := s0WriteGeneratedPackage(t, res.Files)
	cmd = exec.Command("go", "test", "-run", "^$", ".")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("compile: %v\n%s", e, out)
	}
	for _, arm := range []struct{ name, receipt, fail string }{{"", "\"arm\":\"s2-full\",\"status\":\"PASS\"", ""}, {"null", "\"arm\":\"s2-null\",\"status\":\"PASS\",\"go-callbacks\":0,\"foreign-directions\":\"A+B\"", ""}, {"getter-mutant", "\"arm\":\"s2-getter-mutant\",\"status\":\"SEMANTIC-FAIL\"", "getter mismatch"}, {"setter-mutant", "\"arm\":\"s2-setter-mutant\",\"status\":\"SEMANTIC-FAIL\"", "setter mismatch"}} {
		cmd = exec.Command("go", "test", "-count=1", "-v", "-run", "^TestS2$", "-timeout=45s", ".")
		cmd.Dir = outDir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "S2_ARM="+arm.name)
		out, e := cmd.CombinedOutput()
		if arm.fail == "" && e != nil {
			t.Fatalf("%s: %v\n%s", arm.name, e, out)
		}
		if arm.fail != "" && (e == nil || !strings.Contains(string(out), arm.fail)) {
			t.Fatalf("%s no semantic failure:\n%s", arm.name, out)
		}
		if !strings.Contains(string(out), arm.receipt) {
			t.Fatalf("%s no receipt:\n%s", arm.name, out)
		}
		t.Logf("%s:\n%s", arm.name, out)
	}
}
