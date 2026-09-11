//go:build darwin && arm64

package swiftuiprobe

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const staticSymbol = "staticImage"

func staticInt32(at uintptr) int32 {
	return *(*int32)(unsafe.Pointer(at))
}

func staticUintptr(at uintptr) uintptr {
	return *(*uintptr)(unsafe.Pointer(at))
}

func staticRelative(at uintptr) uintptr {
	return uintptr(int64(at) + int64(staticInt32(at)))
}

func staticCString(at uintptr) string {
	var b []byte
	for i := uintptr(0); i < 256; i++ {
		c := *(*byte)(unsafe.Pointer(at + i))
		if c == 0 {
			return string(b)
		}
		b = append(b, c)
	}
	return string(b)
}

// TestT36StaticRelocations reads every pointer class from the loaded image.
// The relative fields must resolve within the blob, while the absolute words
// must equal their on-disk virtual addresses plus the executable's ASLR slide.
func TestT36StaticRelocations(t *testing.T) {
	base := staticRecordAddr()
	if base == 0 {
		t.Fatal("static record address is nil")
	}

	for _, p := range []struct {
		name   string
		field  uintptr
		target uintptr
	}{
		{"record", base + staticRecordOff, base + staticConfOff},
		{"protocol", base + staticConfOff + confOffProtocol, base + staticProtocolOff},
		{"type", base + staticConfOff + confOffTypeRef, base + staticTypeOff},
		{"witness table", base + staticConfOff + confOffWitness, base + staticTableOff},
		{"module name", base + staticModuleOff + metaModuleName, base + 132},
		{"type parent", base + staticTypeOff + metaCtxParent, base + staticModuleOff},
		{"type name", base + staticTypeOff + metaTypeName, base + 141},
		{"protocol name", base + staticProtocolOff + protoName, base + 153},
	} {
		if got := staticRelative(p.field); got != p.target {
			t.Errorf("%s relative pointer = %#x, want %#x", p.name, got, p.target)
		}
	}
	if raw := staticInt32(base + staticConfOff + confOffProtocol); raw&1 != 0 {
		t.Errorf("protocol relative pointer %#x has the indirect bit set", raw)
	}
	if got := staticCString(base + 132); got != "GoStatic" {
		t.Errorf("module name = %q, want GoStatic", got)
	}
	if got := staticCString(base + 141); got != "StaticValue" {
		t.Errorf("type name = %q, want StaticValue", got)
	}
	if got := staticCString(base + 153); got != "StaticProtocol" {
		t.Errorf("protocol name = %q, want StaticProtocol", got)
	}
	if got := *(*uint32)(unsafe.Pointer(base + staticProtocolOff + protoNumReqs)); got != 2 {
		t.Errorf("protocol requirement count = %d, want 2", got)
	}

	f, section, slide, blob := staticMachOBlob(t)
	defer f.Close()
	if section.Seg != "__DATA_CONST" || section.Name != "__rodata" {
		t.Fatalf("static image is in %s,%s, want __DATA_CONST,__rodata", section.Seg, section.Name)
	}

	if slide == 0 {
		t.Fatal("executable has zero ASLR slide, so this run cannot prove relocation")
	}
	for _, p := range []struct {
		name string
		off  int
	}{
		{"table descriptor", staticTableOff},
		{"table witness", staticTableOff + 8},
		{"table adjacent witness", staticTableOff + 16},
		{"value witness", staticVWTOff},
		{"metadata value-witness table", staticMetadataOff - 8},
		{"metadata descriptor", staticMetadataOff + 8},
	} {
		fileValue := binary.LittleEndian.Uint64(blob[p.off : p.off+8])
		loadedValue := uint64(staticUintptr(base + uintptr(p.off)))
		if got := uint64(int64(fileValue) + slide); loadedValue != got {
			t.Errorf("%s loaded as %#x, on-disk %#x + slide %#x = %#x", p.name, loadedValue, fileValue, slide, got)
		}
	}

	for _, off := range []int{staticRecordOff, staticConfOff, staticConfOff + 4, staticConfOff + 8} {
		fileValue := int32(binary.LittleEndian.Uint32(blob[off : off+4]))
		if loadedValue := staticInt32(base + uintptr(off)); loadedValue != fileValue {
			t.Errorf("relative word at +%d changed from on-disk %#x to loaded %#x", off, fileValue, loadedValue)
		}
	}
}

func staticMachOBlob(t *testing.T) (*macho.File, *macho.Section, int64, []byte) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f, err := macho.Open(exe)
	if err != nil {
		t.Fatalf("open test Mach-O: %v", err)
	}
	slide := staticImageSlide(t)
	fileAddr := uint64(int64(staticRecordAddr()) - slide)
	for _, section := range f.Sections {
		if fileAddr < section.Addr || fileAddr+uint64(staticSize) > section.Addr+section.Size {
			continue
		}
		data, err := section.Data()
		if err != nil {
			f.Close()
			t.Fatalf("read %s,%s: %v", section.Seg, section.Name, err)
		}
		off := fileAddr - section.Addr
		return f, section, slide, data[off : off+uint64(staticSize)]
	}
	f.Close()
	t.Fatalf("static image at loaded %#x, file %#x is not contained in one Mach-O section", staticRecordAddr(), fileAddr)
	return nil, nil, 0, nil
}

func staticImageSlide(t *testing.T) int64 {
	t.Helper()
	addr, err := dl.Dlsym(dl.RTLD_DEFAULT, "_dyld_get_image_vmaddr_slide")
	if err != nil {
		t.Fatalf("resolve _dyld_get_image_vmaddr_slide: %v", err)
	}
	var imageSlide func(uint32) int64
	purego.RegisterFunc(&imageSlide, addr)
	return imageSlide(0)
}

