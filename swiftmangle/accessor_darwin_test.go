package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// accessorFixtureSource covers the four accessor letters and both entry-point
// kinds. `coro` is here because a property declared with only _read and _modify
// still exports a getter and a setter alongside them, which is a fact about the
// lowering and not about the declaration.
const accessorFixtureSource = `
public struct St {
	public var a: Int
	public var flag: Bool
	public var computed: Int { get { a } set { a = newValue } }
	public var coro: Int { _read { yield a } _modify { yield &a } }
	public let constant: Int
	public init(a: Int, flag: Bool, constant: Int) {
		self.a = a; self.flag = flag; self.constant = constant
	}
}
public class Cl {
	public var overridable: Int = 0
	public final var sealed: Int = 0
	public init() {}
}
public var global: Int = 0
`

// TestMangleAccessorAgainstCompiler is for MangleAccessor what
// TestMangleFuncAgainstCompiler is for MangleFunc: the expectation is the
// compiler's own export table, and the assertion is string equality against it.
// A demangler round trip would not do, because two strings can demangle to the
// same declaration while only one of them resolves, and dlsym takes the string.
// `swift demangle` is used here only to key the table by the declaration the
// compiler says a symbol names; nothing is asserted about its output.
func TestMangleAccessorAgainstCompiler(t *testing.T) {
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "a.swift")
	if err := os.WriteFile(src, []byte(accessorFixtureSource), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "libap.dylib")
	cmd := exec.Command(swiftc, "-emit-library", "-enable-library-evolution",
		"-module-name", "ap", "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}

	exported := exportedAccessors(t, lib)

	stA := Property{Module: "ap", Nominal: "St", NominalKind: Struct, Name: "a", Type: "Swift.Int"}
	stFlag := Property{Module: "ap", Nominal: "St", NominalKind: Struct, Name: "flag", Type: "Swift.Bool"}
	stComputed := Property{Module: "ap", Nominal: "St", NominalKind: Struct, Name: "computed", Type: "Swift.Int"}
	stCoro := Property{Module: "ap", Nominal: "St", NominalKind: Struct, Name: "coro", Type: "Swift.Int"}
	stConst := Property{Module: "ap", Nominal: "St", NominalKind: Struct, Name: "constant", Type: "Swift.Int"}
	clOpen := Property{Module: "ap", Nominal: "Cl", NominalKind: Class, Name: "overridable", Type: "Swift.Int"}
	clSealed := Property{Module: "ap", Nominal: "Cl", NominalKind: Class, Name: "sealed", Type: "Swift.Int"}
	global := Property{Module: "ap", Name: "global", Type: "Swift.Int"}

	tests := []struct {
		decl  string // as `swift demangle` names it
		prop  Property
		acc   Accessor
		thunk bool
	}{
		{"ap.St.a.getter : Swift.Int", stA, Get, false},
		{"ap.St.a.setter : Swift.Int", stA, Set, false},
		{"ap.St.a.modify : Swift.Int", stA, Modify, false},
		{"ap.St.flag.getter : Swift.Bool", stFlag, Get, false},
		{"ap.St.flag.setter : Swift.Bool", stFlag, Set, false},
		{"ap.St.flag.modify : Swift.Bool", stFlag, Modify, false},
		{"ap.St.computed.getter : Swift.Int", stComputed, Get, false},
		{"ap.St.computed.setter : Swift.Int", stComputed, Set, false},
		{"ap.St.computed.modify : Swift.Int", stComputed, Modify, false},
		{"ap.St.coro.getter : Swift.Int", stCoro, Get, false},
		{"ap.St.coro.setter : Swift.Int", stCoro, Set, false},
		{"ap.St.coro.modify : Swift.Int", stCoro, Modify, false},
		{"ap.St.coro.read : Swift.Int", stCoro, Read, false},
		{"ap.St.constant.getter : Swift.Int", stConst, Get, false},
		{"ap.Cl.sealed.getter : Swift.Int", clSealed, Get, false},
		{"ap.Cl.sealed.setter : Swift.Int", clSealed, Set, false},
		{"ap.Cl.sealed.modify : Swift.Int", clSealed, Modify, false},
		{"dispatch thunk of ap.Cl.overridable.getter : Swift.Int", clOpen, Get, true},
		{"dispatch thunk of ap.Cl.overridable.setter : Swift.Int", clOpen, Set, true},
		{"dispatch thunk of ap.Cl.overridable.modify : Swift.Int", clOpen, Modify, true},
		{"ap.global.getter : Swift.Int", global, Get, false},
		{"ap.global.setter : Swift.Int", global, Set, false},
		{"ap.global.modify : Swift.Int", global, Modify, false},
	}

	if len(tests) != len(exported) {
		t.Errorf("fixture exports %d accessor symbols but %d are asserted; "+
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
				got, err = MangleAccessorThunk(tt.prop, tt.acc)
			} else {
				got, err = MangleAccessor(tt.prop, tt.acc)
			}
			if err != nil {
				t.Fatalf("MangleAccessor: %v", err)
			}
			want, ok := exported[tt.decl]
			if !ok {
				t.Fatalf("fixture exported no symbol for %s; the fixture and "+
					"the table disagree about what was compiled", tt.decl)
			}
			if got != want {
				t.Errorf("MangleAccessor = %q\n                want %q (from the export table)", got, want)
			}
		})
	}
}

// exportedAccessors reads the fixture's exported accessor symbols, keyed by the
// declaration `swift demangle` says each one names. Only the accessor letters
// are taken: a module also exports property descriptors, method descriptors,
// metadata and initializers, and none of those is what MangleAccessor claims to
// produce.
func exportedAccessors(t *testing.T, lib string) map[string]string {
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
		if !strings.HasPrefix(s, "$s") || !isAccessorSymbol(s) {
			continue
		}
		syms = append(syms, s)
	}
	if len(syms) == 0 {
		t.Fatal("no Swift accessor symbols in the fixture; nm or the build is wrong")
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

// isAccessorSymbol reports whether a mangled symbol is an accessor entry point:
// one of the four accessor letters, optionally followed by the dispatch-thunk
// marker. The property descriptor ends vpMV and is excluded, as is the method
// descriptor's Tq.
func isAccessorSymbol(s string) bool {
	s = strings.TrimSuffix(s, "Tj")
	if len(s) < 3 {
		return false
	}
	last, prev := s[len(s)-1], s[len(s)-2]
	if prev != 'v' {
		return false
	}
	switch Accessor(string(last)) {
	case Get, Set, Modify, Read:
		return true
	}
	return false
}
