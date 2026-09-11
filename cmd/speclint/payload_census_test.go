package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// A payload is a tracked file under docs/specs that is not a spec record: a
// transcript, a probe source, a graph, a census table. Records are prose and
// speclint reads them directly. Payloads are the evidence the prose stands on,
// and nothing reads them at all unless a record cites them by name.
//
// That gap is not hypothetical. Three of the five docs/specs *evidence*.txt
// files are cited by nothing, including by the very spec whose numbers they
// are the only surviving record of. A citation is what makes a payload
// load-bearing: deleting a cited .txt drives unresolved citations up and
// TestSpecCorpusDoesNotDriftFurther red. An uncited payload can be deleted
// with every gate in the repo staying green.
//
// So this gate asks of payloads what instrumentcensus asks of instruments:
// not that they be useful, only that somebody has decided about each one.
//
// docs/specs/**/*.json is excluded because internal/corpusaudit already owns
// it, with both a sha256 pin per file and a cardinality assertion over the
// whole set — a stronger contract than citation.
// censusFile is this file. It names every payload it declares, so once it is
// tracked it would satisfy its own citation check for exactly the files it
// exists to report as uncited. A declaration is not a citation, and a census
// that counts itself is measuring the observer.
const censusFile = "cmd/speclint/payload_census_test.go"

var uncited = map[string]string{
	"docs/specs/swiftui-optional-capability-evidence-2026-08-22.txt": "primary evidence: swiftui-optional-capability-2026-08-22.md:25 asserts a baseline whose numbers exist only here. The record never cites it.",
	"docs/specs/swiftui-pointer-style-link-evidence-2026-08-22.txt":  "primary evidence: swiftui-pointer-style-link-2026-08-22.md:12 cites a run whose timestamps and PASS lines exist only here. The record never cites it.",
	"docs/specs/swiftui-toolbar-role-editor-evidence-2026-08-22.txt": "primary evidence: the 65,594-line export count and the raw oracle output behind swiftui-toolbar-role-editor-2026-08-22.md:54 exist only here. Committed alongside the record in 416b2fb; the record contains neither \"evidence\" nor \".txt\".",
}

// The three rows above are not approval. The repair is one added citation
// each, which would promote them to speclint-enforced at no cost in bytes --
// but docs/README.md:119 and docs/specs/README.md:45 declare these records
// immutable, so adding one is an owner's call, not a linter's. Until that
// ruling, this map is the decision on the record.

func trackedPaths(t *testing.T, root string) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	var files []string
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel != "" && !strings.HasPrefix(rel, ".claude/") {
			files = append(files, rel)
		}
	}
	return files
}

// payloads returns the tracked docs/specs files this gate owns.
func payloads(tracked []string) []string {
	var out []string
	for _, rel := range tracked {
		if !strings.HasPrefix(rel, "docs/specs/") {
			continue
		}
		switch strings.ToLower(filepath.Ext(rel)) {
		case ".md", ".json":
			continue // records speclint reads; json corpusaudit pins
		}
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

// TestEveryPayloadIsCitedOrDeclared fails when a payload appears under
// docs/specs that no tracked file names and no row here accounts for.
func TestEveryPayloadIsCitedOrDeclared(t *testing.T) {
	const root = "../.."
	tracked := trackedPaths(t, root)
	if !slices.Contains(tracked, censusFile) {
		t.Fatalf("censusFile is %q, which is not tracked: this file was renamed and the self-citation skip no longer applies", censusFile)
	}
	want := payloads(tracked)
	if len(want) == 0 {
		t.Fatal("no payloads found; the measurement failed rather than the tree being empty")
	}

	// One pass over the tree: for each payload, has any other tracked file
	// named it, by full path or by base name? Base name counts because that
	// is the form speclint's citeRE matches and the form records use.
	cited := map[string]string{}
	for _, rel := range tracked {
		if rel == censusFile {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			continue // in the index but not the working tree
		}
		body := string(b)
		for _, p := range want {
			if rel == p || cited[p] != "" {
				continue
			}
			if strings.Contains(body, p) || strings.Contains(body, filepath.Base(p)) {
				cited[p] = rel
			}
		}
	}

	for _, p := range want {
		switch {
		case cited[p] != "" && uncited[p] != "":
			t.Errorf("%s is declared uncited but %s names it; drop the row", p, cited[p])
		case cited[p] == "" && uncited[p] == "":
			t.Errorf("uncited payload %s: no tracked file names it. Cite it from the record it belongs to, or declare it here with the decision.", p)
		}
	}

	have := map[string]bool{}
	for _, p := range want {
		have[p] = true
	}
	for _, p := range sortedKeys(uncited) {
		if !have[p] {
			t.Errorf("%s is declared here but is no longer a tracked payload; drop the row", p)
		}
	}
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
