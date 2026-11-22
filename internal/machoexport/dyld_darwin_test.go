//go:build darwin

package machoexport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
)

func TestReadImageLibswiftCore(t *testing.T) {
	const libPath = "/usr/lib/swift/libswiftCore.dylib"
	h, err := dl.Dlopen(libPath, dl.RTLD_LAZY)
	if err != nil {
		t.Fatalf("Dlopen(%q): %v", libPath, err)
	}
	defer func() { _ = dl.Dlclose(h) }()

	exports, err := ReadImage(libPath, "_$s")
	if err != nil {
		t.Fatalf("ReadImage(%q, _$s): %v", libPath, err)
	}
	if len(exports) < 1000 {
		t.Fatalf("ReadImage(%q, _$s) returned %d exports, want >= 1000", libPath, len(exports))
	}

	byName := make(map[string]Export, len(exports))
	for i, e := range exports {
		if !strings.HasPrefix(e.RawName, "_$s") {
			t.Fatalf("export %d RawName %q missing _$s prefix", i, e.RawName)
		}
		if !strings.HasPrefix(e.Name, "$s") {
			t.Fatalf("export %d Name %q missing $s prefix", i, e.Name)
		}
		if i > 0 && exports[i-1].Name > e.Name {
			t.Fatalf("exports not sorted at %d: %q > %q", i, exports[i-1].Name, e.Name)
		}
		byName[e.Name] = e
	}

	// Verify well-known Swift stdlib type metadata symbols agree with dlsym.
	for _, sym := range []string{
		"$sSiN", // Swift.Int metadata
		"$sSSN", // Swift.String metadata
		"$sSbN", // Swift.Bool metadata
		"$sSdN", // Swift.Double metadata
	} {
		exp, ok := byName[sym]
		if !ok {
			t.Errorf("symbol %s not found in %s export trie", sym, libPath)
			continue
		}
		if exp.Reexport || exp.StubAndResolver {
			t.Errorf("symbol %s unexpectedly flagged reexport=%v stub=%v", sym, exp.Reexport, exp.StubAndResolver)
		}
		if exp.Address == 0 {
			t.Errorf("symbol %s has zero Address", sym)
			continue
		}
		wantAddr, err := dl.Dlsym(h, sym)
		if err != nil {
			t.Errorf("Dlsym(%s): %v", sym, err)
			continue
		}
		if exp.Address != wantAddr {
			t.Errorf("symbol %s Address = %#x, dlsym = %#x", sym, exp.Address, wantAddr)
		}
	}

	// Verify reading the full unpruned trie also succeeds and is a superset of "_$s".
	allExports, err := ReadImage(libPath, "")
	if err != nil {
		t.Fatalf("ReadImage(%q, \"\"): %v", libPath, err)
	}
	if len(allExports) < len(exports) {
		t.Fatalf("unpruned exports (%d) < _$s exports (%d)", len(allExports), len(exports))
	}
}

func TestReadImageSharedCacheSymlink(t *testing.T) {
	// Foundation.framework/Foundation is a shared-cache symlink to
	// Versions/C/Foundation that does not exist on disk on modern macOS.
	const fwPath = "/System/Library/Frameworks/Foundation.framework/Foundation"
	h, err := dl.Dlopen(fwPath, dl.RTLD_LAZY)
	if err != nil {
		t.Fatalf("Dlopen(%q): %v", fwPath, err)
	}
	defer func() { _ = dl.Dlclose(h) }()

	exports, err := ReadImage(fwPath, "_NSStringFrom")
	if err != nil {
		t.Fatalf("ReadImage(%q): %v", fwPath, err)
	}
	if len(exports) == 0 {
		t.Fatalf("ReadImage(%q, _NSStringFrom) returned 0 exports", fwPath)
	}
	var checked int
	for _, e := range exports {
		if e.Reexport || e.StubAndResolver {
			continue
		}
		wantAddr, err := dl.Dlsym(h, e.Name)
		if err != nil {
			t.Fatalf("Dlsym(%s): %v", e.Name, err)
		}
		if e.Address != wantAddr {
			t.Fatalf("symbol %s Address = %#x, dlsym = %#x", e.Name, e.Address, wantAddr)
		}
		checked++
		if checked >= 3 {
			break
		}
	}
	if checked == 0 {
		t.Fatalf("no normal _NSStringFrom* exports found in %s", fwPath)
	}
}

