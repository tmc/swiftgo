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
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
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
	errata := fs.String("errata", "", "comma-separated errata records whose quoted citations are exempt")
	catalogue := fs.String("catalogue",
		"speclint-errata-2026-08-25.md,speclint-errata-2-2026-08-25.md,speclint-landing-2026-08-25.md,speclint-reconciliation-2026-08-25.md,speclint-external-grading-2026-08-25.md,clause6-disposition-2026-08-26.md",
		"comma-separated spec records that are catalogues of known-bad citations (QUOTATION class); matched against record base names")
	if err := fs.Parse(args); err != nil {
		return err
	}
	exempt := map[string]bool{}
	for _, ef := range strings.Split(*errata, ",") {
		ef = strings.TrimSpace(ef)
		if ef == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(*root, ef))
		if err != nil {
			return fmt.Errorf("errata %s: %w", ef, err)
		}
		for _, m := range citeRE.FindAllString(string(data), -1) {
			exempt[strings.Trim(m, "`")] = true
		}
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
	catSet := map[string]bool{}
	for _, c := range strings.Split(*catalogue, ",") {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		matched := false
		for _, f := range files {
			if f == c || filepath.Base(f) == filepath.Base(c) || strings.HasSuffix(f, "/"+c) {
				catSet[f] = true
				matched = true
			}
		}
		if !matched {
			return fmt.Errorf("catalogue %q matches no specification record — fix the name or remove it", c)
		}
	}

	landed := map[string]bool{}
	manData, err := os.ReadFile(filepath.Join(*root, "docs/specs/evidence-2026-08-25/MANIFEST"))
	if err == nil {
		for _, ln := range strings.Split(string(manData), "\n") {
			ln = strings.TrimSpace(ln)
			if !strings.HasPrefix(ln, "tmp__") {
				continue
			}
			rest := strings.ReplaceAll(strings.TrimPrefix(ln, "tmp__"), "__", "/")
			landed["~/tmp/"+rest] = true
		}
	}
	l := &linter{landed: landed, exempt: exempt, root: *root, strict: *strict, window: *window, lines: make(map[string]int)}
	if err := l.index(); err != nil {
		return err
	}
	for _, f := range files {
		if catSet[f] {
			l.catalogued += citationCount(f)
			continue // QUOTATION: a catalogue of known-bad citations is not itself a claim
		}
		if err := l.checkFile(f); err != nil {
			return err
		}
	}
	// An exemption that suppresses nothing reads as a known gap that is still
	// owed, when in fact nothing is there. The narrowing in
	// assertsGeneratedEvidence retires four of these at once, and without this
	// check they would sit in the freeze list forever, inflating the residue
	// every reader counts. Same disease as the clause it serves.
	if len(files) > 1 {
		// A path-wide errata exemption that suppresses nothing is worse
		// than stale: it is a blind spot. Exemptions resolve through
		// baseCite, so an errata naming a path with no line span pardons
		// EVERY span of that file -- which is what an errata is for when
		// the file's cited lines became historical, and a silent hole
		// when they did not. Requiring the pardon to have suppressed
		// something separates the two without asking anyone to keep a
		// line number in a config file.
		//
		// A SPANNED key is not held to this. An errata's job is to
		// enumerate the stale spans of the path it pardons, so most of
		// those keys are documentation and pardon nothing on their own.
		// Only the path-wide form opens a hole.
		//
		// This is refused rather than counted. A self-pardoning errata is
		// malformed input, not a defect in the corpus: every number below
		// it was computed with a hole in it, so reporting them as a
		// problem class would invite someone to budget the hole. The
		// exit status is the answer.
		//
		// Backticking the eleven source files of the 2026-09-11 split
		// exempted all eleven from line-range checks, and backticking
		// the fifteen records it pointed at exempted those too. Planting
		// a line number that does not exist was the only thing that
		// revealed either; this reports them without the plant.
		var blind []string
		for k := range l.exempt {
			if strings.Contains(k, ":") || l.errataFired[k] {
				continue
			}
			blind = append(blind, k)
		}
		sort.Strings(blind)
		l.blindExemptions = blind
		var stale []string
		for k := range ephemeralExempt {
			if !l.exemptFired[k] {
				stale = append(stale, k)
			}
		}
		sort.Strings(stale)
		for _, k := range stale {
			l.problems = append(l.problems, problem{k, 0, l.total, "stale-exemption", k,
				"frozen in ephemeralExempt but suppresses nothing; remove the key"})
		}
		// A withdrawal banner naming a line that asserts nothing is the same
		// disease: it reads as a retracted claim while retracting nothing,
		// and it would let a record accumulate the appearance of having
		// disposed of its residue.
		var empty []string
		for _, cache := range []map[string]map[int]bool{l.withdrawnCache, l.verifiedCache} {
			for spec, named := range cache {
				for n := range named {
					k := fmt.Sprintf("%s:%d", filepath.Base(spec), n)
					if !l.withdrawalFired[k] {
						empty = append(empty, k)
					}
				}
			}
		}
		sort.Strings(empty)
		for _, k := range empty {
			l.problems = append(l.problems, problem{k, 0, l.total, "stale-withdrawal", k,
				"a WITHDRAWN banner names this line, but it asserts no generated content; remove it from the banner"})
		}
	}

	// A citation linter that enumerates nothing exits 0 and reads as a
	// clean tree. Refuse that outcome: an empty population is a broken
	// instrument, not a result.
	if l.total == 0 {
		return fmt.Errorf("no citations found in %d specification records: empty population", len(files))
	}
	l.report(os.Stdout)
	// Refused after the report so the counts are visible for diagnosis, and
	// refused rather than counted so nobody can budget the hole.
	if len(l.blindExemptions) > 0 {
		for _, k := range l.blindExemptions {
			fmt.Fprintf(os.Stdout, "blind-exemption: %s: an errata pardons every line "+
				"span of this path and suppresses nothing, so its citations are "+
				"ungraded; drop the code span around the path\n", k)
		}
		return fmt.Errorf("%d blind exemption(s): the errata pardons a path whose line "+
			"numbers are still live, so every count above was computed with a hole in it",
			len(l.blindExemptions))
	}
	if len(l.problems) > 0 || len(l.missingTwin) > 0 {
		if len(l.missingTwin) > 0 {
			fmt.Fprintf(os.Stderr, "speclint: %d landed-twin evidence file(s) MISSING\n", len(l.missingTwin))
		}
		os.Exit(1)
	}
	return nil
}

