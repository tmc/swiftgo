//go:build darwin

package foundation

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// The generated constructors for these seven static routes are deliberately
// checked through Foundation's own equality. Storage bytes are not a semantic
// oracle for resilient Swift values.
const formatStyleOptionProbeSwift = `import Foundation
@_cdecl("swiftgoComponentAlways") public func swiftgoComponentAlways(_ p: UnsafeRawPointer) -> Int32 {
  p.load(as: URL.FormatStyle.ComponentDisplayOption.self) == .always ? 1 : 0
}
@_cdecl("swiftgoComponentNever") public func swiftgoComponentNever(_ p: UnsafeRawPointer) -> Int32 {
  p.load(as: URL.FormatStyle.ComponentDisplayOption.self) == .never ? 1 : 0
}
@_cdecl("swiftgoComponentHTTP") public func swiftgoComponentHTTP(_ p: UnsafeRawPointer) -> Int32 {
  p.load(as: URL.FormatStyle.ComponentDisplayOption.self) == .omitIfHTTPFamily ? 1 : 0
}
@_cdecl("swiftgoHostAlways") public func swiftgoHostAlways(_ p: UnsafeRawPointer) -> Int32 {
  p.load(as: URL.FormatStyle.HostDisplayOption.self) == .always ? 1 : 0
}
@_cdecl("swiftgoHostNever") public func swiftgoHostNever(_ p: UnsafeRawPointer) -> Int32 {
  p.load(as: URL.FormatStyle.HostDisplayOption.self) == .never ? 1 : 0
}
@_cdecl("swiftgoHostHTTP") public func swiftgoHostHTTP(_ p: UnsafeRawPointer) -> Int32 {
  p.load(as: URL.FormatStyle.HostDisplayOption.self) == .omitIfHTTPFamily ? 1 : 0
}
@_cdecl("swiftgoHostSpecificFalse") public func swiftgoHostSpecificFalse(_ p: UnsafeRawPointer) -> Int32 {
  let got = p.load(as: URL.FormatStyle.HostDisplayOption.self)
  let want = URL.FormatStyle.HostDisplayOption.omitSpecificSubdomains(["example.com", "世界"], includeMultiLevelSubdomains: false)
  return got == want ? 1 : 0
}
@_cdecl("swiftgoHostSpecificTrue") public func swiftgoHostSpecificTrue(_ p: UnsafeRawPointer) -> Int32 {
  let got = p.load(as: URL.FormatStyle.HostDisplayOption.self)
  let want = URL.FormatStyle.HostDisplayOption.omitSpecificSubdomains(["example.com", "世界"], includeMultiLevelSubdomains: true)
  return got == want ? 1 : 0
}
`

type formatStyleOptionProbe struct {
	componentAlways, componentNever, componentHTTP                       uintptr
	hostAlways, hostNever, hostHTTP, hostSpecificFalse, hostSpecificTrue uintptr
}

func loadFormatStyleOptionProbe(t *testing.T, lib *Handle) formatStyleOptionProbe {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "formatstyle_option_probe.swift")
	library := filepath.Join(dir, "libformatstyle_option_probe.dylib")
	if err := os.WriteFile(source, []byte(formatStyleOptionProbeSwift), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("swiftc", "-emit-library", "-enable-library-evolution", "-module-name", "formatstyle_option_probe", "-o", library, source).CombinedOutput(); err != nil {
		t.Fatalf("format-style option probe: %v\n%s", err, out)
	}
	if err := lib.runtime.Load(library); err != nil {
		t.Fatal(err)
	}
	symbol := func(name string) uintptr {
		address, err := lib.runtime.Symbol(name)
		if err != nil {
			t.Fatalf("format-style option probe symbol %s: %v", name, err)
		}
		return address
	}
	return formatStyleOptionProbe{
		componentAlways: symbol("swiftgoComponentAlways"), componentNever: symbol("swiftgoComponentNever"), componentHTTP: symbol("swiftgoComponentHTTP"),
		hostAlways: symbol("swiftgoHostAlways"), hostNever: symbol("swiftgoHostNever"), hostHTTP: symbol("swiftgoHostHTTP"),
		hostSpecificFalse: symbol("swiftgoHostSpecificFalse"), hostSpecificTrue: symbol("swiftgoHostSpecificTrue"),
	}
}

