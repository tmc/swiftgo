//go:build darwin

package swiftinterface_test

import (
	"debug/macho"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// e1Marker opens the block of internal/fixture/fixture.swift this file is
// about. The block is taken from the fixture rather than restated here, so a
// declaration deleted there fails this test instead of leaving it green
// against a private copy.
const e1Marker = "// MARK: - E1x"

// e1Build compiles the E1x block of the fixture on its own and returns the
// dylib and the interface swiftc printed for it. Building the block alone
// rather than the whole fixture keeps this test to about a second; every
// declaration it names is in the block.
func e1Build(t *testing.T) (lib, iface string) {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	all, err := os.ReadFile(filepath.Join("..", "internal", "fixture", "fixture.swift"))
	if err != nil {
		t.Fatal(err)
	}
	i := strings.Index(string(all), e1Marker)
	if i == -1 {
		t.Fatalf("%q is not in internal/fixture/fixture.swift", e1Marker)
	}
	// The block ends where the next MARK opens. Compiling the whole tail
	// instead drags in every later block, and a later block that names a
	// declaration from above the E1x marker does not compile on its own:
	// EpxEnum's properties are typed SimpleEnum, which is declared near
	// the top of the fixture.
	block := string(all)[i:]
	if j := strings.Index(block[len(e1Marker):], "\n// MARK: - "); j != -1 {
		block = block[:len(e1Marker)+j]
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "e1x.swift")
	if err := os.WriteFile(src, []byte("import Foundation\n"+block), 0o644); err != nil {
		t.Fatal(err)
	}
	lib = filepath.Join(dir, "libe1x.dylib")
	iface = filepath.Join(dir, "swiftfixture.swiftinterface")
	cmd := exec.Command("swiftc",
		"-language-mode", "5",
		"-emit-library", "-enable-library-evolution",
		"-module-name", "swiftfixture",
		"-emit-module", "-emit-module-path", filepath.Join(dir, "swiftfixture.swiftmodule"),
		"-emit-module-interface", "-emit-module-interface-path", iface,
		"-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	return lib, iface
}

// e1Symbols reads the exported symbol names of a dylib, without their leading
// underscore.
func e1Symbols(t *testing.T, lib string) map[string]bool {
	t.Helper()
	f, err := macho.Open(lib)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := make(map[string]bool)
	for _, s := range f.Symtab.Syms {
		out[strings.TrimPrefix(s.Name, "_")] = true
	}
	return out
}

// TestE1ManglingModuleAgreesWithTheShippedSymbols is the check with teeth for
// the fields Parse now records. Each row names what the parser must say and the
// symbol the compiler actually exported for the same declaration, plus the
// symbol a wrong rule would emit. The wrong symbols are not decoration: every
// one of them is what some plausible implementation produces, and every one of
// them is absent from the library, so a binding built on it resolves to a null
// address with no error.
//
//   - Taking the mangling module from the parsed file emits the swiftfixture
//     forms of e1xMovedMember, E1xMovedStruct's metadata, initializer and
//     method, and e1xMovedFree.
//   - Handling @_originallyDefinedIn inside the extension path alone leaves
//     E1xMovedStruct and e1xMovedFree — a nominal and a free function, the
//     ~944 of 2,160 SDK instances that are not extensions — on those same
//     wrong symbols while the extension rows pass.
//   - Always removing the extension-context component on an override emits the
//     unmarked e1xMovedMember.
//   - Always substituting the override's module into the component emits the
//     marked e1xForeignMoved.
func TestE1ManglingModuleAgreesWithTheShippedSymbols(t *testing.T) {
	lib, iface := e1Build(t)
	syms := e1Symbols(t, lib)
	parsed, err := swiftinterface.ParseModuleFile(iface, "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		// name is the declaration as Parse names it; an initializer has
		// none, so "init" matches by kind and parent narrows it to the
		// one nominal meant.
		name         string
		parent       string
		wantMangling string
		// symbol is what the library exports for the declaration, and
		// absent is what a wrong rule would have emitted for it.
		symbol, absent string
	}{
		{"e1xSameModule", "", "swiftfixture",
			"$s12swiftfixture7E1xHostV13e1xSameModuleSiyF", ""},
		{"e1xQualifiedSubject", "", "swiftfixture",
			"$s12swiftfixture7E1xHostV19e1xQualifiedSubjectSiyF", ""},
		// An override on an extension of a local type keeps the
		// extension-context component and puts the override's module in
		// it. "0B5Moved" is the compressed spelling of E1xMoved.
		{"e1xMovedMember", "", "E1xMoved",
			"$s12swiftfixture7E1xHostV0B5MovedE03e1xD6MemberSiyF",
			"$s12swiftfixture7E1xHostV14e1xMovedMemberSiyF"},
		{"e1xForeignPlain", "", "swiftfixture",
			"$s10Foundation4UUIDV12swiftfixtureE15e1xForeignPlainSiyF", ""},
		// An override retargeting an extension to the extended type's own
		// module loses the component entirely: the member mangles as
		// though it were declared inline in Foundation. This is the CoreAI
		// shape.
		{"e1xForeignMoved", "", "Foundation",
			"$s10Foundation4UUIDV15e1xForeignMovedSiyF",
			"$s10Foundation4UUIDV10FoundationE15e1xForeignMovedSiyF"},
		// A non-extension subject, and the members it takes with it.
		{"E1xMovedStruct", "", "E1xMoved",
			"$s8E1xMoved0aB6StructVN", "$s12swiftfixture14E1xMovedStructVN"},
		{"e1xMovedTwice", "", "E1xMoved",
			"$s8E1xMoved0aB6StructV03e1xB5TwiceSiyF",
			"$s12swiftfixture14E1xMovedStructV13e1xMovedTwiceSiyF"},
		{"init", "E1xMovedStruct", "E1xMoved",
			"$s8E1xMoved0aB6StructV1vACSi_tcfC",
			"$s12swiftfixture14E1xMovedStructV1vACSi_tcfC"},
		{"e1xMovedFree", "", "E1xMoved",
			"$s8E1xMoved03e1xB4FreeyS2iF", "$s12swiftfixture12e1xMovedFreeyS2iF"},
	} {
		var found int
		for _, d := range parsed.Decls {
			if d.Name != tt.name && !(tt.name == "init" && d.Kind == swiftinterface.KindInit) {
				continue
			}
			if tt.parent != "" && d.ParentType != tt.parent {
				continue
			}
			found++
			if d.ManglingModule != tt.wantMangling {
				t.Errorf("%s: mangling module = %q, want %q", tt.name, d.ManglingModule, tt.wantMangling)
			}
			if d.Module != "swiftfixture" {
				t.Errorf("%s: declaring module = %q, want swiftfixture", tt.name, d.Module)
			}
		}
		if found != 1 {
			t.Errorf("declarations named %q = %d, want 1", tt.name, found)
		}
		if !syms[tt.symbol] {
			t.Errorf("%s: the library does not export %s", tt.name, tt.symbol)
		}
		if tt.absent != "" && syms[tt.absent] {
			t.Errorf("%s: %s exists after all; this test's wrong-rule symbol is stale", tt.name, tt.absent)
		}
	}

	// One name, three declarations, differing only in later parameters.
	// Resolution by base name alone picks an arbitrary one, and all three
	// symbols are here to make that visible. The third takes a Swift.String
	// so that a consumer of this parse can bind two of the set and refuse
	// the third, which is the shape that shows whether a binder credits a
	// member by signature or by name.
	var overloads int
	for _, d := range parsed.Decls {
		if d.Name == "e1xOverloaded" {
			overloads++
		}
	}
	if overloads != 3 {
		t.Errorf("declarations named e1xOverloaded = %d, want 3", overloads)
	}
	for _, s := range []string{
		"$s12swiftfixture7E1xHostV13e1xOverloaded1aS2i_tF",
		"$s12swiftfixture7E1xHostV13e1xOverloaded1a1bS2i_SitF",
		"$s12swiftfixture7E1xHostV13e1xOverloaded1a1sS2i_SStF",
	} {
		if !syms[s] {
			t.Errorf("the library does not export %s", s)
		}
	}
}

// TestE1ExtensionContextFollowsTheTwoModules checks the rule that decides
// whether an extension member's symbol carries an extension-context component
// at all, against the symbols the compiler emitted for the same declarations.
// The component is present exactly when the extension's mangling module differs
// from the extended type's own module; @_originallyDefinedIn changes the first,
// and the component's presence follows rather than being what the attribute
// controls.
//
// Both directions are here because each of the two obvious rules is right about
// one of them. "An override removes the component" is right for
// e1xForeignMoved and emits a symbol that does not exist for e1xMovedMember;
// "an override substitutes its module into the component" is right for
// e1xMovedMember and emits one that does not exist for e1xForeignMoved.
func TestE1ExtensionContextFollowsTheTwoModules(t *testing.T) {
	lib, iface := e1Build(t)
	syms := e1Symbols(t, lib)
	parsed, err := swiftinterface.ParseModuleFile(iface, "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name          string
		wantComponent bool
		symbol        string
	}{
		{"e1xSameModule", false, "$s12swiftfixture7E1xHostV13e1xSameModuleSiyF"},
		{"e1xMovedMember", true, "$s12swiftfixture7E1xHostV0B5MovedE03e1xD6MemberSiyF"},
		{"e1xForeignPlain", true, "$s10Foundation4UUIDV12swiftfixtureE15e1xForeignPlainSiyF"},
		{"e1xForeignMoved", false, "$s10Foundation4UUIDV15e1xForeignMovedSiyF"},
	} {
		var seen bool
		for _, d := range parsed.Decls {
			if d.Name != tt.name {
				continue
			}
			seen = true
			if d.Scope != swiftinterface.ScopeExtension {
				t.Errorf("%s: scope = %q, want extension", tt.name, d.Scope)
				continue
			}
			if got := d.ExtensionModule != d.ExtensionManglingModule; got != tt.wantComponent {
				t.Errorf("%s: extended module %q, extension mangling module %q, so a component is %v; the symbol %s says %v",
					tt.name, d.ExtensionModule, d.ExtensionManglingModule, got, tt.symbol, tt.wantComponent)
			}
		}
		if !seen {
			t.Errorf("no declaration named %s", tt.name)
		}
		if !syms[tt.symbol] {
			t.Errorf("%s: the library does not export %s", tt.name, tt.symbol)
		}
	}
}