// A problem is one failed citation.
type multiHit struct {
	path  string
	spans string
	paths []string
}

type problem struct {
	spec  string // spec file
	line  int    // line in the spec
	ord   int    // ordinal of the citation within the whole run
	kind  string // missing-file, line-range, quote
	cite  string // the citation as written
	extra string
}

type linter struct {
	exempt          map[string]bool
	errataFired     map[string]bool
	blindExemptions []string

	// Content of a path at a commit, for citations that pin one. Cached
	// because a record cites the same commit many times.
	blobs       map[string]string
	blobErrs    map[string]error
	landed      map[string]bool
	landedTwins []string
	missingTwin []string
	multiHit    []multiHit
	root        string
	strict      bool
	window      int
	problems    []problem

	total             int
	checked           int // citations whose path resolved
	bare              int // citations naming a file with no directory
	suffixes          int // tokens that are filename suffixes discussed in prose
	catalogued        int
	spanned           int                            // resolved citations carrying a line span
	quoted            int                            // spans -strict actually adjudicated
	unquoted          int                            // spans -strict skipped for want of a fragment
	lines             map[string]int                 // source file -> line count, or -1 if absent
	byBase            map[string][]string            // basename -> paths in the tree
	declsCache        map[string]map[string]declSpan // Go file -> declaration sites
	declsErr          map[string]error               // Go file -> why it could not be read
	ephemeral         int                            // citations naming a generated artifact
	ephemeralOK       int                            // …of those, ones carrying a recipe
	ephemeralFrozen   int                            // …of those, known-bare and frozen in ephemeralExempt
	ephemeralAnchored int                            // …of those, covered by a generator invocation elsewhere in the record
	ephemeralNamed    int                            // citations that name a generated artifact without asserting its contents
	exemptFired       map[string]bool                // ephemeralExempt keys that actually suppressed something

	// ephemeralWithdrawn counts citations whose generated-content claim its
	// record has formally withdrawn. A withdrawal is not a second freeze:
	// a frozen citation still asserts, and is owed a command nobody has; a
	// withdrawn one has stopped asserting, so nothing is owed. The
	// distinction matters because these records are agent-authored, which
	// is provable from the citing commits' notes, so "ask the author for
	// the command" names a person who does not exist. A claim whose
	// provenance cannot be recovered should stop claiming, not wait
	// forever for evidence.
	ephemeralWithdrawn  int
	ephemeralReverified int                     // …of the recipe-carrying ones, those whose recipe is an appended VERIFIED banner
	withdrawalFired     map[string]bool         // banner-named lines that actually suppressed something
	withdrawnCache      map[string]map[int]bool // spec -> lines its banner withdraws
	verifiedCache       map[string]map[int]bool // spec -> lines its banner re-derives

	nonGo       int // spans citing a file this instrument cannot parse
	unparseable int // spans whose cited Go file did not yield declarations
	disagree    int // spans where AST and proximity verdicts differ
}

// index records every file in the tree by basename so that a citation naming
// a file without its directory can still be resolved when the name is unique.
//
// Only git-tracked files are indexed. The basename index exists to answer "is
// this name unique in the repository", and an untracked file is not in the
// repository: it is whatever the last test run happened to leave on this
// machine. swiftgen/testdata holds ten gen<hash>/ directories of which exactly
// one has any tracked file, and each carries a conformance.json and a
// swiftgen.json -- so a bare `conformance.json` was reported ambiguous against
// twelve candidates, eleven of which no other checkout has. A new hash dir
// appeared mid-session while a test run was in flight and the candidate list
// grew under the linter's feet.
//
// That made this tool's own count depend on which tests were last run, which
// is the exact property -- reproducibility of evidence paths -- it was built to
// measure. Untracked files are still resolvable when a citation names their
// full path; they are only barred from deciding whether a bare name is unique.
func (l *linter) index() error {
	l.byBase = make(map[string][]string)
	tracked, err := trackedFiles(l.root)
	if err != nil {
		return err
	}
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
		if tracked != nil && !tracked[p] {
			return nil
		}
		l.byBase[name] = append(l.byBase[name], p)
		return nil
	})
}

// trackedFiles returns the set of absolute paths git tracks under root, or nil
// when root is not a git checkout.
//
// A nil set means "index everything", deliberately: running this tool over an
// exported tarball must still work. It degrades to the old, less reproducible
// behaviour rather than reporting every citation as unresolvable, and the
// summary says which mode ran so a count is never compared across the two.
func trackedFiles(root string) (map[string]bool, error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		return nil, nil // not a checkout, or no git: index everything
	}
	set := make(map[string]bool)
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel != "" {
			set[filepath.Join(root, rel)] = true
		}
	}
	if len(set) == 0 {
		return nil, nil
	}
	return set, nil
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
// histRE matches a "By declaring file:" style count table: two or more
// backticked filename-shaped tokens each followed by a number. That is data
// about the corpus, not a claim that a file exists at a path.
var histRE = regexp.MustCompile("(`[A-Za-z0-9_./~-]+`\\s+[0-9]+[,;]\\s*){2,}")

// A citation may pin the commit it was measured at, as path@sha:line. Line
// numbers in a record are a claim about a tree at a moment; unpinned, that
// moment is implicit and the claim rots the first time the file moves. Pinned,
// the claim is about an object git will hold forever, so it is checkable for
// as long as the repository exists and can never need repair.
var citeRE = regexp.MustCompile("`([A-Za-z0-9_./~-]*[A-Za-z0-9_-]\\.(?:go|swift|json|md|s|h|txt|tbd))(?:@([0-9a-f]{7,40}))?((?::[0-9]+(?:-[0-9]+)?)(?:,[0-9]+(?:-[0-9]+)?)*)?`")

