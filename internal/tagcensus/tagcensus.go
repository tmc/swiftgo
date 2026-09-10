// Package tagcensus enumerates the module's custom build constraints.
//
// A test behind a build tag is invisible to "go test ./...": the ordinary
// command neither compiles nor runs it, and reports ok. Twice in this
// repository a tagged suite was red while the default path read green — once
// for swiftgenmutation, once for swiftuioracle — and the second was found only
// by accident. A remedy naming one tag does not generalize; this package
// enumerates the tags themselves so a new one cannot arrive unnoticed.
//
// The census is deliberately dumb: it reads //go:build lines and reports the
// custom identifiers it finds. It makes no claim about whether a tagged suite
// passes. Its single job is to ensure no tag exists that nobody has decided
// about.
package tagcensus

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// wellKnown are constraints supplied by the toolchain rather than by this
// module. They are not custom tags and are never reported.
var wellKnown = map[string]bool{
	"darwin": true, "linux": true, "windows": true, "ios": true, "js": true,
	"amd64": true, "arm64": true, "386": true, "wasm": true,
	"cgo": true, "race": true, "ignore": true, "unix": true, "purego": true,
	"gc": true, "gccgo": true, "msan": true, "asan": true, "boringcrypto": true,
}

// Tag records one custom build constraint and where it appears.
type Tag struct {
	Name  string
	Files []string // module-relative, sorted
}

// Census walks root and returns every custom build tag, sorted by name.
// Directories named testdata, .git and .claude are skipped: the first holds
// fixtures rather than compiled code, and the last holds agent worktrees whose
// files are copies of the module and would double-count every tag.
func Census(root string) ([]Tag, error) {
	byTag := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "testdata", ".git", ".claude", "node_modules":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		names, err := constraintNames(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		for _, n := range names {
			byTag[n] = append(byTag[n], rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]Tag, 0, len(byTag))
	for name, files := range byTag {
		sort.Strings(files)
		out = append(out, Tag{Name: name, Files: files})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// NegatedCensus walks root and returns every negated custom build tag (e.g. !tag),
// sorted by tag name. Files are module-relative and sorted.
func NegatedCensus(root string) ([]Tag, error) {
	byTag := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "testdata", ".git", ".claude", "node_modules":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		neg, err := negatedConstraintNames(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		for _, n := range neg {
			byTag[n] = append(byTag[n], rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]Tag, 0, len(byTag))
	for name, files := range byTag {
		sort.Strings(files)
		out = append(out, Tag{Name: name, Files: files})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// constraintNames returns the custom identifiers in a file's build-constraint
// prologue. Only the prologue is read: a constraint comment is valid only
// before the package clause, so scanning stops there. That also keeps the
// census from matching these words in ordinary prose.
//
// BOTH syntaxes are read. The modern "//go:build" form and the legacy
// "// +build" form are honored by the go command alike — a file carrying only
// "// +build zztag" is excluded from a build without that tag, exactly as a
// //go:build file is. Reading only the modern form would let a hidden suite
// arrive through the old syntax while this census stayed green, which is the
// failure this package exists to prevent. Refuted by the adversary lane
// B7E6CA9B against the first version of this file, and fixed here.
func constraintNames(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var names []string
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if strings.HasPrefix(line, "package ") {
			break
		}
		var expr string
		switch {
		case strings.HasPrefix(line, "//go:build"):
			expr = strings.TrimPrefix(line, "//go:build")
		case strings.HasPrefix(line, "// +build"):
			expr = strings.TrimPrefix(line, "// +build")
		case strings.HasPrefix(line, "//+build"):
			expr = strings.TrimPrefix(line, "//+build")
		default:
			continue
		}
		// The two grammars differ — go:build uses && and ||, +build uses
		// spaces for OR and commas for AND — but the identifiers are the
		// same tokens under both, and only the identifiers are wanted here.
		for _, tok := range strings.FieldsFunc(expr, func(r rune) bool {
			return r == ' ' || r == '(' || r == ')' || r == '!' || r == ',' || r == '\t'
		}) {
			if tok == "&&" || tok == "||" || tok == "" || wellKnown[tok] {
				continue
			}
			names = append(names, tok)
		}
	}
	return names, s.Err()
}

// negatedConstraintNames returns custom identifiers that are negated in a file's
// build-constraint prologue (e.g. !swiftgenmutation, !swiftuioracle).
func negatedConstraintNames(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var names []string
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if strings.HasPrefix(line, "package ") {
			break
		}
		var expr string
		switch {
		case strings.HasPrefix(line, "//go:build"):
			expr = strings.TrimPrefix(line, "//go:build")
		case strings.HasPrefix(line, "// +build"):
			expr = strings.TrimPrefix(line, "// +build")
		case strings.HasPrefix(line, "//+build"):
			expr = strings.TrimPrefix(line, "//+build")
		default:
			continue
		}
		// In both //go:build and // +build, negation is represented with '!'.
		// We match '!' followed immediately by the identifier token.
		for _, tok := range strings.FieldsFunc(expr, func(r rune) bool {
			return r == ' ' || r == '(' || r == ')' || r == ',' || r == '\t'
		}) {
			if strings.HasPrefix(tok, "!") {
				ident := strings.TrimLeft(tok, "!")
				if ident == "" || wellKnown[ident] {
					continue
				}
				names = append(names, ident)
			}
		}
	}
	return names, s.Err()
}
