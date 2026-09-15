package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// runRecipeRE matches a `go test ... -run <pattern>` recipe written in a
// record, capturing the whole command and the filter.
var runRecipeRE = regexp.MustCompile(`go test[^\n` + "`" + `]*?-run[= ]+('[^']*'|"[^"]*"|[^\s` + "`" + `]+)`)

// tagsFlagRE captures the -tags value of the same command.
var tagsFlagRE = regexp.MustCompile(`-tags[= ]+('[^']*'|"[^"]*"|\S+)`)

// buildTagRE captures the constraint line of a test file.
var buildTagRE = regexp.MustCompile(`(?m)^//go:build (.+)$`)

// recipeExempt freezes the recipes that were already broken when this check
// was written. Each is a real defect for anyone who runs it.
//
// They are frozen rather than fixed because a plan record describes what was
// planned on its date. Editing them to name today's tests would rewrite what
// those documents say happened. Records are editable now, so this is a
// judgment about historical accuracy, not a restriction. What this check buys is that the set
// cannot GROW: a recipe written tomorrow against a test that does not exist,
// or against a tagged test without its tag, fails on the day it is written.
//
// Entries may be REMOVED, never added. The stale-recipe check below fails the
// run if any key here stops matching, so a fixed or deleted recipe cannot
// leave a key behind that reads as a known gap.
var recipeExempt = map[string]string{
	"plans/007-generated-package-drift-gate.md:168":       "names TestGeneratedDrift, which no test declares; the gate that landed is TestCommittedOutputIsCurrent",
	"plans/007-generated-package-drift-gate.md:221":       "same TestGeneratedDrift as :168",
	"plans/012-swiftui-callplan-migration.md:292":         "names RawInvoke, which is not a test identifier at all",
	"plans/009-evidence-reconciliation.md:83":             "the alternation is escaped as T33\\|T34\\|T35, which matches nothing even conceptually",
	"plans/009-evidence-reconciliation.md:189":            "T33|T34|T35 names real tests behind -tags swiftuioracle; the recipe omits the tag",
	"docs/specs/b1-typed-call-plan-2026-08-14.md:175":     "^TestB1PlanMutationTeeth$ is real but behind -tags swiftgenmutation, omitted here. IMMUTABLE",
	"docs/specs/g5-mlx-u1a-2026-08-13.md:42":              "^TestDifferentialCatchesAWrongBinding$ is behind -tags swiftgenmutation, omitted here. IMMUTABLE",
	"docs/specs/msgsend-register-file-2026-08-21.md:305":  "Test(NoSuchTest)$ is a DELIBERATE example of this very failure, quoted to demonstrate exit 0. IMMUTABLE",
	"docs/specs/section5-gate-ledger-2026-08-25.md:1199":  "TestLifecycleOracle is behind -tags swiftuioracle, omitted here. IMMUTABLE",
	"docs/specs/section5-gate-ledger-2026-08-25.md:3196":  "^TestS1GeneratedCallPlanTeeth$ is behind -tags swiftgenmutation, omitted here. IMMUTABLE",
	"docs/specs/section5-gate-ledger-2026-08-25.md:3255":  "^TestSwiftgenMutationSuite$ is behind -tags swiftgenmutation, omitted here. IMMUTABLE",
	"docs/specs/swiftui-t20-portability-2026-08-08.md:55": "names ^TestCgoRequired; the gate is TestCgoFreeSwiftCall. IMMUTABLE record",
}

// recipeRetired records a recipe that WAS runnable when its record was
// written and stopped being so because this project later deleted the test it
// names.
//
// That is a different defect from the one recipeExempt freezes, and the
// difference is why it gets its own register rather than a fourteenth key
// there. recipeExempt holds recipes that never ran on any day; its policy is
// that the set cannot grow, because a recipe written against a test that does
// not exist fails on the day it is written. A recipe invalidated by a later
// deletion has no such day, and repointing it is not available either: the
// named test cannot be restored, because the mechanism it measured was removed
// with it, and no test today measures the same thing.
//
// An entry is not a waiver. Each names the commit that removed the test, and
// the check re-derives that claim rather than reading it: the commit must
// resolve, must be an ancestor of HEAD, and its diff must actually delete a
// declaration of that exact name. An entry whose recipe starts running again,
// or whose deletion cannot be shown, fails the run — so a key here costs the
// same as a key in recipeExempt and buys no silence.
var recipeRetired = map[string]struct{ Test, Commit, Why string }{
	"docs/specs/hpke-ciphersuite-order-independent-2026-08-22.md:114": {
		Test:   "TestK6HPKECiphersuiteMovesExactlyFiveDeclarations",
		Commit: "7655588",
		Why: "7655588 admitted the value chain by shape and deleted the opt-in list of CryptoKit " +
			"names this test measured, along with swiftgen/k6_hpke_darwin_test.go that held it. " +
			"Restoring the test would restore a measurement of a mechanism the tree no longer has.",
	},
}