// identRE matches a backticked identifier, used as a quote fragment.
var identRE = regexp.MustCompile("`([A-Za-z_][A-Za-z0-9_.]*)`")

func (l *linter) checkFile(spec string) error {
	data, err := os.ReadFile(spec)
	if err != nil {
		return err
	}
	inFence := false
	lines := strings.Split(string(data), "\n")
	// Register this record's disposition banners before walking its
	// citations. Reading them lazily, only when a generated-artifact
	// citation asks, would leave a banner in a record that has no such
	// citation entirely unseen -- and an unseen banner is exactly the
	// stale-disposition case the check below exists to catch.
	l.withdrawnAt(spec, lines)
	l.verifiedAt(spec, lines)
	for i, text := range lines {
		if strings.HasPrefix(strings.TrimSpace(text), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if histRE.MatchString(text) {
			continue // count-table line: data about the corpus, not citations
		}
		for _, m := range citeRE.FindAllStringSubmatchIndex(text, -1) {
			path := text[m[2]:m[3]]
			at := ""
			if m[4] >= 0 {
				at = text[m[4]:m[5]]
			}
			spans := ""
			if m[6] >= 0 {
				spans = text[m[6]:m[7]]
			}
			if at != "" {
				l.checkPinned(spec, i+1, path, at, spans)
				continue
			}
			l.checkCitation(spec, i+1, text, path, spans)
			l.checkEphemeral(spec, i+1, lines, text, path, spans)
		}
	}
	return nil
}

// generatedArtifacts are basenames that no checkout holds at rest: a run of
// the generator produces them. A citation naming one is a citation to a file
// that existed during somebody's run.
//
// An explicit list, not a pattern, for the reason given at suffixPatterns: a
// rule that guessed which names are generated would quietly start policing
// citations nobody meant it to.
var generatedArtifacts = map[string]bool{
	"conformance.json": true,
	"swiftgen.json":    true,
}

// recipeRE matches the means to regenerate a produced artifact: the generator
// invoked directly, or a named gate that produces it as a side effect. A named
// gate counts because `TestB0LedgerGate` regenerates the artifact and compares
// it -- an earlier pass of this check treated only commands as recipes and put
// eleven reproducible citations in the failure list.
var recipeRE = regexp.MustCompile(`swiftgo\s+(gen|ledger)\b|go run \./cmd/swiftgo|go test\b|\bTest[A-Z]\w+|_test\.go`)

// provenanceRE matches the OTHER way a record can say what produced an
// artifact: naming the commit it was produced at.
//
// This is the stronger form, and the check used to reject it. A command line
// names a program whose output depends on the host SDK -- the 666/617 split
// recorded in the section-5 ledger is two hosts running the same command and
// getting different corpora -- while a commit names the exact tree. Flagging
// the better provenance and accepting the weaker one taught authors to write
// the wrong thing.
//
// A regeneration verb alone is NOT enough: "swiftgen.json -- regenerated."
// asserts that it happened and still leaves nobody able to reproduce it. The
// hash is what makes the claim checkable, so both parts are required.
var provenanceRE = regexp.MustCompile(`(?i)\b(regenerated|generated|produced|emitted|refreshed|derived)\b[^.\n]{0,40}?` + "`" + `[0-9a-f]{7,40}` + "`")

// ephemeralWindow is how far from a citation a recipe may sit and still be
// taken to belong to it.
const ephemeralWindow = 10

// backtickRE matches a backticked span, including the citation the caller is
// grading. Stripping these before reading a line leaves the author's own
// sentence: the line numbers inside a citation are not the author saying a
// number, and counting them as one made every source read look like a
// measurement.
var backtickRE = regexp.MustCompile("`[^`]*`")

// countRE matches a cardinal number written as prose. "V6" and "27.0" are not
// counts; a bare 25 in a sentence about a generated file almost always is.
var countRE = regexp.MustCompile(`(?:^|[^0-9A-Za-z.])[0-9]+(?:$|[^0-9A-Za-z.])`)

// producedRE matches an author saying the artifact was made. provenanceRE is
// the stronger form of this -- it additionally requires a commit hash, and
// satisfies the clause outright. This weaker form only establishes that the
// sentence is ABOUT production, which is what makes a recipe owed.
var producedRE = regexp.MustCompile(`(?i)\b(regenerated|generated|produced|emitted|refreshed|written by|output of)\b`)

// hashCiteRE matches a backticked commit hash. An author who names a commit
// beside a generated artifact is pinning one tree's version of it -- "the
// refusal in conformance.json was introduced by 34860c5" says what is IN the
// file, with no number and no production verb anywhere in the sentence. That
// phrasing was owed a recipe under the old criterion and stayed owed under the
// new one only because TestCommitProvenanceIsARecipe already asserted it. The
// expectation was kept and the rule widened, rather than the other way round.
var hashCiteRE = regexp.MustCompile("`[0-9a-f]{7,40}`")

// evidenceTagRE matches the tags that announce a measured claim.
var evidenceTagRE = regexp.MustCompile(`\[(PROVED|MEASURED|OBSERVED|COUNTED|RAN):`)

// inferredTagRE matches the tag that announces a selected policy: a statement
// about what the schema SHOULD be, which no run produces and no command
// regenerates.
var inferredTagRE = regexp.MustCompile(`\[INFERRED:`)

// assertsGeneratedEvidence reports whether this citation claims the generated
// artifact's CONTENT, as against merely naming the file.
//
// Clause 6 asks whether evidence is reproducible. Applied to every mention of a
// generated basename it could not reach zero, and amendment 14 established why:
// of eleven citations, at least five were not requests for a command at all --
// two describe the JSON schema (one of them selecting a schema that does not
// exist yet), and three are this project's own prose about the residue. Asking
// their authors for a regeneration command turns a source-backed statement into
// a different claim than the one they made.
//
// The narrowing is therefore to what the clause was always for: a citation is
// owed a recipe when it asserts something the artifact's contents decide.
//
//   - a line span into the artifact -- `swiftgen.json:5-6` reads one instance,
//     not the shape of the format
//   - a cardinal number in the author's own prose -- "the contributions sum to
//     25" is a count off a run
//   - a production verb -- "regenerated", "emitted"
//   - an evidence tag -- [PROVED:, [MEASURED:
//
// A source citation sitting beside the claim does NOT excuse it. That exemption
// is the obvious one to want and it is exactly the hole to refuse: anyone could
// clear a missing recipe by writing [READ: some.go:1-2] next to a measurement.
// Nothing below consults [READ:].
//
// [INFERRED:] is the one tag that withdraws a citation, because it announces a
// selected policy rather than a reported result -- and even
// that is refused when the line carries a span or a count, so the tag cannot be
// used to launder a real measurement either.
//
// The author is selecting a policy there, not reporting a result.
func assertsGeneratedEvidence(text, spans string) bool {
	prose := backtickRE.ReplaceAllString(text, " ")
	hasHardEvidence := spans != "" || countRE.MatchString(prose) || hashCiteRE.MatchString(text)
	if inferredTagRE.MatchString(text) && !hasHardEvidence {
		return false
	}
	return hasHardEvidence || producedRE.MatchString(prose) || evidenceTagRE.MatchString(text)
}

// outputDirRE captures the -o argument of a generator invocation.
var outputDirRE = regexp.MustCompile(`-o\s+(\S+)`)

// recordGenerates reports whether this record contains a generator invocation
// that produces the cited artifact, anywhere in the document.
//
// Proximity alone was the wrong model. A record states the command that made
// its evidence ONCE, near the top, and then discusses the results for hundreds
// of lines; ephemeralWindow could never see it. Seven citations were being
// called bare while their exact command sat in the same immutable file --
// k3-cryptokit-family cites internal/cryptokit/swiftgen.json at :13 and runs
// `swiftgo gen ... -o internal/cryptokit` at :134.
//
// The link is the OUTPUT PATH, not the distance: the invocation's -o directory
// must be the directory the citation names. That is why this is a narrowing
// rather than a hole -- a record containing some unrelated generator command
// does not excuse an artifact that command never writes. A citation carrying no
// directory at all is covered by any generator invocation in the record,
// because a dated record concerns one module and its own subject disambiguates.
func recordGenerates(lines []string, path string) bool {
	dir := filepath.Dir(path)
	for i, line := range lines {
		if !recipeRE.MatchString(line) && !strings.Contains(line, "swiftgo gen") {
			continue
		}
		// The invocation is a shell command and is almost always wrapped:
		// k3-cryptokit-family opens `swiftgo gen ... \` at :134 and does not
		// reach -o until :138. Joining the backslash continuations is what
		// lets the marker and the output path be seen together; matching a
		// single line finds neither of the seven real cases.
		cmd := line
		for j := i; j < len(lines)-1 && strings.HasSuffix(strings.TrimRight(lines[j], " "), `\`); j++ {
			cmd += " " + strings.TrimSpace(lines[j+1])
		}
		for _, m := range outputDirRE.FindAllStringSubmatch(cmd, -1) {
			out := strings.Trim(m[1], "\"'`")
			if dir == "." || dir == "" {
				return true // bare basename; the record's own subject names the module
			}
			if out == dir || strings.HasSuffix(dir, "/"+strings.TrimPrefix(out, "./")) ||
				strings.HasSuffix(out, "/"+dir) || strings.HasPrefix(dir, out+"/") {
				return true
			}
		}
	}
	return false
}

// checkEphemeral reports a citation to a generated artifact that carries no
// means of regenerating it.
//
// This is clause 6's actual question -- "are evidence paths and inputs
// reproducible" -- asked mechanically. `[PROVED: histogram of today's
// conformance.json]` names a real file, produced by a real run, on a machine
// whose SDK has since moved; "today" stopped meaning anything the next
// morning. A citation like that cannot be graded by resolving a path, which is
// why every path-resolving class in this linter reported it as fine.
//
// The known residue is frozen in ephemeralExempt rather than fixed. Fixing it
// means writing each author's actual command into the record, which only
// someone with that run's context can do; inventing one would be worse than
// the gap. What this check buys is that the residue cannot GROW silently: a
// new citation to a generated artifact without a recipe goes red on the day it
// is written, when its author is still present to say what produced it.
// withdrawalRE matches a record's own withdrawal banner. The banner is
// appended at the end of a spec, which is the only place these records may be
// edited, and names the lines whose generated-content claim it withdraws.
//
//	<!-- WITHDRAWN 2026-08-28: lines 87,122 — reason -->
var withdrawalRE = regexp.MustCompile(`(?m)^<!-- WITHDRAWN [0-9]{4}-[0-9]{2}-[0-9]{2}: lines ([0-9, ]+)`)

// verifiedRE matches the other disposition a record can append. WITHDRAWN
// retracts a claim nothing can back; VERIFIED keeps one that was re-derived
// against the committed tree, and carries the command that re-derives it. The
// two are not interchangeable: withdrawing a claim that is TRUE loses a
// result, and verifying one that is unbacked invents evidence.
//
//	<!-- VERIFIED 2026-08-28 at <commit>: lines 52 — <command> -->
var verifiedRE = regexp.MustCompile(`(?m)^<!-- VERIFIED [0-9]{4}-[0-9]{2}-[0-9]{2} at [0-9a-f]{7,40}: lines ([0-9, ]+)`)

// withdrawnAt returns the lines spec withdraws, parsed from its banners.
func (l *linter) withdrawnAt(spec string, lines []string) map[int]bool {
	if l.withdrawnCache == nil {
		l.withdrawnCache = map[string]map[int]bool{}
	}
	if got, ok := l.withdrawnCache[spec]; ok {
		return got
	}
	out := bannerLines(withdrawalRE, lines)
	l.withdrawnCache[spec] = out
	return out
}

// verifiedAt returns the lines spec re-derived against the committed tree.
func (l *linter) verifiedAt(spec string, lines []string) map[int]bool {
	if l.verifiedCache == nil {
		l.verifiedCache = map[string]map[int]bool{}
	}
	if got, ok := l.verifiedCache[spec]; ok {
		return got
	}
	out := bannerLines(verifiedRE, lines)
	l.verifiedCache[spec] = out
	return out
}

// bannerLines collects the line numbers named by every banner re matches.
func bannerLines(re *regexp.Regexp, lines []string) map[int]bool {
	out := map[int]bool{}
	for _, m := range re.FindAllStringSubmatch(strings.Join(lines, "\n"), -1) {
		for field := range strings.SplitSeq(m[1], ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(field)); err == nil {
				out[n] = true
			}
		}
	}
	return out
}

