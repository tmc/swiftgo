package speccensus

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// A document that has been superseded says so in its own head. Both spellings
// are in the corpus: completion.md opens "Status: SUPERSEDED 2026-08-18 by
// ...", and the withdrawn records open with a WITHDRAWN banner.
var supersededHeadRE = regexp.MustCompile(`\b(SUPERSEDED|WITHDRAWN)\b`)

// supersededHeadLines is how much of a target is read to decide. A document
// that announces its own supersession does it at the top, where a reader
// arriving from a link sees it; a mention buried in section 3 is prose about
// something else.
const supersededHeadLines = 10

// referenceRE matches both spellings the corpus uses to name another record:
// a markdown link, [`completion.md`](completion.md), and a bare backticked
// path, `docs/specs/completion.md`. Matching only links would miss the worst
// instance found so far -- a sentence calling completion.md "the living status
// page" names it in backticks and cites its SUPERSEDED banner as the support.
var referenceRE = regexp.MustCompile("\\[[^\\]]*\\]\\(([^)]+\\.md)\\)|`([a-zA-Z0-9_./-]+\\.md)`")

// currencyRE matches a paragraph asserting that something is the present state
// of the project. This gate is narrow on purpose: naming a superseded record
// as evidence is correct and the corpus does it about a dozen times. Claiming
// it is current is the defect.
var currencyRE = regexp.MustCompile(`(?i)\b(current|currently|living|latest|remains the|up to date|ordering live|status and ordering)\b`)

// qualifierRE matches a paragraph that marks what it points at as not current.
var qualifierRE = regexp.MustCompile(`(?i)\b(superseded|withdrawn|predecessor|historical|snapshot|no longer|not current)\b`)

// TestNoCurrencyClaimAboutSupersededDoc fails when a document asserts that a
// superseded record is the current state without saying that it is superseded.
//
// This is not a link check. speclint already proves every citation resolves,
// and resolving is exactly what these defects did: one of them cited
// completion.md:1-8 -- the SUPERSEDED banner itself -- as the support for the
// sentence "completion.md remains the living status page". The citation was
// perfect and refuted the claim it was attached to. Nothing read the text on
// the far end of the link, so four banners that were true when written rotted
// silently for a month after the document they pointed at was superseded.
func TestNoCurrencyClaimAboutSupersededDoc(t *testing.T) {
	part, err := Files(repoRoot)
	if err != nil {
		t.Fatalf("partition spec corpus: %v", err)
	}
	var files []string
	for _, name := range append(append(append([]string{}, part.Index...), part.Enduring...), part.Dated...) {
		files = append(files, filepath.Join("docs", "specs", name))
	}
	// The front page is the one document outside docs/specs that steers a
	// reader into it, and it carried this defect too.
	files = append(files, "README.md")
	if len(files) < 50 {
		t.Fatalf("enumerated %d documents, want at least 50: this gate is not reading the corpus", len(files))
	}

	superseded := map[string]bool{} // repo-relative path -> announces its own supersession
	isSuperseded := func(path string) bool {
		if v, ok := superseded[path]; ok {
			return v
		}
		b, err := os.ReadFile(filepath.Join(repoRoot, path))
		if err != nil {
			superseded[path] = false // not a tracked record; speclint owns that
			return false
		}
		lines := strings.SplitN(string(b), "\n", supersededHeadLines+1)
		if len(lines) > supersededHeadLines {
			lines = lines[:supersededHeadLines]
		}
		v := supersededHeadRE.MatchString(strings.Join(lines, "\n"))
		superseded[path] = v
		return v
	}

	var problems []string
	references, supersededTargets := 0, 0
	for _, file := range files {
		b, err := os.ReadFile(filepath.Join(repoRoot, file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		dir := filepath.Dir(file)
		for _, para := range strings.Split(string(b), "\n\n") {
			for _, m := range referenceRE.FindAllStringSubmatch(para, -1) {
				target := m[1]
				if target == "" {
					target = m[2]
				}
				if strings.Contains(target, "://") {
					continue
				}
				references++
				resolved := filepath.Clean(filepath.Join(dir, target))
				if !isSuperseded(resolved) {
					// A bare name may also be written relative to
					// the repo root rather than to the citing file.
					if resolved = filepath.Clean(target); !isSuperseded(resolved) {
						continue
					}
				}
				supersededTargets++
				if !currencyRE.MatchString(para) || qualifierRE.MatchString(para) {
					continue
				}
				problems = append(problems, file+": claims "+resolved+" is current state, and "+resolved+" says it is superseded; say so or point at the governing document")
			}
		}
	}

	// Two vacuity guards. Without them this gate passes by finding nothing
	// to check, which is how a dead join and a dead exclusion entry both
	// shipped green on this project already.
	if references == 0 {
		t.Fatal("no document reference was matched in the whole corpus; the reference pattern is dead")
	}
	if supersededTargets == 0 {
		t.Fatalf("scanned %d references and none resolved to a superseded document; either the corpus has none (then delete this gate) or the head scan is broken", references)
	}
	t.Logf("scanned %d references across %d documents; %d resolve to a superseded record", references, len(files), supersededTargets)

	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}
