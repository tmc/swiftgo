// Copyright 2026 The swiftgo Authors. All rights reserved.

//go:build darwin

package foundation

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The six path-composition members of Foundation.URL are the first receiver
// methods this generator binds that take a String and answer a resilient
// struct. Their convention -- the receiver's storage address in the self
// register, the String's two words in x0/x1, the answer through the
// indirect-result register -- is the value chain's, extended by
// [valueChainParamType] to admit a String parameter. Nothing in the generated
// differential covers them: [valueChainUndifferentiated] excludes every
// value-chain method, because rendering a resilient struct would be the layout
// claim the generator refuses to make.
//
// So the gate is here, outside the generated test, in the shape the K2 gate
// over internal/cryptokit uses. It does not render the answer. It calls a
// getter ALREADY bound on the answer -- URL.path, itself a measured binding --
// and compares that String three ways: against Swift on this host, and against
// Go's own path/filepath, which knows nothing about Foundation. A binding that
// placed the String wrong, or that read the answer out of the wrong register,
// agrees with neither.

// pathCase is one composition, named by what it puts pressure on.
type pathCase struct {
	name string
	base string
	arg  string
	// dir is the isDirectory argument, and dirSet says the case calls the
	// two-argument overload rather than the one-argument one.
	dir, dirSet bool
	// ext says the case appends a path EXTENSION rather than a component.
	ext bool
	// nfd is the exact path Foundation must answer when it differs from the
	// argument's own normalization form. Foundation decomposes a file-URL
	// path (measured: "é" goes in as U+00E9 and comes back as "e" U+0301),
	// which path/filepath does not do, so such a case cannot be compared
	// against filepath.Join and is pinned to this literal instead.
	nfd string
}

func pathCases() []pathCase {
	return []pathCase{
		{name: "a plain component onto a plain directory", base: "/tmp/base", arg: "leaf.txt"},
		{name: "a component onto a path with a trailing slash", base: "/tmp/base/", arg: "leaf.txt"},
		{name: "a component onto the root", base: "/", arg: "leaf.txt"},
		{name: "a component that is itself several", base: "/tmp/base", arg: "a/b/c"},
		{name: "a component holding a space", base: "/tmp/base", arg: "two words.txt"},
		{name: "a component holding a percent, which percent-encoding would eat", base: "/tmp/base", arg: "100%.txt"},
		{name: "a component holding a question mark, which a URL query would eat", base: "/tmp/base", arg: "what?.txt"},
		{name: "a component holding a hash, which a URL fragment would eat", base: "/tmp/base", arg: "a#b.txt"},
		{name: "a component outside ASCII, which Foundation answers decomposed", base: "/tmp/base", arg: "\u00e9t\u00e9-\u65e5\u672c\u8a9e.txt",
			nfd: "/tmp/base/e\u0301te\u0301-\u65e5\u672c\u8a9e.txt"},
		{name: "a component long enough to leave the small-string form", base: "/tmp/base", arg: strings.Repeat("x", 64) + ".txt"},
		{name: "an empty component", base: "/tmp/base", arg: ""},
		{name: "a component declared a directory", base: "/tmp/base", arg: "sub", dir: true, dirSet: true},
		{name: "a component declared not a directory", base: "/tmp/base", arg: "sub", dir: false, dirSet: true},
		{name: "an extension onto a leaf", base: "/tmp/base/leaf", arg: "txt", ext: true},
		{name: "an extension onto a leaf that has one", base: "/tmp/base/leaf.tar", arg: "gz", ext: true},
	}
}

// goPath is the answer Go+swiftgo gives, read back through URL.path.
func (c pathCase) goPath(t *testing.T, lib *Handle) string {
	t.Helper()
	base, err := lib.NewURLWithFileURLWithPath(c.base)
	if err != nil {
		t.Fatalf("%s: base: %v", c.name, err)
	}
	defer func() { _ = base.Close() }()

	var got *URL
	switch {
	case c.ext:
		got, err = base.AppendingPathExtension(c.arg)
	case c.dirSet:
		got, err = base.AppendingPathComponentArg0IsDirectory(c.arg, c.dir)
	default:
		got, err = base.AppendingPathComponentArg0(c.arg)
	}
	if err != nil {
		t.Fatalf("%s: appending: %v", c.name, err)
	}
	defer func() { _ = got.Close() }()

	path, err := got.Path()
	if err != nil {
		t.Fatalf("%s: path: %v", c.name, err)
	}
	return path
}