func (l *linter) checkEphemeral(spec string, specLine int, lines []string, text, path, spans string) {
	if !generatedArtifacts[filepath.Base(path)] {
		return
	}
	if !assertsGeneratedEvidence(text, spans) {
		l.ephemeralNamed++
		return
	}
	l.ephemeral++
	lo, hi := max(0, specLine-1-ephemeralWindow), min(len(lines), specLine+ephemeralWindow)
	window := strings.Join(lines[lo:hi], "\n")
	if recipeRE.MatchString(window) || provenanceRE.MatchString(window) {
		l.ephemeralOK++
		return
	}
	if recordGenerates(lines, path) {
		l.ephemeralAnchored++
		l.ephemeralOK++
		return
	}
	if l.verifiedAt(spec, lines)[specLine] {
		l.ephemeralOK++
		l.ephemeralReverified++
		if l.withdrawalFired == nil {
			l.withdrawalFired = map[string]bool{}
		}
		l.withdrawalFired[fmt.Sprintf("%s:%d", filepath.Base(spec), specLine)] = true
		return
	}
	if l.withdrawnAt(spec, lines)[specLine] {
		l.ephemeralWithdrawn++
		if l.withdrawalFired == nil {
			l.withdrawalFired = map[string]bool{}
		}
		l.withdrawalFired[fmt.Sprintf("%s:%d", filepath.Base(spec), specLine)] = true
		return
	}
	if key := fmt.Sprintf("%s:%d", filepath.Base(spec), specLine); ephemeralExempt[key] {
		if l.exemptFired == nil {
			l.exemptFired = map[string]bool{}
		}
		l.exemptFired[key] = true
		l.ephemeralFrozen++
		return
	}
	l.problems = append(l.problems, problem{spec, specLine, l.total,
		"ephemeral-bare", path,
		"names a generated artifact that nothing in this record produces; " +
			"state the command, or cite it near one"})
}

