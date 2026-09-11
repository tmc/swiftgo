//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// confFixture is the set of addresses every T33 probe needs from a freshly
// built and loaded copy of the Swift fixture. Building the dylib into
// t.TempDir per test keeps each probe's image at a fresh address, which is the
// same condition the registration experiment runs under.
type confFixture struct {
	conformance uintptr // $s12swiftfixture17SwiftwitnessyImplVAA0B6ShapesAAMc
	protocol    uintptr // $s12swiftfixture19SwiftwitnessyShapesMp
	implMeta    uintptr // SwiftwitnessyImpl metadata
	implDesc    uintptr // SwiftwitnessyImpl type context descriptor
	nonconfMeta uintptr // SwiftwitnessyNonConformer metadata
	nonconfDesc uintptr // SwiftwitnessyNonConformer type context descriptor
	conformsFn  uintptr // swift_conformsToProtocol
	registerFn  uintptr // swift_registerProtocolConformances

	// sym resolves a further symbol out of the same loaded copy of the
	// fixture. A probe that needs a protocol requirement descriptor must read
	// it from the image this fixture was loaded from, not from another one.
	sym func(name string) uintptr
}

func confLoad(t *testing.T) confFixture {
	t.Helper()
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
			t.Fatalf("dlsym %s: %v", name, err)
		}
		return p
	}
	meta := func(accessor string) uintptr {
		r, err := swiftcall.Invoke(sym(accessor), 0, 0, nil)
		if err != nil || r.R1 == 0 {
			t.Fatalf("metadata %s: %#x, %v", accessor, r.R1, err)
		}
		return r.R1
	}
	rt := openSwiftUI(t)
	rtSym := func(name string) uintptr {
		p, err := rt.Symbol(name)
		if err != nil {
			t.Fatalf("runtime symbol %s: %v", name, err)
		}
		return p
	}
	f := confFixture{
		conformance: sym("$s12swiftfixture17SwiftwitnessyImplVAA0B6ShapesAAMc"),
		protocol:    sym("$s12swiftfixture19SwiftwitnessyShapesMp"),
		implMeta:    meta("$s12swiftfixture17SwiftwitnessyImplVMa"),
		nonconfMeta: meta("$s12swiftfixture25SwiftwitnessyNonConformerVMa"),
		conformsFn:  rtSym("swift_conformsToProtocol"),
		registerFn:  rtSym("swift_registerProtocolConformances"),
		sym:         sym,
	}
	// A struct metadata's description field is the second word. See
	// swift/include/swift/ABI/Metadata.h TargetValueMetadata::Description.
	f.implDesc = *(*uintptr)(unsafe.Pointer(f.implMeta + 8))
	f.nonconfDesc = *(*uintptr)(unsafe.Pointer(f.nonconfMeta + 8))
	return f
}

// confRel reads the int32 relative offset stored at field and resolves it as a
// RelativeDirectPointer: field + *field, with 0 meaning null.
func confRel(field uintptr) uintptr {
	d := int64(*(*int32)(unsafe.Pointer(field)))
	if d == 0 {
		return 0
	}
	return uintptr(int64(field) + d)
}

// confRelIndirectable resolves a RelativeIndirectablePointer. Per
// swift/include/swift/Basic/RelativePointer.h:242-243, a clear low bit is a
// direct reference and a set low bit means the target is a pointer to load.
func confRelIndirectable(field uintptr) (target uintptr, indirect bool) {
	raw := int64(*(*int32)(unsafe.Pointer(field)))
	if raw == 0 {
		return 0, false
	}
	indirect = raw&1 != 0
	p := uintptr(int64(field) + (raw &^ 1))
	if indirect {
		return *(*uintptr)(unsafe.Pointer(p)), true
	}
	return p, false
}

