//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftinterface"
)

func TestURLComponentsURLDirectSymbol(t *testing.T) {
	h, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Skipf("dlopen Foundation: %v", err)
	}
	defer purego.Dlclose(h)

	sym, err := purego.Dlsym(h, "$s10Foundation13URLComponentsV3url10relativeToAA3URLVSgAH_tF")
	if err != nil || sym == 0 {
		t.Fatalf("dlsym URLComponents.url(relativeTo:): %v", err)
	}
}

func urlComponentsURLGenerator(t *testing.T) Generator {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		parent := strings.TrimPrefix(d.ParentType, "Foundation.")
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "URLComponents") {
			decls = append(decls, d)
		} else if parent == "URL" {
			if (d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath") ||
				(d.Kind == swiftinterface.KindVar && d.Name == "absoluteString") {
				decls = append(decls, d)
			}
		} else if parent == "URLComponents" {
			if (d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "string") ||
				(d.Kind == swiftinterface.KindVar && (d.Name == "url" || d.Name == "string" || d.Name == "scheme" || d.Name == "host" || d.Name == "path" || d.Name == "query")) ||
				(d.Kind == swiftinterface.KindFunc && d.Name == "url" && len(d.Params) == 1 && d.Params[0].Label == "relativeTo") {
				decls = append(decls, d)
			}
		}
	}
	return Generator{
		Module:               "Foundation",
		Header:               testHeader("Foundation"),
		MinimumMacOS:         "26.0",
		Library:              "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:                decls,
		Probe:                resolveAll,
		ConformingReceivers:  []string{"URL", "URLComponents"},
		ReceiverInitializers: map[string][]string{"URL": {"fileURLWithPath"}, "URLComponents": {"string"}},
		FailableInitializers: []string{"Foundation.URLComponents.init?(string: Swift.String)"},
	}
}

func generateURLComponentsURLFiles(t *testing.T) map[string][]byte {
	t.Helper()
	g := urlComponentsURLGenerator(t)
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var urlCompReceiver *ReceiverBinding
	for i := range res.Receivers {
		if res.Receivers[i].TypeName == "URLComponents" {
			urlCompReceiver = &res.Receivers[i]
			break
		}
	}
	if urlCompReceiver == nil {
		t.Fatalf("URLComponents receiver not generated, refused: %+v", res.Refused)
	}
	for _, in := range urlCompReceiver.Initializers {
		t.Logf("URLComponents initializer: %s", in.GoName)
	}
	hasMethod := false
	for _, m := range urlCompReceiver.Methods {
		if m.GoName == "UrlRelativeTo" {
			hasMethod = true
			if !m.URLComponentsURL {
				t.Fatalf("UrlRelativeTo method has URLComponentsURL = false")
			}
			break
		}
	}
	if !hasMethod {
		t.Fatalf("URLComponents has no UrlRelativeTo method; methods: %+v, refused: %+v", urlCompReceiver.Methods, res.Refused)
	}

	res.Files["zz_urlcomponents_url_test.go"] = []byte(urlComponentsURLGate)
	return res.Files
}

func TestURLComponentsURLGate(t *testing.T) {
	files := generateURLComponentsURLFiles(t)
	dir := writeTempPackage(t, files)
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestURLComponentsURL", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "url(relativeTo:) complete") {
		t.Fatalf("URLComponents.url(relativeTo:) gate failed: %v\n%s", err, out)
	}
}

