// Copyright 2026 The swiftgo Authors. All rights reserved.

//go:build darwin

package swiftgen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestFoundationReceiverCoverage is a report over every receiver emitted by
// the Foundation fixture. It deliberately does not fail on uncovered members:
// the table is measurement for roadmap selection, not an admission policy.
// Caller attribution uses the generated function return types, rather than
// guessing constructor names.
//
// A member counts as compared for the receiver whose value the differential
// actually calls it on: a builder chain such as
// NewURLParseStrategy().Scheme(...) credits Scheme to URLParseStrategy, and a
// value handed back through a helper's func-typed parameter is typed by that
// parameter. Before this, members were credited by a New<Name> prefix on the
// helper, which credited nothing to URLParseStrategy and credited
// LocaleLanguage with LocaleLanguageCode's HashValue.
//
// A receiver that binds only Close is still allowed an empty population, but
// only if some differential row builds one and closes it; otherwise it is a
// lent argument no row varies, and the test fails.
func TestFoundationReceiverCoverage(t *testing.T) {
	const generated = "../example/localefacts/internal/foundation/foundation.gen.go"
	const differential = "../example/localefacts/internal/foundation/foundation.gen_test.go"
	names := receiverCoverageNames(t, generated)
	type row struct {
		name            string
		bound, compared int
		gaps            []string
		callers         map[string]bool
	}
	var rows []row
	var totalBound, totalCompared, totalGaps int
	returnTypes := receiverCoverageReturnTypes(t, generated)
	reached := receiverCoverageCompared(t, generated, differential)
	for _, name := range names {
		bound := receiverCoverageBound(t, generated, name)
		compared := map[string]bool{}
		for member := range reached[name] {
			compared[member] = true
		}
		callers := map[string]bool{}
		for _, root := range []string{".", "../example/localefacts/internal/foundation"} {
			for member := range receiverCoverageRepoCalls(t, root, name, returnTypes) {
				callers[member] = true
			}
		}
		var gaps []string
		// compared is the set of bound members that the differential actually
		// exercised. Keep the populations identical before reporting totals.
		for member := range compared {
			if !bound[member] {
				delete(compared, member)
			}
		}
		for member := range bound {
			if !compared[member] {
				gaps = append(gaps, member)
			}
		}
		sort.Strings(gaps)
		rows = append(rows, row{name, len(bound), len(compared), gaps, callers})
		totalBound += len(bound)
		totalCompared += len(compared)
		totalGaps += len(gaps)
	}
	sort.Slice(rows, func(i, j int) bool {
		uncalled := func(r row) int {
			n := 0
			for _, member := range r.gaps {
				if !r.callers[member] {
					n++
				}
			}
			return n
		}
		if uncalled(rows[i]) != uncalled(rows[j]) {
			return uncalled(rows[i]) > uncalled(rows[j])
		}
		if len(rows[i].gaps) != len(rows[j].gaps) {
			return len(rows[i].gaps) > len(rows[j].gaps)
		}
		return rows[i].name < rows[j].name
	})
	if len(rows) == 0 || totalBound < 50 || totalCompared < 20 {
		t.Fatalf("coverage population too small: receivers=%d bound=%d compared=%d", len(rows), totalBound, totalCompared)
	}
	if totalBound-totalCompared != totalGaps {
		t.Fatalf("coverage totals inconsistent: bound=%d compared=%d gaps=%d", totalBound, totalCompared, totalGaps)
	}
	for _, r := range rows {
		if r.bound == 0 {
			// A value built only to be lent to a builder, such as
			// URL.ParseStrategy's ComponentParseStrategy, binds Close
			// and nothing else: there is no member to compare. What
			// there is to check is that the differential builds one
			// and hands it back -- a lent value no row reaches is an
			// argument no row varies, and that is not an empty
			// population but an untested one.
			if receiverCoverageHasClose(t, generated, r.name) {
				if !reached[r.name]["Close"] {
					t.Fatalf("coverage receiver=%s binds only Close, and no differential row builds and closes one", r.name)
				}
				t.Logf("coverage receiver=%s binds only Close; the differential builds and closes it", r.name)
				continue
			}
			t.Fatalf("coverage receiver=%s has empty bound population", r.name)
		}
		var gaps []string
		uncalled := 0
		for _, member := range r.gaps {
			status := "none"
			if r.callers[member] {
				status = "called"
			} else {
				uncalled++
			}
			gaps = append(gaps, member+"("+status+")")
		}
		t.Logf("coverage receiver=%s bound=%d compared=%d uncovered=%d uncalled=%d gaps=%s", r.name, r.bound, r.compared, len(r.gaps), uncalled, strings.Join(gaps, ","))
	}
	zeroCompared := 0
	for _, r := range rows {
		if r.compared == 0 {
			zeroCompared++
		}
	}
	t.Logf("coverage table: receivers=%d bound=%d compared=%d uncovered=%d zero-compared=%d", len(rows), totalBound, totalCompared, totalGaps, zeroCompared)
}

