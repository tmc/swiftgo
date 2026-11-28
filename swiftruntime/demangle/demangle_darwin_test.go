//go:build darwin && arm64

package demangle_test

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftruntime/demangle"
)

func openDemangler(t *testing.T) *demangle.Demangler {
	t.Helper()
	d, err := demangle.Open("")
	if err != nil {
		fixture.SkipOrFail(t, "no toolchain libswiftDemangle: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestDemangler(t *testing.T) {
	d := openDemangler(t)

	const mangled = "$sSS5countSivg"
	name, err := d.Name(mangled)
	if err != nil {
		t.Fatalf("Name: %v", err)
	}
	if want := "Swift.String.count.getter : Swift.Int"; name != want {
		t.Errorf("Name = %q, want %q", name, want)
	}
	simple, err := d.SimplifiedName(mangled)
	if err != nil {
		t.Fatalf("SimplifiedName: %v", err)
	}
	if !strings.HasPrefix(simple, "String.count") {
		t.Errorf("SimplifiedName = %q, want it to start with String.count", simple)
	}
	module, err := d.ModuleName(mangled)
	if err != nil {
		t.Fatalf("ModuleName: %v", err)
	}
	if module != "Swift" {
		t.Errorf("ModuleName = %q, want Swift", module)
	}
	if !d.IsSwiftSymbol(mangled) {
		t.Errorf("IsSwiftSymbol(%q) = false, want true", mangled)
	}
	if d.IsSwiftSymbol("_objc_msgSend") {
		t.Error("IsSwiftSymbol(_objc_msgSend) = true, want false")
	}
	if _, err := d.Name("_objc_msgSend"); !errors.Is(err, demangle.ErrNotSwiftSymbol) {
		t.Errorf("Name(_objc_msgSend) err = %v, want ErrNotSwiftSymbol", err)
	}
}

// TestDemanglerLongName exercises the buffer growth path with a name longer
// than the initial buffer.
func TestDemanglerLongName(t *testing.T) {
	d := openDemangler(t)

	const depth = 130 // Swift.Array<Swift.Array<...<Swift.String>...>>
	mangled := "$s" + strings.Repeat("Say", depth) + "SS" + strings.Repeat("G", depth) + "N"
	name, err := d.Name(mangled)
	if err != nil {
		t.Fatalf("Name: %v", err)
	}
	if len(name) <= 256 {
		t.Errorf("name is %d bytes, want the growth path to be exercised: %q", len(name), name)
	}
	if !strings.Contains(name, "Swift.String") {
		t.Errorf("name = %q, want it to mention Swift.String", name)
	}
}

func TestOpenPath(t *testing.T) {
	out, err := exec.Command("xcrun", "--find", "swift").Output()
	if err != nil {
		fixture.SkipOrFail(t, "xcrun --find swift: %v", err)
	}
	swift := strings.TrimSpace(string(out))
	path := filepath.Clean(filepath.Join(filepath.Dir(swift), "..", "lib", "libswiftDemangle.dylib"))

	d, err := demangle.OpenPath(path)
	if err != nil {
		t.Fatalf("OpenPath(%q): %v", path, err)
	}
	defer d.Close()

	got, err := d.ModuleName("$sSS5countSivg")
	if err != nil {
		t.Fatalf("ModuleName: %v", err)
	}
	if got != "Swift" {
		t.Errorf("ModuleName = %q, want Swift", got)
	}
}

func TestDemanglerConcurrentClose(t *testing.T) {
	d, err := demangle.Open("")
	if err != nil {
		fixture.SkipOrFail(t, "no toolchain libswiftDemangle: %v", err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 32 {
				_, _ = d.Name("$sSS5countSivg")
				_, _ = d.SimplifiedName("$sSS5countSivg")
				_, _ = d.ModuleName("$sSS5countSivg")
				_ = d.IsSwiftSymbol("$sSS5countSivg")
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		d.Close()
		d.Close()
	}()
	wg.Wait()

	var nilDemangler *demangle.Demangler
	nilDemangler.Close()
	if nilDemangler.IsSwiftSymbol("$sSS5countSivg") {
		t.Error("nil Demangler.IsSwiftSymbol = true, want false")
	}
	if _, err := nilDemangler.Name("$sSS5countSivg"); err == nil {
		t.Error("nil Demangler.Name = nil error, want error")
	}
}

func TestDemanglerClosedNULReturnsClosedError(t *testing.T) {
	d, err := demangle.Open("")
	if err != nil {
		fixture.SkipOrFail(t, "no toolchain libswiftDemangle: %v", err)
	}
	d.Close()

	for _, tc := range []struct {
		name string
		call func(string) (string, error)
	}{
		{"Name", d.Name},
		{"SimplifiedName", d.SimplifiedName},
		{"ModuleName", d.ModuleName},
	} {
		_, err := tc.call("foo\x00bar")
		if err == nil {
			t.Fatalf("closed %s(nul) succeeded, want closed error", tc.name)
		}
		if errors.Is(err, demangle.ErrNotSwiftSymbol) {
			t.Fatalf("closed %s(nul) returned ErrNotSwiftSymbol (%v), want closed error", tc.name, err)
		}
		if !strings.Contains(err.Error(), "closed") {
			t.Fatalf("closed %s(nul) err = %v, want error mentioning closed", tc.name, err)
		}
	}
}
