//go:build ignore

// Superseded speclint reimplementation, archived from commit a83e3f2 and kept
// only for the audit trail. It is not the speclint command: that is
// cmd/speclint, and this file is build-tagged out so that it cannot be
// mistaken for it or built as one.
//
// Measured against the same corpus at the same moment, this implementation
// enumerated 155 citations where cmd/speclint enumerated 1787, and reported 9
// problems where cmd/speclint reported 464. Its regex required backticks and a
// path:N shape and skipped bare names, so it was blind to the bare-name,
// external, and missing-file classes entirely. That 8.7% population was
// reported at the time as "directionally identical" to the full one, which is
// the error this archive exists to record. See
// docs/specs/speclint-reconciliation-2026-08-25.md.
//
// Do not run this. Run cmd/speclint.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Violation struct {
	Spec     string `json:"spec"`
	Line     int    `json:"line"`
	Citation string `json:"citation"`
	Kind     string `json:"kind"` // dead-path | past-eof | quote-mismatch
	Detail   string `json:"detail"`
}

var citeRe = regexp.MustCompile("`([a-zA-Z0-9_/.-]+\\.(?:go|md|json|swift|sh|py|csv|tbd|s)):(\\d+)`")

func main() {
	root := flag.String("root", ".", "repo root")
	dir := flag.String("dir", "docs/specs", "specs directory to lint")
	errata := flag.String("errata", "", "file listing exempt citations (one per line)")
	flag.Parse()
	if abs, err := filepath.Abs(*root); err == nil {
		*root = abs
	}

	exempt := map[string]bool{}
	if *errata != "" {
		f, err := os.Open(*errata)
		if err == nil {
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				line := strings.TrimSpace(sc.Text())
				if line != "" && !strings.HasPrefix(line, "#") {
					exempt[line] = true
				}
			}
			f.Close()
		}
	}

	index := buildIndex(*root)
	specs, _ := filepath.Glob(filepath.Join(*dir, "*.md"))
	sort.Strings(specs)
	var vs []Violation
	total := 0
	resolved := 0

	for _, spec := range specs {
		data, err := os.ReadFile(spec)
		if err != nil {
			continue
		}
		for i, line := range strings.Split(string(data), "\n") {
			for _, m := range citeRe.FindAllStringSubmatch(line, -1) {
				total++
				path, lineNo := m[1], m[2]
				key := fmt.Sprintf("%s:%s", path, lineNo)
				if exempt[key] || exempt[path] {
					continue
				}
				if strings.Contains(path, "testdata/") || strings.Contains(path, "gen") && strings.HasSuffix(path, ".go") {
					continue
				}
				full := resolvePath(*root, path, *dir, index)
				if full == "" {
					vs = append(vs, Violation{spec, i + 1, key, "dead-path", "file not found"})
					continue
				}
				data2, err := os.ReadFile(full)
				if err != nil {
					vs = append(vs, Violation{spec, i + 1, key, "dead-path", "file unreadable"})
					continue
				}
				lines := strings.Split(string(data2), "\n")
				n := 0
				fmt.Sscanf(lineNo, "%d", &n)
				if n < 1 || n > len(lines) {
					vs = append(vs, Violation{spec, i + 1, key, "past-eof",
						fmt.Sprintf("cited line %d but file has %d lines", n, len(lines))})
					continue
				}
				resolved++
				// advisory quote check
				if q := strings.Index(line, "\""); q >= 0 {
					if end := strings.Index(line[q+1:], "\""); end > 0 {
						want := line[q+1 : q+1+end]
						if len(want) > 8 && !strings.Contains(lines[n-1], want) &&
							!windowContains(lines, n-1, 5, want) {
							vs = append(vs, Violation{spec, i + 1, key, "quote-mismatch",
								"quoted text not within ±5 lines"})
						}
					}
				}
			}
		}
	}

	out := struct {
		Total      int         `json:"total_citations"`
		Resolved   int         `json:"resolved"`
		Violations []Violation `json:"violations"`
	}{total, resolved, vs}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fail(err.Error())
	}
	os.Stdout.Write(b)
	if hard := countHard(vs); hard > 0 {
		fmt.Fprintf(os.Stderr, "speclint: %d hard failures\n", hard)
		os.Exit(1)
	}
}

// buildIndex maps basename -> first matching path under root (skipping .git).
func buildIndex(root string) map[string]string {
	idx := map[string]string{}
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		b := filepath.Base(p)
		if _, ok := idx[b]; !ok {
			rel, _ := filepath.Rel(root, p)
			idx[b] = rel
		}
		return nil
	})
	return idx
}

// resolvePath tries the citation as-given from repo root, then relative to
// the citing spec's directory (../swiftui/x = sibling of docs/specs/..), then
// as a basename via the index.
func resolvePath(root, path, specDir string, index map[string]string) string {
	bases := []string{root, filepath.Join(root, specDir)}
	if strings.HasPrefix(path, "..") {
		bases = append(bases, filepath.Dir(root)) // sibling repos (../swiftui)
	}
	for _, base := range bases {
		full := filepath.Join(base, path)
		if _, err := os.Stat(full); err == nil {
			return full
		}
	}
	if rel, ok := index[filepath.Base(path)]; ok {
		return filepath.Join(root, rel)
	}
	// sibling-repo fallback for bare basenames (../swiftui is outside root)
	sib := filepath.Join(filepath.Dir(root), "swiftui", filepath.Base(path))
	if _, err := os.Stat(sib); err == nil {
		return sib
	}
	return ""
}

func windowContains(lines []string, center, w int, want string) bool {
	for i := center - w; i <= center+w; i++ {
		if i >= 0 && i < len(lines) && strings.Contains(lines[i], want) {
			return true
		}
	}
	return false
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "speclint:", msg)
	os.Exit(1)
}

func countHard(vs []Violation) int {
	n := 0
	for _, v := range vs {
		if v.Kind == "dead-path" || v.Kind == "past-eof" {
			n++
		}
	}
	return n
}
