// Copyright 2026 The swiftgo Authors. All rights reserved.

//go:build darwin

package foundation

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type queryAppendItem struct {
	name  string
	value OptionalString
}

type queryAppendCase struct {
	name  string
	base  string
	items []queryAppendItem
	// Foundation preserves a literal plus and uses %20 for a space. These
	// pinned bytes differ from net/url's application/x-www-form-urlencoded
	// encoding; they are a fact about Foundation, not an alternate Go encoder.
	foundationQuery string
}

func queryAppendCases() []queryAppendCase {
	item := func(name, value string) queryAppendItem {
		return queryAppendItem{name, OptionalString{Value: value, Some: true}}
	}
	return []queryAppendCase{
		{name: "plain", base: "https://example.com/p", items: []queryAppendItem{item("key", "value")}},
		{name: "existing query and fragment", base: "https://example.com/p?old=1#frag", items: []queryAppendItem{item("key", "value")}},
		{name: "duplicate names preserve order", base: "https://example.com/p?dup=first", items: []queryAppendItem{item("dup", "second"), item("dup", "third")}},
		{name: "nil and empty values", base: "https://example.com/p", items: []queryAppendItem{{name: "flag"}, item("empty", "")}},
		{name: "heap strings", base: "https://example.com/p", items: []queryAppendItem{item(strings.Repeat("name", 16), strings.Repeat("value", 16))}},
		{name: "percent encoding", base: "https://example.com/p?old=1#frag", items: []queryAppendItem{item("special", "space &+=é")}, foundationQuery: "special=space%20%26+%3D%C3%A9"},
		{name: "nil slice", base: "https://example.com/p", items: nil},
		{name: "empty slice", base: "https://example.com/p", items: []queryAppendItem{}},
		{name: "nil slice existing query", base: "https://example.com/p?old=1", items: nil},
		{name: "empty slice existing query", base: "https://example.com/p?old=1", items: []queryAppendItem{}},
	}
}