// retiredWithTheTest reports whether commit's diff deletes a declaration of
// test, and returns why it could not be shown otherwise.
func retiredWithTheTest(t *testing.T, commit, test string) error {
	t.Helper()
	full, err := exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", commit+"^{commit}").Output()
	if err != nil {
		return fmt.Errorf("commit %s does not resolve: %v", commit, err)
	}
	sha := strings.TrimSpace(string(full))
	if err := exec.Command("git", "-C", repoRoot, "merge-base", "--is-ancestor", sha, "HEAD").Run(); err != nil {
		return fmt.Errorf("commit %s is not an ancestor of HEAD", commit)
	}
	out, err := exec.Command("git", "-C", repoRoot, "show", "--format=", "-U0", sha).Output()
	if err != nil {
		return fmt.Errorf("git show %s: %v", commit, err)
	}
	want := "-func " + test + "("
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, want) {
			return nil
		}
	}
	return fmt.Errorf("commit %s deletes no declaration of %s", commit, test)
}

// TestRecipesNameRunnableTests fails when a record tells a reader to run a
// `go test -run` command that would run nothing.
//
// `go test -run` answers a filter matching no test with `ok ... [no tests to
// run]` and exit status 0. A reader following a recipe from a plan or a spec
// therefore sees success for having executed nothing. This project has found
// that same failure six separate times, and the recipes below were the seventh
// through thirteenth instances of it, sitting in the documents people are most
// likely to follow.
//
// Two distinct ways a recipe can be empty, and both are checked:
//
//   - the filter matches no declared test at all
//   - the filter matches only tests behind a build tag that the recipe does
//     not pass, so the population is zero on the reader's machine while the
//     identifier is perfectly real
//
// The second is the harder one and the reason a name-only check would not have
// been enough: `go test -run TestQ2 ./internal/swiftuiprobe/` names three real
// tests and runs none of them without `-tags swiftuioracle`.
func TestRecipesNameRunnableTests(t *testing.T) {
	decls := declaredTests(t)
	if len(decls) == 0 {
		t.Fatal("no test declarations found in the tracked tree: instrument broken, not a pass")
	}

	files := trackedRecords(t, "plans/*.md", "docs/specs/*.md")
	if len(files) == 0 {
		t.Fatal("no records to check: empty population, not a pass")
	}

	seen := map[string]bool{}
	recipes, placeholders := 0, 0
	for _, file := range files {
		body := trackedBlob(t, file)
		for i, line := range strings.Split(body, "\n") {
			m := runRecipeRE.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			pattern := strings.Trim(m[1], `'"`)
			if !runnableFilter(pattern) {
				placeholders++
				continue
			}
			recipes++
			site := file + ":" + recipeItoa(i+1)
			have := recipeTags(line)

			// go test -run takes a slash-separated path of patterns, one per
			// nesting level. Only the first element selects a top-level test;
			// the rest select subtests, which are not declarations and cannot
			// be enumerated from source.
			top := pattern
			if i := strings.Index(top, "/"); i >= 0 {
				top = top[:i]
			}
			matched, needTags := matchTests(decls, top)
			var why string
			switch {
			case len(matched) == 0:
				why = "matches no declared test"
			case !satisfied(needTags, have):
				why = "matches only tests behind build tag(s) " + strings.Join(tagKeys(needTags), ", ") +
					", which this command does not pass"
			}
			if why == "" {
				if reason, frozen := recipeExempt[site]; frozen {
					t.Errorf("%s: frozen as broken (%q) but now runs something; remove the key", site, reason)
				}
				if r, retired := recipeRetired[site]; retired {
					t.Errorf("%s: retired with %s (%q) but now runs something; remove the key", site, r.Test, r.Why)
				}
				continue
			}
			seen[site] = true
			if _, frozen := recipeExempt[site]; frozen {
				continue
			}
			if r, retired := recipeRetired[site]; retired {
				switch {
				case why != "matches no declared test":
					t.Errorf("%s: retired as deleted, but the recipe is broken for another reason: %s", site, why)
				case top != r.Test:
					t.Errorf("%s: retired against %s, but the recipe names %s", site, r.Test, top)
				default:
					if err := retiredWithTheTest(t, r.Commit, r.Test); err != nil {
						t.Errorf("%s: retirement unproven: %v", site, err)
					}
				}
				continue
			}
			t.Errorf("%s: `-run %s` %s.\n"+
				"go test prints `ok ... [no tests to run]` and exits 0, so a reader following this "+
				"recipe sees success for having run nothing.", site, pattern, why)
		}
	}
	if recipes == 0 {
		t.Fatal("no `go test -run` recipes found in any record: the regex stopped matching, not the records")
	}
	for site := range recipeExempt {
		if !seen[site] {
			t.Errorf("recipeExempt has %s, which no longer matches a broken recipe; remove the key", site)
		}
	}
	for site := range recipeRetired {
		if !seen[site] {
			t.Errorf("recipeRetired has %s, which no longer matches a broken recipe; remove the key", site)
		}
	}
	t.Logf("skipped %d non-literal filter(s); checked %d `go test -run` recipe(s) across %d record(s) against %d declared tests; %d frozen, %d retired",
		placeholders, recipes, len(files), len(decls), len(recipeExempt), len(recipeRetired))
}