// checkPinned adjudicates a citation that names the commit it was measured
// at: path@sha:line. The content is read from git, not from the working tree,
// so the answer does not depend on what the tree looks like today.
//
// This is the citation form that cannot rot. An unpinned line number is a
// claim about whichever tree the reader happens to have, and the corpus
// carries 156 line-range and missing-file problems that are exactly that
// claim going stale -- 149 of them naming Go files that moved. None of those
// is repairable by editing the cited file, and freezing the RECORD does not
// help, because the thing that moved is the code. Pinning moves the claim to
// an object git keeps forever.
//
// A failure here is a real defect the author can fix, not rot: either the sha
// is wrong, or the file genuinely did not say that there.
func (l *linter) checkPinned(spec string, specLine int, path, at, spans string) {
	l.total++
	src, err := l.gitShow(at, path)
	if err != nil {
		l.problems = append(l.problems, problem{spec, specLine, l.total,
			"pinned-missing", path + "@" + at + spans,
			"git cannot read that path at that commit: " + err.Error()})
		return
	}
	l.checked++
	if strings.TrimPrefix(spans, ":") == "" {
		return
	}
	l.spanned++
	n := strings.Count(src, "\n")
	if !strings.HasSuffix(src, "\n") && src != "" {
		n++
	}
	for _, span := range strings.Split(strings.TrimPrefix(spans, ":"), ",") {
		if span == "" {
			continue
		}
		if _, hi := parseSpan(span); hi > n {
			l.problems = append(l.problems, problem{spec, specLine, l.total,
				"pinned-range", path + "@" + at + spans,
				fmt.Sprintf("%s had %d lines at %s", path, n, at)})
		}
	}
}

// gitShow reads a path's content at a commit, caching by both, because a
// record cites the same commit many times over.
func (l *linter) gitShow(at, path string) (string, error) {
	key := at + ":" + path
	if l.blobs == nil {
		l.blobs = map[string]string{}
		l.blobErrs = map[string]error{}
	}
	if s, ok := l.blobs[key]; ok {
		return s, nil
	}
	if err, ok := l.blobErrs[key]; ok {
		return "", err
	}
	// Run git in the linted tree, not the process's directory. The paths in
	// a citation are relative to the corpus root, and a git invoked
	// elsewhere resolves them against a different repository or none.
	out, err := exec.Command("git", "-C", l.root, "show", key).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			err = errors.New(strings.TrimSpace(string(ee.Stderr)))
		}
		l.blobErrs[key] = err
		return "", err
	}
	l.blobs[key] = string(out)
	return string(out), nil
}

