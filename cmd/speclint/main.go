// Command speclint verifies source citations in the specification records
// under docs/specs against the tree they cite.
//
// Usage:
//
//	speclint [-root dir] [-specs dir] [-strict] [-quote N] [paths...]
//
// A citation is a backtick-quoted reference to a source file, optionally
// carrying a line or line range: `swiftgen/swiftgen.go:144-153`. Citations
// appear both bare in prose and inside [READ: ...] and [PROVED: ...] tags;
// speclint treats both the same way.
//
// Three layers of checking, in increasing strictness:
//
//	missing-file  the cited path does not resolve to a file in the tree
//	line-range    the cited line is past the end of the file
//	quote         (-strict) a quoted identifier next to the citation does not
//	              appear within -quote lines of the cited line
//
// Two further classes separate what did not resolve but is not rot:
//
//	external      the path names a sibling checkout, an SDK header, or a
//	              scratch directory, which this tree does not keep fresh
//	bare-name     the path carries no directory and does not resolve to a
//	              unique file in the tree, so it cannot be graded
//
// The summary reports citations, resolved, unresolved, and problems.
// Resolved and problems are not disjoint: a citation whose path resolves
// can still fail its line range, so it is counted in both. Only
// resolved+unresolved sums to the citation total. Problems can exceed
// unresolved+affected-citations because a citation carrying several
// comma-separated spans reports one problem per failing span.
//
// speclint exits 1 if any problem is reported, and reports an error if it
// enumerates no citations at all: a linter that silently finds nothing to
// check must not be mistaken for a clean tree.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "speclint: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("speclint", flag.ExitOnError)
	root := fs.String("root", ".", "module root the citations are relative to")
	specs := fs.String("specs", "docs/specs", "directory of specification records")
	strict := fs.Bool("strict", false, "also check quoted fragments near the cited line")
	window := fs.Int("quote", 12, "lines above and below a citation searched for its fragment")
	if err := fs.Parse(args); err != nil {
		return err
	}

	files := fs.Args()
	if len(files) == 0 {
		var err error
		files, err = filepath.Glob(filepath.Join(*root, *specs, "*.md"))
		if err != nil {
			return err
		}
	}
	if len(files) == 0 {
		return fmt.Errorf("no specification records found")
	}

	l := &linter{root: *root, strict: *strict, window: *window, lines: make(map[string]int)}
	if err := l.index(); err != nil {
		return err
	}
	for _, f := range files {
		if err := l.checkFile(f); err != nil {
			return err
		}
	}
	// A citation linter that enumerates nothing exits 0 and reads as a
	// clean tree. Refuse that outcome: an empty population is a broken
	// instrument, not a result.
	if l.total == 0 {
		return fmt.Errorf("no citations found in %d specification records: empty population", len(files))
	}
	l.report(os.Stdout)
	if len(l.problems) > 0 {
		os.Exit(1)
	}
	return nil
}

// A problem is one failed citation.
type problem struct {
	spec  string // spec file
	line  int    // line in the spec
	ord   int    // ordinal of the citation within the whole run
	kind  string // missing-file, line-range, quote
	cite  string // the citation as written
	extra string
}

type linter struct {
	root     string
	strict   bool
	window   int
	problems []problem

	total    int
	checked  int                 // citations whose path resolved
	bare     int                 // citations naming a file with no directory
	spanned  int                 // resolved citations carrying a line span
	quoted   int                 // spans -strict actually adjudicated
	unquoted int                 // spans -strict skipped for want of a fragment
	lines    map[string]int      // source file -> line count, or -1 if absent
	byBase   map[string][]string // basename -> paths in the tree
}

// index records every file in the tree by basename so that a citation naming
// a file without its directory can still be resolved when the name is unique.
func (l *linter) index() error {
	l.byBase = make(map[string][]string)
	return filepath.WalkDir(l.root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || name == "node_modules" {
				return filepath.SkipDir
			}
			// Do not walk into a nested checkout. An agent worktree under
			// .claude/worktrees, or any other repository vendored inside
			// this one, holds a second copy of nearly every file in the
			// tree. Indexing those copies makes almost every basename
			// ambiguous, which silently demotes resolvable bare-name
			// citations into the ungradeable bare-name class. Measured on
			// this repo with four such worktrees present: 464 problems
			// against 305 for the same commit without them.
			if p != l.root && isCheckout(p) {
				return filepath.SkipDir
			}
			return nil
		}
		l.byBase[name] = append(l.byBase[name], p)
		return nil
	})
}

