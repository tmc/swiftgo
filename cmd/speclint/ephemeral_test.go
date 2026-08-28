package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestCheckEphemeralNeedsARecipe proves clause 6's question asked mechanically:
// a citation to a generated artifact must say what produced it.
//
// The arms that matter are the last two. A check like this earns its place only
// if it stays quiet for a citation that IS reproducible -- otherwise its output
// is noise and gets ignored -- and only if a name that is not a generated
// artifact never reaches it at all.
//
// The recipe forms are both tested because an earlier pass of this measurement
// counted only generator commands and put eleven reproducible citations in the
// failure list: `TestB0LedgerGate` regenerates the artifact and compares it, so
// a named gate is a recipe just as much as a command line is.
func TestCheckEphemeralNeedsARecipe(t *testing.T) {
	for _, tt := range []struct {
		name    string
		body    string
		wantRed bool
	}{
		{
			name:    "bare citation to a generated artifact",
			body:    "The refused histogram of `conformance.json` shows 23 entries.\n",
			wantRed: true,
		},
		{
			name:    "recipe as a generator command",
			body:    "Produced by `swiftgo gen -macos 26.0`.\nThe histogram of `conformance.json` shows 23 entries.\n",
			wantRed: false,
		},
		{
			name:    "recipe as a named gate",
			body:    "`TestB0LedgerGate` reads it back from disk.\nThe histogram of `conformance.json` shows 23 entries.\n",
			wantRed: false,
		},
		{
			name:    "a name that is not a generated artifact",
			body:    "See `swiftgen/shape.go` for the classifier.\n",
			wantRed: false,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			spec := filepath.Join(dir, "rec-2026-01-01.md")
			if err := os.WriteFile(spec, []byte(tt.body), 0o644); err != nil {
				t.Fatal(err)
			}
			l := &linter{root: dir, lines: map[string]int{}}
			if err := l.index(); err != nil {
				t.Fatal(err)
			}
			if err := l.checkFile(spec); err != nil {
				t.Fatal(err)
			}
			red := false
			for _, p := range l.problems {
				if p.kind == "ephemeral-bare" {
					red = true
				}
			}
			if red != tt.wantRed {
				t.Errorf("ephemeral-bare fired = %v, want %v (problems: %+v)", red, tt.wantRed, l.problems)
			}
		})
	}
}

// TestDispositionBanners proves the two dispositions a record can append, in
// both directions.
//
// The freeze these replace assumed the fix was "the citing author's command,
// and nobody else can supply it". The citing commits carry git notes naming a
// model, so there is no such author and the wait could not end. A record may
// now retract a claim it cannot back, or keep one it re-derived and carry the
// command -- but neither may be a way to make the count go quiet, which is why
// the last two arms matter more than the first two.
func TestDispositionBanners(t *testing.T) {
	const cite = "The refused histogram of `conformance.json` shows 23 entries.\n"
	for _, tt := range []struct {
		name      string
		body      string
		wantBare  bool
		wantEmpty bool // a banner that disposes of nothing
	}{
		{
			name:     "bare with no banner stays red",
			body:     cite,
			wantBare: true,
		},
		{
			name: "withdrawn line is no longer bare",
			body: cite + "\n<!-- WITHDRAWN 2026-08-28: lines 1 — the run that produced it is gone -->\n",
		},
		{
			name: "verified line is no longer bare",
			body: cite + "\n<!-- VERIFIED 2026-08-28 at 9c213c3: lines 1 — read from the committed manifest -->\n",
		},
		{
			// The disease the freeze had: a key that suppresses nothing
			// reads as a disposed claim while disposing of nothing.
			name:      "a banner naming a line that asserts nothing is red",
			body:      "See `swiftgen/shape.go` for the classifier.\n\n<!-- WITHDRAWN 2026-08-28: lines 1 — nothing here asserts -->\n",
			wantEmpty: true,
		},
		{
			// A banner must name the asserting line, not merely exist in
			// the record, or one banner would silence a whole file.
			name:      "a banner naming the wrong line does not cover the citation",
			body:      cite + "\n<!-- WITHDRAWN 2026-08-28: lines 99 — wrong line -->\n",
			wantBare:  true,
			wantEmpty: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			spec := filepath.Join(dir, "rec-2026-01-01.md")
			if err := os.WriteFile(spec, []byte(tt.body), 0o644); err != nil {
				t.Fatal(err)
			}
			l := &linter{root: dir, lines: map[string]int{}}
			if err := l.index(); err != nil {
				t.Fatal(err)
			}
			if err := l.checkFile(spec); err != nil {
				t.Fatal(err)
			}
			bare := false
			for _, p := range l.problems {
				if p.kind == "ephemeral-bare" {
					bare = true
				}
			}
			if bare != tt.wantBare {
				t.Errorf("ephemeral-bare fired = %v, want %v (problems: %+v)", bare, tt.wantBare, l.problems)
			}
			// The stale check runs over the whole corpus, so assert the
			// condition it keys on: a banner-named line that suppressed
			// nothing.
			var unfired []string
			for _, cache := range []map[string]map[int]bool{l.withdrawnCache, l.verifiedCache} {
				for s, named := range cache {
					for n := range named {
						if !l.withdrawalFired[filepath.Base(s)+":"+strconv.Itoa(n)] {
							unfired = append(unfired, filepath.Base(s)+":"+strconv.Itoa(n))
						}
					}
				}
			}
			if got := len(unfired) > 0; got != tt.wantEmpty {
				t.Errorf("banner disposing of nothing = %v, want %v (%v)", got, tt.wantEmpty, unfired)
			}
		})
	}
}

