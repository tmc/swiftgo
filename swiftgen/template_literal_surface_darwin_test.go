//go:build darwin && arm64

package swiftgen

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestURLTemplateLiteralSurface checks the whole generated package under both
// default and shipped initializer policy. A receiver replacing an owned-only
// wrapper must keep the old observations and every previously accepted symbol.
func TestURLTemplateLiteralSurface(t *testing.T) {
	var config struct {
		FailableInitializers []string `json:"failableinits"`
	}
	configData, e := os.ReadFile("../example/localefacts/internal/foundation/swiftgen.json")
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(configData, &config); e != nil {
		t.Fatal(e)
	}
	for _, policy := range []struct {
		name  string
		inits []string
	}{{"default", nil}, {"shipped", config.FailableInitializers}} {
		t.Run(policy.name, func(t *testing.T) {
			generate := func(before bool) (*Result, Generator) {
				g, ok := blockerGenerator(foundationInterface(t), "Foundation")
				if !ok {
					t.Fatal("generator unavailable")
				}
				g.FailableInitializers = policy.inits
				fired := 0
				for i := range g.Decls {
					d := &g.Decls[i]
					if declIdentity(d) != templateLiteralIdentity {
						continue
					}
					fired++
					if before {
						d.ExtensionResolved = false
						d.ExtensionResolutionWhy = "extension has conformance"
						d.Verdict = ""
						d.Reason = ""
						swiftinterface.Classify(d, 0)
					}
				}
				if fired != 1 {
					t.Fatalf("target guard%d", fired)
				}
				r, e := g.Generate()
				if e != nil {
					t.Fatal(e)
				}
				return r, g
			}
			before, bg := generate(true)
			after, ag := generate(false)
			accepted := func(r *Result) map[string][]string {
				m := map[string][]string{}
				for _, a := range r.Accepted {
					m[a.Identity] = a.Symbols
				}
				return m
			}
			a, b := accepted(before), accepted(after)
			var gains []string
			for id, syms := range a {
				if got, ok := b[id]; !ok {
					t.Fatalf("accepted identity lost %s", id)
				} else if strings.Join(syms, "\x00") != strings.Join(got, "\x00") {
					t.Fatalf("accepted symbol changed %s: %v -> %v", id, syms, got)
				}
			}
			for id := range b {
				if _, ok := a[id]; !ok {
					gains = append(gains, id)
				}
			}
			sort.Strings(gains)
			want := []string{"Foundation.URL.Template.Value.hash:into=Swift.Hasher#true", templateLiteralIdentity}
			if strings.Join(gains, "\n") != strings.Join(want, "\n") {
				t.Fatalf("gained identities %v want%v", gains, want)
			}
			surface := func(r *Result) map[string]string {
				m := map[string]string{}
				for n, data := range r.Files {
					if !strings.HasSuffix(n, ".gen.go") {
						continue
					}
					f, e := parser.ParseFile(token.NewFileSet(), n, data, 0)
					if e != nil {
						t.Fatal(e)
					}
					for _, d := range f.Decls {
						fn, ok := d.(*ast.FuncDecl)
						if !ok || !fn.Name.IsExported() {
							continue
						}
						name := fn.Name.Name
						if fn.Recv != nil {
							typ := fn.Recv.List[0].Type
							if star, ok := typ.(*ast.StarExpr); ok {
								typ = star.X
							}
							id, ok := typ.(*ast.Ident)
							if !ok {
								t.Fatalf("receiver shape %T", typ)
							}
							name = id.Name + "." + name
						}
						var signature bytes.Buffer
						if e := format.Node(&signature, token.NewFileSet(), fn.Type); e != nil {
							t.Fatal(e)
						}
						m[name] = signature.String()
					}
				}
				return m
			}
			old, new := surface(before), surface(after)
			for name := range old {
				if got, ok := new[name]; !ok {
					t.Fatalf("public method lost %s", name)
				} else if got != old[name] {
					t.Fatalf("public signature changed %s: %s -> %s", name, old[name], got)
				}
			}
			for _, name := range []string{"URLTemplateValue.Size", "URLTemplateValue.StorageBytes", "Handle.URLTemplateValueText", "Handle.NewURLTemplateValue"} {
				if _, ok := new[name]; !ok {
					t.Fatalf("public method absent %s", name)
				}
			}
			first := func(r *Result) map[string]int {
				m := map[string]int{}
				for _, x := range r.Refused {
					m[x.Reason]++
				}
				return m
			}
			receiver := func(r *Result) map[string]int {
				m := map[string]int{}
				for _, x := range r.Refused {
					for _, why := range x.ReceiverReasons {
						m[why]++
					}
				}
				return m
			}
			result := map[string]any{"gained": gains, "lost": []string{}, "changed_symbols": []string{}, "first_baseline": first(before), "first_candidate": first(after), "receiver_baseline": receiver(before), "receiver_candidate": receiver(after)}
			// Optional evidence output is a receipt, not a pin this test updates.
			if dir := os.Getenv("SWIFTGEN_TEMPLATE_RECEIPTS"); dir != "" {
				bytes, e := json.MarshalIndent(result, "", "  ")
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(dir+"/"+policy.name+"-surface.json", bytes, 0600); e != nil {
					t.Fatal(e)
				}
			}
			t.Logf("policy%s accepted%d->%d gained%v public baseline%d candidate%d all previous symbols unchanged, URL real+1", policy.name, len(before.Accepted), len(after.Accepted), gains, len(old), len(new))
			_ = bg
			_ = ag
		})
	}
}
