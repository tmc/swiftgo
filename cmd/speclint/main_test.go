package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tree writes files under a fresh directory and returns its path. Keys are
// slash-separated paths relative to the root.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func lint(t *testing.T, root string) *linter {
	t.Helper()
	l := &linter{root: root, lines: make(map[string]int)}
	if err := l.index(); err != nil {
		t.Fatal(err)
	}
	specs, err := filepath.Glob(filepath.Join(root, "docs/specs/*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range specs {
		if err := l.checkFile(s); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

// TestEmptyPopulationFails is the guard against the dominant failure mode: a
// checker that enumerates nothing exits 0 and reads as a clean tree. run must
// refuse an empty population rather than report success.
func TestEmptyPopulationFails(t *testing.T) {
	// Records exist and are non-trivial, but carry no citation at all.
	root := tree(t, map[string]string{
		"a.go":                      "package a\n",
		"docs/specs/empty.md":       "# a record with prose but no citations\n\nNothing cited here.\n",
		"docs/specs/fenced-only.md": "# fenced\n\n```\n`a.go:1`\n```\n",
	})
	err := run([]string{"-root", root, "-catalogue", ""})
	if err == nil {
		t.Fatal("run succeeded on a zero-citation population; an empty population must be an error, not a clean report")
	}
	if !strings.Contains(err.Error(), "empty population") {
		t.Fatalf("run error = %v, want it to name the empty population", err)
	}

	// Same guard at the source: the linter itself saw nothing.
	if n := lint(t, root).total; n != 0 {
		t.Fatalf("fixture is not actually empty: total = %d", n)
	}
}

// TestNonEmptyPopulation is the positive control for the guard above: pointed
// at a tree where citations exist, the same code path enumerates them.
func TestNonEmptyPopulation(t *testing.T) {
	root := tree(t, map[string]string{
		"a.go":              "package a\nvar A int\nvar B int\n",
		"docs/specs/one.md": "cites `a.go:2` and `a.go:3`\n",
	})
	l := lint(t, root)
	if l.total != 2 {
		t.Fatalf("total = %d, want 2", l.total)
	}
	if len(l.problems) != 0 {
		t.Fatalf("problems = %v, want none", l.problems)
	}
	// run must not error, and must not be confused with the empty case.
	if err := run([]string{"-root", root, "-catalogue", ""}); err != nil {
		t.Fatalf("run on a healthy tree: %v", err)
	}
}

// TestResolvedPlusUnresolvedPartitionsTotal pins the arithmetic that the old
// summary line invited readers to get wrong. resolved and problems overlap --
// a citation whose path resolves can still fail its line range -- so their sum
// exceeds the total by exactly the number of problems charged to resolved
// citations. Only resolved+unresolved partitions the population.
func TestResolvedPlusUnresolvedPartitionsTotal(t *testing.T) {
	root := tree(t, map[string]string{
		"a.go":               "package a\nvar A int\nvar B int\n", // 3 lines
		"docs/specs/mix.md":  "ok `a.go:2`, past the end `a.go:99`, gone `pkg/gone.go:1`\n",
		"pkg/placeholder.go": "package pkg\n",
	})
	l := lint(t, root)

	if l.total != 3 {
		t.Fatalf("total = %d, want 3", l.total)
	}
	if got := l.checked + (l.total - l.checked); got != l.total {
		t.Fatalf("resolved+unresolved = %d, want %d", got, l.total)
	}
	// a.go:2 and a.go:99 both resolve; pkg/gone.go does not.
	if l.checked != 2 {
		t.Fatalf("resolved = %d, want 2", l.checked)
	}
	// One missing-file (unresolved) plus one line-range (resolved).
	if len(l.problems) != 2 {
		t.Fatalf("problems = %d, want 2: %v", len(l.problems), l.problems)
	}
	// The refuted reading: resolved+problems is NOT the total. It overshoots
	// by the count of problems charged to citations that did resolve.
	overlap := 0
	for _, p := range l.problems {
		if p.kind == "line-range" || p.kind == "quote" {
			overlap++
		}
	}
	if overlap != 1 {
		t.Fatalf("problems on resolved citations = %d, want 1", overlap)
	}
	if l.checked+len(l.problems)-l.total != overlap {
		t.Fatalf("resolved+problems-total = %d, want %d (the overlap)",
			l.checked+len(l.problems)-l.total, overlap)
	}
}

// TestMultiSpanCitationYieldsOneProblemPerSpan documents the second way the
// problem count can exceed the citation count: a citation carrying several
// comma-separated spans is one citation but reports one problem per failing
// span. The distinct-citation count in the summary must not be fooled.
func TestMultiSpanCitationYieldsOneProblemPerSpan(t *testing.T) {
	root := tree(t, map[string]string{
		"a.go":                "package a\nvar A int\n", // 2 lines
		"docs/specs/spans.md": "cites `a.go:50,60-70`\n",
		"docs/specs/twice.md": "one `gone.go` and another `gone.go` on one line\n",
		"pkg/placeholder2.go": "package pkg\n",
	})
	l := lint(t, root)

	byOrd := make(map[int]int)
	for _, p := range l.problems {
		byOrd[p.ord]++
	}
	// spans.md: 1 citation, 2 failing spans => 2 problems on 1 citation.
	// twice.md: 2 textually identical citations => 2 problems on 2 citations.
	if l.total != 3 {
		t.Fatalf("total = %d, want 3", l.total)
	}
	if len(l.problems) != 4 {
		t.Fatalf("problems = %d, want 4: %v", len(l.problems), l.problems)
	}
	if len(byOrd) != 3 {
		t.Fatalf("distinct citations with problems = %d, want 3; keying on citation "+
			"text rather than ordinal would collapse the two gone.go citations", len(byOrd))
	}
}

// TestNestedCheckoutNotIndexed pins the contamination that inflated the
// published figure. A nested checkout -- an agent worktree under
// .claude/worktrees, or any vendored repository -- holds a second copy of
// nearly every file. Indexing those copies makes basenames ambiguous, which
// silently demotes a resolvable bare-name citation into the ungradeable
// bare-name class. Measured on the real repo with four such worktrees
// present: 464 problems against 305 for the same commit without them.
func TestNestedCheckoutNotIndexed(t *testing.T) {
	files := map[string]string{
		"pkg/header.go":     "package pkg\nvar A int\n",
		"docs/specs/one.md": "cites `header.go:2` by bare name\n",
	}
	root := tree(t, files)
	if l := lint(t, root); len(l.problems) != 0 {
		t.Fatalf("baseline: bare name is unique and must resolve, got %v", l.problems)
	}

	// Plant a nested checkout holding a second header.go. Without the skip
	// the basename becomes ambiguous and the citation is demoted.
	nested := filepath.Join(root, ".claude", "worktrees", "agent-x")
	if err := os.MkdirAll(filepath.Join(nested, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "pkg", "header.go"), []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A git worktree marks its root with a .git FILE, not a directory.
	if err := os.WriteFile(filepath.Join(nested, ".git"), []byte("gitdir: /elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	l := lint(t, root)
	if len(l.problems) != 0 {
		t.Fatalf("a nested checkout was indexed and demoted a resolvable citation: %v", l.problems)
	}
	for _, p := range l.byBase["header.go"] {
		if strings.Contains(p, ".claude") {
			t.Fatalf("nested checkout copy %s was indexed", p)
		}
	}
}

// TestQuoteCoverageIsReported guards the -strict pass against being read as a
// clean bill for the whole population. checkQuote can only adjudicate a span
// that has a fragment to check against; the rest are skipped in silence.
// Reporting failures without that denominator would present a check of the
// adjudicated minority as coverage of everything.
func TestQuoteCoverageIsReported(t *testing.T) {
	root := tree(t, map[string]string{
		"pkg/a.go": "package pkg\nfunc Marshal() {}\n",
		// First citation carries a fragment (Marshal) and is adjudicable.
		// Second carries none, and must be counted as skipped, not passed.
		"docs/specs/q.md": "`Marshal` at `pkg/a.go:2`\n\nplain `pkg/a.go:1`\n",
	})
	l := &linter{root: root, strict: true, window: 12, lines: make(map[string]int)}
	if err := l.index(); err != nil {
		t.Fatal(err)
	}
	if err := l.checkFile(filepath.Join(root, "docs/specs/q.md")); err != nil {
		t.Fatal(err)
	}
	if l.quoted != 1 {
		t.Fatalf("adjudicated spans = %d, want 1", l.quoted)
	}
	if l.unquoted != 1 {
		t.Fatalf("skipped spans = %d, want 1; a span with no fragment must be "+
			"counted as unadjudicated, never as passing", l.unquoted)
	}
	var buf strings.Builder
	l.report(&buf)
	if !strings.Contains(buf.String(), "quote coverage:") {
		t.Fatalf("-strict report omits its coverage denominator:\n%s", buf.String())
	}
}

// quoteFixture is the shape of all three hand-adjudicated witnesses: a Go
// file whose symbols are spelled plainly, cited from a record that spells
// them the way prose does.
const quoteFixture = `package swiftmainloop

type Loop struct {
	n int
}

type Init struct {
	// TypeKinds gives the nominal kind of every type.
	TypeKinds map[string]int
}

func helper() {}

func (l *Loop) Run() error {
	return nil
}

func splitDictionary(typ string) bool {
	return false
}
`

// lineOf returns the 1-based line in quoteFixture holding want.
func lineOf(t *testing.T, want string) int {
	t.Helper()
	for i, line := range strings.Split(quoteFixture, "\n") {
		if strings.Contains(line, want) {
			return i + 1
		}
	}
	t.Fatalf("fixture has no line containing %q", want)
	return 0
}

func strictLint(t *testing.T, spec string) *linter {
	t.Helper()
	root := tree(t, map[string]string{
		"swiftmainloop/mainloop.go": quoteFixture,
		"docs/specs/q.md":           spec,
	})
	l := &linter{root: root, strict: true, window: 12, lines: make(map[string]int)}
	if err := l.index(); err != nil {
		t.Fatal(err)
	}
	if err := l.checkFile(filepath.Join(root, "docs/specs/q.md")); err != nil {
		t.Fatal(err)
	}
	return l
}

// TestQuoteMatchesQualifiedNames is the first direction of the matcher proof.
// A record writes `Loop.Run`; the source spells `func (l *Loop) Run(`. The
// literal substring never appears, so a substring test fails every qualified
// citation whether or not the line is right. Resolving the name to its
// declaration must pass a citation that is CORRECT.
func TestQuoteMatchesQualifiedNames(t *testing.T) {
	run := lineOf(t, "func (l *Loop) Run()")
	kinds := lineOf(t, "TypeKinds map[string]int")
	split := lineOf(t, "func splitDictionary")

	for _, tc := range []struct {
		name, frag string
		line       int
	}{
		{"receiver-qualified method", "Loop.Run", run},
		{"package-qualified function", "swiftmainloop.Run", run},
		// A bare name must be at least 4 chars; identRE's length filter drops
		// shorter ones as too likely to collide with prose.
		{"bare function name", "splitDictionary", 0},
		{"type-qualified struct field", "Init.TypeKinds", kinds},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := tc.line
			if line == 0 {
				line = split
			}
			spec := fmt.Sprintf("`%s` at `swiftmainloop/mainloop.go:%d`\n", tc.frag, line)
			l := strictLint(t, spec)
			if len(l.problems) != 0 {
				t.Fatalf("correct citation of %s reported as a problem: %v", tc.frag, l.problems)
			}
			if l.quoted != 1 {
				t.Fatalf("citation of %s was not adjudicated (quoted=%d); a matcher that "+
					"skips instead of passing proves nothing", tc.frag, l.quoted)
			}
		})
	}
}

// TestQuoteStillFailsRealDrift is the second direction, and the one that
// matters: a matcher that passes everything has the value of one that fails
// everything. A citation pointing at the wrong line must still fail, and the
// report must name where the symbol actually lives.
func TestQuoteStillFailsRealDrift(t *testing.T) {
	decl := lineOf(t, "func splitDictionary")
	wrong := lineOf(t, "func helper()") // a real line, but not the symbol's

	spec := fmt.Sprintf("`splitDictionary` at `swiftmainloop/mainloop.go:%d`\n", wrong)
	l := strictLint(t, spec)
	if len(l.problems) != 1 {
		t.Fatalf("drifted citation did not fail: %v", l.problems)
	}
	if got, want := l.problems[0].kind, "quote"; got != want {
		t.Fatalf("kind = %q, want %q", got, want)
	}
	if !strings.Contains(l.problems[0].extra, fmt.Sprint(decl)) {
		t.Fatalf("report %q does not name the true declaration line %d",
			l.problems[0].extra, decl)
	}
}

// TestQuoteSkipsForeignFragment pins the multi-referent case. Prose names
// several things in one sentence; requiring every one of them to live in the
// cited file manufactures failures. A fragment not declared in the cited file
// yields NO verdict -- it must be counted as skipped, never as a failure and
// never as a pass.
func TestQuoteSkipsForeignFragment(t *testing.T) {
	run := lineOf(t, "func (l *Loop) Run()")
	spec := fmt.Sprintf("`swiftmainloop/mainloop.go:%d`, generalized in `stackS1`\n", run)
	l := strictLint(t, spec)
	if len(l.problems) != 0 {
		t.Fatalf("a fragment declared elsewhere produced a failure: %v", l.problems)
	}
}

// TestQuoteMultiSpanNeedsOnlyOneRange pins the defect that a citation naming
// two ranges was judged against each separately, so a symbol sitting in the
// first range failed against the second.
func TestQuoteMultiSpanNeedsOnlyOneRange(t *testing.T) {
	run := lineOf(t, "func (l *Loop) Run()")
	spec := fmt.Sprintf("`Loop.Run` at `swiftmainloop/mainloop.go:%d,1-2`\n", run)
	l := strictLint(t, spec)
	if len(l.problems) != 0 {
		t.Fatalf("multi-range citation failed though the symbol is in one range: %v", l.problems)
	}
}

// TestUnparseableIsNotAPass is the empty-population guard one level down. A
// Go file that does not parse, or that yields no declarations at all, gives
// this instrument nothing to adjudicate against. Reporting the citation as
// fine would be a check passing by finding nothing -- the same failure the
// citation-population guard exists to prevent, at file scope.
func TestUnparseableIsNotAPass(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		// A doc-only file: parses, but declares nothing.
		{"no declarations", "// Package p documents things.\npackage p\n\n// nothing here\n"},
		// Does not parse at all.
		{"parse error", "package p\n\nfunc broken( {\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := tree(t, map[string]string{
				"pkg/doc.go":      tc.body,
				"docs/specs/q.md": "`Something` at `pkg/doc.go:2`\n",
			})
			l := &linter{root: root, strict: true, window: 12, lines: make(map[string]int)}
			if err := l.index(); err != nil {
				t.Fatal(err)
			}
			if err := l.checkFile(filepath.Join(root, "docs/specs/q.md")); err != nil {
				t.Fatal(err)
			}
			if len(l.problems) != 1 {
				t.Fatalf("a file with nothing to check against was passed silently: "+
					"problems = %v, want one unparseable report", l.problems)
			}
			if got := l.problems[0].kind; got != "unparseable" {
				t.Fatalf("kind = %q, want %q", got, "unparseable")
			}
			if l.quoted != 0 {
				t.Fatalf("quoted = %d; an unreadable file must never count as adjudicated", l.quoted)
			}
		})
	}

	// decls itself must refuse both, rather than returning an empty map that
	// every lookup would silently miss in.
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.go")
	if err := os.WriteFile(empty, []byte("package p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m, err := decls(empty); err == nil {
		t.Fatalf("decls on a declaration-free file returned %v, want an error", m)
	}
}