// isCheckout reports whether dir is the root of a git checkout: it holds a
// .git directory, or the .git file a worktree uses to point at its parent.
func isCheckout(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// citeRE matches a backtick-quoted source citation. The path must carry a
// directory separator or a known source extension so that prose identifiers
// in backticks are not mistaken for paths.
var citeRE = regexp.MustCompile("`([A-Za-z0-9_./~-]*[A-Za-z0-9_-]\\.(?:go|swift|json|md|s|h|txt|tbd))((?::[0-9]+(?:-[0-9]+)?)(?:,[0-9]+(?:-[0-9]+)?)*)?`")

// identRE matches a backticked identifier, used as a quote fragment.
var identRE = regexp.MustCompile("`([A-Za-z_][A-Za-z0-9_.]*)`")

func (l *linter) checkFile(spec string) error {
	data, err := os.ReadFile(spec)
	if err != nil {
		return err
	}
	inFence := false
	for i, text := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(text), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		for _, m := range citeRE.FindAllStringSubmatchIndex(text, -1) {
			path := text[m[2]:m[3]]
			spans := ""
			if m[4] >= 0 {
				spans = text[m[4]:m[5]]
			}
			l.checkCitation(spec, i+1, text, path, spans)
		}
	}
	return nil
}

func (l *linter) checkCitation(spec string, specLine int, text, path, spans string) {
	l.total++
	cite := path + spans
	src, n := l.resolve(spec, path)
	if n < 0 {
		kind := "missing-file"
		if l.external(path) {
			// A record may cite the Swift compiler sources, a sibling
			// checkout, or a scratch directory. Those paths are not this
			// tree's to keep fresh.
			kind = "external"
		} else if !strings.Contains(path, "/") {
			// A bare file name is ambiguous by construction: it may name a
			// file in a sibling repository or one of several files sharing
			// the name. Report it apart from a rotted path.
			kind = "bare-name"
			l.bare++
		}
		l.problems = append(l.problems, problem{spec, specLine, l.total, kind, cite, ""})
		return
	}
	l.checked++
	ord := l.total
	if strings.TrimPrefix(spans, ":") != "" {
		l.spanned++
	}
	for _, span := range strings.Split(strings.TrimPrefix(spans, ":"), ",") {
		if span == "" {
			continue
		}
		lo, hi := parseSpan(span)
		if hi > n {
			l.problems = append(l.problems, problem{spec, specLine, ord, "line-range", cite,
				fmt.Sprintf("%s has %d lines", src, n)})
			continue
		}
		if l.strict {
			l.checkQuote(spec, specLine, ord, text, src, lo, hi, cite)
		}
	}
}

func parseSpan(s string) (lo, hi int) {
	a, b, ok := strings.Cut(s, "-")
	lo, _ = strconv.Atoi(a)
	hi = lo
	if ok {
		hi, _ = strconv.Atoi(b)
	}
	return lo, hi
}

// checkQuote requires that some backticked identifier appearing on the same
// spec line as the citation also appears within the window around it.
func (l *linter) checkQuote(spec string, specLine, ord int, text, src string, lo, hi int, cite string) {
	var want []string
	for _, m := range identRE.FindAllStringSubmatch(text, -1) {
		id := m[1]
		if strings.Contains(id, ".go") || len(id) < 4 {
			continue
		}
		want = append(want, id)
	}
	if len(want) == 0 {
		// No fragment to check against: this span is NOT adjudicated.
		// Counting it as passing would certify something never checked.
		l.unquoted++
		return
	}
	l.quoted++
	body, err := os.ReadFile(src)
	if err != nil {
		return
	}
	all := bytes.Split(body, []byte("\n"))
	from, to := max(0, lo-1-l.window), min(len(all), hi+l.window)
	near := string(bytes.Join(all[from:to], []byte("\n")))
	for _, id := range want {
		if strings.Contains(near, id) {
			return // one confirmed fragment is enough
		}
	}
	l.problems = append(l.problems, problem{spec, specLine, ord, "quote", cite,
		"none of " + strings.Join(want, ", ") + " appears nearby"})
}

