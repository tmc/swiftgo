package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// subscriptFixtureSource covers the axes a subscript symbol has and a property
// symbol does not: the argument label, the index count, the index type, and a
// non-final class's dispatch thunk. `coro` is here for the same reason the
// property fixture's is — a subscript declared with only _read and _modify
// still exports a getter and a setter alongside them, which is a fact about the
// lowering and not about the declaration.
const subscriptFixtureSource = `
public struct Sub {
	public var base: Int
	public init(base: Int) { self.base = base }
	public subscript(i: Int) -> Int { get { base } set { base = newValue } }
	public subscript(at i: Int) -> Int { get { base } set { base = newValue } }
	public subscript(i: Int, j: Int) -> Int { get { base } set { base = newValue } }
	public subscript(flag: Bool) -> Int { get { base } set { base = newValue } }
	public subscript(i: Int) -> Bool { get { base > 0 } set { base = newValue ? 1 : 0 } }
	public subscript(coro i: Int) -> Int { _read { yield base } _modify { yield &base } }
	public subscript(ro i: Int) -> Int { base }
}
public class Cl {
	public var base: Int = 0
	public init() {}
	public subscript(i: Int) -> Int { get { base } set { base = newValue } }
}
`

// TestMangleSubscriptAgainstCompiler is for MangleSubscript what
// TestMangleAccessorAgainstCompiler is for MangleAccessor: the expectation is
// the compiler's own export table, and the assertion is string equality against
// it. A demangler round trip would not do, because two strings can demangle to
// the same declaration while only one of them resolves, and dlsym takes the
// string.
//
// The label rows are the point. A subscript index carries no argument label
// unless one is written — the opposite of a function parameter — and writing
// one moves the symbol from yS2icig to 2atS2i_tcig, so a generator that dropped
// the label would mangle a symbol that does not exist.
func TestMangleSubscriptAgainstCompiler(t *testing.T) {
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "s.swift")
	if err := os.WriteFile(src, []byte(subscriptFixtureSource), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "libsp.dylib")
	cmd := exec.Command(swiftc, "-emit-library", "-enable-library-evolution",
		"-module-name", "sp", "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}

	exported := exportedSubscripts(t, lib)

	plain := Subscript{Module: "sp", Nominal: "Sub", NominalKind: Struct, Indices: []string{"Swift.Int"}, Value: "Swift.Int"}
	labelled := Subscript{Module: "sp", Nominal: "Sub", NominalKind: Struct, Indices: []string{"Swift.Int"}, Labels: []string{"at"}, Value: "Swift.Int"}
	two := Subscript{Module: "sp", Nominal: "Sub", NominalKind: Struct, Indices: []string{"Swift.Int", "Swift.Int"}, Value: "Swift.Int"}
	boolIndex := Subscript{Module: "sp", Nominal: "Sub", NominalKind: Struct, Indices: []string{"Swift.Bool"}, Value: "Swift.Int"}
	boolValue := Subscript{Module: "sp", Nominal: "Sub", NominalKind: Struct, Indices: []string{"Swift.Int"}, Value: "Swift.Bool"}
	coro := Subscript{Module: "sp", Nominal: "Sub", NominalKind: Struct, Indices: []string{"Swift.Int"}, Labels: []string{"coro"}, Value: "Swift.Int"}
	readOnly := Subscript{Module: "sp", Nominal: "Sub", NominalKind: Struct, Indices: []string{"Swift.Int"}, Labels: []string{"ro"}, Value: "Swift.Int"}
	class := Subscript{Module: "sp", Nominal: "Cl", NominalKind: Class, Indices: []string{"Swift.Int"}, Value: "Swift.Int"}

	tests := []struct {
		decl  string // as `swift demangle` names it
		sub   Subscript
		acc   Accessor
		thunk bool
	}{
		{"sp.Sub.subscript.getter : (Swift.Int) -> Swift.Int", plain, Get, false},
		{"sp.Sub.subscript.setter : (Swift.Int) -> Swift.Int", plain, Set, false},
		{"sp.Sub.subscript.modify : (Swift.Int) -> Swift.Int", plain, Modify, false},
		{"sp.Sub.subscript.getter : (at: Swift.Int) -> Swift.Int", labelled, Get, false},
		{"sp.Sub.subscript.setter : (at: Swift.Int) -> Swift.Int", labelled, Set, false},
		{"sp.Sub.subscript.modify : (at: Swift.Int) -> Swift.Int", labelled, Modify, false},
		{"sp.Sub.subscript.getter : (Swift.Int, Swift.Int) -> Swift.Int", two, Get, false},
		{"sp.Sub.subscript.setter : (Swift.Int, Swift.Int) -> Swift.Int", two, Set, false},
		{"sp.Sub.subscript.modify : (Swift.Int, Swift.Int) -> Swift.Int", two, Modify, false},
		{"sp.Sub.subscript.getter : (Swift.Bool) -> Swift.Int", boolIndex, Get, false},
		{"sp.Sub.subscript.setter : (Swift.Bool) -> Swift.Int", boolIndex, Set, false},
		{"sp.Sub.subscript.modify : (Swift.Bool) -> Swift.Int", boolIndex, Modify, false},
		{"sp.Sub.subscript.getter : (Swift.Int) -> Swift.Bool", boolValue, Get, false},
		{"sp.Sub.subscript.setter : (Swift.Int) -> Swift.Bool", boolValue, Set, false},
		{"sp.Sub.subscript.modify : (Swift.Int) -> Swift.Bool", boolValue, Modify, false},
		{"sp.Sub.subscript.getter : (coro: Swift.Int) -> Swift.Int", coro, Get, false},
		{"sp.Sub.subscript.setter : (coro: Swift.Int) -> Swift.Int", coro, Set, false},
		{"sp.Sub.subscript.modify : (coro: Swift.Int) -> Swift.Int", coro, Modify, false},
		{"sp.Sub.subscript.read : (coro: Swift.Int) -> Swift.Int", coro, Read, false},
		{"sp.Sub.subscript.getter : (ro: Swift.Int) -> Swift.Int", readOnly, Get, false},
		{"dispatch thunk of sp.Cl.subscript.getter : (Swift.Int) -> Swift.Int", class, Get, true},
		{"dispatch thunk of sp.Cl.subscript.setter : (Swift.Int) -> Swift.Int", class, Set, true},
		{"dispatch thunk of sp.Cl.subscript.modify : (Swift.Int) -> Swift.Int", class, Modify, true},
	}

	if len(tests) != len(exported) {
		t.Errorf("fixture exports %d subscript accessor symbols but %d are asserted; "+
			"an unasserted export is a shape this gate is not measuring",
			len(exported), len(tests))
		for decl := range exported {
			found := false
			for _, tt := range tests {
				if tt.decl == decl {
					found = true
					break
				}
			}
			if !found {
				t.Logf("unasserted export: %s", decl)
			}
		}
	}

	for _, tt := range tests {
		t.Run(tt.decl, func(t *testing.T) {
			var got string
			var err error
			if tt.thunk {
				got, err = MangleSubscriptThunk(tt.sub, tt.acc)
			} else {
				got, err = MangleSubscript(tt.sub, tt.acc)
			}
			if err != nil {
				t.Fatalf("MangleSubscript: %v", err)
			}
			want, ok := exported[tt.decl]
			if !ok {
				t.Fatalf("fixture exported no symbol for %s; the fixture and "+
					"the table disagree about what was compiled", tt.decl)
			}
			if got != want {
				t.Errorf("MangleSubscript = %q\n                 want %q (from the export table)", got, want)
			}
		})
	}

	// The direct symbol of a non-final class subscript exists — nm -a finds
	// it as a local `t` symbol — but it is not exported, so it is not
	// reachable: the export table carries the thunk and nothing else.
	// Calling MangleSubscript for one produces a string dlsym cannot find,
	// which is why the caller must know which of the two to ask for.
	direct, err := MangleSubscript(class, Get)
	if err != nil {
		t.Fatal(err)
	}
	for _, sym := range exported {
		if sym == direct {
			t.Fatalf("%s is exported, so a non-final class subscript does have a direct symbol", direct)
		}
	}
}

