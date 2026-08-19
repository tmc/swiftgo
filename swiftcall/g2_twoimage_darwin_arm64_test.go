//go:build darwin && arm64

package swiftcall

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
)

// G2's contract at generic-interop-roadmap-2026-08-14.md:194 requires that two
// handles do not share symbols or values. The values half has had teeth since
// G2h. The symbols half did not, and it could not be given any by the fixture
// alone: with ONE image in the process there is exactly one definition of every
// name, so a scoped resolution and a global one must agree, and agreeing proves
// nothing about which one happened.
//
// So the gate needs two images that export ONE symbol name with DIFFERENT
// bodies. Same module name, because the module is mangled into the symbol and
// two module names would give two symbols with nothing to disambiguate;
// different bodies, because two builds of one source agree on every value and
// could only show that the addresses differ.
//
// What a wrong answer looks like is the reason the bodies differ rather than
// just the addresses. A resolution that went through the global namespace
// returns the FIRST-LOADED definition to both handles, so both would answer
// 111. Comparing addresses alone would call that caught only if the two images
// happened to map at different offsets; comparing the values called through
// them cannot be satisfied by any address coincidence.
const (
	twoImageModule = "g2two"

	// $s + len + module + len + name + SiyF: a module-level nullary
	// function returning Int. Stated rather than scanned, so a mangling
	// change fails this file loudly instead of quietly resolving something
	// else.
	//
	// The function is NOT named after the module. Swift substitutes a
	// repeated module prefix, so g2twoProbe mangles as 0A5Probe rather than
	// 10g2twoProbe -- verified with nm, after writing the obvious name here
	// and watching dlsym fail to find it.
	twoImageSymbol = "$s5g2two10probeValueSiyF"

	twoImageSourceA = "public func probeValue() -> Int { return 111 }\n"
	twoImageSourceB = "public func probeValue() -> Int { return 222 }\n"
)

// buildTwoImages compiles the two one-line modules and returns their dylib
// paths in the order (111, 222).
func buildTwoImages(t *testing.T) (libA, libB string) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) string {
		src := filepath.Join(dir, name)
		if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		built, err := fixturebuild.BuildAs(twoImageModule, src, "-language-mode", "5")
		if err != nil {
			t.Fatalf("build %s: %v", name, err)
		}
		return filepath.Join(built, "lib"+twoImageModule+".dylib")
	}
	return write("a.swift", twoImageSourceA), write("b.swift", twoImageSourceB)
}

// callProbe calls a nullary Swift function returning Int at addr.
func callProbe(t *testing.T, addr uintptr) int {
	t.Helper()
	var regs [7]uintptr
	r, _, _, _, err := Call(addr, 0, &regs, 0)
	if err != nil {
		t.Fatalf("call %#x: %v", addr, err)
	}
	return int(r)
}

// TestG2TwoImagesResolveIndependently requires each handle to resolve the
// definition in ITS OWN image, when both images export one name.
//
// This is the ungated half of :194. The images are opened with the loader flags
// swiftcall.Open already uses; RTLD_GLOBAL governs whether these symbols become
// visible to OTHER lookups and does not unscope dlsym on a handle, which is the
// distinction this gate exists to hold in place.
func TestG2TwoImagesResolveIndependently(t *testing.T) {
	libA, libB := buildTwoImages(t)

	imA, err := Open(libA)
	if err != nil {
		t.Fatal(err)
	}
	imB, err := Open(libB)
	if err != nil {
		t.Fatal(err)
	}

	addrA, err := imA.Symbol(twoImageSymbol)
	if err != nil {
		t.Fatal(err)
	}
	addrB, err := imB.Symbol(twoImageSymbol)
	if err != nil {
		t.Fatal(err)
	}

	if addrA == addrB {
		t.Fatalf("both handles resolved %s to %#x, so the two handles share symbols", twoImageSymbol, addrA)
	}
	if got := callProbe(t, addrA); got != 111 {
		t.Errorf("the first handle's %s answered %d, want 111 from its own image", twoImageSymbol, got)
	}
	if got := callProbe(t, addrB); got != 222 {
		t.Errorf("the second handle's %s answered %d, want 222 from its own image", twoImageSymbol, got)
	}
}

// TestG2GlobalResolutionIsFirstLoaded records the separate fact that makes the
// gate above necessary, and keeps it from being folded into the sharing claim.
//
// Open uses RTLD_GLOBAL, so both images DO leak their symbols into the global
// namespace, and a global resolution answers with whichever of them loaded
// first. That is true at the same time as the independence above, and it is why
// a binding that resolved globally would be wrong in a way no single-image
// measurement could see.
//
// The order is established within this test rather than assumed: whichever
// value the global namespace returns must be the one belonging to the image
// that was already loaded when it was asked.
func TestG2GlobalResolutionIsFirstLoaded(t *testing.T) {
	libA, libB := buildTwoImages(t)

	// A previous test in this binary may already have loaded both images;
	// dlopen is idempotent per path, so first-loaded is a property of the
	// process, not of this function. Ask the global namespace BEFORE either
	// Open here and use that as the baseline when it already answers.
	before, beforeErr := dl.Dlsym(dl.RTLD_DEFAULT, twoImageSymbol)

	imA, err := Open(libA)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(libB); err != nil {
		t.Fatal(err)
	}

	global, err := dl.Dlsym(dl.RTLD_DEFAULT, twoImageSymbol)
	if err != nil {
		t.Fatalf("the global namespace does not answer %s, so RTLD_GLOBAL did not publish it: %v", twoImageSymbol, err)
	}

	want := uintptr(0)
	if beforeErr == nil {
		want = before
	} else {
		// Nothing was loaded before this test, so the image opened
		// first here is the first-loaded one.
		want, err = imA.Symbol(twoImageSymbol)
		if err != nil {
			t.Fatal(err)
		}
	}
	if global != want {
		t.Fatalf("the global namespace resolved %s to %#x, want the first-loaded definition at %#x",
			twoImageSymbol, global, want)
	}
	if got, first := callProbe(t, global), callProbe(t, want); got != first {
		t.Fatalf("the global resolution answered %d and the first-loaded definition answered %d", got, first)
	}
}
