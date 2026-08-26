//go:build darwin

package swiftinterface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// The brace-tracker scope gate.
//
// A .swiftinterface prints the body of every @inlinable and
// @_alwaysEmitIntoClient function, initializer and accessor. Those braces open
// the declaration's own statement text, not a scope with members. Before the
// fix this file gates, the parser read them as scopes: it swallowed the
// declaration header (an attribute-prefixed generic initializer matched the
// attribute-only branch), then read the statements inside the brace it had
// left open as declarations of an unknown scope. Measured on the shipped
// arm64e interfaces of macOS 26:
//
//	SwiftUI:     5495 decls, 306 unknown-scope (init 294, var 12)
//	SwiftUICore: 4387 decls, 198 unknown-scope (init 135, var 61, func 2)
//
// The invented names are enumerated in
// swiftgen/testdata/invented-decls-prefix-20260825.txt (sha256
// 6e8ddd4830e64b3ad0f05ddd119ffd53043398ab1b365b13e93da49d2e76cdb9). Two of
// them — comparisonValue and areInNondecreasingOrder — read as real API, which
// is why a count, not an eyeball, is the gate.
//
// The property: for a well-formed shipped interface, no declaration comes out
// at ScopeUnknown. ScopeUnknown remains the tracker's refusal for text it
// could not read; the gate says the shipped interfaces contain no such text.
var braceScopeGateModules = []string{"SwiftUI", "SwiftUICore"}

// braceScopeMinimumDecls is the nonzero-population floor. A parse that
// returned nothing would satisfy "zero unknown-scope declarations" by finding
// nothing at all; the floor makes that RED. It is far below the measured
// totals (5609 and 4435) so that an SDK revision does not move it.
const braceScopeMinimumDecls = 3000

// unknownScopeDecls returns the declarations the parse placed at ScopeUnknown.
// It is the gate's checker, used on real interfaces, on planted violations and
// on mutated declaration slices alike, so a tooth that reddens it reddens the
// gate.
func unknownScopeDecls(decls []Decl) []Decl {
	var out []Decl
	for _, d := range decls {
		if d.Scope == ScopeUnknown {
			out = append(out, d)
		}
	}
	return out
}

