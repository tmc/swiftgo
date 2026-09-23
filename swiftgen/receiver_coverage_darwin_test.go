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
	for _, name := range names {
		bound := receiverCoverageBound(t, generated, name)
		compared := receiverCoverageCompared(t, differential, name)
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
			// and nothing else: there is no member to compare.
			if receiverCoverageHasClose(t, generated, r.name) {
				t.Logf("coverage receiver=%s binds only Close", r.name)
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

func receiverCoverageCompared(t *testing.T, path, name string) map[string]bool {
	t.Helper()
	return receiverCoverageAST(t, receiverCoverageParse(t, path, nil), name)
}

func receiverCoverageAST(t *testing.T, file *ast.File, name string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		locals := map[string]bool{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			a, ok := n.(*ast.AssignStmt)
			if !ok || len(a.Rhs) == 0 {
				return true
			}
			call, ok := a.Rhs[0].(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !receiverCoverageConstructor(name, sel.Sel.Name) {
				return true
			}
			if id, ok := a.Lhs[0].(*ast.Ident); ok {
				locals[id.Name] = true
			}
			return true
		})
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
			if ok && locals[id.Name] {
				out[sel.Sel.Name] = true
			}
			return true
		})
	}
	return out
}

func receiverCoverageConstructor(name, selector string) bool {
	if !strings.HasPrefix(selector, "New"+name) {
		return false
	}
	if name == "URL" {
		for _, other := range []string{"Components", "Query", "Resource"} {
			if strings.HasPrefix(selector, "NewURL"+other) {
				return false
			}
		}
	}
	return true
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
