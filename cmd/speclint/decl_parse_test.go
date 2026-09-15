package main

import (
	"strings"
	"testing"
)

// childTestSource is the shape swiftgo uses to run a test in a spawned
// package: the whole file is a backtick-quoted constant that a parent test
// materializes into a temp directory and runs with its own `go test`.
//
// TestChildOnlyExample below is a real test on the day it runs, but it is not
// declared by the file that holds it, so a parent-package `-run` filter can
// never reach it. The literal is written with an escaped backtick pair so this
// file can hold one.
const childTestSource = "package generated\n\n" +
	"import \"testing\"\n\n" +
	"const program = " + "`" + "\n" +
	"func TestChildOnlyExample(t *testing.T) { t.Fatal(\"unreachable\") }\n" +
	"`" + "\n\n" +
	"func TestParentRunsTheChild(t *testing.T) { _ = program }\n"

// TestDeclaredTestNamesIgnoresStringLiterals pins the defect that made the
// recipe check blind.
//
// Before this, declaredTests enumerated names with `(?m)^func (Test[A-Za-z0-9_]*)\(`.
// That regex matches inside a raw string literal, so 64 names with no
// declaration anywhere in this repository read as declared. A recipe citing
// one would pass the recipe check AND pass `go test -run`, which answers a
// filter matching nothing with `ok ... [no tests to run]` and exit 0 -- the
// exact failure TestRecipesNameRunnableTests exists to catch.
func TestDeclaredTestNamesIgnoresStringLiterals(t *testing.T) {
	if !strings.Contains(childTestSource, "func TestChildOnlyExample(") {
		t.Fatal("fixture no longer contains the literal declaration: instrument broken, not a pass")
	}
	got := declaredTestNames(t, "child_test.go", childTestSource)
	want := []string{"TestParentRunsTheChild"}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("declaredTestNames = %v, want %v", got, want)
	}
	t.Logf("literal-shielded names rejected=1 file-scope names accepted=%d", len(got))
}

// TestDeclaredTestsExcludesKnownChildOnlyNames checks the same property
// against the real tree rather than a fixture.
//
// TestHomeOwnership is written at column 0 inside the raw string literal at
// swiftgen/foundationurl_home_darwin_test.go:50, so the old regex matched it.
// `go test -run '^TestHomeOwnership$' ./swiftgen/` prints `no tests to run`
// and exits 0. TestRecipesNameRunnableTests is a real declaration in this
// package, so it anchors the check against a false pass from an empty map.
func TestDeclaredTestsExcludesKnownChildOnlyNames(t *testing.T) {
	decls := declaredTests(t)
	if len(decls) == 0 {
		t.Fatal("no declarations: instrument broken, not a pass")
	}
	if _, ok := decls["TestRecipesNameRunnableTests"]; !ok {
		t.Fatal("a test declared in this very file is missing: instrument broken, not a pass")
	}
	childOnly := []string{
		"TestHomeOwnership",      // swiftgen/foundationurl_home_darwin_test.go:50
		"TestURLQueryItem",       // swiftgen/urlqueryitem_darwin_test.go
		"TestResourceDates",      // swiftgen/urlresourcedates_darwin_test.go
		"TestURLMutatingDirect",  // swiftgen/foundationurl_mutating_direct_darwin_test.go
		"TestGeneratedSubscript", // swiftgen/dispatch_subscript_darwin_test.go
	}
	for _, name := range childOnly {
		if _, ok := decls[name]; ok {
			t.Errorf("%s reads as declared, but it exists only inside a string literal; "+
				"a recipe citing it would run nothing and exit 0", name)
		}
	}
	t.Logf("child-only names checked=%d rejected=%d declarations=%d",
		len(childOnly), len(childOnly), len(decls))
}