// TestReceiverCoverageAttribution pins the typing rule the coverage table
// rests on. A URL.ParseStrategy is reachable only as the result of a builder
// called on another one, so a rule that types values by constructor name
// counted it compared=0. The same rule credited LocaleLanguage with the
// members of LocaleLanguageCode, because one name is a prefix of the other.
func TestReceiverCoverageAttribution(t *testing.T) {
	const generated = `package p
type Handle struct{}
type Strategy struct{}
type Component struct{}
type LocaleLanguage struct{}
type LocaleLanguageCode struct{}
func (lib *Handle) NewStrategy() (*Strategy, error)
func (lib *Handle) NewComponent() (*Component, error)
func (lib *Handle) NewLocaleLanguageCode() (*LocaleLanguageCode, error)
func (v *Strategy) Scheme(c *Component) (*Strategy, error)
func (v *Strategy) Parse(s string) (string, error)
func (v *Strategy) Format() (string, error)
func (v *Strategy) Inner() (string, error)
func (v *Component) Close() error
func (v *Component) Reset() error
func (v *LocaleLanguageCode) HashValue() (int, error)
func (v *LocaleLanguage) HashValue() (int, error)
`
	const differential = `package p
func chain() {
	base, _ := lib.NewStrategy()
	c, _ := lib.NewComponent()
	defer c.Close()
	v, _ := base.Scheme(c)
	v.Parse("chain")
}
func param(build func() (*Strategy, error)) {
	v, _ := build()
	v.Format()
}
func prefix() {
	v, _ := lib.NewLocaleLanguageCode()
	v.HashValue()
}
func shadow() {
	v, _ := lib.NewComponent()
	func() {
		v, _ := lib.NewStrategy()
		v.Inner()
	}()
	v.Reset()
}
`
	sigs := receiverCoverageSignatures(receiverCoverageParse(t, "generated.go", []byte(generated)))
	got := receiverCoverageAST(receiverCoverageParse(t, "differential_test.go", []byte(differential)), sigs)
	want := map[string][]string{
		"Handle":             {"NewComponent", "NewLocaleLanguageCode", "NewStrategy"},
		"Strategy":           {"Format", "Inner", "Parse", "Scheme"},
		"Component":          {"Close", "Reset"},
		"LocaleLanguageCode": {"HashValue"},
	}
	for _, name := range []string{"Handle", "Strategy", "Component", "LocaleLanguage", "LocaleLanguageCode"} {
		var members []string
		for m := range got[name] {
			members = append(members, m)
		}
		sort.Strings(members)
		if strings.Join(members, ",") != strings.Join(want[name], ",") {
			t.Errorf("%s compared %v, want %v", name, members, want[name])
		}
	}
}

func receiverCoverageNames(t *testing.T, path string) []string {
	t.Helper()
	file := receiverCoverageParse(t, path, nil)
	seen := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		id, ok := star.X.(*ast.Ident)
		if ok {
			seen[id.Name] = true
		}
	}
	var out []string
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func receiverCoverageBound(t *testing.T, path, name string) map[string]bool {
	t.Helper()
	file := receiverCoverageParse(t, path, nil)
	out := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		id, ok := star.X.(*ast.Ident)
		if !ok || id.Name != name || !fn.Name.IsExported() || fn.Name.Name == "Close" {
			continue
		}
		out[fn.Name.Name] = true
	}
	return out
}

// receiverCoverageHasClose reports whether name has a Close method, the one
// exported member receiverCoverageBound leaves out.
func receiverCoverageHasClose(t *testing.T, path, name string) bool {
	t.Helper()
	file := receiverCoverageParse(t, path, nil)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 || fn.Name.Name != "Close" {
			continue
		}
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		if id, ok := star.X.(*ast.Ident); ok && id.Name == name {
			return true
		}
	}
	return false
}