func TestURLComponentsURLGateMutants(t *testing.T) {
	decl := swiftinterface.Decl{
		Module:     "Foundation",
		ParentType: "URLComponents",
		ParentKind: swiftinterface.KindStruct,
		Kind:       swiftinterface.KindFunc,
		Name:       "url",
		Params: []swiftinterface.Param{
			{Label: "relativeTo", Name: "base", Type: "Foundation.URL?"},
		},
		Results: []string{"Foundation.URL?"},
	}
	if !urlComponentsURLMethod(&decl) {
		t.Fatal("base decl failed urlComponentsURLMethod")
	}

	cases := []struct {
		name string
		edit func(*swiftinterface.Decl)
	}{
		{"wrong module", func(d *swiftinterface.Decl) { d.Module = "CoreFoundation" }},
		{"wrong parent type", func(d *swiftinterface.Decl) { d.ParentType = "URL" }},
		{"extension scope", func(d *swiftinterface.Decl) { d.Scope = swiftinterface.ScopeExtension }},
		{"frozen parent", func(d *swiftinterface.Decl) { d.ParentFrozen = true }},
		{"generic parent", func(d *swiftinterface.Decl) { d.ParentGeneric = true }},
		{"static func", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"mutating func", func(d *swiftinterface.Decl) { d.IsMutating = true }},
		{"throwing func", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"async func", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"generic params", func(d *swiftinterface.Decl) { d.GenericParams = []swiftinterface.GenericParam{{Name: "T"}} }},
		{"wrong name", func(d *swiftinterface.Decl) { d.Name = "makeURL" }},
		{"wrong param count", func(d *swiftinterface.Decl) { d.Params = nil }},
		{"wrong param label", func(d *swiftinterface.Decl) { d.Params[0].Label = "base" }},
		{"wrong param type", func(d *swiftinterface.Decl) { d.Params[0].Type = "Foundation.URL" }},
		{"inout param", func(d *swiftinterface.Decl) { d.Params[0].InOut = true }},
		{"escaping param", func(d *swiftinterface.Decl) { d.Params[0].Escaping = true }},
		{"wrong result count", func(d *swiftinterface.Decl) { d.Results = nil }},
		{"wrong result type", func(d *swiftinterface.Decl) { d.Results[0] = "Foundation.URL" }},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mutant := decl
			mutant.Params = append([]swiftinterface.Param(nil), decl.Params...)
			mutant.Results = append([]string(nil), decl.Results...)
			c.edit(&mutant)
			if urlComponentsURLMethod(&mutant) {
				t.Errorf("mutant %q passed urlComponentsURLMethod unexpectedly", c.name)
			}
		})
	}
}