func braceScopeParse(t *testing.T, module string) []Decl {
	t.Helper()
	path, searched, ok := fixture.FindInterface(module)
	if !ok {
		fixture.SkipOrFail(t, "%s.swiftinterface unavailable; searched %s", module, strings.Join(searched, " "))
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	parsed, err := Parse(f, module)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	t.Logf("%s: %s: %d declarations", module, path, len(parsed.Decls))
	return parsed.Decls
}

// TestBraceScopeGate is the gate. It runs the checker over both shipped
// interfaces and, in the SAME run, over one interface carrying a planted
// decoy declaration and a planted scope violation. Reporting PASS requires
// all three: zero unknown-scope declarations in the shipped text, the
// enumerator finding the decoy, and the checker firing RED on the violation.
func TestBraceScopeGate(t *testing.T) {
	parsedAny := false
	for _, module := range braceScopeGateModules {
		decls := braceScopeParse(t, module)
		parsedAny = true
		if len(decls) < braceScopeMinimumDecls {
			t.Fatalf("%s: parse produced %d declarations, want at least %d; a parse that found nothing cannot witness this property", module, len(decls), braceScopeMinimumDecls)
		}
		if bad := unknownScopeDecls(decls); len(bad) != 0 {
			for i, d := range bad {
				if i == 20 {
					t.Errorf("%s: ... and %d more", module, len(bad)-20)
					break
				}
				t.Errorf("%s: %s %q is at unknown scope", module, d.Kind, d.Name)
			}
			t.Fatalf("%s: %d declarations at unknown scope, want 0", module, len(bad))
		}
	}
	if !parsedAny {
		t.Fatal("gate enumerated no interfaces")
	}

	// PLANTED POSITIVE, same run. Both plants ride on a real interface, so
	// a gate that stopped reading the file — or stopped classifying what
	// it read — fails here rather than passing by finding nothing.
	t.Run("planted decoy and violation", func(t *testing.T) {
		path, _, ok := fixture.FindInterface("SwiftUI")
		if !ok {
			fixture.SkipOrFail(t, "SwiftUI.swiftinterface unavailable")
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// The decoy is well-formed and stands at top level. The
		// violation is a stray closing brace, which is the one thing
		// the tracker refuses outright, followed by a declaration that
		// must therefore come out at unknown scope.
		const decoy = "zzBraceScopeGateDecoy"
		const violation = "zzBraceScopeGateViolation"
		planted := string(src) +
			"\npublic func " + decoy + "() -> Swift.Int\n" +
			"}\n" +
			"public func " + violation + "() -> Swift.Int\n"

		dir := t.TempDir()
		p := filepath.Join(dir, "planted.swiftinterface")
		if err := os.WriteFile(p, []byte(planted), 0o644); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		parsed, err := Parse(f, "SwiftUI")
		if err != nil {
			t.Fatalf("parse planted interface: %v", err)
		}

		foundDecoy := false
		for _, d := range parsed.Decls {
			if d.Name == decoy {
				foundDecoy = true
				if d.Scope != ScopeTopLevel {
					t.Errorf("decoy scope = %q, want %q", d.Scope, ScopeTopLevel)
				}
			}
		}
		if !foundDecoy {
			t.Fatal("PLANTED DECOY NOT FOUND: the enumerator did not reach the end of the interface, so a zero unknown-scope result from it proves nothing")
		}

		bad := unknownScopeDecls(parsed.Decls)
		firedOnViolation := false
		for _, d := range bad {
			if d.Name == violation {
				firedOnViolation = true
			}
		}
		if !firedOnViolation {
			t.Fatalf("PLANTED VIOLATION NOT CAUGHT: checker reported %d unknown-scope declarations and none was %q; the checker is not wired to the population", len(bad), violation)
		}
	})
}

// TestBraceScopeGateMutationTeeth reddens the gate's checker from the other
// side: on a population it is handed rather than one it parses. Without these,
// a checker hardwired to report zero would pass the gate above forever.
func TestBraceScopeGateMutationTeeth(t *testing.T) {
	decls := braceScopeParse(t, "SwiftUI")
	if len(decls) < braceScopeMinimumDecls {
		t.Fatalf("unmutated parse produced %d declarations, want at least %d", len(decls), braceScopeMinimumDecls)
	}
	if bad := unknownScopeDecls(decls); len(bad) != 0 {
		t.Fatalf("unmutated parse is already red: %d unknown-scope declarations", len(bad))
	}

	t.Run("one declaration moved to unknown scope", func(t *testing.T) {
		mutated := append([]Decl(nil), decls...)
		// Target a named declaration so a mutation that never applied
		// is distinguishable from one that did.
		target := -1
		for i := range mutated {
			if mutated[i].Name != "" {
				target = i
				break
			}
		}
		if target == -1 {
			t.Fatal("mutation target absent: no named declaration in the parse")
		}
		mutated[target].Scope = ScopeUnknown
		bad := unknownScopeDecls(mutated)
		if len(bad) != 1 || bad[0].Name != mutated[target].Name {
			t.Fatalf("checker reported %d unknown-scope declarations after mutating %q, want exactly that one", len(bad), mutated[target].Name)
		}
	})

	t.Run("empty population is not a pass", func(t *testing.T) {
		if len(unknownScopeDecls(nil)) != 0 {
			t.Fatal("checker is not zero on an empty slice")
		}
		// The floor, not the checker, is what refuses an empty parse.
		// State it here so that removing the floor from the gate above
		// reddens something.
		if 0 >= braceScopeMinimumDecls {
			t.Fatal("population floor is zero; an empty parse would pass the gate")
		}
	})
}