// TestEphemeralExemptOnlyNamesRealSites keeps the freeze from becoming a
// pardon. Every exempt key must still be a live citation in the corpus.
//
// Without this, an entry whose record was edited -- a line inserted above it,
// a citation reworded -- would silently go on suppressing nothing, and a real
// bare citation appearing at that line later would be born already exempt.
// The list may shrink as records gain their commands; it must never carry a
// key that no longer names anything.
func TestEphemeralExemptOnlyNamesRealSites(t *testing.T) {
	root := ".."
	for key := range ephemeralExempt {
		base, lineno, ok := strings.Cut(key, ":")
		if !ok {
			t.Errorf("exempt key %q is not base:line", key)
			continue
		}
		path := filepath.Join(root, "..", "docs", "specs", base)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("exempt key %q: %v", key, err)
			continue
		}
		lines := strings.Split(string(data), "\n")
		n := 0
		for _, c := range lineno {
			n = n*10 + int(c-'0')
		}
		if n < 1 || n > len(lines) {
			t.Errorf("exempt key %q points past the end of the record (%d lines)", key, len(lines))
			continue
		}
		if !citeRE.MatchString(lines[n-1]) {
			t.Errorf("exempt key %q no longer names a citation; the record moved. Line reads: %q", key, lines[n-1])
		}
	}
}

// TestCommitProvenanceIsARecipe proves the check accepts a commit hash as
// provenance, and that a regeneration verb WITHOUT one is still refused.
//
// That second arm is the point. "swiftgen.json -- regenerated." asserts the
// artifact was produced and leaves nobody able to reproduce it; accepting the
// verb alone would turn the check into a keyword it could be satisfied by
// accident. The hash is what makes the claim checkable.
//
// The first arm is a defect fix, not a relaxation: the check previously flagged
// `regenerated at 34860c5` while accepting `go run ./cmd/swiftgo gen`, which is
// the weaker of the two. A command names a program whose output depends on the
// host SDK -- the 666/617 split in the section-5 ledger is two hosts running
// the same command and getting different corpora -- while a commit names the
// exact tree. The check was teaching authors to write the worse provenance.
func TestCommitProvenanceIsARecipe(t *testing.T) {
	for _, tt := range []struct {
		name    string
		body    string
		wantRed bool
	}{
		{
			name:    "commit provenance",
			body:    "`swiftgen.json`, regenerated at `34860c5`, records 617/71/546.\n",
			wantRed: false,
		},
		{
			name:    "regeneration verb with no hash is still bare",
			body:    "**`internal/cryptokit/swiftgen.json`** — regenerated.\n",
			wantRed: true,
		},
		{
			name:    "a hash with no regeneration verb is not provenance",
			body:    "The refusal in `conformance.json` was introduced by `34860c5`.\n",
			wantRed: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			spec := filepath.Join(dir, "prov-2026-01-01.md")
			if err := os.WriteFile(spec, []byte(tt.body), 0o644); err != nil {
				t.Fatal(err)
			}
			l := &linter{root: dir, lines: map[string]int{}}
			if err := l.index(); err != nil {
				t.Fatal(err)
			}
			if err := l.checkFile(spec); err != nil {
				t.Fatal(err)
			}
			red := false
			for _, p := range l.problems {
				if p.kind == "ephemeral-bare" {
					red = true
				}
			}
			if red != tt.wantRed {
				t.Errorf("ephemeral-bare fired = %v, want %v (problems: %+v)", red, tt.wantRed, l.problems)
			}
		})
	}
}

