//go:build darwin && arm64

package swiftuiprobe

import (
	"bytes"
	"context"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const t36StaticSymbol = "t36StaticImage"

func t36Int32(at uintptr) int32 {
	return *(*int32)(unsafe.Pointer(at))
}

func t36Uintptr(at uintptr) uintptr {
	return *(*uintptr)(unsafe.Pointer(at))
}

func t36Relative(at uintptr) uintptr {
	return uintptr(int64(at) + int64(t36Int32(at)))
}

func t36CString(at uintptr) string {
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
	base := t36StaticRecordAddr()
	if base == 0 {
		t.Fatal("static record address is nil")
	}

	for _, p := range []struct {
		name   string
		field  uintptr
		target uintptr
	}{
		{"record", base + t36RecordOff, base + t36ConfOff},
		{"protocol", base + t36ConfOff + t33OffProtocol, base + t36ProtocolOff},
		{"type", base + t36ConfOff + t33OffTypeRef, base + t36TypeOff},
		{"witness table", base + t36ConfOff + t33OffWitness, base + t36TableOff},
		{"module name", base + t36ModuleOff + t34ModuleName, base + 132},
		{"type parent", base + t36TypeOff + t34CtxParent, base + t36ModuleOff},
		{"type name", base + t36TypeOff + t34TypeName, base + 141},
		{"protocol name", base + t36ProtocolOff + t35ProtoName, base + 153},
	} {
		if got := t36Relative(p.field); got != p.target {
			t.Errorf("%s relative pointer = %#x, want %#x", p.name, got, p.target)
		}
	}
	if raw := t36Int32(base + t36ConfOff + t33OffProtocol); raw&1 != 0 {
		t.Errorf("protocol relative pointer %#x has the indirect bit set", raw)
	}
	if got := t36CString(base + 132); got != "GoStatic" {
		t.Errorf("module name = %q, want GoStatic", got)
	}
	if got := t36CString(base + 141); got != "StaticValue" {
		t.Errorf("type name = %q, want StaticValue", got)
	}
	if got := t36CString(base + 153); got != "StaticProtocol" {
		t.Errorf("protocol name = %q, want StaticProtocol", got)
	}
	if got := *(*uint32)(unsafe.Pointer(base + t36ProtocolOff + t35ProtoNumReqs)); got != 2 {
		t.Errorf("protocol requirement count = %d, want 2", got)
	}

	f, section, slide, blob := t36MachOBlob(t)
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
		{"table descriptor", t36TableOff},
		{"table witness", t36TableOff + 8},
		{"table adjacent witness", t36TableOff + 16},
		{"value witness", t36VWTOff},
		{"metadata value-witness table", t36MetadataOff - 8},
		{"metadata descriptor", t36MetadataOff + 8},
	} {
		fileValue := binary.LittleEndian.Uint64(blob[p.off : p.off+8])
		loadedValue := uint64(t36Uintptr(base + uintptr(p.off)))
		if got := uint64(int64(fileValue) + slide); loadedValue != got {
			t.Errorf("%s loaded as %#x, on-disk %#x + slide %#x = %#x", p.name, loadedValue, fileValue, slide, got)
		}
	}

	for _, off := range []int{t36RecordOff, t36ConfOff, t36ConfOff + 4, t36ConfOff + 8} {
		fileValue := int32(binary.LittleEndian.Uint32(blob[off : off+4]))
		if loadedValue := t36Int32(base + uintptr(off)); loadedValue != fileValue {
			t.Errorf("relative word at +%d changed from on-disk %#x to loaded %#x", off, fileValue, loadedValue)
		}
	}
}

func t36MachOBlob(t *testing.T) (*macho.File, *macho.Section, int64, []byte) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f, err := macho.Open(exe)
	if err != nil {
		t.Fatalf("open test Mach-O: %v", err)
	}
	slide := t36ImageSlide(t)
	fileAddr := uint64(int64(t36StaticRecordAddr()) - slide)
	for _, section := range f.Sections {
		if fileAddr < section.Addr || fileAddr+uint64(t36StaticSize) > section.Addr+section.Size {
			continue
		}
		data, err := section.Data()
		if err != nil {
			f.Close()
			t.Fatalf("read %s,%s: %v", section.Seg, section.Name, err)
		}
		off := fileAddr - section.Addr
		return f, section, slide, data[off : off+uint64(t36StaticSize)]
	}
	f.Close()
	t.Fatalf("static image at loaded %#x, file %#x is not contained in one Mach-O section", t36StaticRecordAddr(), fileAddr)
	return nil, nil, 0, nil
}

func t36ImageSlide(t *testing.T) int64 {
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
	src, err := os.ReadFile("t36_static_darwin_arm64.s")
	if err != nil {
		t.Fatal(err)
	}
	dir := t36PersistentTemp(t, "swiftgo-t36-scope-")
	for _, pkg := range []string{"a", "b"} {
		pkgDir := filepath.Join(dir, pkg)
		if err := os.MkdirAll(pkgDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pkgDir, "static_darwin_arm64.s"), src, 0o644); err != nil {
			t.Fatal(err)
		}
		goSrc := fmt.Sprintf("package %s\n\nfunc t36StaticRecordAddr() uintptr\n\nfunc Record() uintptr { return t36StaticRecordAddr() }\n", pkg)
		if err := os.WriteFile(filepath.Join(pkgDir, "static_darwin_arm64.go"), []byte(goSrc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"go.mod": "module example.com/t36scope\n\ngo 1.25\n",
		"main.go": `package main

import (
	"fmt"
	"example.com/t36scope/a"
	"example.com/t36scope/b"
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
		if !strings.HasSuffix(sym.Name, t36StaticSymbol) {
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

func t36PersistentTemp(t *testing.T, pattern string) string {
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
	t36DispatchChild  = "SWIFTGO_T36_STATIC_DISPATCH"
	t36DispatchMarker = "swiftgo T36 static record dispatched"
)

// TestT36StaticConformanceDispatch registers the four-byte record directly
// out of the executable's read-only section. The runtime returns the emitted
// WitnessTablePattern, and requirement zero computes from the x20 receiver.
func TestT36StaticConformanceDispatch(t *testing.T) {
	if os.Getenv(t36DispatchChild) != "" {
		t36StaticConformanceDispatch(t)
		fmt.Fprintln(os.Stderr, t36DispatchMarker)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT36StaticConformanceDispatch$", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), t36DispatchChild+"=1")
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("static dispatch child timed out: %v\n%s", ctx.Err(), out)
	}
	if err != nil || !bytes.Contains(out, []byte(t36DispatchMarker)) {
		t.Fatalf("static dispatch child: %v\n%s", err, out)
	}
}

func t36StaticConformanceDispatch(t *testing.T) {
	base := t36StaticRecordAddr()
	metadata := base + t36MetadataOff
	protocol := base + t36ProtocolOff
	table := base + t36TableOff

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
	if got := t36Uintptr(table); got != base+t36ConfOff {
		t.Fatalf("witness table descriptor = %#x, want %#x", got, base+t36ConfOff)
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
		if got, want := call(t36Uintptr(table+8), value), value+36; got != want {
			t.Errorf("requirement zero on %d = %d, want %d", value, got, want)
		}
	}
	if got := call(t36Uintptr(table+16), 7); got != 0x36363636 {
		t.Errorf("adjacent requirement = %#x, want 0x36363636", got)
	}
}