func (p formatStyleOptionProbe) equal(t *testing.T, symbol, value uintptr) {
	t.Helper()
	plan := swiftcall.Plan{Symbol: "formatstyle_option_probe", Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}}, Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt}}
	result, err := plan.Execute(symbol, 0, 0, []swiftcall.Arg{swiftcall.Int(value)})
	if err != nil {
		t.Fatal(err)
	}
	if result.R1 != 1 {
		t.Fatalf("Foundation equality probe = %d, want 1", result.R1)
	}
}

func TestFormatStyleOptionNativeGate(t *testing.T) {
	lib, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	probe := loadFormatStyleOptionProbe(t, lib)

	component := []struct {
		name                      string
		make                      func() (*URLFormatStyleComponentDisplayOption, error)
		probe                     uintptr
		target, description, hash *uintptr
	}{
		{"always", lib.URLFormatStyleComponentDisplayOptionAlways, probe.componentAlways, &lib.symURLFormatStyleComponentDisplayOptionAlways, &lib.symURLFormatStyleComponentDisplayOptionDescriptionGetter, &lib.symURLFormatStyleComponentDisplayOptionHashValueGetter},
		{"never", lib.URLFormatStyleComponentDisplayOptionNever, probe.componentNever, &lib.symURLFormatStyleComponentDisplayOptionNever, &lib.symURLFormatStyleComponentDisplayOptionDescriptionGetter, &lib.symURLFormatStyleComponentDisplayOptionHashValueGetter},
		{"omitIfHTTPFamily", lib.URLFormatStyleComponentDisplayOptionOmitIfHTTPFamily, probe.componentHTTP, &lib.symURLFormatStyleComponentDisplayOptionOmitIfHTTPFamily, &lib.symURLFormatStyleComponentDisplayOptionDescriptionGetter, &lib.symURLFormatStyleComponentDisplayOptionHashValueGetter},
	}
	for _, tc := range component {
		t.Run("component/"+tc.name, func(t *testing.T) {
			for i := 0; i < 40; i++ {
				v, err := tc.make()
				if err != nil {
					t.Fatal(err)
				}
				description, err := v.Description()
				if err != nil || description == "" {
					t.Fatalf("description = %q, %v", description, err)
				}
				firstHash, err := v.HashValue()
				if err != nil {
					t.Fatal(err)
				}
				secondHash, err := v.HashValue()
				if err != nil || firstHash != secondHash {
					t.Fatalf("hashValue = (%d, %d), %v", firstHash, secondHash, err)
				}
				probe.equal(t, tc.probe, uintptr(v.value.Pointer()))
				if err := v.Close(); err != nil {
					t.Fatal(err)
				}
				runtime.KeepAlive(v)
			}
		})
	}

	host := []struct {
		name                      string
		make                      func() (*URLFormatStyleHostDisplayOption, error)
		probe                     uintptr
		target, description, hash *uintptr
	}{
		{"always", lib.URLFormatStyleHostDisplayOptionAlways, probe.hostAlways, &lib.symURLFormatStyleHostDisplayOptionAlways, &lib.symURLFormatStyleHostDisplayOptionDescriptionGetter, &lib.symURLFormatStyleHostDisplayOptionHashValueGetter},
		{"never", lib.URLFormatStyleHostDisplayOptionNever, probe.hostNever, &lib.symURLFormatStyleHostDisplayOptionNever, &lib.symURLFormatStyleHostDisplayOptionDescriptionGetter, &lib.symURLFormatStyleHostDisplayOptionHashValueGetter},
		{"omitIfHTTPFamily", lib.URLFormatStyleHostDisplayOptionOmitIfHTTPFamily, probe.hostHTTP, &lib.symURLFormatStyleHostDisplayOptionOmitIfHTTPFamily, &lib.symURLFormatStyleHostDisplayOptionDescriptionGetter, &lib.symURLFormatStyleHostDisplayOptionHashValueGetter},
	}
	for _, tc := range host {
		t.Run("host/"+tc.name, func(t *testing.T) {
			for i := 0; i < 40; i++ {
				v, err := tc.make()
				if err != nil {
					t.Fatal(err)
				}
				description, err := v.Description()
				if err != nil || description == "" {
					t.Fatalf("description = %q, %v", description, err)
				}
				firstHash, err := v.HashValue()
				if err != nil {
					t.Fatal(err)
				}
				secondHash, err := v.HashValue()
				if err != nil || firstHash != secondHash {
					t.Fatalf("hashValue = (%d, %d), %v", firstHash, secondHash, err)
				}
				probe.equal(t, tc.probe, uintptr(v.value.Pointer()))
				if err := v.Close(); err != nil {
					t.Fatal(err)
				}
				runtime.KeepAlive(v)
			}
		})
	}

	for _, includeMultiLevel := range []bool{false, true} {
		t.Run("host/omitSpecificSubdomains/"+map[bool]string{false: "false", true: "true"}[includeMultiLevel], func(t *testing.T) {
			for i := 0; i < 40; i++ {
				v, err := lib.URLFormatStyleHostDisplayOptionOmitSpecificSubdomains([]string{"世界", "example.com", "世界", "example.com"}, includeMultiLevel)
				if err != nil {
					t.Fatal(err)
				}
				if includeMultiLevel {
					probe.equal(t, probe.hostSpecificTrue, uintptr(v.value.Pointer()))
				} else {
					probe.equal(t, probe.hostSpecificFalse, uintptr(v.value.Pointer()))
				}
				if err := v.Close(); err != nil {
					t.Fatal(err)
				}
				runtime.KeepAlive(v)
			}
		})
	}

	// A missing target must fail closed and must not manufacture a value.
	for _, tc := range component {
		t.Run("negative/component/"+tc.name, func(t *testing.T) {
			v, err := tc.make()
			if err != nil {
				t.Fatal(err)
			}
			saved := *tc.target
			*tc.target = 0
			defer func() { *tc.target = saved }()
			if missing, err := tc.make(); err == nil || missing != nil {
				t.Fatalf("missing target result = (%v, %v), want nil and error", missing, err)
			}
			*tc.target = saved
			savedDescription, savedHash := *tc.description, *tc.hash
			*tc.description, *tc.hash = 0, 0
			defer func() { *tc.description, *tc.hash = savedDescription, savedHash }()
			if _, err := v.Description(); err == nil {
				t.Fatal("missing description target was not rejected")
			}
			if _, err := v.HashValue(); err == nil {
				t.Fatal("missing hashValue target was not rejected")
			}
			v.Close()
		})
	}
	for _, tc := range host {
		t.Run("negative/host/"+tc.name, func(t *testing.T) {
			v, err := tc.make()
			if err != nil {
				t.Fatal(err)
			}
			saved := *tc.target
			*tc.target = 0
			defer func() { *tc.target = saved }()
			if missing, err := tc.make(); err == nil || missing != nil {
				t.Fatalf("missing target result = (%v, %v), want nil and error", missing, err)
			}
			*tc.target = saved
			savedDescription, savedHash := *tc.description, *tc.hash
			*tc.description, *tc.hash = 0, 0
			defer func() { *tc.description, *tc.hash = savedDescription, savedHash }()
			if _, err := v.Description(); err == nil {
				t.Fatal("missing description target was not rejected")
			}
			if _, err := v.HashValue(); err == nil {
				t.Fatal("missing hashValue target was not rejected")
			}
			v.Close()
		})
	}
	t.Run("negative/host/omitSpecificSubdomains", func(t *testing.T) {
		saved := lib.symURLFormatStyleHostDisplayOptionOmitSpecificSubdomains
		lib.symURLFormatStyleHostDisplayOptionOmitSpecificSubdomains = 0
		defer func() { lib.symURLFormatStyleHostDisplayOptionOmitSpecificSubdomains = saved }()
		if v, err := lib.URLFormatStyleHostDisplayOptionOmitSpecificSubdomains([]string{"世界"}, true); err == nil || v != nil {
			t.Fatalf("missing target result = (%v, %v), want nil and error", v, err)
		}
	})

	closed, err := lib.URLFormatStyleComponentDisplayOptionAlways()
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := closed.Size(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed option Size error = %v, want %v", err, swiftcall.ErrClosed)
	}
	if _, err := closed.Description(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed option Description error = %v, want %v", err, swiftcall.ErrClosed)
	}
	if _, err := closed.HashValue(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed option HashValue error = %v, want %v", err, swiftcall.ErrClosed)
	}

	foreignLib, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer foreignLib.Close()
	foreign, err := foreignLib.URLFormatStyleHostDisplayOptionAlways()
	if err != nil {
		t.Fatal(err)
	}
	defer foreign.Close()
	if err := foreign.check(lib); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Fatalf("foreign option check = %v, want %v", err, swiftcall.ErrForeignHandle)
	}
}
