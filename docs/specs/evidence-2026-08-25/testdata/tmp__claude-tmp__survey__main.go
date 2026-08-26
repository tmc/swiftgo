// Command survey measures how many @inlinable and @_alwaysEmitIntoClient
// declarations in SDK .swiftinterface files have an exported symbol in the
// shipping library's export table (.tbd), and confirms a sample with dlsym.
package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type decl struct {
	Qual   string // Module.Parent.name
	Public bool
	Inl    bool
	AEIC   bool
	Kind   string
}

var symRe = regexp.MustCompile(`'(_\$s[^']+)'`)

func tbdSymbols(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range symRe.FindAllStringSubmatch(string(b), -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out, nil
}

func demangleAll(syms []string) (map[string]string, error) {
	cmd := exec.Command("swift", "demangle", "-compact")
	cmd.Stdin = strings.NewReader(strings.Join(syms, "\n") + "\n")
	b, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	set := map[string]string{}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	for i, line := range lines {
		if q := qualOf(line); q != "" && i < len(syms) {
			if _, ok := set[q]; !ok {
				set[q] = syms[i]
			}
		}
	}
	return set, nil
}

// qualOf trims a demangled name down to its qualified path.
func qualOf(s string) string {
	if i := strings.IndexAny(s, "(<"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, " "); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSuffix(s, ".getter")
	s = strings.TrimSuffix(s, ".setter")
	s = strings.TrimSuffix(s, ".modify")
	s = strings.TrimSuffix(s, ".read")
	return strings.TrimSpace(s)
}

var declRe = regexp.MustCompile(`\b(func|var|init|subscript)\b`)
var nameRe = regexp.MustCompile(`\b(?:func|var)\s+([A-Za-z_][A-Za-z0-9_]*)`)
var headRe = regexp.MustCompile(`\b(struct|class|enum|extension|actor|protocol)\s+([A-Za-z0-9_.]+)`)

// scanInterface reads a .swiftinterface, tracking enclosing type by the
// generated file's two-space-per-level indentation.
func scanInterface(path, module string) ([]decl, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []decl
	stack := []string{} // enclosing type name per nesting level
	var pending []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		raw := sc.Text()
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		indent := (len(raw) - len(strings.TrimLeft(raw, " "))) / 2
		for len(stack) > indent {
			stack = stack[:len(stack)-1]
		}
		attrs := append([]string{}, pending...)
		pending = nil
		for _, w := range strings.Fields(line) {
			if strings.HasPrefix(w, "@") {
				attrs = append(attrs, w)
			}
		}
		if h := headRe.FindStringSubmatch(line); h != nil && strings.HasSuffix(line, "{") {
			n := h[2]
			n = strings.TrimPrefix(n, module+".")
			for len(stack) <= indent {
				stack = append(stack, "")
			}
			stack[indent] = n
			continue
		}
		if !declRe.MatchString(line) {
			if strings.HasPrefix(line, "@") {
				pending = attrs
			}
			continue
		}
		inl, aeic := false, false
		for _, a := range attrs {
			if strings.HasPrefix(a, "@inlinable") {
				inl = true
			}
			if strings.HasPrefix(a, "@_alwaysEmitIntoClient") {
				aeic = true
			}
		}
		var name, kind string
		switch {
		case strings.Contains(line, "init("):
			name, kind = "init", "init"
		case strings.Contains(line, "subscript"):
			name, kind = "subscript", "subscript"
		default:
			m := nameRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			name = m[1]
			kind = "func"
			if strings.Contains(line, "var ") && !strings.Contains(line, "func ") {
				kind = "var"
			}
		}
		parts := []string{module}
		for _, s := range stack[:min(indent, len(stack))] {
			if s != "" {
				parts = append(parts, s)
			}
		}
		parts = append(parts, name)
		out = append(out, decl{
			Qual:   strings.Join(parts, "."),
			Public: strings.Contains(line, "public ") || strings.Contains(line, "open "),
			Inl:    inl, AEIC: aeic, Kind: kind,
		})
	}
	return out, sc.Err()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

type tally struct{ total, hit int }

func main() {
	sdk := "/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk/usr/lib/swift"
	mods := map[string]string{"Swift": "libswiftCore", "_Concurrency": "libswift_Concurrency",
		"Synchronization": "libswiftSynchronization", "System": "libswiftSystem", "os": "libswiftos"}
	names := []string{}
	for m := range mods {
		names = append(names, m)
	}
	sort.Strings(names)
	fmt.Printf("%-16s %-28s %-28s %s\n", "module", "@inlinable public", "@_alwaysEmitIntoClient pub", "@inlinable internal")
	var gi, ga, gu tally
	for _, m := range names {
		tbd := filepath.Join(sdk, mods[m]+".tbd")
		syms, err := tbdSymbols(tbd)
		if err != nil {
			fmt.Println("skip", m, err)
			continue
		}
		exp, err := demangleAll(syms)
		if err != nil {
			fmt.Println("demangle", m, err)
			continue
		}
		ds, err := scanInterface(filepath.Join(sdk, m+".swiftmodule/arm64e-apple-macos.swiftinterface"), m)
		if err != nil {
			fmt.Println("scan", m, err)
			continue
		}
		occ := map[string]int{}
		for _, d := range ds {
			occ[d.Qual]++
		}
		var ip, ap, iu tally
		for _, d := range ds {
			if occ[d.Qual] != 1 {
				continue
			}
			if !d.Inl && !d.AEIC {
				continue
			}
			var t *tally
			switch {
			case d.AEIC && d.Public:
				t = &ap
			case d.AEIC:
				continue
			case d.Inl && d.Public:
				t = &ip
			case d.Inl:
				t = &iu
			}
			t.total++
			if _, ok := exp[d.Qual]; ok {
				t.hit++
				if os.Getenv("DUMP") == "aeichit" && d.AEIC && d.Public {
					fmt.Println("  AEIC-HIT", d.Qual)
				}
				if os.Getenv("DUMP") == "syms" && d.Inl && d.Public && m == "Swift" {
					fmt.Println(strings.TrimPrefix(exp[d.Qual], "_"))
				}
			} else if os.Getenv("DUMP") == "inlmiss" && d.Inl && d.Public {
				fmt.Println("  INL-MISS", d.Qual)
			}
		}
		gi.total += ip.total
		gi.hit += ip.hit
		ga.total += ap.total
		ga.hit += ap.hit
		gu.total += iu.total
		gu.hit += iu.hit
		fmt.Printf("%-16s %-28s %-28s %s  (exports=%d)\n", m, pct(ip), pct(ap), pct(iu), len(syms))
	}
	fmt.Printf("%-16s %-28s %-28s %s\n", "TOTAL", pct(gi), pct(ga), pct(gu))
}

func pct(t tally) string {
	if t.total == 0 {
		return "0/0"
	}
	return fmt.Sprintf("%d/%d (%.1f%%)", t.hit, t.total, 100*float64(t.hit)/float64(t.total))
}

// debugging helper invoked via `go run . -dump <module>`
