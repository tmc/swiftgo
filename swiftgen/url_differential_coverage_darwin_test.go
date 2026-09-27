// Copyright 2026 The swiftgo Authors. All rights reserved.

//go:build darwin

package swiftgen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The generated differential does not compare every bound URL member, and the
// members it skips are skipped by one predicate with two disjuncts:
// [valueChainUndifferentiated] is method.Mutating || method.ValueResult != "".
// This gate names the resulting population so that it is a fact in the tree
// rather than something a reader re-derives by hand -- which two sessions did
// on 2026-09-18, both wrongly.
//
// It derives both sides mechanically. A "bound member" is an exported method
// on *URL in the generated binding, less Close. A "compared member" is a
// method called on a value the generated differential built with one of the
// lib.NewURL* constructors, found by walking the AST rather than by grepping:
// a grep for ".Append(" finds Foundation.Data.Append, a different receiver,
// and a grep for a helper NAME mis-sizes the population because the helpers
// are spelled by three different rules (see
// docs/specs/claude-md-narratives-2026-09-26.md).
//
// WHAT THE SKIPPED MEMBERS ARE COVERED BY, measured 2026-09-21 by running
// each gate and reading its own output rather than the suite's exit code:
//
//	member                                  gate                       verdict
//	AppendingPathComponentArg0              pathcomposition (untagged) PASS, 15 cases
//	AppendingPathComponentArg0IsDirectory   pathcomposition            PASS
//	AppendingPathExtension                  pathcomposition            PASS
//	AppendPathComponentArg0                 pathcomposition, mutating  PASS
//	AppendPathComponentArg0IsDirectory      pathcomposition, mutating  PASS
//	AppendPathExtension                     pathcomposition, mutating  PASS
//	DeletingLastPathComponent               urlchain oracle            mutation arm SEMANTIC-FAIL
//	DeletingPathExtension                   urlchain oracle            mutation arm SEMANTIC-FAIL
//	ResolvingSymlinksInPath                 urlchain oracle            mutation arm SEMANTIC-FAIL
//	DeleteLastPathComponent                 urlchain oracle            PASS
//	Standardize                             urlchain oracle            PASS
//	DeletePathExtension                     mutating-direct            PASS, mutant killed
//	ResolveSymlinksInPath                   mutating-direct            PASS, mutant killed
//	ResourceValues                          resourcevalues teeth       PASS
//	SetResourceValues                       resourcevalues teeth       PASS
//	RemoveCachedResourceValue               resourcekey single teeth   per-key flush, mutation arms
//	RemoveAllCachedResourceValues           removeall gate (untagged)  ownership and error only
//	PromisedItemResourceValues              promiseditem (untagged)    PASS, mutant killed
//	Append                                  NOTHING
//	Appending                               NOTHING
//
// Those nineteen rows name six gates. Four -- urlchain oracle,
// mutating-direct, resourcevalues teeth and resourcekey single teeth -- are
// behind -tags swiftgenmutation, which a default go test does not build; the
// two in example/localefacts are the only ones a default run exercises.
// PromisedItemResourceValues, bound 2026-09-25, is a twentieth row and a
// seventh gate: promised_item_resource_values_darwin_test.go in
// example/localefacts compares it against Swift on a file, a directory and a
// missing path, and a keys = nil mutant reddens all three rows by name. The
// tag is the project's documented second suite (README), not a disabled one.
//
// So "the differential does not compare these" is not "these are untested".
// Seventeen of the nineteen are compared against an oracle that can disagree
// -- Swift on this host, path/filepath, or the filesystem -- and six of those
// carry a mutation arm that is measured to kill. Exactly two have no caller in
// any test in this repository: URL.Append and URL.Appending, the pair that
// takes []*URLQueryItem. They are the honest remainder, and they are what a
// slice aimed at URL differential coverage should buy.
func TestURLDifferentialMemberCoverage(t *testing.T) {
	const pkg = "../example/localefacts/internal/foundation"
	bound := urlBoundMembers(t, filepath.Join(pkg, "foundation.gen.go"))
	compared := urlComparedMembers(t, filepath.Join(pkg, "foundation.gen_test.go"))

	// A zero here is the wrong filter far more often than an empty
	// population, so both sides are floored before they are differenced.
	if len(bound) < 50 {
		t.Fatalf("found %d bound URL members, want at least 50: the receiver filter no longer matches the generated binding", len(bound))
	}
	if len(compared) < 20 {
		t.Fatalf("found %d compared URL members, want at least 20: the constructor filter no longer matches the generated differential", len(compared))
	}

	var uncovered []string
	for _, m := range bound {
		if !compared[m] {
			uncovered = append(uncovered, m)
		}
	}
	sort.Strings(uncovered)

	want := []string{
		"Append",
		"AppendPathComponentArg0",
		"AppendPathComponentArg0IsDirectory",
		"AppendPathExtension",
		"Appending",
		"AppendingPathComponentArg0",
		"AppendingPathComponentArg0IsDirectory",
		"AppendingPathExtension",
		"DeleteLastPathComponent",
		"DeletePathExtension",
		"DeletingLastPathComponent",
		"DeletingPathExtension",
		"PromisedItemResourceValues",
		"RemoveAllCachedResourceValues",
		"RemoveCachedResourceValue",
		"ResolveSymlinksInPath",
		"ResolvingSymlinksInPath",
		"ResourceValues",
		"SetResourceValues",
		"Standardize",
	}
	if strings.Join(uncovered, ",") != strings.Join(want, ",") {
		t.Errorf("URL members the differential does not compare:\n got %v\nwant %v\n"+
			"If a member LEFT this list, the differential grew and the table in this test's doc comment is stale.\n"+
			"If one ARRIVED, coverage was lost. Either way, measure where the member is covered before repinning.",
			uncovered, want)
	}
	t.Logf("URL members: %d bound, %d compared by the differential, %d not", len(bound), len(bound)-len(uncovered), len(uncovered))
}