// TestT36StaticSymbolsAreObjectLocal links two copies of the actual assembly.
// The local static-image symbols must coexist and have distinct addresses.
func TestT36StaticSymbolsAreObjectLocal(t *testing.T) {
	src, err := os.ReadFile("static_image_darwin_arm64.s")
	if err != nil {
		t.Fatal(err)
	}
	dir := staticPersistentTemp(t, "swiftgo-t36-scope-")
	for _, pkg := range []string{"a", "b"} {
		pkgDir := filepath.Join(dir, pkg)
		if err := os.MkdirAll(pkgDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pkgDir, "static_darwin_arm64.s"), src, 0o644); err != nil {
			t.Fatal(err)
		}
		goSrc := fmt.Sprintf("package %s\n\nfunc staticRecordAddr() uintptr\n\nfunc Record() uintptr { return staticRecordAddr() }\n", pkg)
		if err := os.WriteFile(filepath.Join(pkgDir, "static_darwin_arm64.go"), []byte(goSrc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"go.mod": "module example.com/staticscope\n\ngo 1.25\n",
		"main.go": `package main

import (
	"fmt"
	"example.com/staticscope/a"
	"example.com/staticscope/b"
)

func main() {
	x, y := a.Record(), b.Record()
	if x == 0 || y == 0 || x == y {
		panic(fmt.Sprintf("static image addresses = %#x, %#x", x, y))
	}
	fmt.Printf("distinct static images: %#x %#x\n", x, y)
}
`,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(dir, "scope")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("link two object-local static images: %v\n%s", err, out)
	}
	out, err = exec.Command(bin).CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("distinct static images:")) {
		t.Fatalf("run two object-local static images: %v\n%s", err, out)
	}
	f, err := macho.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if f.Symtab == nil {
		t.Fatal("two-image scope binary has no symbol table")
	}
	var found int
	for _, sym := range f.Symtab.Syms {
		if !strings.HasSuffix(sym.Name, staticSymbol) {
			continue
		}
		found++
		if sym.Type&1 != 0 {
			t.Errorf("static image symbol %q is external; another image can collide with it", sym.Name)
		}
	}
	if found != 2 {
		t.Fatalf("linked %d static image symbols, want 2 object-local copies", found)
	}
}

func staticPersistentTemp(t *testing.T, pattern string) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, "tmp")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, pattern)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

const (
	staticDispatchChild  = "SWIFTGO_T36_STATIC_DISPATCH"
	staticDispatchMarker = "swiftgo T36 static record dispatched"
)

// TestT36StaticConformanceDispatch registers the four-byte record directly
// out of the executable's read-only section. The runtime returns the emitted
// WitnessTablePattern, and requirement zero computes from the x20 receiver.
func TestT36StaticConformanceDispatch(t *testing.T) {
	if os.Getenv(staticDispatchChild) != "" {
		staticConformanceDispatch(t)
		fmt.Fprintln(os.Stderr, staticDispatchMarker)
		return
	}
	out, err := runChild(t, "TestT36StaticConformanceDispatch", []string{staticDispatchChild + "=1"},
		"-test.run=^TestT36StaticConformanceDispatch$")
	if err != nil || !bytes.Contains(out, []byte(staticDispatchMarker)) {
		t.Fatalf("static dispatch child: %v\n%s", err, out)
	}
}

func staticConformanceDispatch(t *testing.T) {
	base := staticRecordAddr()
	metadata := base + staticMetadataOff
	protocol := base + staticProtocolOff
	table := base + staticTableOff

	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	register, err := rt.Symbol("swift_registerProtocolConformances")
	if err != nil {
		t.Fatal(err)
	}
	conforms, err := rt.Symbol("swift_conformsToProtocol")
	if err != nil {
		t.Fatal(err)
	}
	lookup := func() uintptr {
		res, err := swiftcall.Invoke(conforms, 0, 0, []swiftcall.Arg{swiftcall.Int(metadata), swiftcall.Int(protocol)})
		if err != nil {
			t.Fatalf("swift_conformsToProtocol: %v", err)
		}
		return res.R1
	}
	if before := lookup(); before != 0 {
		t.Fatalf("pre-registration conformance = %#x, want nil", before)
	}
	if _, err := swiftcall.Invoke(register, 0, 0, []swiftcall.Arg{swiftcall.Int(base), swiftcall.Int(base + 4)}); err != nil {
		t.Fatalf("swift_registerProtocolConformances: %v", err)
	}
	if after := lookup(); after != table {
		t.Fatalf("post-registration witness table = %#x, want emitted table %#x", after, table)
	}
	if got := staticUintptr(table); got != base+staticConfOff {
		t.Fatalf("witness table descriptor = %#x, want %#x", got, base+staticConfOff)
	}

	call := func(fn uintptr, value int64) int64 {
		var pin runtime.Pinner
		pin.Pin(&value)
		defer pin.Unpin()
		res, err := swiftcall.Invoke(fn, uintptr(unsafe.Pointer(&value)), 0,
			[]swiftcall.Arg{swiftcall.Int(metadata), swiftcall.Int(table)})
		runtime.KeepAlive(value)
		if err != nil {
			t.Fatalf("invoke static witness %#x: %v", fn, err)
		}
		return int64(res.R1)
	}
	for _, value := range []int64{7, 41} {
		if got, want := call(staticUintptr(table+8), value), value+36; got != want {
			t.Errorf("requirement zero on %d = %d, want %d", value, got, want)
		}
	}
	if got := call(staticUintptr(table+16), 7); got != 0x36363636 {
		t.Errorf("adjacent requirement = %#x, want 0x36363636", got)
	}
}