// runnableFilter reports whether a filter is a literal command a reader could
// paste, as against prose standing in for one.
//
// A record writes `-run <gate>` when it means "whichever gate applies", and
// `-run TestK1…` when it has elided the rest. Those are not broken recipes and
// flagging them would be worse than not checking at all: a gate that reports
// things nobody can act on is a gate people learn to ignore, which is the same
// end state as one that cannot fail.
func runnableFilter(pattern string) bool {
	if pattern == "" || pattern == `\` {
		return false // a shell line continuation, not a filter
	}
	for _, bad := range []string{"<", ">", "…", "...", "$GATE", "${"} {
		if strings.Contains(pattern, bad) {
			return false
		}
	}
	// Deliberately NOT "does it look like a test name". An earlier version
	// required the token "Test" and thereby skipped `-run RawInvoke` and
	// `-run T33\|T34\|T35` -- three real defects, dropped because they did
	// not look like what they were supposed to name. A filter that names
	// nothing runnable is the finding; whether it resembles a test
	// identifier is not the question.
	return regexp.MustCompile(`[A-Za-z0-9_]`).MatchString(pattern)
}

// declaredTests maps each declared test name to the build tags each declaring
// file needs, one entry per file. A name can be declared in several packages
// under different constraints — TestDifferential is generated untagged into
// internal/cryptokit and internal/coreaidelegates and written by hand behind
// swiftgenmutation in swiftgen — so collapsing them to one entry would report
// whichever file sorted last as though it were the only declaration.
func declaredTests(t *testing.T) map[string][]map[string]bool {
	t.Helper()
	out, err := exec.Command("git", "-C", repoRoot, "ls-files", "*_test.go").Output()
	if err != nil {
		t.Skipf("git unavailable: %v", err)
	}
	decls := map[string][]map[string]bool{}
	for _, file := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if file == "" {
			continue
		}
		body := trackedBlob(t, file)
		tags := map[string]bool{}
		if m := buildTagRE.FindStringSubmatch(body); m != nil {
			for _, tok := range regexp.MustCompile(`[^A-Za-z0-9_]+`).Split(m[1], -1) {
				switch tok {
				case "", "darwin", "arm64", "amd64", "linux", "cgo", "go1", "ignore":
				default:
					tags[tok] = true
				}
			}
		}
		for _, name := range declaredTestNames(t, file, body) {
			decls[name] = append(decls[name], tags)
		}
	}
	return decls
}

// matchTests returns the declared tests a -run pattern selects, and the build
// tags every one of them requires.
func matchTests(decls map[string][]map[string]bool, pattern string) (matched []string, need map[string]bool) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, nil // an uncompilable filter matches nothing, which the caller reports
	}
	need = map[string]bool{}
	first := true
	for name, sets := range decls {
		if !re.MatchString(name) {
			continue
		}
		matched = append(matched, name)
		// A tag is required only if EVERY matched declaration needs it; one
		// untagged declaration means the recipe runs something. Each file
		// declaring the name counts separately.
		for _, tags := range sets {
			if first {
				for tag := range tags {
					need[tag] = true
				}
				first = false
				continue
			}
			for tag := range need {
				if !tags[tag] {
					delete(need, tag)
				}
			}
		}
	}
	return matched, need
}

func satisfied(need, have map[string]bool) bool {
	for tag := range need {
		if !have[tag] {
			return false
		}
	}
	return true
}

func recipeTags(line string) map[string]bool {
	have := map[string]bool{}
	if m := tagsFlagRE.FindStringSubmatch(line); m != nil {
		for _, tag := range strings.Split(strings.Trim(m[1], `'"`), ",") {
			have[strings.TrimSpace(tag)] = true
		}
	}
	return have
}

func trackedRecords(t *testing.T, globs ...string) []string {
	t.Helper()
	args := append([]string{"-C", repoRoot, "ls-files"}, globs...)
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		t.Skipf("git unavailable: %v", err)
	}
	var files []string
	for _, f := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files
}

// trackedBlob reads a file as git has it, not as the working tree has it.
func trackedBlob(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", repoRoot, "show", "HEAD:"+path).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func tagKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func recipeItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// declaredTestNames returns the file-scope test functions body declares.
//
// It parses rather than matching text. swiftgo writes whole test files as
// backtick-quoted constants that a spawned `go test` materializes and runs, so
// a `^func (Test...)\(` regex matches names that the scanned file does not
// declare. Those names then read as runnable to the recipe check, which exists
// precisely because `go test -run` answers an empty filter with exit 0. A
// declaration list built from the AST cannot see inside a string literal.
func declaredTestNames(t *testing.T, path, body string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, body, 0)
	if err != nil {
		t.Errorf("parse %s: %v", path, err)
		return nil
	}
	var names []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") {
			continue
		}
		names = append(names, fn.Name.Name)
	}
	return names
}