// urlBoundMembers lists the exported methods on *URL in the generated
// binding, less Close. Close is every receiver's, not URL's API.
func urlBoundMembers(t *testing.T, path string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	var out []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		ident, ok := star.X.(*ast.Ident)
		if !ok || ident.Name != "URL" {
			continue
		}
		if !fn.Name.IsExported() || fn.Name.Name == "Close" {
			continue
		}
		out = append(out, fn.Name.Name)
	}
	sort.Strings(out)
	return out
}

// urlComparedMembers lists the methods the generated differential calls on a
// URL. It finds the URLs first -- the variables a helper assigns from a
// lib.NewURL* constructor -- and then reads the calls made on those variables,
// so a method of the same name on another receiver is not counted.
func urlComparedMembers(t *testing.T, path string) map[string]bool {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	out := make(map[string]bool)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		urls := make(map[string]bool)
		// Pass one: which locals hold a URL.
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Rhs) != 1 {
				return true
			}
			call, ok := assign.Rhs[0].(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !strings.HasPrefix(sel.Sel.Name, "NewURL") {
				return true
			}
			// NewURLComponents* and NewURLQueryItem* build other
			// receivers whose members collide with URL's by name.
			if strings.HasPrefix(sel.Sel.Name, "NewURLComponents") ||
				strings.HasPrefix(sel.Sel.Name, "NewURLQuery") ||
				strings.HasPrefix(sel.Sel.Name, "NewURLResource") {
				return true
			}
			if ident, ok := assign.Lhs[0].(*ast.Ident); ok {
				urls[ident.Name] = true
			}
			return true
		})
		if len(urls) == 0 {
			continue
		}
		// Pass two: the calls made on them.
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			recv, ok := sel.X.(*ast.Ident)
			if !ok || !urls[recv.Name] {
				return true
			}
			out[sel.Sel.Name] = true
			return true
		})
	}
	return out
}