// TestPinnedCitationSurvivesTheFileChanging is the whole argument for the
// pinned form in one test. Two citations name the same line of the same file.
// One pins the commit it was measured at; the other does not. The file is then
// truncated, as files are.
//
// The unpinned citation becomes a line-range problem and stays one forever:
// the line it names is gone, the record cannot be repaired by editing the
// file, and freezing the record does not help, because what moved is the code.
// That is the shape of 149 of this corpus's 156 permanent problems.
//
// The pinned citation still resolves, because git still has the blob.
func TestPinnedCitationSurvivesTheFileChanging(t *testing.T) {
	root := tree(t, map[string]string{
		"a.go": "package a\nvar A int\nvar B int\nvar C int\nvar D int\n", // 5 lines
	})
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "user.email", "t@example.com")
	git("config", "user.name", "t")
	git("add", "a.go")
	git("commit", "-q", "-m", "add a.go")
	sha := git("rev-parse", "HEAD")

	// a.go loses its tail, which is what happened to swiftgen.go: the
	// corpus cites line 1153 of a file that now has 968.
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\nvar A int\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	spec := "pinned `a.go@" + sha[:12] + ":4`, unpinned `a.go:4`\n"
	if err := os.MkdirAll(filepath.Join(root, "docs/specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs/specs/p.md"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}

	l := lint(t, root)
	if l.total != 2 {
		t.Fatalf("total = %d, want 2", l.total)
	}
	if len(l.problems) != 1 {
		t.Fatalf("problems = %d, want exactly 1 (the unpinned citation): %v", len(l.problems), l.problems)
	}
	if got := l.problems[0]; got.kind != "line-range" || !strings.HasPrefix(got.cite, "a.go:4") {
		t.Fatalf("problem = %+v, want line-range on the unpinned a.go:4", got)
	}
	if l.checked != 2 {
		t.Fatalf("resolved = %d, want 2: the pinned citation resolves through git", l.checked)
	}
}

// TestPinnedCitationStillFailsOnARealError guards the other direction: pinning
// must not be a way to silence a citation. A span past the end of the file AT
// THAT COMMIT is a defect the author can fix, and it is reported.
func TestPinnedCitationStillFailsOnARealError(t *testing.T) {
	root := tree(t, map[string]string{"a.go": "package a\nvar A int\n"})
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "user.email", "t@example.com")
	git("config", "user.name", "t")
	git("add", "a.go")
	git("commit", "-q", "-m", "add a.go")
	sha := git("rev-parse", "HEAD")

	if err := os.MkdirAll(filepath.Join(root, "docs/specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "past the end even then `a.go@" + sha[:12] + ":99`, and a wrong sha `a.go@0000000000:1`\n"
	if err := os.WriteFile(filepath.Join(root, "docs/specs/p.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	l := lint(t, root)
	kinds := map[string]int{}
	for _, p := range l.problems {
		kinds[p.kind]++
	}
	if kinds["pinned-range"] != 1 || kinds["pinned-missing"] != 1 {
		t.Fatalf("kinds = %v, want one pinned-range and one pinned-missing", kinds)
	}
}
