package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// checkCorpus reports every way the specs under root disagree with what
// cmd/specfollow would generate. It is the gate's whole judgement, factored
// out so the tests below can run it against corpora with planted faults --
// a gate that has only ever been run against a clean tree has not been shown
// to be able to fail.
func checkCorpus(root string) []string {
	var problems []string
	edges, err := collect(root)
	if err != nil {
		return []string{err.Error()}
	}
	if len(edges) == 0 {
		// Not a return: a corpus with no declarations can still carry an
		// orphaned generated block, and that is exactly the state a deleted
		// declaration leaves behind.
		problems = append(problems, "no declarations found at all; the walk is broken or the marker spelling changed")
	}
	byParent := map[string][]Edge{}
	for _, e := range edges {
		if _, err := os.Stat(filepath.Join(root, e.Parent)); err != nil {
			problems = append(problems, e.Child+" declares follows-up-on "+e.Parent+", which does not exist")
			continue
		}
		byParent[e.Parent] = append(byParent[e.Parent], e)
	}

	specs, _ := filepath.Glob(filepath.Join(root, "docs/specs/*.md"))
	for _, s := range specs {
		b, err := os.ReadFile(s)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		name := filepath.ToSlash(mustRel(root, s))
		start, end, ok := GeneratedSpan(string(b))
		es := byParent[name]
		if len(es) == 0 {
			if ok {
				problems = append(problems, name+" carries a generated followups block that no record declares")
			}
			continue
		}
		if !ok {
			problems = append(problems, name+" is declared as a follows-up-on target but carries no generated block; run go run ./cmd/specfollow")
			continue
		}
		want := strings.TrimSuffix(Render(es), "\n")
		if got := string(b[start:end]); got != want {
			problems = append(problems, name+" generated block is stale; run go run ./cmd/specfollow")
		}
	}
	return problems
}

func mustRel(root, p string) string {
	r, err := filepath.Rel(root, p)
	if err != nil {
		return p
	}
	return r
}

// TestDeclaredFollowupsAreGenerated is the gate: every declared relationship
// has an existing target and the target carries the current generated block.
// It checks navigation only. Whether the newer record's answer is right, or
// still right, is semantic review, which no linter here performs.
func TestDeclaredFollowupsAreGenerated(t *testing.T) {
	for _, p := range checkCorpus("../..") {
		t.Error(p)
	}
}

// TestCorpusCheckReportsPlantedFaults calibrates the gate. Each case plants
// one fault in a scratch corpus and requires the check to name it.
func TestCorpusCheckReportsPlantedFaults(t *testing.T) {
	const decl = "<!-- relationship:begin -->\nfollows-up-on: docs/specs/old.md\nquestion: does the kind reach the mangler\n<!-- relationship:end -->\n"

	generated := Render([]Edge{{Parent: "docs/specs/old.md", Child: "docs/specs/new.md", Question: "does the kind reach the mangler"}})

	tests := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{"missing block", "# old\n", decl, "carries no generated block"},
		{"stale block", "# old\n\n" + genBegin + "\nwrong\n" + genEnd + "\n", decl, "generated block is stale"},
		{"orphan block", "# old\n\n" + generated, "# new\n", "no record declares"},
		{"no declarations at all", "# old\n", "# new\n", "no declarations found at all"},
		{"dangling target", "# old\n", strings.Replace(decl, "old.md", "absent.md", 1), "which does not exist"},
		{"question omitted", "# old\n", "<!-- relationship:begin -->\nfollows-up-on: docs/specs/old.md\n<!-- relationship:end -->\n", "names no question"},
		{"supersedes refused", "# old\n", "<!-- relationship:begin -->\nsupersedes: docs/specs/old.md\n<!-- relationship:end -->\n", "not an accepted relationship"},
		{"clean", "# old\n\n" + generated, decl, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "docs/specs"), 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(root, "docs/specs/old.md"), tt.old)
			write(t, filepath.Join(root, "docs/specs/new.md"), tt.new)

			got := strings.Join(checkCorpus(root), "\n")
			if tt.want == "" {
				if got != "" {
					t.Fatalf("clean corpus reported %q", got)
				}
				return
			}
			if !strings.Contains(got, tt.want) {
				t.Fatalf("checkCorpus = %q, want a problem containing %q", got, tt.want)
			}
		})
	}
}

// TestGeneratedBlockIsNotCensusEvidence pins the subtraction a census needs.
// A generated backlink cites the newer record, so a census that counted it
// would find every parent cited by the tool that exists to link them -- the
// generator answering the question it exists to be measured by.
func TestGeneratedBlockIsNotCensusEvidence(t *testing.T) {
	body := "# old\n\nSee swiftmangle/symbol.go:1071.\n\n" +
		Render([]Edge{{Parent: "docs/specs/old.md", Child: "docs/specs/new.md", Question: "q"}})
	start, end, ok := GeneratedSpan(body)
	if !ok {
		t.Fatal("GeneratedSpan found no generated region")
	}
	outside := body[:start] + body[end:]
	if strings.Contains(outside, "docs/specs/new.md") {
		t.Error("the child citation survives the subtraction, so a census would count a generated link")
	}
	if !strings.Contains(outside, "swiftmangle/symbol.go:1071") {
		t.Error("the subtraction removed hand-written evidence")
	}
}

// TestReplaceIsLinePreserving pins the property docs/specs depends on:
// citations elsewhere pin line numbers in these files, so regenerating must
// never move a line that was already there.
func TestReplaceIsLinePreserving(t *testing.T) {
	const body = "# old\n\nline three\nline four\n"
	first, err := Replace(body, Render([]Edge{{Child: "docs/specs/a.md", Question: "q"}}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first, body) {
		t.Fatalf("first generation did not append:\n%s", first)
	}
	second, err := Replace(first, Render([]Edge{
		{Child: "docs/specs/a.md", Question: "q"},
		{Child: "docs/specs/b.md", Question: "q2"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(second, body) {
		t.Fatalf("regeneration moved an existing line:\n%s", second)
	}
	if !strings.Contains(second, "docs/specs/b.md") {
		t.Error("regeneration dropped the new edge")
	}
	if strings.Count(second, genBegin) != 1 {
		t.Error("regeneration left a second generated region")
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