// receiverCoverageCompared answers, per receiver type, the members the
// differential calls on a value of that type. A value is typed by where it
// came from, not by what it is named: a Handle constructor, a method of
// another typed value -- the builder chain base.Scheme(option) that is the
// only way a URL.ParseStrategy is reached -- or a parameter, including a
// func parameter that answers one. Each function literal is its own scope,
// because the differential reuses v and u for different types row by row.
func receiverCoverageCompared(t *testing.T, generated, differential string) map[string]map[string]bool {
	t.Helper()
	sigs := receiverCoverageSignatures(receiverCoverageParse(t, generated, nil))
	file := receiverCoverageParse(t, differential, nil)
	for k, v := range receiverCoverageSignatures(file) {
		if _, ok := sigs[k]; !ok {
			sigs[k] = v
		}
	}
	return receiverCoverageAST(file, sigs)
}

// receiverCoverageSignatures maps "Recv.Method", or ".Func" for a function,
// to the receiver type named by its first *T result.
func receiverCoverageSignatures(file *ast.File) map[string]string {
	out := map[string]string{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Type.Results == nil {
			continue
		}
		result := ""
		for _, field := range fn.Type.Results.List {
			if name := receiverCoveragePointee(field.Type); name != "" {
				result = name
				break
			}
		}
		if result == "" {
			continue
		}
		recv := ""
		if fn.Recv != nil && len(fn.Recv.List) == 1 {
			recv = receiverCoveragePointee(fn.Recv.List[0].Type)
		}
		out[recv+"."+fn.Name.Name] = result
	}
	return out
}

// receiverCoveragePointee answers T for *T and "" for anything else.
func receiverCoveragePointee(e ast.Expr) string {
	star, ok := e.(*ast.StarExpr)
	if !ok {
		return ""
	}
	if id, ok := star.X.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// receiverCoverageAST attributes every x.M(...) call in file to the type of
// x. A func-typed binding is recorded as "func:T", so calling it answers T.
func receiverCoverageAST(file *ast.File, sigs map[string]string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	typeOf := func(env map[string]string, call *ast.CallExpr) string {
		switch fun := call.Fun.(type) {
		case *ast.SelectorExpr:
			if x, ok := fun.X.(*ast.Ident); ok {
				if recv := env[x.Name]; recv != "" && !strings.HasPrefix(recv, "func:") {
					return sigs[recv+"."+fun.Sel.Name]
				}
			}
		case *ast.Ident:
			if bound := env[fun.Name]; strings.HasPrefix(bound, "func:") {
				return strings.TrimPrefix(bound, "func:")
			}
			return sigs["."+fun.Name]
		}
		return ""
	}
	bind := func(env map[string]string, names []*ast.Ident, typ ast.Expr) {
		kind := receiverCoveragePointee(typ)
		if ft, ok := typ.(*ast.FuncType); ok && ft.Results != nil && len(ft.Results.List) > 0 {
			if r := receiverCoveragePointee(ft.Results.List[0].Type); r != "" {
				kind = "func:" + r
			}
		}
		for _, n := range names {
			if kind == "" {
				delete(env, n.Name)
			} else {
				env[n.Name] = kind
			}
		}
	}
	var scope func(ftype *ast.FuncType, body *ast.BlockStmt, outer map[string]string)
	scope = func(ftype *ast.FuncType, body *ast.BlockStmt, outer map[string]string) {
		env := map[string]string{}
		for k, v := range outer {
			env[k] = v
		}
		if ftype != nil && ftype.Params != nil {
			for _, field := range ftype.Params.List {
				bind(env, field.Names, field.Type)
			}
		}
		var visit func(n ast.Node) bool
		visit = func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				scope(n.Type, n.Body, env)
				return false
			case *ast.ValueSpec:
				if n.Type != nil {
					bind(env, n.Names, n.Type)
				}
			case *ast.AssignStmt:
				if len(n.Rhs) != 1 || len(n.Lhs) == 0 {
					return true
				}
				id, ok := n.Lhs[0].(*ast.Ident)
				if !ok || id.Name == "_" {
					return true
				}
				kind := ""
				switch rhs := n.Rhs[0].(type) {
				case *ast.CallExpr:
					kind = typeOf(env, rhs)
				case *ast.Ident:
					kind = env[rhs.Name]
				}
				// The right side is attributed under the bindings it
				// was written against, before v, err := v.M() rebinds v.
				ast.Inspect(n.Rhs[0], visit)
				if kind != "" {
					env[id.Name] = kind
				} else if n.Tok == token.DEFINE {
					delete(env, id.Name)
				}
				return false
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				x, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				recv := env[x.Name]
				if recv == "" || strings.HasPrefix(recv, "func:") {
					return true
				}
				if out[recv] == nil {
					out[recv] = map[string]bool{}
				}
				out[recv][sel.Sel.Name] = true
			}
			return true
		}
		ast.Inspect(body, visit)
	}
	// lib is the package's handle, declared once at file scope.
	global := map[string]string{"lib": "Handle"}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
			scope(fn.Type, fn.Body, global)
		}
	}
	return out
}

