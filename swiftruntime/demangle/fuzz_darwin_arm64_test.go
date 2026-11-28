//go:build darwin && arm64

package demangle_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftruntime/demangle"
)

func FuzzDemangler(f *testing.F) {
	d, err := demangle.Open("")
	if err != nil {
		fixture.SkipOrFail(f, "no toolchain libswiftDemangle: %v", err)
		return
	}
	f.Cleanup(func() { _ = d.Close() })

	closedD, err := demangle.Open("")
	if err != nil {
		fixture.SkipOrFail(f, "no toolchain libswiftDemangle (closed): %v", err)
		return
	}
	closedD.Close()

	seeds := []string{
		"",
		"$s",
		"_$s",
		"$S",
		"_T",
		"$sSS5countSivg",
		"$sSiN",
		"_objc_msgSend",
		"plain_c_symbol",
		"$sSS5countSivg\x00trailing",
		"\x00$sSiN",
		"$s\x01\x02\x03\x04",
		"$s" + strings.Repeat("Say", 130) + "SS" + strings.Repeat("G", 130) + "N",
		"$s" + strings.Repeat("Say", 20) + "Si" + strings.Repeat("G", 20) + "N",
		"$s" + strings.Repeat("99999999", 8),
		strings.Repeat("$s", 128),
		strings.Repeat("Z", 4096),
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, mangled string) {
		if len(mangled) > 16384 {
			mangled = mangled[:16384]
		}
		// Closed demangler must always fail cleanly.
		if _, err := closedD.Name(mangled); err == nil {
			t.Fatalf("closed Demangler.Name(%q) succeeded", mangled)
		}
		if closedD.IsSwiftSymbol(mangled) {
			t.Fatalf("closed Demangler.IsSwiftSymbol(%q) = true, want false", mangled)
		}

		hasNUL := strings.IndexByte(mangled, 0) >= 0

		name, err := d.Name(mangled)
		if mangled == "" {
			if err == nil {
				t.Fatalf("Name(%q) = (%q, nil), want error", mangled, name)
			}
		} else if hasNUL {
			if !errors.Is(err, demangle.ErrNotSwiftSymbol) {
				t.Fatalf("Name(%q with NUL) err = %v, want ErrNotSwiftSymbol", mangled, err)
			}
		}

		simple, serr := d.SimplifiedName(mangled)
		if mangled == "" && serr == nil {
			t.Fatalf("SimplifiedName(%q) = (%q, nil), want error", mangled, simple)
		}
		if hasNUL && !errors.Is(serr, demangle.ErrNotSwiftSymbol) {
			t.Fatalf("SimplifiedName(%q with NUL) err = %v, want ErrNotSwiftSymbol", mangled, serr)
		}

		mod, merr := d.ModuleName(mangled)
		if mangled == "" && merr == nil {
			t.Fatalf("ModuleName(%q) = (%q, nil), want error", mangled, mod)
		}
		if hasNUL && !errors.Is(merr, demangle.ErrNotSwiftSymbol) {
			t.Fatalf("ModuleName(%q with NUL) err = %v, want ErrNotSwiftSymbol", mangled, merr)
		}

		isSwift := d.IsSwiftSymbol(mangled)
		if (mangled == "" || hasNUL) && isSwift {
			t.Fatalf("IsSwiftSymbol(%q) = true, want false", mangled)
		}
	})
}

func TestDemanglerNULAndClosedGuards(t *testing.T) {
	d := openDemangler(t)

	// Embedded NUL must not truncate into a valid Swift symbol.
	if d.IsSwiftSymbol("$sSS5countSivg\x00garbage") {
		t.Fatal("IsSwiftSymbol truncated at embedded NUL")
	}
	if got, err := d.Name("$sSS5countSivg\x00garbage"); !errors.Is(err, demangle.ErrNotSwiftSymbol) {
		t.Fatalf("Name with embedded NUL = (%q, %v), want ErrNotSwiftSymbol", got, err)
	}
	if got, err := d.SimplifiedName("$sSS5countSivg\x00garbage"); !errors.Is(err, demangle.ErrNotSwiftSymbol) {
		t.Fatalf("SimplifiedName with embedded NUL = (%q, %v), want ErrNotSwiftSymbol", got, err)
	}
	if got, err := d.ModuleName("$sSS5countSivg\x00garbage"); !errors.Is(err, demangle.ErrNotSwiftSymbol) {
		t.Fatalf("ModuleName with embedded NUL = (%q, %v), want ErrNotSwiftSymbol", got, err)
	}

	// Closed demangler returns clean errors.
	d2, err := demangle.Open("")
	if err != nil {
		fixture.SkipOrFail(t, "no toolchain libswiftDemangle: %v", err)
		return
	}
	d2.Close()
	if _, err := d2.Name("$sSS5countSivg"); err == nil {
		t.Fatal("closed Demangler.Name succeeded")
	}
	if _, err := d2.SimplifiedName("$sSS5countSivg"); err == nil {
		t.Fatal("closed Demangler.SimplifiedName succeeded")
	}
	if _, err := d2.ModuleName("$sSS5countSivg"); err == nil {
		t.Fatal("closed Demangler.ModuleName succeeded")
	}
	if d2.IsSwiftSymbol("$sSS5countSivg") {
		t.Fatal("closed Demangler.IsSwiftSymbol = true, want false")
	}
}
