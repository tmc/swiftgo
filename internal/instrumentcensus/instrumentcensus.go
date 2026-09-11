// Package instrumentcensus enumerates the module's executable-shaped files.
//
// An instrument nobody calls is not a neutral leftover. Its output drifts
// without anything failing, and a later reader cannot tell a stale number from
// a current one. docs/specs/orphan-instrument-sweep-2026-08-25.md swept for
// exactly this and found two cases, but it was a sweep run by hand on a day:
// it declared a population of six, and by 2026-09-10 the tree held forty-one.
// scripts/pintax.sh arrived twelve days after that sweep closed, with no
// caller, and nothing noticed — because nothing was watching the population,
// only the six members it happened to have on the day.
//
// So this package does for instruments what tagcensus does for build tags. It
// enumerates; it makes no claim about whether any instrument works or is
// useful. Its single job is to ensure no executable-shaped file exists that
// nobody has decided about. The deciding happens in the test.
//
// Only tracked files count. Untracked probe mains under scratch/ are
// deliberate throwaway apparatus and are excluded by .git/info/exclude, which
// is the same boundary the 2026-08-25 sweep drew after correcting itself.
package instrumentcensus

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Kinds of instrument.
const (
	Command = "command" // a directory holding a package main
	Script  = "script"  // a tracked .sh or .py file
)

// An Instrument is one executable-shaped entry in the tree.
type Instrument struct {
	// Path is module-relative: a directory for a Command, a file for a
	// Script. A command is identified by its directory because that is what
	// "go run" and "go build" name, and because several files can share one.
	Path string
	Kind string
}

// Census returns every tracked instrument in root, sorted by path.
//
// It returns an error only when the tree cannot be read. A root that is not a
// git checkout yields no instruments rather than an error, because an
// untracked tree has no population to police; callers that require a real
// population must check the length themselves, as an empty census is a broken
// measurement rather than a clean result.
func Census(root string) ([]Instrument, error) {
	tracked, err := trackedFiles(root)
	if err != nil {
		return nil, err
	}
	seen := map[string]string{}
	for _, rel := range tracked {
		switch {
		case strings.HasSuffix(rel, ".sh"), strings.HasSuffix(rel, ".py"):
			seen[rel] = Script
		case strings.HasSuffix(rel, ".go"):
			ok, err := declaresMain(filepath.Join(root, rel))
			if err != nil {
				return nil, err
			}
			if ok {
				dir := filepath.Dir(rel)
				if dir == "" {
					dir = "."
				}
				seen[dir] = Command
			}
		}
	}
	out := make([]Instrument, 0, len(seen))
	for path, kind := range seen {
		out = append(out, Instrument{Path: path, Kind: kind})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// trackedFiles lists the module-relative paths git has in its index.
func trackedFiles(root string) ([]string, error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		return nil, nil // not a checkout: no tracked population to report
	}
	var files []string
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel != "" && !strings.HasPrefix(rel, ".claude/") {
			files = append(files, rel)
		}
	}
	return files, nil
}

// declaresMain reports whether path declares package main. It reads the
// clause rather than the file name so a command is found wherever it lives.
func declaresMain(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil // in the index but not the working tree
		}
		return false, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "package main" {
			return true, nil
		}
		if strings.HasPrefix(line, "package ") {
			return false, nil // some other package: stop at the clause
		}
	}
	return false, s.Err()
}