// external reports whether a cited path names something outside this tree:
// a home-relative scratch file, a parent-relative sibling checkout, or a path
// whose leading directory does not exist at the module root.
func (l *linter) external(path string) bool {
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "../") {
		return true
	}
	head, _, ok := strings.Cut(path, "/")
	if !ok {
		return false
	}
	fi, err := os.Stat(filepath.Join(l.root, head))
	return err != nil || !fi.IsDir()
}

// resolve locates a cited path in the tree and returns its line count, or -1.
// A citation is tried against the module root, against the directory holding
// the citing record, and, when it names no directory, against the tree index.
func (l *linter) resolve(spec, path string) (string, int) {
	var cand []string
	if strings.HasPrefix(path, "~/") {
		return "", -1 // deliberately outside the tree
	}
	if strings.Contains(path, "/") {
		cand = append(cand,
			filepath.Join(l.root, path),
			filepath.Join(filepath.Dir(spec), path),
			filepath.Join(l.root, strings.TrimLeft(path, "./")))
	} else if hits := l.byBase[path]; len(hits) == 1 {
		cand = append(cand, hits[0])
	} else {
		cand = append(cand, filepath.Join(filepath.Dir(spec), path))
	}
	for _, p := range cand {
		n, ok := l.lines[p]
		if !ok {
			n = countLines(p)
			l.lines[p] = n
		}
		if n >= 0 {
			return p, n
		}
	}
	return "", -1
}

func countLines(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return -1
	}
	defer f.Close()
	n := 0
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 1<<20), 1<<20)
	for s.Scan() {
		n++
	}
	if s.Err() != nil {
		return -1
	}
	return n
}

func (l *linter) report(w io.Writer) {
	sort.Slice(l.problems, func(i, j int) bool {
		a, b := l.problems[i], l.problems[j]
		if a.spec != b.spec {
			return a.spec < b.spec
		}
		return a.line < b.line
	})
	for _, p := range l.problems {
		fmt.Fprintf(w, "%s:%d: %s: %s", p.spec, p.line, p.kind, p.cite)
		if p.extra != "" {
			fmt.Fprintf(w, " (%s)", p.extra)
		}
		fmt.Fprintln(w)
	}
	// resolved and problems overlap, so they must not be presented as a
	// partition of the total. Report unresolved alongside them: only
	// resolved+unresolved sums to the citation count. Report the number of
	// distinct citations carrying a problem too, since one citation with
	// several failing spans contributes several problems.
	// Key on the citation's ordinal, not on its text: two occurrences of the
	// same citation on one spec line are two citations, not one.
	seen := make(map[int]bool)
	for _, p := range l.problems {
		seen[p.ord] = true
	}
	byKind := make(map[string]int)
	for _, p := range l.problems {
		byKind[p.kind]++
	}
	kinds := make([]string, 0, len(byKind))
	for k := range byKind {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		fmt.Fprintf(w, "# %-13s %d\n", k, byKind[k])
	}
	fmt.Fprintf(w, "# %d citations = %d resolved + %d unresolved; %d problems on %d citations\n",
		l.total, l.checked, l.total-l.checked, len(l.problems), len(seen))
	if l.strict {
		// Coverage, not just failures. checkQuote can only adjudicate a span
		// that has a fragment to check against; the rest are skipped in
		// silence. Reporting only the failures would present a check of the
		// adjudicated minority as a clean bill for the whole population.
		fmt.Fprintf(w, "# quote coverage: %d of %d resolved citations carry a line span; "+
			"of their spans %d adjudicated, %d skipped for want of a fragment\n",
			l.spanned, l.checked, l.quoted, l.unquoted)
	}
}