// exportedSubscripts reads the fixture's exported subscript accessor symbols,
// keyed by the declaration `swift demangle` says each one names.
func exportedSubscripts(t *testing.T, lib string) map[string]string {
	t.Helper()
	out, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatalf("nm: %v", err)
	}
	var syms []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		s := strings.TrimPrefix(fields[2], "_")
		if !strings.HasPrefix(s, "$s") || !isSubscriptAccessorSymbol(s) {
			continue
		}
		syms = append(syms, s)
	}
	if len(syms) == 0 {
		t.Fatal("no Swift subscript accessor symbols in the fixture; nm or the build is wrong")
	}

	dem := exec.Command("swift", "demangle", "--compact")
	dem.Stdin = strings.NewReader(strings.Join(syms, "\n"))
	demOut, err := dem.Output()
	if err != nil {
		t.Fatalf("swift demangle: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(demOut), "\n"), "\n")
	if len(lines) != len(syms) {
		t.Fatalf("swift demangle returned %d lines for %d symbols", len(lines), len(syms))
	}
	accessors := make(map[string]string)
	for i, decl := range lines {
		decl = strings.TrimSpace(decl)
		if prev, dup := accessors[decl]; dup {
			t.Fatalf("two exported symbols demangle to %q: %q and %q", decl, prev, syms[i])
		}
		accessors[decl] = syms[i]
	}
	return accessors
}

// isSubscriptAccessorSymbol reports whether a mangled symbol is a subscript
// accessor entry point: ci and one of the four accessor letters, optionally
// followed by the dispatch-thunk marker. The property descriptor ends cipMV and
// is excluded, as is the method descriptor's Tq.
func isSubscriptAccessorSymbol(s string) bool {
	s = strings.TrimSuffix(s, "Tj")
	if len(s) < 4 {
		return false
	}
	if s[len(s)-3] != 'c' || s[len(s)-2] != 'i' {
		return false
	}
	switch Accessor(s[len(s)-1:]) {
	case Get, Set, Modify, Read:
		return true
	}
	return false
}

// TestMangleSubscriptRefusals holds the subscript mangler's refusals to their
// exact strings. Every string here is produced by a call this test makes.
func TestMangleSubscriptRefusals(t *testing.T) {
	base := Subscript{Module: "sp", Nominal: "Sub", NominalKind: Struct, Indices: []string{"Swift.Int"}, Value: "Swift.Int"}
	cases := []struct {
		name string
		call func() (string, error)
		want string
	}{
		{
			name: "an invalid accessor letter",
			call: func() (string, error) { return MangleSubscript(base, Accessor("q")) },
			want: `mangle subscript sp.Sub: invalid accessor kind "q"`,
		},
		{
			name: "no module",
			call: func() (string, error) {
				s := base
				s.Module = ""
				return MangleSubscript(s, Get)
			},
			want: "mangle subscript: no module",
		},
		{
			name: "no nominal type",
			call: func() (string, error) {
				s := base
				s.Nominal = ""
				return MangleSubscript(s, Get)
			},
			want: "mangle subscript sp: no nominal type",
		},
		{
			name: "no indices",
			call: func() (string, error) {
				s := base
				s.Indices = nil
				return MangleSubscript(s, Get)
			},
			want: "mangle subscript sp.Sub: no indices",
		},
		{
			name: "a label per index is required",
			call: func() (string, error) {
				s := base
				s.Labels = []string{"a", "b"}
				return MangleSubscript(s, Get)
			},
			want: "mangle subscript sp.Sub: 2 labels for 1 indices",
		},
		{
			name: "no value type",
			call: func() (string, error) {
				s := base
				s.Value = ""
				return MangleSubscript(s, Get)
			},
			want: "mangle subscript sp.Sub: no value type",
		},
		{
			name: "a variadic index",
			call: func() (string, error) {
				s := base
				s.Indices = []string{"Swift.Int..."}
				return MangleSubscript(s, Get)
			},
			want: `mangle subscript sp.Sub: variadic index "Swift.Int..."; the callee takes one Array, not a word per index`,
		},
		{
			name: "a thunk for a struct",
			call: func() (string, error) { return MangleSubscriptThunk(base, Get) },
			want: "mangle subscript thunk sp.Sub: Sub is not a class",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.call()
			if err == nil {
				t.Fatalf("no error, got symbol %q", got)
			}
			if err.Error() != tc.want {
				t.Fatalf("error = %q, want %q", err.Error(), tc.want)
			}
		})
	}
}