// mutatingGoPath is the same composition through the MUTATING member, which
// writes through the self register instead of answering. It must land on the
// same string; a receiver copied by value between the call and the read would
// answer the base unchanged.
func (c pathCase) mutatingGoPath(t *testing.T, lib *Handle) string {
	t.Helper()
	v, err := lib.NewURLWithFileURLWithPath(c.base)
	if err != nil {
		t.Fatalf("%s: base: %v", c.name, err)
	}
	defer func() { _ = v.Close() }()

	switch {
	case c.ext:
		err = v.AppendPathExtension(c.arg)
	case c.dirSet:
		err = v.AppendPathComponentArg0IsDirectory(c.arg, c.dir)
	default:
		err = v.AppendPathComponentArg0(c.arg)
	}
	if err != nil {
		t.Fatalf("%s: append: %v", c.name, err)
	}
	path, err := v.Path()
	if err != nil {
		t.Fatalf("%s: path: %v", c.name, err)
	}
	return path
}

// swiftExpr is the Swift source that prints the same answer.
func (c pathCase) swiftExpr() string {
	base := fmt.Sprintf("URL(fileURLWithPath: %s)", swiftQuote(c.base))
	switch {
	case c.ext:
		return fmt.Sprintf("%s.appendingPathExtension(%s).path", base, swiftQuote(c.arg))
	case c.dirSet:
		return fmt.Sprintf("%s.appendingPathComponent(%s, isDirectory: %t).path", base, swiftQuote(c.arg), c.dir)
	default:
		return fmt.Sprintf("%s.appendingPathComponent(%s).path", base, swiftQuote(c.arg))
	}
}

// filepathPath is the independent answer: Go's own path/filepath, which has
// never heard of Foundation. It stands in for the K2 gate's published
// constant. Only the plain-component cases are comparable -- isDirectory has
// no filepath analogue, and an extension is not a join -- so the rest answer
// "" and are skipped by the caller.
func (c pathCase) filepathPath() string {
	if c.ext || c.dirSet || c.arg == "" || c.nfd != "" {
		return ""
	}
	return filepath.Join(c.base, c.arg)
}

func swiftQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString("\\\"")
		case '\\':
			b.WriteString("\\\\")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// pathSwiftOracle compiles and runs Swift on this host, one printed line per
// case, in order.
func pathSwiftOracle(t *testing.T, cases []pathCase) []string {
	t.Helper()
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Fatalf("swiftc is not installed on a host that has Foundation, so this gate would "+
			"compare path/filepath against itself: %v", err)
	}
	var src strings.Builder
	src.WriteString("import Foundation\n")
	for _, c := range cases {
		fmt.Fprintf(&src, "print(%s)\n", c.swiftExpr())
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(path, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "oracle")
	if out, err := exec.Command(swiftc, "-O", "-o", bin, path).CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != len(cases) {
		t.Fatalf("oracle printed %d lines, want %d:\n%s", len(lines), len(cases), out)
	}
	return lines
}

// TestURLPathCompositionAgreesWithSwiftAndWithFilepath is the gate over the
// String-parameter value-chain convention.
func TestURLPathCompositionAgreesWithSwiftAndWithFilepath(t *testing.T) {
	lib, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Skipf("Foundation did not open: %v", err)
	}
	defer func() { _ = lib.Close() }()

	cases := pathCases()
	oracle := pathSwiftOracle(t, cases)

	compared := 0
	for i, c := range cases {
		got := c.goPath(t, lib)
		t.Logf("%-72s Go+Foundation %q", c.name, got)
		if got != oracle[i] {
			t.Errorf("%s: Go+Foundation = %q, Swift on this host = %q", c.name, got, oracle[i])
		}
		if c.nfd != "" {
			// Pinned rather than skipped: the normalization
			// difference is a fact about Foundation, and a gate
			// that merely skipped it would not notice the day it
			// changed.
			if got != c.nfd {
				t.Errorf("%s: Go+Foundation = %q, want the decomposed %q", c.name, got, c.nfd)
			}
			if plain := filepath.Join(c.base, c.arg); got == plain {
				t.Errorf("%s: Go+Foundation = %q equals path/filepath's %q, so Foundation no longer decomposes and this case has stopped testing what it names", c.name, got, plain)
			}
		}
		if want := c.filepathPath(); want != "" {
			compared++
			if got != want {
				t.Errorf("%s: Go+Foundation = %q, Go path/filepath = %q", c.name, got, want)
			}
		}
		if mut := c.mutatingGoPath(t, lib); mut != got {
			t.Errorf("%s: the mutating member left %q, the answering member gave %q", c.name, mut, got)
		}
	}
	// The independent leg has to actually run: if every case fell into the
	// skip above, this gate would be Swift against Swift.
	if compared < 5 {
		t.Errorf("path/filepath compared %d cases, want at least 5: without the independent leg this gate is Swift against itself", compared)
	}
}
