// Command swiftui-e4-census writes a source/SIL/TBD census of flat bridge
// exports. The TBD, rather than a mangled-name guess, is the export oracle.
package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: swiftui-e4-census sources-dir bridge.sil SwiftUICore.tbd")
		os.Exit(2)
	}
	sources := os.Args[1]
	files, err := filepath.Glob(filepath.Join(sources, "bridge_*.swift"))
	if err != nil {
		panic(err)
	}
	sort.Strings(files)
	sil, err := os.ReadFile(os.Args[2])
	if err != nil {
		panic(err)
	}
	tbd, err := os.ReadFile(os.Args[3])
	if err != nil {
		panic(err)
	}
	refs := swiftUIRefs(string(sil))
	exported := tbdSymbols(string(tbd))
	w := csv.NewWriter(os.Stdout)
	if err := w.Write([]string{"cdecl_name", "swift_api", "mangled_symbol", "exported_in_tbd", "notes"}); err != nil {
		panic(err)
	}
	var total, flat, yes int
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			panic(err)
		}
		for _, fn := range functions(string(data)) {
			total++
			if fn.nested {
				continue
			}
			flat++
			symbols := refs[fn.name]
			api, symbol, result, note := "no direct SwiftUI function_ref", "", "no", "no SwiftUICore callable symbol in wrapper body"
			if len(symbols) > 0 {
				symbol = implementationTarget(symbols)
				api = demangle(symbol)
				if exported[symbol] {
					result = "yes"
					yes++
					note = "exact SwiftUICore.tbd match"
				} else {
					note = "SIL candidate absent from SwiftUICore.tbd"
				}
			}
			if len(symbols) > 1 {
				note += fmt.Sprintf("; %d SwiftUI refs; dependencies: %s", len(symbols), strings.Join(symbols, " "))
			}
			if err := w.Write([]string{fn.name, api, symbol, result, note}); err != nil {
				panic(err)
			}
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		panic(err)
	}
	fmt.Fprintf(os.Stderr, "c_exports=%d flat=%d nested=%d exported_in_SwiftUICore_tbd=%d\n", total, flat, total-flat, yes)
}

type function struct {
	name   string
	nested bool
}

func functions(s string) []function {
	var out []function
	for off := 0; ; {
		i := strings.Index(s[off:], "@_cdecl(\"")
		if i < 0 {
			return out
		}
		i += off + len("@_cdecl(\"")
		j := strings.IndexByte(s[i:], '"')
		if j < 0 {
			return out
		}
		name := s[i : i+j]
		start := i + j
		open := strings.IndexByte(s[start:], '{')
		if open < 0 {
			return out
		}
		open += start
		end, nested := matchingBrace(s, open)
		if end < 0 {
			panic("unmatched brace for " + name)
		}
		out = append(out, function{name: name, nested: nested})
		off = end + 1
	}
}

var asmName = regexp.MustCompile(`asmname "([^"]+)".*@\$([^ :]+)To`)
var silFunction = regexp.MustCompile(`(?ms)^sil .*?@\$([^ :]+) : .*?^}\s*// end sil function '\$[^']+'`)
var swiftRef = regexp.MustCompile(`function_ref @?(\$s7SwiftUI[^ :]+)`)
var symbol = regexp.MustCompile(`\$s7SwiftUI[A-Za-z0-9_]+`)

func swiftUIRefs(s string) map[string][]string {
	baseToName := make(map[string]string)
	for _, m := range asmName.FindAllStringSubmatch(s, -1) {
		baseToName[m[2]] = m[1]
	}
	out := make(map[string][]string)
	for _, m := range silFunction.FindAllStringSubmatch(s, -1) {
		name := baseToName[m[1]]
		if name == "" {
			continue
		}
		seen := make(map[string]bool)
		for _, ref := range swiftRef.FindAllStringSubmatch(m[0], -1) {
			if !seen[ref[1]] {
				out[name] = append(out[name], ref[1])
				seen[ref[1]] = true
			}
		}
	}
	return out
}

func tbdSymbols(s string) map[string]bool {
	out := make(map[string]bool)
	for _, sym := range symbol.FindAllString(s, -1) {
		out[sym] = true
	}
	return out
}

func implementationTarget(symbols []string) string {
	// Swift source evaluates argument defaults and constructs the final AnyView
	// around the requested API. The last non-default, non-erasure reference is
	// therefore the wrapper's requested operation in these flat bodies.
	for i := len(symbols) - 1; i >= 0; i-- {
		s := symbols[i]
		if !strings.Contains(s, "FfA") && !strings.Contains(s, "7AnyView") {
			return s
		}
	}
	return symbols[0]
}

var demangled = make(map[string]string)

func demangle(sym string) string {
	if got := demangled[sym]; got != "" {
		return got
	}
	cmd := exec.Command("xcrun", "swift-demangle", "--compact", sym)
	out, err := cmd.Output()
	if err != nil {
		return "SwiftUI function_ref (demangle failed)"
	}
	got := strings.TrimSpace(string(out))
	demangled[sym] = got
	return got
}

func matchingBrace(s string, open int) (int, bool) {
	depth := 0
	nested := false
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
			if depth > 1 {
				nested = true
			}
		case '}':
			depth--
			if depth == 0 {
				return i, nested
			}
		}
	}
	return -1, false
}
