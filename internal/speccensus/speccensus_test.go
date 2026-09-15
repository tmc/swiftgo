package speccensus

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// repoRoot is the module root, two levels up from internal/speccensus.
const repoRoot = "../.."

// enduringRowRE matches a row of the README's table of enduring documents:
//
//	| `spec.md` | Current for the ABI and evidence rules. ... |
//
// It deliberately requires the row shape. The README also names
// `generic-interop-roadmap-2026-08-14.md` and `completion.md` in running prose,
// and a bare backtick match would read those as table entries.
var enduringRowRE = regexp.MustCompile("(?m)^\\| `([a-z0-9-]+\\.md)` \\|")

// swiftuiGroupRE matches the sentence sizing the superseded-scope group:
//
//   - **The 44 `swiftui-*` records (2026-08-07 to 2026-08-10)** predate ...
var swiftuiGroupRE = regexp.MustCompile("\\*\\*The (\\d+) `swiftui-\\*` records \\((\\d{4}-\\d{2}-\\d{2}) to (\\d{4}-\\d{2}-\\d{2})\\)\\*\\*")

// TestSpecRecordPartition keeps docs/specs/README.md's account of its own
// corpus from becoming prose.
//
// The README told a reader the dated records were "122 files, one per slice".
// They were 364, and had been climbing by roughly nine a day since the sentence
// was written on 2026-08-18: a record is added by every slice, so a pinned
// population count there is a number that is wrong the day after anyone repins
// it. Correcting 122 to 364 would have bought about four hours.
//
// So the count is gone from the README and what is checked instead is the
// partition, which is the claim that actually matters to a reader and does not
// move when a slice lands: every tracked top-level file under docs/specs is the
// README itself, one of the enduring documents the README's table lists, or a
// record carrying its date. An undated document that nobody added to the table
// fails here, and so does a table row naming a file that is gone -- which is
// the drift the "122" could not report, because a count says nothing about
// which files it counted.
//
// The one count that IS pinned is the 44 swiftui-* records of 2026-08-07 to
// 2026-08-10. That group is closed: it belongs to the 23-operation scope the
// roadmap replaced, and no slice adds to it. A count over a closed range moves
// only when something is deleted from history, which is an event worth being
// told about; a count over an open one teaches the reader to bump the number.
func TestSpecRecordPartition(t *testing.T) {
	p, err := Files(repoRoot)
	if err != nil {
		t.Fatalf("list tracked spec files: %v", err)
	}
	// An empty census is a broken measurement, not an empty corpus.
	if len(p.Dated) == 0 {
		t.Fatal("no dated records found; the instrument is broken rather than the corpus empty")
	}
	if len(p.Index) != 1 {
		t.Fatalf("docs/specs/README.md = %v, want exactly one index document", p.Index)
	}
	t.Logf("spec corpus: %d index + %d enduring + %d dated = %d tracked top-level .md under docs/specs",
		len(p.Index), len(p.Enduring), len(p.Dated), len(p.Index)+len(p.Enduring)+len(p.Dated))

	data, err := os.ReadFile(filepath.Join(repoRoot, "docs", "specs", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)

	listed := map[string]bool{}
	for _, m := range enduringRowRE.FindAllStringSubmatch(text, -1) {
		listed[m[1]] = true
	}
	if len(listed) == 0 {
		t.Fatal("docs/specs/README.md lists no enduring documents; the table this test reads is gone, " +
			"which is itself the drift it exists to catch")
	}
	have := map[string]bool{}
	for _, name := range p.Enduring {
		have[name] = true
	}
	for _, name := range p.Enduring {
		if !listed[name] {
			t.Errorf("docs/specs/%s carries no date and no row in the README's table: a reader has "+
				"no way to tell whether it describes the system or a day. Add a row, or date the file.", name)
		}
	}
	for name := range listed {
		if !have[name] {
			t.Errorf("docs/specs/README.md's table has a row for %s, which is not a tracked undated "+
				"file under docs/specs: it was deleted, renamed or dated.", name)
		}
	}
	t.Logf("README table lists %d enduring document(s); the tree has %d undated", len(listed), len(p.Enduring))

	m := swiftuiGroupRE.FindStringSubmatch(text)
	if m == nil {
		t.Fatal("docs/specs/README.md no longer sizes the swiftui-* group")
	}
	want, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := m[2], m[3]
	var group []string
	for _, name := range p.Dated {
		if !strings.HasPrefix(name, "swiftui-") {
			continue
		}
		if d := datedRE.FindStringSubmatch(name)[1]; d >= lo && d <= hi+"z" {
			group = append(group, name)
		}
	}
	sort.Strings(group)
	if len(group) != want {
		t.Errorf("docs/specs/README.md says %d swiftui-* records between %s and %s; the tree has %d:\n\t%s\n"+
			"Update the README rather than this test.", want, lo, hi, len(group), strings.Join(group, "\n\t"))
	}
	t.Logf("swiftui-* records in %s..%s: %d", lo, hi, len(group))
}