// queryAppendSwiftOracle measures both methods, including a second call that
// must accumulate. JSON preserves absent queries separately from empty ones.
func queryAppendSwiftOracle(t *testing.T, cases []queryAppendCase) [][]*string {
	t.Helper()
	var src strings.Builder
	src.WriteString("import Foundation\nvar rows: [[String?]] = []\n")
	for _, c := range cases {
		var items []string
		for _, item := range c.items {
			value := "nil"
			if item.value.Some {
				value = swiftQuote(item.value.Value)
			}
			items = append(items, fmt.Sprintf("URLQueryItem(name: %s, value: %s)", swiftQuote(item.name), value))
		}
		fmt.Fprintf(&src, `do {
let base = URL(string: %s)!
let items: [URLQueryItem] = [%s]
let first = base.appending(queryItems: items)
let second = first.appending(queryItems: items)
var mutable = base
mutable.append(queryItems: items)
let once = mutable.query
mutable.append(queryItems: items)
rows.append([base.query, first.query, second.query, once, mutable.query])
}
`, swiftQuote(c.base), strings.Join(items, ", "))
	}
	src.WriteString("print(String(data: try! JSONEncoder().encode(rows), encoding: .utf8)!)\n")
	dir := t.TempDir()
	source, binary := filepath.Join(dir, "main.swift"), filepath.Join(dir, "oracle")
	if err := os.WriteFile(source, []byte(src.String()), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("swiftc", "-O", source, "-o", binary).CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command(binary).CombinedOutput()
	if err != nil {
		t.Fatalf("Swift oracle: %v\n%s", err, out)
	}
	var rows [][]*string
	if err := json.Unmarshal(out, &rows); err != nil {
		t.Fatalf("Swift oracle JSON: %v\n%s", err, out)
	}
	if len(rows) != len(cases) {
		t.Fatalf("Swift oracle rows = %d, want %d", len(rows), len(cases))
	}
	for i, row := range rows {
		if len(row) != 5 {
			t.Fatalf("Swift oracle row %d has %d results, want 5", i, len(row))
		}
	}
	return rows
}

func TestURLQueryAppendAgreesWithSwiftAndNetURL(t *testing.T) {
	lib, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	cases := queryAppendCases()
	oracle := queryAppendSwiftOracle(t, cases)
	independent := 0
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			newURL := func() *URL {
				v, err := lib.NewURLWithString(c.base)
				if err != nil || v == nil {
					t.Fatalf("base URL: %v", err)
				}
				t.Cleanup(func() {
					if err := v.Close(); err != nil {
						t.Error(err)
					}
				})
				return v
			}
			read := func(v *URL) OptionalString {
				q, err := v.Query()
				if err != nil {
					t.Fatal(err)
				}
				return q
			}
			base, mutable := newURL(), newURL()
			var items []*URLQueryItem
			if c.items != nil {
				items = make([]*URLQueryItem, len(c.items))
			}
			for j, item := range c.items {
				v, err := lib.NewURLQueryItem(item.name, item.value)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := v.Close(); err != nil {
						t.Error(err)
					}
				})
				items[j] = v
			}
			first, err := base.Appending(items)
			if err != nil || first == nil {
				t.Fatalf("Appending: %v", err)
			}
			defer first.Close()
			second, err := first.Appending(items)
			if err != nil || second == nil {
				t.Fatalf("second Appending: %v", err)
			}
			defer second.Close()
			if err := mutable.Append(items); err != nil {
				t.Fatalf("Append: %v", err)
			}
			once := read(mutable)
			if err := mutable.Append(items); err != nil {
				t.Fatalf("second Append: %v", err)
			}
			// Each call borrows a copy. The caller's items remain usable, and
			// changing and closing them must not change either URL result.
			for _, item := range items {
				if err := item.SetName("changed after calls"); err != nil {
					t.Fatal(err)
				}
				if err := item.Close(); err != nil {
					t.Fatal(err)
				}
			}
			got := []OptionalString{read(base), read(first), read(second), once, read(mutable)}
			// A returned URL also outlives its source receiver.
			if err := base.Close(); err != nil {
				t.Fatal(err)
			}
			if err := first.Close(); err != nil {
				t.Fatal(err)
			}
			if q := read(second); q != got[2] {
				t.Errorf("result after source close = %+v, want %+v", q, got[2])
			}
			labels := []string{"unchanged receiver", "Appending", "Appending twice", "Append", "Append twice"}
			for j, p := range oracle[i] {
				want := OptionalString{}
				if p != nil {
					want = OptionalString{Value: *p, Some: true}
				}
				if got[j] != want {
					t.Errorf("%s = %+v, Swift = %+v", labels[j], got[j], want)
				}
			}
			parsed, err := url.Parse(c.base)
			if err != nil {
				t.Fatal(err)
			}
			var parts []string
			for _, item := range c.items {
				part := url.QueryEscape(item.name)
				if item.value.Some {
					part += "=" + url.QueryEscape(item.value.Value)
				}
				parts = append(parts, part)
			}
			added := strings.Join(parts, "&")
			if c.foundationQuery != "" {
				if added == c.foundationQuery {
					t.Fatal("Foundation encoding no longer differs from net/url")
				}
				added = c.foundationQuery
			} else {
				independent++
			}
			want := parsed.RawQuery
			for call := 1; call <= 2; call++ {
				if added != "" {
					if want != "" {
						want += "&"
					}
					want += added
				}
				// Foundation creates a present empty query for nil or empty input,
				// even when the base had no query. Pin that optional-state behavior.
				expected := OptionalString{Value: want, Some: true}
				for _, j := range []int{call, call + 2} {
					if got[j] != expected {
						t.Errorf("%s = %+v, independent/pinned query = %+v", labels[j], got[j], expected)
					}
				}
			}
			t.Logf("Append and Appending: once=%+v twice=%+v", got[1], got[2])
		})
	}
	if independent != len(cases)-1 {
		t.Errorf("net/url cases = %d, want %d", independent, len(cases)-1)
	}
	t.Logf("query append gate: cases=%d net/url=%d pinned=1 methods=2 calls=2", len(cases), independent)
}