func (l *linter) checkCitation(spec string, specLine int, text, path, spans string) {
	l.total++
	cite := path + spans
	twinRel := ""
	if strings.HasPrefix(path, "~/") {
		twinRel = "docs/specs/evidence-2026-08-25/" +
			strings.ReplaceAll(strings.TrimPrefix(path, "~/"), "/", "__")
	}
	src, n := l.resolve(spec, path)
	if n < 0 && twinRel != "" && l.landed[path] {
		// Landed per manifest but the durable copy is gone: rot of the
		// evidence itself. This is never downgraded to external — the whole
		// point of landing the artifact was that its loss is visible.
		l.problems = append(l.problems, problem{spec, specLine, l.total,
			"missing-landed-twin", cite + spans,
			"durable copy GONE: restore " + twinRel + " from git history"})
		return
	}
	if n < 0 {
		if len(l.byBase[path]) > 1 {
			if soleCandidateNamedBy(spec, l.byBase[path]) != "" {
				l.checked++
				return
			}
			l.problems = append(l.problems, problem{spec, specLine, l.total,
				"ambiguous", cite + spans,
				"candidates: " + strings.Join(l.byBase[path], ", ")})
			return
		}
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
			if suffixPatterns[path] {
				// A filename SUFFIX discussed in prose, not a file.
				l.suffixes++
				return
			}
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
	var ranges [][2]int
	for _, span := range strings.Split(strings.TrimPrefix(spans, ":"), ",") {
		if span == "" {
			continue
		}
		lo, hi := parseSpan(span)
		if hi > n {
			if l.exempt[cite] || l.exempt[baseCite(cite)] {
				if l.errataFired == nil {
					l.errataFired = map[string]bool{}
				}
				// Record both spellings: the pardon may have come
				// from the exact citation or from the path.
				if l.exempt[cite] {
					l.errataFired[cite] = true
				}
				if l.exempt[baseCite(cite)] {
					l.errataFired[baseCite(cite)] = true
				}
				continue
			}
			l.problems = append(l.problems, problem{spec, specLine, ord, "line-range", cite,
				fmt.Sprintf("%s has %d lines", src, n)})
			continue
		}
		ranges = append(ranges, [2]int{lo, hi})
	}
	// Adjudicate the quote once over ALL the citation's ranges. A record that
	// writes `swiftgen.go:18-51,286-295` is citing one symbol at two places;
	// requiring it to sit in every range manufactures a failure.
	if l.strict && len(ranges) > 0 {
		l.checkQuote(spec, specLine, ord, text, src, ranges, cite)
	}
}

// nearby is the superseded proximity test, retained only so that the two
// verdicts can be compared. It reports whether id appears as a literal
// substring within l.window lines of any cited range.
func (l *linter) nearby(all [][]byte, ranges [][2]int, id string) bool {
	for _, r := range ranges {
		from, to := max(0, r[0]-1-l.window), min(len(all), r[1]+l.window)
		if from >= to {
			continue
		}
		if bytes.Contains(bytes.Join(all[from:to], []byte("\n")), []byte(id)) {
			return true
		}
	}
	return false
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

// checkQuote adjudicates a citation's line span against the declaration site
// of a symbol named beside it in the record.
//
// The check resolves each backticked fragment on the spec line to a
// declaration in the cited file and asks whether the cited lines are where
// that declaration lives. It does NOT ask whether the fragment appears as a
// substring near the cited line. That older test failed every qualified
// citation -- `Loop.Run` against `func (l *Loop) Run(` -- regardless of
// whether the line was right, and it passed on any chance occurrence of a
// short identifier within an arbitrary window.
//
// A fragment that is not declared in the cited file is NOT adjudicable here:
// prose routinely names several referents in one sentence, and requiring all
// of them to live in one cited file manufactures failures. Such a span is
// counted as skipped, never as passing.
//
// A span passes if the cited lines touch the declaration, or if the symbol's
// own identifier occurs literally inside the cited lines -- a citation may
// legitimately point at a use rather than a definition.
func (l *linter) checkQuote(spec string, specLine, ord int, text, src string, ranges [][2]int, cite string) {
	var want []string
	seen := make(map[string]bool)
	for _, m := range identRE.FindAllStringSubmatch(text, -1) {
		id := m[1]
		if strings.Contains(id, ".go") || len(id) < 4 || seen[id] {
			continue
		}
		seen[id] = true
		want = append(want, id)
	}
	if len(want) == 0 {
		l.unquoted++
		return
	}
	// Only Go sources can be resolved. Anything else is unadjudicated, and
	// must be reported as such rather than silently passed.
	if !strings.HasSuffix(src, ".go") {
		l.nonGo++ // Swift, assembly, testdata: out of this instrument's reach
		l.unquoted++
		return
	}
	d, ok := l.declsCache[src]
	if !ok {
		var err error
		d, err = decls(src)
		if l.declsCache == nil {
			l.declsCache = make(map[string]map[string]declSpan)
			l.declsErr = make(map[string]error)
		}
		l.declsCache[src], l.declsErr[src] = d, err
	}
	if d == nil {
		// The instrument could not read the cited file. Report it as its own
		// class. Counting it as a silent skip would let a file this check
		// cannot parse look indistinguishable from one it checked and liked.
		l.unparseable++
		l.problems = append(l.problems, problem{spec, specLine, ord, "unparseable", cite,
			fmt.Sprintf("%s: %v; citation NOT adjudicated", src, l.declsErr[src])})
		return
	}

	body, err := os.ReadFile(src)
	if err != nil {
		l.unquoted++
		return
	}
	all := bytes.Split(body, []byte("\n"))
	cited := ""
	for _, r := range ranges {
		if r[0] >= 1 && r[0]-1 < len(all) {
			cited += string(bytes.Join(all[r[0]-1:min(len(all), r[1])], []byte("\n"))) + "\n"
		}
	}

	var misses []string
	for _, id := range want {
		site, declared := d[id]
		if !declared {
			continue // not this file's symbol: not adjudicable by it
		}
		hit := strings.Contains(cited, lastSegment(id))
		for _, r := range ranges {
			hit = hit || site.contains(r[0], r[1])
		}
		// Do not let the new instrument quietly overrule the old one. Where
		// the AST verdict and the proximity verdict differ, that difference
		// is data about one of the two checks, and it is counted.
		if hit != l.nearby(all, ranges, id) {
			l.disagree++
		}
		if hit {
			l.quoted++
			return // adjudicated and correct
		}
		misses = append(misses, fmt.Sprintf("%s is declared at %d", id, site.lo))
	}
	if len(misses) == 0 {
		l.unquoted++ // no fragment resolved here: no verdict
		return
	}
	l.quoted++
	l.problems = append(l.problems, problem{spec, specLine, ord, "quote", cite,
		strings.Join(misses, "; ")})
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
		// X1 landed-twin resolution: a ~/tmp citation whose artifact was
		// copied into docs/specs/evidence-2026-08-25/ resolves there. The
		// mapping is reported as a "landed-twin" note in the summary, and a
		// missing twin still fails (missing-file) rather than passing.
		//
		// Two directories are searched, not one. A landed .go artifact is
		// carried under testdata/ so the go tool does not try to build it;
		// 25ea116 moved two such files there and this resolver, which knew
		// only the flat directory, then reported both as "durable copy GONE:
		// restore from git history". The evidence was present the whole time
		// and the instruction was wrong. A resolver that knows one of the two
		// places an artifact may legitimately live reports rot that is not
		// rot, which costs more than the missing citation it was built to find.
		slug := strings.ReplaceAll(strings.TrimPrefix(path, "~/"), "/", "__")
		for _, dir := range []string{"docs/specs/evidence-2026-08-25/", "docs/specs/evidence-2026-08-25/testdata/"} {
			twin := filepath.Join(l.root, dir+slug)
			if n := countLines(twin); n >= 0 {
				l.landedTwins = append(l.landedTwins, path+" -> "+dir+filepath.Base(twin))
				return twin, n
			}
		}
		return "", -1
	}
	if strings.Contains(path, "/") {
		cand = append(cand,
			filepath.Join(l.root, path),
			filepath.Join(filepath.Dir(spec), path),
			filepath.Join(l.root, strings.TrimLeft(path, "./")),
			filepath.Join(l.root, "swiftclosure", "testdata", filepath.Base(path)),
			filepath.Join(l.root, "internal", "fixture", filepath.Base(path)),
			filepath.Join(l.root, "internal", "swiftuiprobe", "testdata", strings.TrimPrefix(path, "testdata/")),
			filepath.Join(l.root, "..", "swiftui", "examples", strings.TrimPrefix(path, "examples/")),
			filepath.Join(l.root, "..", "swiftui", "examples", filepath.Base(path)),
			filepath.Join(l.root, "..", "swiftui", path))
	} else if hits := l.byBase[path]; len(hits) == 1 {
		cand = append(cand, hits[0])
	} else if len(l.byBase[path]) > 1 {
		// Disambiguation by the citing record's own subject: the record's
		// base name names the module it concerns. Resolve ONLY if exactly
		// one candidate's directory components answer to that name — a
		// wrong resolution is worse than a visible ambiguity, because an
		// ambiguous row is seen again while a wrongly-resolved one is
		// counted as evidence and never looked at.
		if only := soleCandidateNamedBy(spec, l.byBase[path]); only != "" {
			cand = append(cand, only)
		} else {
			l.multiHit = append(l.multiHit, multiHit{path: path, paths: l.byBase[path]})
		}
	}
	_ = spec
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

// citationCount counts backticked path[:span] citations in a file.
func citationCount(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return len(citeRE.FindAllString(string(data), -1))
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

// reportCoverage states what fraction of the corpus was adjudicated, and it
// runs first.
//
// "Resolved" means a citation names a path that exists. It says nothing about
// whether the cited lines hold what the record claims: that is adjudication, it
// happens only in checkQuote, and checkQuote runs only under -strict and only
// on a span with a fragment to check against. So the problem count is a verdict
// on the adjudicated minority -- outside -strict, on nothing whatsoever -- and
// printing it alone read as a clean bill for the whole population.
//
// It goes at the top because the report is 499 lines and the reader stops
// where the answer looks like it is. A denominator at line 497 is a footnote,
// which is where this one already was.
//
// Keep the colon. The ratchet reads per-class tallies with a regexp matching
// "# <name> <count>" to end of line, so a summary of that shape would be
// counted as a problem class and break the partition it checks.
func (l *linter) reportCoverage(w io.Writer) {
	adjudicated := 0
	if l.strict {
		adjudicated = l.quoted
	}
	share := ""
	if l.total > 0 {
		share = fmt.Sprintf(" (%.1f%%)", 100*float64(adjudicated)/float64(l.total))
	}
	fmt.Fprintf(w, "# quote coverage: %d of %d citations ADJUDICATED against the content "+
		"they claim%s; %d of the %d resolved carry a line span that could be\n",
		adjudicated, l.total, share, l.spanned, l.checked)
	if !l.strict {
		fmt.Fprintf(w, "# quote coverage: -strict is not set, so no line span was read at "+
			"all: every count below is about whether a path exists, not about what is "+
			"written at the line cited\n")
	}
}

func (l *linter) report(w io.Writer) {
	l.reportCoverage(w)
	sort.Slice(l.problems, func(i, j int) bool {
		a, b := l.problems[i], l.problems[j]
		if a.spec != b.spec {
			return a.spec < b.spec
		}
		return a.line < b.line
	})
	for _, mt := range l.missingTwin {
		fmt.Fprintf(w, "missing-landed-twin: %s (the durable copy of this evidence is GONE — restore from git history: docs/specs/evidence-2026-08-25/)\n", mt)
	}
	if l.ephemeral > 0 {
		// Printed unconditionally, including when the frozen count is the
		// whole residue. A freeze that reports nothing is indistinguishable
		// from a clause that passes, which is the failure this project keeps
		// finding; the number has to stay in front of whoever runs the tool.
		fmt.Fprintf(w, "# %d citations assert a generated artifact's contents: %d carry a recipe, %d are withdrawn by their record (provenance unrecoverable), %d are frozen bare (clause 6 residue; see clause6-disposition-2026-08-26.md amendments 10 and 11)\n",
			l.ephemeral, l.ephemeralOK, l.ephemeralWithdrawn, l.ephemeralFrozen)
	}
	if l.ephemeralNamed > 0 {
		// Also unconditional, and for the same reason as the line above. These
		// are citations the narrowed criterion stopped counting; printing the
		// number is what keeps the narrowing honest, because a criterion that
		// quietly shrinks its own population looks exactly like progress.
		fmt.Fprintf(w, "# %d citations name a generated artifact without asserting its contents (not owed a recipe; amendment 14)\n", l.ephemeralNamed)
	}
	if l.catalogued > 0 {
		fmt.Fprintf(w, "# %d citations in catalogue records excluded as QUOTATION (known-bad catalogues cite themselves)\n", l.catalogued)
	}
	for _, t := range l.landedTwins {
		fmt.Fprintf(w, "landed-twin: %s\n", t)
	}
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
		fmt.Fprintf(w, "# quote coverage: of the spans, %d skipped for want of a resolvable "+
			"fragment, %d cite a non-Go file this instrument cannot parse, %d cite a Go file "+
			"that yielded no declarations\n",
			l.unquoted-l.nonGo, l.nonGo, l.unparseable)
		fmt.Fprintf(w, "# quote agreement: %d spans where the declaration verdict and the "+
			"superseded proximity verdict DIFFER\n", l.disagree)
	}
}

// baseCite strips a trailing :line or :lo-hi span from a citation.
//
// Exemptions are looked up through this, so an errata record that names any
// one span of a file pardons EVERY span of that file. That is deliberate -- an
// errata exists because a file's cited line numbers became historical all at
// once -- but it means a record cannot both pardon a path and make a live
// line-range claim about it: the claim pardons itself. A record that mentions
// a file whose spans should still be graded must name it without a code span,
// so this lookup never sees it.
//
// Caught by planting swiftgen/refuse.go:99999 in a record that backticked the
// eleven files of the 2026-09-11 split and watching it not be reported.
func baseCite(cite string) string {
	if i := strings.LastIndex(cite, ":"); i > 0 {
		return cite[:i]
	}
	return cite
}

// soleCandidateNamedBy disambiguates an ambiguous citation using the citing
// record's own subject, and returns "" whenever it cannot do so unambiguously.
//
// A record named k2-cryptokit-incremental-2026-08-18.md that cites
// "conformance.json" means internal/cryptokit's: it is about one module and
// says so in its file name. That signal was already on disk and unused, which
// is why two names -- conformance.json and swiftgen.json -- accounted for 44
// of the 65 ambiguous citations, each offering the same dozen candidates.
//
// EXACTLY ONE match is required, and that is the whole safety argument. A
// wrong disambiguation is worse than an ambiguous one: an ambiguous citation
// is visibly unresolved, while a wrongly-resolved one is counted as evidence
// and never looked at again. Where two candidates both answer to the record's
// name, or none does, the citation stays ambiguous and stays visible.
//
// Matching is on path components rather than substrings, with a four-character
// floor, so that "cryptokit" matches internal/cryptokit/ while "gen" does not
// match every generated fixture directory.
func soleCandidateNamedBy(spec string, candidates []string) string {
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(spec), ".md"))
	var hit string
	for _, c := range candidates {
		matched := false
		for _, part := range strings.Split(filepath.Dir(c), string(filepath.Separator)) {
			if len(part) < 4 {
				continue
			}
			if strings.Contains(base, strings.ToLower(part)) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if hit != "" {
			return ""
		}
		hit = c
	}
	return hit
}

// suffixPatterns are filename SUFFIXES that appear in prose -- "files ending
// in _darwin.go" -- rather than references to files. They support no claim and
// cannot be resolved, because there is nothing to resolve.
//
// This is an explicit list and NOT a pattern, deliberately. The obvious rule --
// "a token starting with _ or . is a suffix" -- would swallow real files:
// docs/specs/evidence-2026-08-25/testdata/tmp__yield-chain__ck__cryptokit.go
// was carried for a while under a leading underscore, and .swiftgen-commit.json
// is an ordinary dotfile name. An exclusion mechanism that over-matches hides
// citations, and a hidden citation is worse than a reported one: the reported
// one is looked at.
//
// A list can only ever hide exactly what it names, and every addition is a diff
// somebody reviews. Six entries is small enough that the pattern buys nothing
// and risks something.
var suffixPatterns = map[string]bool{
	"_arm64.go":       true,
	"_darwin.go":      true,
	"_darwin_test.go": true,
	"_test.go":        true,
	".gen.go":         true,
	".gen_test.go":    true,
}

// ephemeralExempt is the residue that existed when checkEphemeral was written:
// citations to a generated artifact whose records do not say what produced it.
//
// It is a freeze, not a pardon. Each entry is a real gap in clause 6 and is
// enumerated in docs/specs/clause6-disposition-2026-08-26.md, amendment 10; dispositioned individually in amendment 11.
// They are exempt because the fix is the citing author's command, and nobody
// else can supply it without inventing evidence -- the 666/617 SDK split
// recorded in the section-5 ledger is proof that regenerating one of these
// today would not reproduce the artifact the claim was made against.
//
// Keys are per SITE, so one key can suppress more than one citation:
// section5-gate-ledger:3882 names two generated artifacts on one line, which
// is why 6 keys freeze 7 citations.
//
// Four keys were removed on 2026-08-26 when assertsGeneratedEvidence narrowed
// the criterion to citations that assert an artifact's CONTENTS. Those four
// -- completion:103, section5-gate-ledger:3809 and :3834, yield-chain:456 --
// were never owed a command: one selects a future schema, two are this
// project's own prose about the residue, one is a parenthetical path mention.
// They are not pardoned, they are out of scope. A stale-exemption check now
// fails the run if any key here suppresses nothing, because a key that
// suppresses nothing reads as a known gap that is still owed.
//
// completion:71 stayed, and it is worth saying why, because a human reading
// disagrees with the instrument here. Amendment 14 classes it as a schema
// description; the criterion counts it as owed, because the line contains the
// word "generated" as a table row label. The prediction was five removals and
// the instrument produced four. The criterion is not being tuned to agree with
// the prediction: fitting a
// rule to a case it was written to judge is how a criterion stops measuring
// anything.
//
// section5-gate-ledger:3706 was removed when provenanceRE landed: it says
// "regenerated at `34860c5`" and now passes on its own merits. A key that
// suppresses nothing is worse than no key, because it reads as a known gap
// that is still owed.
//
// Entries may be REMOVED, never added. Removing one means somebody wrote the
// command into that record. A new ephemeral-bare citation is meant to go red
// on the day it is written, while its author can still say what produced it.
var ephemeralExempt = map[string]bool{
	// Emptied 2026-08-28. Every key was dispositioned in its own record: five
	// withdrawn, one verified. The freeze's premise was that the fix is "the citing
	// author's command, and nobody else can supply it" -- but the citing commits
	// carry git notes reading model=claude-opus-5[1m], and one carries no note at
	// all. These records are agent-authored. The author whose command the freeze was
	// waiting for does not exist, so waiting was never going to end.
	//
	// Keeping the map, rather than deleting it, so a future bare citation has
	// somewhere to be frozen deliberately -- and so the stale-exemption check above
	// keeps refusing keys that suppress nothing.
}