func receiverCoverageRepoCalls(t *testing.T, root, name string, returnTypes map[string]string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" || info.Name() == "vendor" || info.Name() == "tmp" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "foundation.gen.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sources := append([][]byte{data}, receiverCoverageRawSources(string(data))...)
		for _, source := range sources {
			file, err := parser.ParseFile(token.NewFileSet(), path, source, 0)
			if err == nil {
				for member := range receiverCoverageRepoAST(t, file, name, returnTypes) {
					out[member] = true
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return out
}

// receiverCoverageRepoAST intentionally uses broader source attribution than
// the differential gate. Repository callers may obtain values from Open,
// parameters, fields, or another receiver method; constructor-only anchoring
// silently turns those real callers into false gaps.
func receiverCoverageRepoAST(t *testing.T, file *ast.File, name string, returnTypes map[string]string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		locals := map[string]bool{}
		if fn.Type.Params != nil {
			for _, field := range fn.Type.Params.List {
				star, ok := field.Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				id, isID := star.X.(*ast.Ident)
				if isID && id.Name == name {
					for _, n := range field.Names {
						locals[n.Name] = true
					}
				}
			}
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			a, ok := n.(*ast.AssignStmt)
			if !ok || len(a.Rhs) == 0 {
				return true
			}
			if id, ok := a.Lhs[0].(*ast.Ident); ok {
				if call, ok := a.Rhs[0].(*ast.CallExpr); ok {
					callee := ""
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
						callee = sel.Sel.Name
					} else if ident, ok := call.Fun.(*ast.Ident); ok {
						callee = ident.Name
					}
					if returnTypes[callee] == name {
						locals[id.Name] = true
					}
				}
			}
			return true
		})
		// Propagate receiver-typed aliases until no new locals appear.
		for changed := true; changed; {
			changed = false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				a, ok := n.(*ast.AssignStmt)
				if !ok || len(a.Rhs) == 0 {
					return true
				}
				id, ok := a.Lhs[0].(*ast.Ident)
				if !ok {
					return true
				}
				call, ok := a.Rhs[0].(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && locals[x.Name] && returnTypes[sel.Sel.Name] == name && !locals[id.Name] {
						locals[id.Name] = true
						changed = true
					}
				}
				return true
			})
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
			if id, ok := sel.X.(*ast.Ident); ok && locals[id.Name] {
				out[sel.Sel.Name] = true
			}
			return true
		})
	}
	return out
}

func receiverCoverageReturnTypes(t *testing.T, path string) map[string]string {
	t.Helper()
	file := receiverCoverageParse(t, path, nil)
	out := map[string]string{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Type.Results == nil {
			continue
		}
		for _, field := range fn.Type.Results.List {
			star, ok := field.Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			id, ok := star.X.(*ast.Ident)
			if ok {
				out[fn.Name.Name] = id.Name
				break
			}
		}
	}
	return out
}

func receiverCoverageRawSources(source string) [][]byte {
	var out [][]byte
	for at := 0; at < len(source); {
		start := strings.IndexByte(source[at:], '`')
		if start < 0 {
			break
		}
		start += at
		end := strings.IndexByte(source[start+1:], '`')
		if end < 0 {
			break
		}
		end += start + 1
		body := source[start+1 : end]
		if strings.Contains(body, "package ") && strings.Contains(body, "func ") {
			out = append(out, []byte(body))
		}
		at = end + 1
	}
	return out
}

func receiverCoverageParse(t *testing.T, path string, source []byte) *ast.File {
	t.Helper()
	if source == nil {
		var err error
		source, err = os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
	}
	file, err := parser.ParseFile(token.NewFileSet(), path, source, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return file
}