// TestRecordGeneratesLinksByOutputPath proves the record-level rule is tied to
// the generator's OUTPUT PATH, not to the mere presence of a command.
//
// The middle arm is the one that makes this a narrowing rather than a hole. A
// record may run a generator for one module and cite an artifact belonging to
// another; if any command anywhere excused any artifact, the check would be
// satisfied by coincidence and clause 6 would be unfalsifiable.
//
// The rule exists because proximity was the wrong model: a record states its
// command once near the top and discusses results for hundreds of lines after,
// so seven citations were called bare while their exact invocation sat in the
// same immutable file.
func TestRecordGeneratesLinksByOutputPath(t *testing.T) {
	gen := "go run ./cmd/swiftgo gen -macos 26.0 CryptoKit /System/... -o internal/cryptokit"
	for _, tt := range []struct {
		name  string
		lines []string
		path  string
		want  bool
	}{
		{
			name:  "output directory is the cited directory",
			lines: []string{gen, "", "...200 lines later...", "The counts, from `internal/cryptokit/conformance.json`:"},
			path:  "internal/cryptokit/conformance.json",
			want:  true,
		},
		{
			name:  "a generator for a different module does not excuse it",
			lines: []string{gen, "", "and `internal/coreaidelegates/conformance.json` records the inputs"},
			path:  "internal/coreaidelegates/conformance.json",
			want:  false,
		},
		{
			name:  "no generator invocation at all",
			lines: []string{"The refused histogram of `conformance.json` shows 23 entries."},
			path:  "internal/cryptokit/conformance.json",
			want:  false,
		},
		{
			name:  "a bare basename is covered by the record's own subject",
			lines: []string{"go run ./cmd/swiftgo gen ... -o ~/tmp/pi-census/lwcr", "", "[READ: `conformance.json`]"},
			path:  "conformance.json",
			want:  true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := recordGenerates(tt.lines, tt.path); got != tt.want {
				t.Errorf("recordGenerates(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

// TestAssertsGeneratedEvidence is the planted-positive proof for the clause 6
// narrowing ruled on 2026-08-26: count only citations that assert a generated
// artifact's contents, not citations that merely name one.
//
// The first arm is the one that matters. A narrowing that shrinks its own
// population always looks like progress, so the load-bearing case is the
// laundering attempt: a real measurement with a source citation written beside
// it must STAY owed. If that arm ever goes green, anyone can clear a missing
// recipe by typing [READ: something.go:1-2] next to a number.
func TestAssertsGeneratedEvidence(t *testing.T) {
	for _, tt := range []struct {
		name  string
		text  string
		spans string
		want  bool
		why   string
	}{{
		name: "a source citation beside a measurement does not excuse it",
		text: "the accepted list in `conformance.json` sums to 25 [READ: `swiftgen/swiftgen.go:18-51`]",
		want: true,
		why:  "THE GUARD. a count is a count however much source sits next to it",
	}, {
		name: "an INFERRED tag cannot launder a count either",
		text: "`conformance.json` will carry 42 modules [INFERRED: selected policy]",
		want: true,
		why:  "the tag withdraws a policy statement, not a number",
	}, {
		name:  "an INFERRED tag cannot launder a line span either",
		text:  "`internal/cryptokit/swiftgen.json:5-6` [INFERRED: selected policy]",
		spans: ":5-6",
		want:  true,
		why:   "a span reads one instance; the tag does not make it stop having read it",
	}, {
		name: "a selected policy with neither span nor count is not owed",
		text: "the V6 schema will record the interface and toolchain matrix in `conformance.json` [INFERRED: selected policy]",
		want: false,
		why:  "no run produces a schema that does not exist yet",
	}, {
		name:  "a line span into a generated artifact asserts one instance",
		text:  "`internal/coreaidelegates/swiftgen.json:5-6` records the inputs:",
		spans: ":5-6",
		want:  true,
		why:   "reading lines out of a generated file is reading a result",
	}, {
		name: "a parenthetical path mention is not a claim",
		text: "  (`internal/cryptokit/swiftgen.json`), and the chain model explains why: a",
		want: false,
		why:  "naming the file is not saying anything its contents decide",
	}, {
		name: "a production verb makes a recipe owed",
		text: "**`internal/cryptokit/swiftgen.json`** — regenerated.",
		want: true,
		why:  "an author saying it was regenerated is owed what regenerated it",
	}, {
		name:  "line numbers inside the citation are not the author saying a number",
		text:  "`swiftgen/swiftgen.go:18-51,286-295` is where the shape is defined",
		spans: ":18-51,286-295",
		want:  true,
		why:   "spans still count as reading an instance -- but see the next case",
	}, {
		name: "digits inside backticks alone do not make a claim",
		text: "the field is named in `conformance.json` and in `swiftgen.go:286-295`",
		want: false,
		why:  "stripping backticks is what stops every source read looking like a measurement",
	}} {
		t.Run(tt.name, func(t *testing.T) {
			if got := assertsGeneratedEvidence(tt.text, tt.spans); got != tt.want {
				t.Fatalf("assertsGeneratedEvidence(%q, %q) = %v, want %v (%s)",
					tt.text, tt.spans, got, tt.want, tt.why)
			}
		})
	}
}
