//go:build darwin

package swiftinterface_test

import (
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// nominal maps a parsed declaration kind onto the mangling's nominal kind.
// Only the three nominal kinds have metadata symbols.
func nominal(k swiftinterface.DeclKind) (swiftmangle.Nominal, bool) {
	switch k {
	case swiftinterface.KindStruct:
		return swiftmangle.Struct, true
	case swiftinterface.KindClass:
		return swiftmangle.Class, true
	case swiftinterface.KindEnum:
		return swiftmangle.Enum, true
	}
	return "", false
}

// TestDlsymResolvesParsedEnumKind is the check with teeth for the kind Parse
// assigns an enum. It reads CryptoKit's own .swiftinterface, mangles a
// metadata accessor out of the kind Parse recorded and nothing else, and
// requires that symbol to be the one the real CryptoKit image exports.
//
// Nothing here hardcodes the enum kind or the declarations to expect: if Parse
// recorded these as structs the mangling would spell V and no such symbol is
// exported, and if Parse dropped them, as it did before enums were recognised,
// the count guard at the end fails. The whole set comes from the file, so a
// machine with a different SDK checks a different set rather than failing on a
// count. A round-trip through the demangler could not catch any of this,
// because demangling discards the nominal kind.
func TestDlsymResolvesParsedEnumKind(t *testing.T) {
	const image = "/System/Library/Frameworks/CryptoKit.framework/CryptoKit"
	iface := findInterface(t, "CryptoKit")

	parsed, err := swiftinterface.ParseFile(iface)
	if err != nil {
		t.Fatal(err)
	}
	decls := parsed.Decls

	// The image lives in the dyld shared cache and has no file on disk, so
	// only dlopen can answer whether it is there.
	h, err := dl.Dlopen(image, dl.RTLD_LAZY)
	if err != nil {
		t.Skipf("dlopen: %v", err)
	}
	defer dl.Dlclose(h)

	// The set under test is derived from the file rather than named here,
	// so a different SDK cannot turn a kind error into a count error, or a
	// count error into a pass. A declaration is in the set when exactly one
	// of the three nominal manglings of its name resolves in the image.
	// That excludes a nested or non-public type, whose bare name mangles to
	// nothing the image exports — the parser has no scope tracking yet, so
	// its recorded name is unqualified. It also excludes an ambiguity: two
	// resolving manglings would mean the bare name reaches two different
	// types, which decides nothing about the kind.
	//
	// A nested type may repeat a top-level name, so each name is tried once.
	tried := make(map[string]bool)
	checked := 0
	for _, d := range decls {
		if d.Kind != swiftinterface.KindEnum || d.Name == "" || tried[d.Name] {
			continue
		}
		tried[d.Name] = true

		resolves := make(map[swiftmangle.Nominal]string)
		for _, k := range []swiftmangle.Nominal{swiftmangle.Struct, swiftmangle.Class, swiftmangle.Enum} {
			sym, err := swiftmangle.MangleMetadataAccessor("CryptoKit", d.Name, k, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := dl.Dlsym(h, sym); err == nil {
				resolves[k] = sym
			}
		}
		if len(resolves) != 1 {
			continue
		}

		checked++
		kind, ok := nominal(d.Kind)
		if !ok {
			t.Errorf("%s: parsed kind %q is not a nominal type", d.Name, d.Kind)
			continue
		}
		if _, hit := resolves[kind]; !hit {
			for k, sym := range resolves {
				t.Errorf("%s: parsed as %q, but the image exports it as %q (%s)", d.Name, d.Kind, k, sym)
			}
		}
	}

	// Before the fix Parse dropped every enum declaration, so the loop above
	// would run zero times and every assertion in it would vacuously hold.
	if checked == 0 {
		t.Errorf("no enum declaration in %s resolved in %s; the kind was never exercised", iface, image)
	}
	t.Logf("checked %d enum declarations against %s", checked, image)
}

// findInterface returns the path of a framework's macOS .swiftinterface. If no
// installed SDK holds it, the test fails under strict mode and skips only when
// the operator set SWIFTGO_ALLOW_SKIP; either way the roots searched are named.
func findInterface(t *testing.T, module string) string {
	t.Helper()
	p, searched, ok := fixture.FindInterface(module)
	if !ok {
		fixture.SkipOrFail(t, "%s.swiftinterface unavailable; searched %v", module, searched)
	}
	// Name the SDK. Several Xcode bundles are installed on a typical
	// development host, and a surprising parse result is traceable only if
	// the log says which SDK produced the interface.
	t.Logf("%s interface from %s", module, p)
	return p
}