const urlComponentsURLGate = `package foundation

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

func TestURLComponentsURL(t *testing.T) {
	requireImage(t)

	// Step 1: Run differential test against native Swift oracle
	swiftSource := ` + "`" + `import Foundation

struct Case: Codable {
	let comp: String
	let base: String?
}

let testCases: [Case] = [
	Case(comp: "https://example.com/alpha/beta?x=1", base: nil),
	Case(comp: "gamma/delta?y=2", base: "/var/root/alpha/"),
	Case(comp: "/absolute/path", base: "/var/root/alpha/"),
	Case(comp: "?onlyquery=true", base: "/var/root/base/"),
	Case(comp: "#fragment", base: "/var/root/base/"),
	Case(comp: "rel", base: "/var/root/"),
]

var results: [String] = []
for tc in testCases {
	let c = URLComponents(string: tc.comp)!
	let b = tc.base != nil ? URL(fileURLWithPath: tc.base!) : nil
	let u = c.url(relativeTo: b)
	results.append(u?.absoluteString ?? "nil")
}

// Invalid syntax: scheme + host + relative path (RFC 3986 violation)
var invalidComp = URLComponents()
invalidComp.scheme = "http"
invalidComp.host = "example.com"
invalidComp.path = "relative"
let invURL = invalidComp.url(relativeTo: nil)
results.append(invURL?.absoluteString ?? "nil")

let data = try! JSONEncoder().encode(results)
print(String(data: data, encoding: .utf8)!)
` + "`" + `

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "oracle.swift")
	binPath := filepath.Join(dir, "oracle")
	if err := os.WriteFile(srcPath, []byte(swiftSource), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("swiftc", srcPath, "-o", binPath).CombinedOutput(); err != nil {
		t.Fatalf("compile oracle: %v\n%s", err, out)
	}
	out, err := exec.Command(binPath).CombinedOutput()
	if err != nil {
		t.Fatalf("run oracle: %v\n%s", err, out)
	}
	var swiftWants []string
	if err := json.Unmarshal(out, &swiftWants); err != nil {
		t.Fatalf("unmarshal oracle output: %v\n%s", err, out)
	}

	type goCase struct {
		comp string
		base string
	}
	goCases := []goCase{
		{comp: "https://example.com/alpha/beta?x=1", base: ""},
		{comp: "gamma/delta?y=2", base: "/var/root/alpha/"},
		{comp: "/absolute/path", base: "/var/root/alpha/"},
		{comp: "?onlyquery=true", base: "/var/root/base/"},
		{comp: "#fragment", base: "/var/root/base/"},
		{comp: "rel", base: "/var/root/"},
	}

	for i, tc := range goCases {
		comp, err := lib.NewURLComponents(tc.comp)
		if err != nil {
			t.Fatalf("row %d: NewURLComponents: %v", i, err)
		}
		var base *URL
		if tc.base != "" {
			b, err := lib.NewURL(strings.TrimPrefix(tc.base, "file://"))
			if err != nil {
				t.Fatalf("row %d: NewURL: %v", i, err)
			}
			base = b
		}
		resURL, err := comp.UrlRelativeTo(base)
		if err != nil {
			t.Errorf("semantic mismatch: row %d: UrlRelativeTo: %v", i, err)
			if base != nil {
				_ = base.Close()
			}
			_ = comp.Close()
			continue
		}
		got := "nil"
		if resURL != nil {
			got, err = resURL.AbsoluteString()
			if err != nil {
				t.Fatalf("row %d: AbsoluteString: %v", i, err)
			}
			_ = resURL.Close()
		}
		if base != nil {
			_ = base.Close()
		}
		_ = comp.Close()

		if got != swiftWants[i] {
			t.Errorf("semantic mismatch: row %d (%q relative to %q): got %q, want %q", i, tc.comp, tc.base, got, swiftWants[i])
		}
	}

	// Invalid components test
	invComp, err := lib.NewURLComponents("http://example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := invComp.SetPath("relative"); err != nil {
		t.Fatal(err)
	}
	invRes, err := invComp.UrlRelativeTo(nil)
	if err != nil {
		t.Errorf("semantic mismatch: invalid comp UrlRelativeTo: %v", err)
	} else if invRes != nil {
		str, _ := invRes.AbsoluteString()
		_ = invRes.Close()
		t.Errorf("semantic mismatch: invalid comp answered non-nil URL: %s", str)
	}
	_ = invComp.Close()

	// Step 2: Handle & receiver lifecycle guards
	var nilComp *URLComponents
	if _, err := nilComp.UrlRelativeTo(nil); !errors.Is(err, swiftcall.ErrClosed) {
		t.Errorf("semantic mismatch: nil receiver err = %v, want ErrClosed", err)
	}

	closedComp, err := lib.NewURLComponents("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := closedComp.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := closedComp.UrlRelativeTo(nil); !errors.Is(err, swiftcall.ErrClosed) {
		t.Errorf("semantic mismatch: closed receiver err = %v, want ErrClosed", err)
	}

	liveComp, err := lib.NewURLComponents("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	defer liveComp.Close()

	closedBase, err := lib.NewURL("/tmp")
	if err != nil {
		t.Fatal(err)
	}
	if err := closedBase.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := liveComp.UrlRelativeTo(closedBase); !errors.Is(err, swiftcall.ErrClosed) {
		t.Errorf("semantic mismatch: closed base err = %v, want ErrClosed", err)
	}

	foreignLib, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	defer foreignLib.Close()
	foreignBase, err := foreignLib.NewURL("/tmp")
	if err != nil {
		t.Fatal(err)
	}
	defer foreignBase.Close()
	if _, err := liveComp.UrlRelativeTo(foreignBase); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Errorf("semantic mismatch: foreign base err = %v, want ErrForeignHandle", err)
	}

	// Step 3: Allocation balance
	h, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(h)
	type statistics struct {
		blocks, padding            uint32
		size, max, allocated uint64
	}
	var stats func(uintptr, *statistics)
	purego.RegisterLibFunc(&stats, h, "malloc_zone_statistics")
	live := func() int {
		runtime.GC()
		var s statistics
		stats(0, &s)
		return int(s.blocks)
	}

	benchComp, err := lib.NewURLComponents("https://example.com/test")
	if err != nil {
		t.Fatal(err)
	}
	defer benchComp.Close()

	const n = 5000
	runLoop := func() {
		for i := 0; i < n; i++ {
			u, err := benchComp.UrlRelativeTo(nil)
			if err != nil {
				t.Fatal(err)
			}
			if u != nil {
				_ = u.Close()
			}
		}
	}
	runLoop() // warmup
	before := live()
	runLoop()
	after := live()
	diff := after - before
	t.Logf("malloc zone blocks diff over %d iterations: %d", n, diff)
	if diff > 100 {
		t.Errorf("semantic mismatch: possible leak: block growth %d over %d iterations", diff, n)
	}

	t.Log("url(relativeTo:) complete")
}
`