func TestReadImageSwiftFixture(t *testing.T) {
	const modName = "machoexportfix"
	srcPath := filepath.Join(t.TempDir(), "fixture.swift")
	const swiftSrc = `
public func add(_ a: Int, _ b: Int) -> Int {
    return a + b
}

public func mul(_ a: Double, _ b: Double) -> Double {
    return a * b
}

public struct Point {
    public var x: Int
    public var y: Int
    public init(x: Int, y: Int) {
        self.x = x
        self.y = y
    }
}
`
	if err := os.WriteFile(srcPath, []byte(swiftSrc), 0o644); err != nil {
		t.Fatalf("write swift fixture: %v", err)
	}

	dir, err := fixture.BuildAs(modName, srcPath)
	if err != nil {
		fixture.SkipOrFail(t, "build swift fixture: %v", err)
		return
	}
	dylibPath := filepath.Join(dir, "lib"+modName+".dylib")

	h, err := dl.Dlopen(dylibPath, dl.RTLD_NOW)
	if err != nil {
		t.Fatalf("Dlopen(%q): %v", dylibPath, err)
	}
	defer func() { _ = dl.Dlclose(h) }()

	// Verify both the direct path and a symlink to the dylib.
	linkPath := filepath.Join(t.TempDir(), "alias.dylib")
	if err := os.Symlink(dylibPath, linkPath); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	wantSymbols := []string{
		"$s14machoexportfix3addyS2i_SitF",
		"$s14machoexportfix3mulyS2d_SdtF",
		"$s14machoexportfix5PointVMa",
	}

	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "direct", path: dylibPath},
		{name: "symlink", path: linkPath},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exports, err := ReadImage(tc.path, "_$s")
			if err != nil {
				t.Fatalf("ReadImage(%q, _$s): %v", tc.path, err)
			}
			byName := make(map[string]Export, len(exports))
			for _, e := range exports {
				byName[e.Name] = e
			}
			for _, sym := range wantSymbols {
				exp, ok := byName[sym]
				if !ok {
					t.Errorf("symbol %s missing from %q exports (got %d exports)", sym, tc.path, len(exports))
					continue
				}
				if exp.Address == 0 {
					t.Errorf("symbol %s has zero Address", sym)
					continue
				}
				wantAddr, err := dl.Dlsym(h, sym)
				if err != nil {
					t.Errorf("Dlsym(%s): %v", sym, err)
					continue
				}
				if exp.Address != wantAddr {
					t.Errorf("symbol %s Address = %#x, dlsym = %#x", sym, exp.Address, wantAddr)
				}
			}
		})
	}
}

func TestReadImageLibSystemReexports(t *testing.T) {
	// libSystem.B.dylib is always loaded in Darwin processes and contains
	// real-world re-exports and normal exports.
	exports, err := ReadImage("/usr/lib/libSystem.B.dylib", "")
	if err != nil {
		t.Fatalf("ReadImage(libSystem.B.dylib): %v", err)
	}
	if len(exports) == 0 {
		t.Fatal("ReadImage(libSystem.B.dylib) returned 0 exports")
	}
	var reexports int
	for _, e := range exports {
		if e.Reexport {
			reexports++
			if e.Address != 0 {
				t.Fatalf("re-export %q has non-zero Address %#x", e.Name, e.Address)
			}
		}
	}
	if reexports == 0 {
		t.Logf("libSystem.B.dylib returned %d exports (0 re-exports)", len(exports))
	}
}

func TestReadImageErrors(t *testing.T) {
	if _, err := ReadImage("", "_$s"); err == nil {
		t.Fatal("ReadImage empty path: expected error, got nil")
	}
	if _, err := ReadImage("/nonexistent/path/libmachoexport_missing.dylib", "_$s"); err == nil {
		t.Fatal("ReadImage missing image: expected error, got nil")
	}
	if _, err := (Image{}).ReadExports("_$s"); err == nil {
		t.Fatal("zero Image.ReadExports: expected error, got nil")
	}
}

func TestFindImageRelativePathAfterChdir(t *testing.T) {
	const modName = "machoexportrel"
	srcPath := filepath.Join(t.TempDir(), "fixture.swift")
	const swiftSrc = `public func relAdd(_ a: Int, _ b: Int) -> Int { a + b }` + "\n"
	if err := os.WriteFile(srcPath, []byte(swiftSrc), 0o644); err != nil {
		t.Fatalf("write swift fixture: %v", err)
	}
	dir, err := fixture.BuildAs(modName, srcPath)
	if err != nil {
		fixture.SkipOrFail(t, "build swift fixture: %v", err)
		return
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	relPath := "./lib" + modName + ".dylib"
	h, err := dl.Dlopen(relPath, dl.RTLD_NOW)
	if err != nil {
		t.Fatalf("Dlopen(%q): %v", relPath, err)
	}
	defer func() { _ = dl.Dlclose(h) }()

	img, err := FindImage(relPath)
	if err != nil {
		t.Fatalf("FindImage(%q): %v", relPath, err)
	}

	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	exports, err := img.ReadExports("_$s")
	if err != nil {
		t.Fatalf("ReadExports after Chdir: %v", err)
	}
	found := false
	for _, e := range exports {
		if e.Name == "$s14machoexportrel6relAddyS2i_SitF" && e.Address != 0 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("relAdd export not found after Chdir (got %d exports)", len(exports))
	}
}
