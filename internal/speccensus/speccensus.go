// Package speccensus partitions the spec corpus under docs/specs.
//
// docs/specs holds two kinds of file that are read differently: a small set of
// ENDURING documents that describe the system as it is, and a large and growing
// set of DATED RECORDS, each a snapshot of what was measured on a day. Which
// kind a file is decides whether a reader should believe it, and the only thing
// that says so is the file name.
//
// The population is the tracked files at the top level of docs/specs. Tracked,
// because a walk also finds the stale agent worktrees under .claude/ and every
// generated tree an interrupted test run left behind; top level, because
// docs/specs/evidence-2026-08-25/ holds captured payloads rather than records.
package speccensus

import (
	"os/exec"
	"regexp"
	"sort"
	"strings"
)

// datedRE matches the date a record carries in its name. Three spellings are in
// the tree and all three are records: 2026-08-14, the 2026-08-15b that
// disambiguates a second record written the same day, and the compact 20260907.
var datedRE = regexp.MustCompile(`-(20\d{2}-\d{2}-\d{2}[a-z]?|20\d{6})\.md$`)

// A Partition is the spec corpus split by what kind of document each file is.
// Every tracked top-level .md under docs/specs lands in exactly one field.
type Partition struct {
	// Index is docs/specs/README.md, the document that names the others.
	Index []string
	// Enduring are the undated documents: the ones that describe the system
	// rather than a day's measurement.
	Enduring []string
	// Dated are the records, one per slice.
	Dated []string
}

// Files reports the partition of the spec corpus in the checkout at root.
// Names are relative to docs/specs.
func Files(root string) (Partition, error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "docs/specs/*.md").Output()
	if err != nil {
		return Partition{}, err
	}
	var p Partition
	for _, path := range strings.Split(string(out), "\x00") {
		name, ok := strings.CutPrefix(path, "docs/specs/")
		if !ok || strings.Contains(name, "/") {
			continue // a payload under evidence-*, not a record
		}
		switch {
		case name == "README.md":
			p.Index = append(p.Index, name)
		case datedRE.MatchString(name):
			p.Dated = append(p.Dated, name)
		default:
			p.Enduring = append(p.Enduring, name)
		}
	}
	sort.Strings(p.Index)
	sort.Strings(p.Enduring)
	sort.Strings(p.Dated)
	return p, nil
}
