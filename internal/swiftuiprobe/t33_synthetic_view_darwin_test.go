//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"debug/macho"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// TestT33SwiftRegistrationSections establishes the first Route A boundary.
// The bridge is a compiled Swift image, while the Go test executable is the
// candidate image for a synthetic View descriptor and conformance records.
func TestT33SwiftRegistrationSections(t *testing.T) {
	bridge := bridgePath(t)
	if !hasSwiftRegistrationSections(t, bridge) {
		t.Fatalf("compiled Swift bridge %s has no Swift registration sections", bridge)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if hasSwiftRegistrationSections(t, exe) {
		t.Fatalf("Go test executable %s unexpectedly has Swift registration sections", exe)
	}
}

// TestT33DynamicConformanceRegistration tries the exported registration path
// with a heap-resident record. The fixture's existing conformance supplies a
// known-good descriptor shape; the cloned record changes only its type from
// the conforming struct to an otherwise nonconforming struct of the same
// layout.
func TestT33DynamicConformanceRegistration(t *testing.T) {
	if os.Getenv("SWIFTUI_T33_CHILD") != "1" {
		t.Skip("run manually while establishing Route A's registration ABI")
	}
	dir := t.TempDir()
	lib := filepath.Join(dir, "libswiftfixture.dylib")
	src := filepath.Join("..", "fixture", "fixture.swift")
	if out, err := exec.Command("swiftc", "-emit-library", "-enable-library-evolution", "-module-name", "swiftfixture", "-o", lib, src).CombinedOutput(); err != nil {
		t.Fatalf("build T33 fixture: %v: %s", err, out)
	}
	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	sym := func(name string) uintptr {
		p, err := dl.Dlsym(h, name)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	rt := openSwiftUI(t)
	metaAccessor := sym("$s12swiftfixture25SwiftwitnessyNonConformerVMa")
	meta, err := swiftcall.Invoke(metaAccessor, 0, 0, nil)
	if err != nil || meta.R1 == 0 {
		t.Fatalf("T33 nonconformer metadata: %#x, %v", meta.R1, err)
	}
	proto := sym("$s12swiftfixture19SwiftwitnessyShapesMp")
	conforms, err := rt.Symbol("swift_conformsToProtocol")
	if err != nil {
		t.Fatal(err)
	}
	before, err := swiftcall.Invoke(conforms, 0, 0, []swiftcall.Arg{swiftcall.Int(meta.R1), swiftcall.Int(proto)})
	if err != nil || before.R1 != 0 {
		t.Fatalf("T33 pre-registration conformance = %#x, %v; want nil", before.R1, err)
	}

	mem := t33Malloc(32)
	if mem == 0 {
		t.Fatal("T33 malloc")
	}
	// The runtime retains this record range after registration. It deliberately
	// outlives the test's call and is reclaimed when the child exits.
	buf := unsafe.Slice((*byte)(unsafe.Pointer(mem)), 32)
	desc := mem + 8
	original := sym("$s12swiftfixture17SwiftwitnessyImplVAA0B6ShapesAAMc")
	copy(buf[8:24], unsafe.Slice((*byte)(unsafe.Pointer(original)), 16))
	nonconformerDescriptor := *(*uintptr)(unsafe.Pointer(meta.R1 + 8))
	t33Relative(t, desc+4, nonconformerDescriptor)
	for _, off := range []uintptr{8, 12} {
		old := int64(int32(*(*uint32)(unsafe.Pointer(original + off))))
		t33Relative(t, desc+off, uintptr(int64(original+off)+old))
	}
	t33Relative(t, mem, desc)

	register, err := rt.Symbol("swift_registerProtocolConformances")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(register, 0, 0, []swiftcall.Arg{swiftcall.Int(mem), swiftcall.Int(mem + 4)}); err != nil {
		t.Fatalf("swift_registerProtocolConformances: %v", err)
	}
	after, err := swiftcall.Invoke(conforms, 0, 0, []swiftcall.Arg{swiftcall.Int(meta.R1), swiftcall.Int(proto)})
	if err != nil || after.R1 == 0 {
		if os.Getenv("SWIFTUI_T33_CHILD") == "1" {
			fmt.Fprintln(os.Stderr, "swiftgo T33 heap record not discoverable")
			os.Exit(1)
		}
		t.Fatalf("T33 heap record was not discoverable: %#x, %v", after.R1, err)
	}
}

func TestT33DynamicConformanceRegistrationRefusal(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestT33DynamicConformanceRegistration$", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T33_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err == nil || (!bytes.Contains(out, []byte("swiftgo T33 heap-relative range wall")) && !bytes.Contains(out, []byte("swiftgo T33 heap record not discoverable"))) {
		t.Fatalf("T33 registration child: %v: %s", err, out)
	}
}

func t33Relative(t *testing.T, field, target uintptr) {
	t.Helper()
	delta := int64(target) - int64(field)
	if int64(int32(delta)) != delta {
		if os.Getenv("SWIFTUI_T33_CHILD") == "1" {
			fmt.Fprintln(os.Stderr, "swiftgo T33 heap-relative range wall")
			os.Exit(1)
		}
		t.Fatalf("T33 relative pointer %#x -> %#x is outside Int32 range", field, target)
	}
	*(*int32)(unsafe.Pointer(field)) = int32(delta)
}

func hasSwiftRegistrationSections(t *testing.T, path string) bool {
	t.Helper()
	f, err := macho.Open(path)
	if err != nil {
		t.Fatalf("open Mach-O %s: %v", path, err)
	}
	defer f.Close()
	var types, protocols bool
	for _, s := range f.Sections {
		switch s.Name {
		case "__swift5_types":
			types = true
		case "__swift5_proto":
			protocols = true
		}
	}
	return types && protocols
}
