//go:build darwin && arm64

package corecoverage

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftruntime"
)

// Run runs m normally unless SWIFTGO_CORE_LIBRARY names an instrumented core.
// In that mode it verifies symbol and metadata routing, loads the same fixture
// for target and no-test controls, resets counters, and explicitly flushes them.
func Run(m *testing.M, fixture string) int {
	library := os.Getenv("SWIFTGO_CORE_LIBRARY")
	if library == "" {
		return m.Run()
	}
	run, err := prepare(library, fixture)
	if err != nil {
		fmt.Fprintln(os.Stderr, "core coverage:", err)
		return 1
	}
	return run(m)
}

func prepare(library, fixture string) (func(*testing.M) int, error) {
	profile := os.Getenv("SWIFTGO_CORE_PROFILE")
	if profile == "" {
		return nil, fmt.Errorf("SWIFTGO_CORE_PROFILE is required")
	}
	expected, err := filepath.EvalSymlinks(library)
	if err != nil {
		return nil, err
	}
	// Resolve the same install name used by the packages under test. A private
	// dlopen of the custom path would not prove these calls use that image.
	handle, err := dl.Dlopen("/usr/lib/swift/libswiftCore.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	funcs := make(map[string]uintptr)
	for _, name := range []string{"native_reach_start", "native_reach_flush", "native_reach_image", "native_reach_images", "swift_retain", "swift_release", "swift_getTypeByMangledNameInContext", "$sSSN", "$sSiN", "$sSS12_tryFromUTF8ySSSgSRys5UInt8VGFZ", "$sSS11utf8CStrings15ContiguousArrayVys4Int8VGvg"} {
		ptr, err := dl.Dlsym(handle, name)
		if err != nil {
			return nil, err
		}
		funcs[name] = ptr
	}
	var image func(uintptr) string
	var images func() int32
	var start func(string) int32
	var flush func() int32
	purego.RegisterFunc(&image, funcs["native_reach_image"])
	purego.RegisterFunc(&images, funcs["native_reach_images"])
	purego.RegisterFunc(&start, funcs["native_reach_start"])
	purego.RegisterFunc(&flush, funcs["native_reach_flush"])
	verify := func(name string, ptr uintptr) error {
		path := image(ptr)
		actual, err := filepath.EvalSymlinks(path)
		if err != nil {
			return fmt.Errorf("image for %s: %w", name, err)
		}
		if actual != expected {
			return fmt.Errorf("%s resolved to %s, want %s", name, actual, expected)
		}
		fmt.Fprintf(os.Stderr, "core-symbol: %s %#x %s\n", name, ptr, actual)
		return nil
	}
	for name, ptr := range funcs {
		if err := verify(name, ptr); err != nil {
			return nil, err
		}
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		return nil, err
	}
	// Keep image handles alive for the whole test process.
	for _, name := range []string{"SS", "Si"} {
		typ, err := rt.TypeByMangledName(name)
		if err != nil {
			return nil, err
		}
		if err := verify("metadata "+name, typ.Pointer()); err != nil {
			return nil, err
		}
	}
	if _, err := dl.Dlopen(fixture, dl.RTLD_NOW|dl.RTLD_GLOBAL); err != nil {
		return nil, err
	}
	if n := images(); n != 1 {
		return nil, fmt.Errorf("loaded %d Swift core images, want one", n)
	}
	data, err := os.ReadFile(expected)
	if err != nil {
		return nil, err
	}
	identity := struct {
		Library string
		SHA256  string
		Profile string
	}{expected, fmt.Sprintf("%x", sha256.Sum256(data)), profile}
	if err := json.NewEncoder(os.Stderr).Encode(identity); err != nil {
		return nil, err
	}
	if code := start(profile); code != 0 {
		return nil, fmt.Errorf("profile start returned %d", code)
	}
	return func(m *testing.M) int {
		code := m.Run()
		if n := images(); n != 1 {
			fmt.Fprintf(os.Stderr, "core coverage: loaded %d core images\n", n)
			code = 1
		}
		if result := flush(); result != 0 {
			fmt.Fprintf(os.Stderr, "core coverage: flush returned %d\n", result)
			code = 1
		}
		info, err := os.Stat(profile)
		if err != nil || info.Size() == 0 {
			fmt.Fprintf(os.Stderr, "core coverage: missing or empty profile: %v\n", err)
			code = 1
		}
		return code
	}, nil
}
