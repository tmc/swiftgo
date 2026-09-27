// Copyright 2026 The swiftgo Authors. All rights reserved.

//go:build darwin

package swiftgen

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// formatStyleBuilderCase matches a builder row's name, and
// formatStyleBuilderCall the builder call in its Swift expression.
var (
	formatStyleBuilderCase = regexp.MustCompile(`^URL\.FormatStyle\.(scheme|user|password|host|port|path|query|fragment)\(_:\)\.format\(_:\)/\d+$`)
	formatStyleBuilderCall = regexp.MustCompile(`\)\.(scheme|user|password|host|port|path|query|fragment)\((\.[A-Za-z]+)\)\.format\(`)
)

// TestURLFormatStyleBuilderRowsSeparateOptions requires that, for each of the
// eight URL.FormatStyle builders, every pair of the option values its rows
// pass answers differently on at least one row of the generated differential.
//
// A pair no row separates is a pair the binding may confuse without a red:
// the differential compares answers, and two options that answer alike on
// every row are one option as far as it can tell. Measured 2026-09-23 on the
// four URLs verify_samples.json then held: never and omitIfHTTPFamily
// answered alike on all 12 rows of six builders -- user, password, port,
// query, fragment and host -- because the only URL with those components was
// https, where omitIfHTTPFamily is never. A user(_:) mutant that passed never
// for omitIfHTTPFamily survived the whole differential. The fifth row, a
// non-HTTP URL with every component, is what separates them.
//
// It runs the Swift side of the rows, the way the documented measurement
// does (docs/specs/claude-md-narratives-2026-09-26.md,
// "The measurement, and how to redo it"): the answers are
// the oracle's, not a prediction of them.
func TestURLFormatStyleBuilderRowsSeparateOptions(t *testing.T) {
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Skip("swiftc not installed")
	}
	const file = "../example/localefacts/internal/foundation/foundation.gen_test.go"
	type row struct {
		builder, option, key, swift string
	}
	var rows []row
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		cl, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		fields := map[string]string{}
		for _, e := range cl.Elts {
			kv, ok := e.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := kv.Key.(*ast.Ident)
			lit, lok := kv.Value.(*ast.BasicLit)
			if !ok || !lok || lit.Kind != token.STRING {
				continue
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			fields[id.Name] = s
		}
		m := formatStyleBuilderCase.FindStringSubmatch(fields["Name"])
		if m == nil {
			return true
		}
		swift := fields["Swift"]
		call := formatStyleBuilderCall.FindAllStringSubmatchIndex(swift, -1)
		if len(call) != 1 || swift[call[0][2]:call[0][3]] != m[1] {
			t.Fatalf("%s: want one %s(_:) call in %s", fields["Name"], m[1], swift)
		}
		c := call[0]
		rows = append(rows, row{
			builder: m[1],
			option:  swift[c[4]:c[5]],
			key:     swift[:c[4]] + "_" + swift[c[5]:],
			swift:   swift,
		})
		return true
	})

	// A join that matches nothing reports every builder separated.
	builders := map[string]bool{}
	for _, r := range rows {
		builders[r.builder] = true
	}
	if len(builders) != 8 {
		t.Fatalf("found builder rows for %d builders, want 8: the case filter no longer matches the generated differential", len(builders))
	}

	var src strings.Builder
	src.WriteString("import Foundation\n")
	src.WriteString(`
func swiftgoVerifyFrame<T>(_ value: T) -> String {
    let body = String(describing: value).utf8.map { byte in
        let digits = String(byte, radix: 16)
        return byte < 16 ? "0" + digits : digits
    }.joined()
    return "swiftgo:" + body
}
`)
	for _, r := range rows {
		fmt.Fprintf(&src, "print(swiftgoVerifyFrame(%s))\n", r.swift)
	}
	dir := t.TempDir()
	prog := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(prog, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bin, err := oracleBinary(swiftc, src.String(), nil, prog, dir)
	if err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	cmd := exec.Command(bin)
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		t.Fatalf("oracle: %v", err)
	}
	var values []string
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		v, ok := strings.CutPrefix(sc.Text(), "swiftgo:")
		if !ok {
			t.Fatalf("unframed oracle line %q", sc.Text())
		}
		values = append(values, v)
	}
	if len(values) != len(rows) {
		t.Fatalf("oracle answered %d values for %d rows", len(values), len(rows))
	}

	// answers[builder][key][option] is the oracle's answer for one row.
	answers := map[string]map[string]map[string]string{}
	for i, r := range rows {
		if answers[r.builder] == nil {
			answers[r.builder] = map[string]map[string]string{}
		}
		if answers[r.builder][r.key] == nil {
			answers[r.builder][r.key] = map[string]string{}
		}
		answers[r.builder][r.key][r.option] = values[i]
	}
	var names []string
	for b := range answers {
		names = append(names, b)
	}
	sort.Strings(names)
	for _, b := range names {
		options := map[string]bool{}
		distinct := map[string]bool{}
		count := 0
		for _, byOption := range answers[b] {
			count += len(byOption)
			for o, v := range byOption {
				options[o] = true
				distinct[v] = true
			}
		}
		var opts []string
		for o := range options {
			opts = append(opts, o)
		}
		sort.Strings(opts)
		if len(opts) < 2 {
			t.Errorf("%s(_:): rows pass %d option values, want at least 2", b, len(opts))
		}
		var pairs []string
		for i := range opts {
			for j := i + 1; j < len(opts); j++ {
				n := 0
				for _, byOption := range answers[b] {
					x, xok := byOption[opts[i]]
					y, yok := byOption[opts[j]]
					if xok && yok && x != y {
						n++
					}
				}
				pairs = append(pairs, fmt.Sprintf("%s/%s:%d", opts[i], opts[j], n))
				if n == 0 {
					t.Errorf("%s(_:): no row separates %s from %s, so a binding that passed one for the other agrees with the oracle on every row", b, opts[i], opts[j])
				}
			}
		}
		t.Logf("%-8s rows=%d distinct=%d separated %s", b, count, len(distinct), strings.Join(pairs, " "))
	}
}
