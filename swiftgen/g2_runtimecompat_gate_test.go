package swiftgen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The roadmap's section 5.2 runtime-compatibility row requires that every
// generated package's Open enforces the recorded deployment target before it
// loads an image: swiftcall.RequireMacOS must be called before the first
// swiftcall.Open call inside func Open. This gate derives its population from
// the go toolchain — a package is a member iff a file in it declares an Open
// that calls swiftcall.Open — and checks the ordering in each member's syntax.
//
// The map below is empty, and every member is now held to the ordering. It
// once exempted internal/coreaidelegates, on the premise that regenerating it
// needed an SDK interface and a framework image "absent from all reachable
// hosts". That premise expired: tm4sm runs macOS 27, and 27480a2 regenerated
// the package there with the enforcement restored. The exemption's own
// staleness tooth reported itself at ee45be0 — the entry is removed because
// the gate said to remove it, not because anyone judged it obsolete.
//
// Keep the mechanism. An exemption that cannot go stale is how a temporary
// waiver becomes permanent, and this one earned its keep by expiring loudly.

var g2OpenEnforcementExemptions = map[string]string{}

type g2Member struct {
	ImportPath string
	Dir        string
}

// g2Population walks the module's packages with go list and returns every
// package whose non-test sources declare an Open function calling
// swiftcall.Open.
func g2Population(t *testing.T) []g2Member {
	t.Helper()
	cmd := exec.Command("go", "list", "-f", "{{.Dir}}", "github.com/tmc/swiftgo/...")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list module packages: %v: %s", err, out)
	}
	var members []g2Member
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		dir := strings.TrimSpace(line)
		if dir == "" {
			continue
		}
		importPath := g2ImportPath(dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue // not a directory of Go sources
		}
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			ok, err := g2FileDeclaresEnforcedOpen(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("%s: %v", filepath.Join(dir, name), err)
			}
			if ok {
				members = append(members, g2Member{ImportPath: importPath, Dir: dir})
				break
			}
		}
	}
	return members
}

func g2ImportPath(dir string) string {
	cmd := exec.Command("go", "list", "-f", "{{.ImportPath}}", dir)
	out, err := cmd.Output()
	if err != nil {
		return dir
	}
	return strings.TrimSpace(string(out))
}

// g2FileDeclaresEnforcedOpen reports whether the file declares an Open
// function whose body calls swiftcall.Open.
func g2FileDeclaresEnforcedOpen(path string) (bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return false, fmt.Errorf("parse: %w", err)
	}
	found := false
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "Open" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "swiftcall" && sel.Sel.Name == "Open" {
				found = true
			}
			return true
		})
		if found {
			return true, nil
		}
	}
	return false, nil
}

// g2CheckEnforcement runs the ordering assertion over members and returns one
// error per violation. It is exported to the test below as the single place a
// mutation must turn red.
func g2CheckEnforcement(members []g2Member) []error {
	var errs []error
	exempted := make(map[string]bool, len(g2OpenEnforcementExemptions))
	for _, m := range members {
		reason, exemptedPkg := g2OpenEnforcementExemptions[m.ImportPath]
		errs2, err := g2CheckOne(m.Dir, m.ImportPath)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %v", m.ImportPath, err))
			continue
		}
		if len(errs2) != 0 {
			if exemptedPkg {
				exempted[m.ImportPath] = true
				continue
			}
			errs = append(errs, errs2...)
			continue
		}
		if exemptedPkg {
			errs = append(errs, fmt.Errorf("%s: stale exemption: %s", m.ImportPath, reason))
			continue
		}
	}
	_ = exempted
	return errs
}

// g2CheckOne checks every swiftcall.Open-carrying Open declaration in the
// package directory at path.
func g2CheckOne(dir, importPath string) ([]error, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(dir, name)
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "Open" {
				continue
			}
			var requirePos, openPos token.Pos
			hasRequire, hasOpen := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok || id.Name != "swiftcall" {
					return true
				}
				switch sel.Sel.Name {
				case "RequireMacOS":
					if !hasRequire || call.Pos() < requirePos {
						requirePos = call.Pos()
					}
					hasRequire = true
				case "Open":
					if !hasOpen || call.Pos() < openPos {
						openPos = call.Pos()
					}
					hasOpen = true
				}
				return true
			})
			if hasOpen && (!hasRequire || requirePos > openPos) {
				errs = append(errs, fmt.Errorf(
					"%s.%s calls swiftcall.Open without calling swiftcall.RequireMacOS before it; the recorded deployment target must be enforced before the image loads",
					importPath, name))
			}
		}
	}
	return errs, nil
}

// TestG2RuntimeCompatibilityGate requires every generated package's Open to
// enforce the recorded minimum macOS before loading the image.
func TestG2RuntimeCompatibilityGate(t *testing.T) {
	members := g2Population(t)
	if len(members) == 0 {
		t.Fatal("no Open population found; the gate would pass vacuously")
	}
	for _, err := range g2CheckEnforcement(members) {
		t.Error(err)
	}
}

// TestG2RuntimeCompatibilityMutation removes the entire if-RequireMacOS
// statement from a faithful copy of cryptokit's generated Open and requires
// the checker above to go red naming cryptokit — red at its own assertion,
// from a compiling mutation, not a parse failure.
func TestG2RuntimeCompatibilityMutation(t *testing.T) {
	src, err := os.ReadFile("../internal/cryptokit/cryptokit.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	unmutated := t.TempDir()
	if err := os.WriteFile(filepath.Join(unmutated, "cryptokit.gen.go"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	const importPath = "github.com/tmc/swiftgo/internal/cryptokit"

	// Positive control: the unmutated copy passes.
	if errs := g2CheckEnforcement([]g2Member{{ImportPath: importPath, Dir: unmutated}}); len(errs) != 0 {
		t.Fatalf("unmutated copy already fails; RED would not come from the mutation: %v", errs)
	}

	// Splice out the whole if statement whose condition calls
	// swiftcall.RequireMacOS, then re-parse to prove the mutation compiles.
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "cryptokit.gen.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var cutStart, cutEnd int
	ast.Inspect(f, func(n ast.Node) bool {
		stmt, ok := n.(*ast.IfStmt)
		if !ok || cutStart != 0 {
			return true
		}
		callsRequire := false
		ast.Inspect(stmt, func(m ast.Node) bool {
			call, ok := m.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "swiftcall" && sel.Sel.Name == "RequireMacOS" {
				callsRequire = true
			}
			return true
		})
		if callsRequire {
			cutStart = fset.Position(stmt.Pos()).Offset
			cutEnd = fset.Position(stmt.End()).Offset
		}
		return true
	})
	if cutStart == 0 {
		t.Fatal("no RequireMacOS statement found to mutate")
	}
	mutated := append([]byte{}, src[:cutStart]...)
	mutated = append(mutated, src[cutEnd:]...)
	if _, err := parser.ParseFile(token.NewFileSet(), "mutated.go", mutated, 0); err != nil {
		t.Fatalf("mutation does not compile; a build-fail red is a backstop, not this tooth: %v", err)
	}
	mutDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(mutDir, "cryptokit.gen.go"), mutated, 0o644); err != nil {
		t.Fatal(err)
	}

	errs := g2CheckEnforcement([]g2Member{{ImportPath: importPath, Dir: mutDir}})
	red := false
	for _, e := range errs {
		if strings.Contains(e.Error(), importPath) && strings.Contains(e.Error(), "without calling swiftcall.RequireMacOS") {
			red = true
		}
	}
	if !red {
		t.Fatalf("mutation produced %v; want red naming %s for the missing pre-call enforcement", errs, importPath)
	}
}