// confTypeKind extracts TypeReferenceKind from ConformanceFlags. See
// swift/include/swift/ABI/MetadataValues.h:761-762.
func confTypeKind(flags uint32) uint32 { return (flags >> 3) & 0x7 }

func confDumpDescriptor(t *testing.T, label string, desc uintptr) {
	t.Helper()
	words := unsafe.Slice((*uint32)(unsafe.Pointer(desc)), 4)
	proto, indirect := confRelIndirectable(desc + 0)
	flags := words[3]
	t.Logf("%s @ %#x", label, desc)
	t.Logf("  raw            = %08x %08x %08x %08x", words[0], words[1], words[2], words[3])
	t.Logf("  Protocol   +0  = %#x (indirect=%v)", proto, indirect)
	t.Logf("  TypeRef    +4  = %#x", confRel(desc+4))
	t.Logf("  WitnessTbl +8  = %#x", confRel(desc+8))
	t.Logf("  Flags      +12 = %#08x typeRefKind=%d", flags, confTypeKind(flags))
}

// TestT33DiagnoseCompilerRecord reports what the compiler actually emitted for
// SwiftwitnessyImpl: SwiftwitnessyShapes, so the cloned record can be compared
// against a known-good one field by field. This reads a compiler-produced
// descriptor; it is a diagnostic, not a production path.
func TestT33DiagnoseCompilerRecord(t *testing.T) {
	f := confLoad(t)
	t.Logf("protocol descriptor = %#x", f.protocol)
	t.Logf("impl metadata = %#x desc = %#x", f.implMeta, f.implDesc)
	t.Logf("nonconformer metadata = %#x desc = %#x", f.nonconfMeta, f.nonconfDesc)
	confDumpDescriptor(t, "compiler conformance descriptor", f.conformance)

	proto, _ := confRelIndirectable(f.conformance + 0)
	if proto != f.protocol {
		t.Errorf("Protocol field resolves to %#x, want protocol descriptor %#x", proto, f.protocol)
	}
	if got := confRel(f.conformance + 4); got != f.implDesc {
		t.Errorf("TypeRef resolves to %#x, want SwiftwitnessyImpl descriptor %#x", got, f.implDesc)
	}
	flags := *(*uint32)(unsafe.Pointer(f.conformance + 12))
	if k := confTypeKind(flags); k != 0 {
		t.Errorf("TypeReferenceKind = %d, want 0 (DirectTypeDescriptor)", k)
	}
}

