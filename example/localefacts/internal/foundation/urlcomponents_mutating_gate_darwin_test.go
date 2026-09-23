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

type urlComponentsMutatingCase struct{ name, property, value string }

// TestURLComponentsMutatingCoverage exercises the uncovered URLComponents
// mutators. The caller inventory is intentionally outside this gate: its
// selector-to-return-type analysis is still being calibrated. Each case keeps
// plain and percent-encoded properties distinct so a merged predicate cannot
// make this gate pass vacuously.
func TestURLComponentsMutatingCoverage(t *testing.T) {
	cases := []urlComponentsMutatingCase{
		{"SetEncodedHost", "encodedHost", "example.com"},
		{"SetFragment", "fragment", "frag space"},
		{"SetHost", "host", "example.com"},
		{"SetPassword", "password", "p@ss word"},
		{"SetPercentEncodedFragment", "percentEncodedFragment", "frag%20space"},
		{"SetPercentEncodedHost", "percentEncodedHost", "example.com"},
		{"SetPercentEncodedPassword", "percentEncodedPassword", "p%40ss"},
		{"SetPercentEncodedPath", "percentEncodedPath", "/a%20b"},
		{"SetPercentEncodedQuery", "percentEncodedQuery", "a=1%202"},
		{"SetPercentEncodedQueryItems", "percentEncodedQueryItems", "a=1&b=2"},
		{"SetPercentEncodedUser", "percentEncodedUser", "alice%20smith"},
		{"SetPort", "port", "8443"},
		{"SetScheme", "scheme", "https"},
		{"SetUser", "user", "alice smith"},
		{"UrlRelativeTo", "urlRelativeTo", "https://example.com/base/"},
	}
	if len(cases) < 15 {
		t.Fatalf("cases=%d, want at least 15", len(cases))
	}
	want := urlComponentsMutatingSwiftOracle(t, cases)
	lib, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, err := lib.NewURLComponentsWithString("https://user:pass@example.com:443/a%20b?x=1#old")
			if err != nil || v == nil {
				t.Fatalf("new components: %v", err)
			}
			defer v.Close()
			var setErr error
			switch c.property {
			case "scheme":
				setErr = v.SetScheme(OptionalString{Value: c.value, Some: true})
			case "user":
				setErr = v.SetUser(OptionalString{Value: c.value, Some: true})
			case "password":
				setErr = v.SetPassword(OptionalString{Value: c.value, Some: true})
			case "host":
				setErr = v.SetHost(OptionalString{Value: c.value, Some: true})
			case "port":
				setErr = v.SetPort(OptionalInt{Value: 8443, Some: true})
			case "path":
				setErr = v.SetPath(c.value)
			case "query":
				setErr = v.SetQuery(OptionalString{Value: c.value, Some: true})
			case "fragment":
				setErr = v.SetFragment(OptionalString{Value: c.value, Some: true})
			case "percentEncodedUser":
				setErr = v.SetPercentEncodedUser(OptionalString{Value: c.value, Some: true})
			case "percentEncodedPassword":
				setErr = v.SetPercentEncodedPassword(OptionalString{Value: c.value, Some: true})
			case "percentEncodedHost":
				setErr = v.SetPercentEncodedHost(OptionalString{Value: c.value, Some: true})
			case "encodedHost":
				setErr = v.SetEncodedHost(OptionalString{Value: c.value, Some: true})
			case "percentEncodedPath":
				setErr = v.SetPercentEncodedPath(c.value)
			case "percentEncodedQuery":
				setErr = v.SetPercentEncodedQuery(OptionalString{Value: c.value, Some: true})
			case "percentEncodedQueryItems":
				item, e := lib.NewURLQueryItem("a", OptionalString{Value: "1", Some: true})
				if e != nil {
					t.Fatal(e)
				}
				defer item.Close()
				setErr = v.SetPercentEncodedQueryItems([]*URLQueryItem{item})
			case "percentEncodedFragment":
				setErr = v.SetPercentEncodedFragment(OptionalString{Value: c.value, Some: true})
			case "urlRelativeTo":
				base, e := lib.NewURLWithString(c.value)
				if e != nil {
					t.Fatal(e)
				}
				defer base.Close()
				// The result is owned: a dropped *URL keeps its buffer
				// pinned, and the next collection panics the process.
				var u *URL
				u, setErr = v.UrlRelativeTo(base)
				if u != nil {
					defer u.Close()
				}
			}
			if setErr != nil {
				t.Fatal(setErr)
			}
			gotOptional, err := v.String()
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if gotOptional.Some {
				got = gotOptional.Value
			}
			if c.property == "urlRelativeTo" {
				base, e := lib.NewURLWithString(c.value)
				if e != nil {
					t.Fatal(e)
				}
				defer base.Close()
				result, e := v.UrlRelativeTo(base)
				if e != nil || result == nil {
					t.Fatalf("UrlRelativeTo: %v", e)
				}
				defer result.Close()
				got, e = result.AbsoluteString()
				if e != nil {
					t.Fatal(e)
				}
			}
			if got != want[i] {
				t.Errorf("got %q, Swift %q", got, want[i])
			}
			t.Logf("%s=%q", c.name, got)
		})
	}
}

func urlComponentsMutatingSwiftOracle(t *testing.T, cases []urlComponentsMutatingCase) []string {
	t.Helper()
	var src strings.Builder
	src.WriteString("import Foundation\nvar out:[String]=[]\n")
	for _, c := range cases {
		fmt.Fprintf(&src, "do { var v=URLComponents(string:%q)!; ", "https://user:pass@example.com:443/a%20b?x=1#old")
		switch c.property {
		case "scheme", "user", "password", "host", "fragment", "percentEncodedUser", "percentEncodedPassword", "percentEncodedHost", "percentEncodedFragment":
			fmt.Fprintf(&src, "v.%s=%q", c.property, c.value)
		case "encodedHost":
			fmt.Fprintf(&src, "v.encodedHost=%q", c.value)
		case "port":
			src.WriteString("v.port=8443")
		case "percentEncodedPath", "percentEncodedQuery":
			fmt.Fprintf(&src, "v.%s=%q", c.property, c.value)
		case "percentEncodedQueryItems":
			src.WriteString("v.percentEncodedQueryItems=[URLQueryItem(name:\"a\", value:\"1\")]")
		case "urlRelativeTo":
			fmt.Fprintf(&src, "_ = v.url(relativeTo: URL(string:%q)!)", c.value)
		}
		src.WriteString("; out.append(v.string ?? \"<nil>\") }\n")
	}
	src.WriteString("print(String(data:try! JSONEncoder().encode(out),encoding:.utf8)!)\n")
	d := t.TempDir()
	s, b := filepath.Join(d, "main.swift"), filepath.Join(d, "oracle")
	if err := os.WriteFile(s, []byte(src.String()), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("swiftc", "-O", s, "-o", b).CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command(b).CombinedOutput()
	if err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}
	var want []string
	if err := json.Unmarshal(out, &want); err != nil {
		t.Fatalf("oracle JSON: %v", err)
	}
	return want
}

var _ = url.URL{}
