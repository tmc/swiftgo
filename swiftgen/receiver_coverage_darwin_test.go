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
	var totalBound, totalCompared int
	for _, name := range names {
		bound := receiverCoverageBound(t, generated, name)
		compared := receiverCoverageCompared(t, differential, name)
		callers := map[string]bool{}
		for _, root := range []string{".", "../example/localefacts/internal/foundation"} {
			for member := range receiverCoverageRepoCalls(t, root, name) {
				callers[member] = true
			}
		}
		var gaps []string
		for member := range bound {
			if !compared[member] {
				gaps = append(gaps, member)
			}
		}
		sort.Strings(gaps)
		rows = append(rows, row{name, len(bound), len(compared), gaps, callers})
		totalBound += len(bound)
		totalCompared += len(compared)
	}
	sort.Slice(rows, func(i, j int) bool {
		if len(rows[i].gaps) != len(rows[j].gaps) {
			return len(rows[i].gaps) > len(rows[j].gaps)
		}
		return rows[i].name < rows[j].name
	})
	if len(rows) == 0 || totalBound < 50 || totalCompared < 20 {
		t.Fatalf("coverage population too small: receivers=%d bound=%d compared=%d", len(rows), totalBound, totalCompared)
	}
	for _, r := range rows {
		var gaps []string
		for _, member := range r.gaps {
			status := "none"
			if r.callers[member] {
				status = "called"
			}
			gaps = append(gaps, member+"("+status+")")
		}
		t.Logf("coverage receiver=%s bound=%d compared=%d uncovered=%d gaps=%s", r.name, r.bound, r.compared, len(r.gaps), strings.Join(gaps, ","))
	}
	t.Logf("coverage table: receivers=%d bound=%d compared=%d uncovered=%d", len(rows), totalBound, totalCompared, totalBound-totalCompared)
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
			if !ok || len(a.Rhs) != 1 {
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

func receiverCoverageRepoCalls(t *testing.T, root, name string) map[string]bool {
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
		if !strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "foundation.gen_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(data), "New"+name) {
			return nil
		}
		sources := append([][]byte{data}, receiverCoverageRawSources(string(data))...)
		for _, source := range sources {
			file, err := parser.ParseFile(token.NewFileSet(), path, source, 0)
			if err == nil {
				for member := range receiverCoverageAST(t, file, name) {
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