// TestT33DiagnoseClonedRecord builds exactly the record the deleted T33
// registration experiment built and reports which of its fields survive the
// clone. It does not register anything.
//
// It is a defect witness: it asserts the damage rather than its absence, so it
// must go RED if anyone ever fixes the fixup sequence it reproduces. A red run
// here is not a regression, it is the news that the sequence changed, and the
// right response is to delete this test rather than to make it green again.
func TestT33DiagnoseClonedRecord(t *testing.T) {
	f := confLoad(t)
	// The block is placed near the image on purpose. Whether a Go-heap
	// allocation happens to land within int32 of the image is a separate
	// question, measured by TestT33GoHeapRelativeRange; letting it decide
	// whether these fixups run at all is what made the original experiment's
	// verdict depend on the day's address-space layout.
	mem := confNearAlloc(t, f.conformance, 0x1000)
	buf := unsafe.Slice((*byte)(unsafe.Pointer(mem)), 32)
	desc := mem + 8
	copy(buf[8:24], unsafe.Slice((*byte)(unsafe.Pointer(f.conformance)), 16))

	t.Logf("record = %#x descriptor = %#x image conformance = %#x", mem, desc, f.conformance)

	set := func(field, target uintptr) {
		d := int64(target) - int64(field)
		if !confFits(d) {
			t.Fatalf("relative pointer %#x -> %#x is outside int32 range", field, target)
		}
		*(*int32)(unsafe.Pointer(field)) = int32(d)
	}
	// This is the existing experiment's fixup sequence, verbatim: TypeRef at
	// +4, then offsets 8 and 12 re-relativized from the original.
	set(desc+4, f.nonconfDesc)
	for _, off := range []uintptr{8, 12} {
		old := int64(int32(*(*uint32)(unsafe.Pointer(f.conformance + off))))
		set(desc+off, uintptr(int64(f.conformance+off)+old))
	}
	set(mem, desc)

	confDumpDescriptor(t, "cloned conformance descriptor", desc)

	// Every field the runtime reads is checked separately, because a single
	// "not discoverable" verdict cannot say which one is wrong. Two of the five
	// are wrong, and this test records which two: it is a witness for the
	// defect, so it asserts the damage rather than its absence.
	proto, indirect := confRelIndirectable(desc + 0)
	if indirect {
		t.Errorf("cloned Protocol has the indirect bit set")
	}
	if proto == f.protocol {
		t.Errorf("cloned Protocol resolves to the protocol descriptor %#x; the fixup sequence never rewrote offset 0, so it should not", proto)
	}

	// The three fields the fixup sequence handles as relative pointers do
	// survive, which is why the defect is not visible from the outcome alone.
	if got := confRel(desc + 4); got != f.nonconfDesc {
		t.Errorf("cloned TypeRef resolves to %#x, want %#x", got, f.nonconfDesc)
	}
	if got, want := confRel(desc+8), confRel(f.conformance+8); got != want {
		t.Errorf("cloned WitnessTablePattern resolves to %#x, want %#x", got, want)
	}
	if got := confRel(mem); got != desc {
		t.Errorf("cloned record entry resolves to %#x, want %#x", got, desc)
	}

	origFlags := *(*uint32)(unsafe.Pointer(f.conformance + 12))
	gotFlags := *(*uint32)(unsafe.Pointer(desc + 12))
	if gotFlags == origFlags {
		t.Errorf("cloned Flags = %#08x, matching the compiler's; the fixup sequence treats offset 12 as a relative pointer, so it should not", gotFlags)
	}
	if k := confTypeKind(gotFlags); k <= 3 {
		t.Logf("note: corrupted Flags happened to land on a valid TypeReferenceKind %d", k)
	}
}

func confFits(d int64) bool { return int64(int32(d)) == d }

var confMmapFn func(addr, length uintptr, prot, flags, fd int32, offset int64) uintptr

// confNearAlloc reserves n zeroed bytes and asks the kernel to place them near
// hint, so that every relative pointer between the block and hint's image fits
// in the int32 a Swift relative pointer stores. Without the hint the Go heap
// lands more than 2GiB from a freshly dlopened image often enough that the
// distance, not the record's contents, decides the experiment.
func confNearAlloc(t *testing.T, hint, n uintptr) uintptr {
	t.Helper()
	if confMmapFn == nil {
		if confLibSystem == 0 {
			confMalloc(1)
		}
		purego.RegisterLibFunc(&confMmapFn, confLibSystem, "mmap")
	}
	const (
		protRead    = 0x1
		protWrite   = 0x2
		mapPrivate  = 0x0002
		mapAnon     = 0x1000
		failedAddr  = ^uintptr(0)
		pageMask    = ^uintptr(0xfff)
		searchLimit = 4096
	)
	// Walk backwards a page at a time from the hint. The kernel treats a
	// non-MAP_FIXED address as advisory, so an occupied page yields some other
	// address rather than an error; the range check below is what decides.
	for i := uintptr(0); i < searchLimit; i++ {
		want := (hint & pageMask) - (i+1)*0x1000
		got := confMmapFn(want, n, protRead|protWrite, mapPrivate|mapAnon, -1, 0)
		if got == failedAddr || got == 0 {
			continue
		}
		if confFits(int64(hint) - int64(got)) {
			return got
		}
	}
	t.Fatalf("no anonymous mapping within int32 range of %#x", hint)
	return 0
}
