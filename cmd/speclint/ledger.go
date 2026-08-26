//go:build ignore

// Ledgerderive is a feasibility probe, not a gate. It reads the Section-5/6
// gate ledger and reports, per row, whether the row's STATUS cell could be
// derived from `go test -json` instead of hand-maintained: whether the row
// names a Go test at all, whether that test exists in the tree, and whether
// it can run in a normal batch (a darwin-only or build-tagged test cannot).
//
// Usage:
//
//	go run cmd/speclint/ledger.go [-root dir] [-ledger path]
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	rowRE  = regexp.MustCompile(`^\|\s*([^|]+?)\s*\|\s*([^|]+?)\s*\|(.*)$`)
	testRE = regexp.MustCompile(`\bTest[A-Z][A-Za-z0-9_]*`)
	fileRE = regexp.MustCompile("`([A-Za-z0-9_./-]+_test\\.go)")
	tagRE  = regexp.MustCompile(`^//go:build (.*)$`)
)

type row struct {
	gate    string
	status  string
	tests   []string // test identifiers named by the row
	files   []string // *_test.go paths named by the row
	found   []string // tests located in the tree
	tags    []string // build constraints on the files holding them
	missing []string
}

func main() {
	root := flag.String("root", ".", "module root")
	ledger := flag.String("ledger", "docs/specs/section5-gate-ledger-2026-08-25.md", "ledger record")
	flag.Parse()

	data, err := os.ReadFile(filepath.Join(*root, *ledger))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var rows []row
	for _, line := range strings.Split(string(data), "\n") {
		m := rowRE.FindStringSubmatch(line)
		if m == nil || strings.HasPrefix(m[1], "---") || m[1] == "Gate" || m[1] == "Milestone" || m[1] == "Workload" {
			continue
		}
		r := row{gate: m[1], status: m[2]}
		body := m[2] + m[3]
		r.tests = uniq(testRE.FindAllString(body, -1))
		for _, f := range fileRE.FindAllStringSubmatch(body, -1) {
			r.files = append(r.files, f[1])
		}
		rows = append(rows, r)
	}

	var named, derivable, batch int
	for i := range rows {
		r := &rows[i]
		for _, t := range r.tests {
			file, ok := locate(*root, t)
			if !ok {
				r.missing = append(r.missing, t)
				continue
			}
			r.found = append(r.found, t)
			if tag := constraint(file); tag != "" {
				r.tags = append(r.tags, tag)
			}
		}
		if len(r.tests) > 0 || len(r.files) > 0 {
			named++
		}
		if len(r.found) > 0 {
			derivable++
			if len(r.tags) == 0 {
				batch++
			}
		}
		fmt.Printf("%-24s %-28s tests=%d found=%v missing=%v tags=%v files=%v\n",
			trunc(r.gate, 24), trunc(r.status, 28), len(r.tests), r.found, r.missing, uniq(r.tags), r.files)
	}
	fmt.Printf("\n# %d rows; %d name a test or test file; %d name a test that exists; %d of those are unconstrained (batch-runnable)\n",
		len(rows), named, derivable, batch)
}

// locate finds the file declaring a test function.
func locate(root, name string) (string, bool) {
	out, err := exec.Command("grep", "-rl", "--include=*_test.go", "func "+name+"(", root).Output()
	if err != nil || len(out) == 0 {
		return "", false
	}
	return strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0], true
}

// constraint returns the build constraint on a file, from its //go:build line
// or its GOOS/GOARCH name suffix.
func constraint(path string) string {
	base := filepath.Base(path)
	for _, suffix := range []string{"_darwin_arm64_test.go", "_darwin_test.go"} {
		if strings.HasSuffix(base, suffix) {
			return strings.TrimSuffix(strings.TrimPrefix(suffix, "_"), "_test.go")
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if m := tagRE.FindStringSubmatch(line); m != nil {
			return m[1]
		}
		if strings.HasPrefix(line, "package ") {
			break
		}
	}
	return ""
}

func uniq(s []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n-1] + "…"
	}
	return s
}
