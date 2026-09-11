//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// T34 hands Swift type metadata for a struct that no compiler produced, and
// asks Swift for something only that metadata can answer.
//
// metaLayoutSize is swiftfixture.t1cxLayoutSize<T>(_: T.Type) -> Int, an
// unspecialized generic whose whole body is a load of T's value witness table
// and a load of the size out of it. It is compiler-emitted on purpose: the
// reader has to be Swift, or the result is Go reading its own memory.
const metaLayoutSize = "$s12swiftfixture14t1cxLayoutSizeySixmlF"

// metaScratchSize is the block each probe lays its type out in. The layout is a
// value witness table, two context descriptors, two name strings and the
// metadata; the block is far larger, so a mistake in the layout is a
// metaBuildType error rather than a silent overrun.
const metaScratchSize = 0x1000

// metaStridePoison goes in the stride slot whenever the size slot holds the
// value under test, and in the size slot when the control moves the value to
// stride. It is not a plausible size for anything, so an answer carrying it
// names the field it was read from.
const metaStridePoison = 0x5A5A5A5A

// metaSizes are the two sizes the probe writes into the size value witness.
// Neither is the size of any type in the fixture or in the Swift runtime, so
// an answer equal to one of them was read out of the table below and not found
// somewhere in the image.
var metaSizes = []uintptr{0x1D33, 0x2A17}

// metaSpec fills in the parts every probe here wants the same way: a
// non-reflectable, POD, eight-byte-aligned struct whose function value
// witnesses all point at a Go function that records having been called.
func metaDefaultSpec(t *testing.T, name string, size, stride uintptr) metaSpec {
	t.Helper()
	return metaSpec{
		Module:      fmt.Sprintf("GoScratch%d", os.Getpid()),
		Name:        name,
		Size:        size,
		Stride:      stride,
		AlignMask:   7,
		NumFields:   1,
		FuncWitness: metaGoFuncWitness(),
	}
}

// metaBuild lays a type out and reads every field back before returning it. A
// probe whose answer depends on a field is entitled to fail here rather than
// in the measurement, and a field this does not check is a field the probe is
// not allowed to claim it wrote.
func metaBuild(t *testing.T, f confFixture, spec metaSpec) metaType {
	t.Helper()
	mem := confNearAlloc(t, f.protocol, metaScratchSize)
	l, err := metaBuildType(mem, metaScratchSize, spec)
	if err != nil {
		t.Fatalf("build scratch type: %v", err)
	}

	if got := *(*uintptr)(unsafe.Pointer(l.metadata - metaVWTBack)); got != l.vwt {
		t.Fatalf("value witness pointer at metadata-8 = %#x, want %#x", got, l.vwt)
	}
	if got := *(*uintptr)(unsafe.Pointer(l.metadata + metaKind)); got != metaKindStruct {
		t.Fatalf("metadata kind = %#x, want %#x (MetadataKind::Struct)", got, metaKindStruct)
	}
	if got := *(*uintptr)(unsafe.Pointer(l.metadata + metaDesc)); got != l.desc {
		t.Fatalf("metadata description = %#x, want %#x", got, l.desc)
	}
	if got := *(*uintptr)(unsafe.Pointer(l.vwt + metaVWSize)); got != spec.Size {
		t.Fatalf("value witness size = %#x, want %#x", got, spec.Size)
	}
	if got := *(*uintptr)(unsafe.Pointer(l.vwt + metaVWStride)); got != spec.Stride {
		t.Fatalf("value witness stride = %#x, want %#x", got, spec.Stride)
	}

	descFlags := *(*uint32)(unsafe.Pointer(l.desc + metaCtxFlags))
	if kind := descFlags & 0x1f; kind != metaKindStructDesc {
		t.Fatalf("type descriptor kind = %d, want %d (ContextDescriptorKind::Struct)", kind, metaKindStructDesc)
	}
	if descFlags&0x80 != 0 {
		t.Fatalf("type descriptor flags %#x claim a generic context that is not laid out", descFlags)
	}
	if parent := confRel(l.desc + metaCtxParent); parent != l.module {
		t.Fatalf("type descriptor parent = %#x, want the module descriptor at %#x", parent, l.module)
	}
	if kind := *(*uint32)(unsafe.Pointer(l.module + metaCtxFlags)) & 0x1f; kind != metaKindModule {
		t.Fatalf("module descriptor kind = %d, want %d (ContextDescriptorKind::Module)", kind, metaKindModule)
	}
	if got := metaCString(confRel(l.desc + metaTypeName)); got != spec.Name {
		t.Fatalf("type descriptor name = %q, want %q", got, spec.Name)
	}
	if got := metaCString(confRel(l.module + metaModuleName)); got != spec.Module {
		t.Fatalf("module descriptor name = %q, want %q", got, spec.Module)
	}
	return l
}

// metaCString reads a NUL-terminated string out of the layout.
func metaCString(at uintptr) string {
	if at == 0 {
		return ""
	}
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

// metaCallLayoutSize calls t1cxLayoutSize with meta as both the metatype
// argument and the generic argument for T, which is how a caller spells
// t1cxLayoutSize(SomeType.self): a thin metatype value is the metadata
// pointer, and the generic argument follows the formal arguments.
func metaCallLayoutSize(t *testing.T, f confFixture, meta uintptr) uintptr {
	t.Helper()
	res, err := swiftcall.Invoke(f.sym(metaLayoutSize), 0, 0,
		[]swiftcall.Arg{swiftcall.Int(meta), swiftcall.Int(meta)})
	if err != nil {
		t.Fatalf("t1cxLayoutSize: %v", err)
	}
	return res.R1
}

// TestT34LayoutSizeReadsValueWitnessSize gates the reader on its own
// instructions, so that "the answer travelled through the size value witness"
// is a decoded fact about the code that ran rather than a reading of the
// source. It decodes at the address dlsym returned, which is the copy that
// executes.
//
// A compiler that changed how MemoryLayout<T>.size is emitted — or an offset
// wrong in metaVWSize — fails here, where the cause is named, instead of
// turning the probes below into a measurement of some other field.
func TestT34LayoutSizeReadsValueWitnessSize(t *testing.T) {
	f := confLoad(t)
	metaReg, off, _, err := metaDecodeLayoutSizeRead(f.sym(metaLayoutSize))
	if err != nil {
		t.Fatalf("decode t1cxLayoutSize: %v", err)
	}
	if metaReg != 1 {
		t.Fatalf("t1cxLayoutSize loads the value witness table from x%d, "+
			"but this probe passes T's metadata in x1", metaReg)
	}
	if off != metaVWSize {
		t.Fatalf("t1cxLayoutSize returns the word at value witness table +%d, want +%d (size)", off, metaVWSize)
	}
	t.Logf("t1cxLayoutSize returns [[x%d - %d] + %d], which is the size value witness",
		metaReg, metaVWTBack, off)
}

// metaDecodeLayoutSizeRead finds the two loads that make up t1cxLayoutSize's
// answer: an LDUR of the value witness table from one word before the
// metadata, and an LDR of the returned word out of that table. It returns the
// register the metadata arrived in and the offset the answer was read from.
//
// Only those two encodings are decoded; every other instruction is skipped,
// because the body also spills its arguments and this is not trying to be a
// disassembler. What it must not do is find nothing and report success, so
// both loads are required and the second has to read through the first.
func metaDecodeLayoutSizeRead(addr uintptr) (metaReg uint32, off uintptr, at uintptr, err error) {
	const (
		ldurMask = 0xFFE00C00 // LDUR Xt, [Xn, #simm9]
		ldurBits = 0xF8400000
		ldrMask  = 0xFFC00000 // LDR Xt, [Xn, #imm12 * 8]
		ldrBits  = 0xF9400000
		retWord  = 0xD65F03C0 // RET x30
	)
	vwtReg, haveVWT := uint32(0), false
	for i := uintptr(0); i < 32; i++ {
		w := *(*uint32)(unsafe.Pointer(addr + i*4))
		rt, rn := w&0x1f, (w>>5)&0x1f
		switch {
		case w == retWord:
			return 0, 0, 0, fmt.Errorf("returned after %d instructions without both loads", i)
		case w&ldurMask == ldurBits:
			imm := int32(w<<11) >> 23 // sign-extend imm9
			if imm != -metaVWTBack {
				continue
			}
			metaReg, vwtReg, haveVWT = rn, rt, true
		case haveVWT && w&ldrMask == ldrBits && rn == vwtReg:
			if rt != 0 {
				return 0, 0, 0, fmt.Errorf("value witness load at +%d targets x%d, not the result register x0", i*4, rt)
			}
			return metaReg, uintptr((w>>10)&0xfff) * 8, addr + i*4, nil
		}
	}
	return 0, 0, 0, fmt.Errorf("no value witness load within 32 instructions")
}

// TestT34ScratchMetadataSize is the result. Swift is handed metadata built out
// of the ABI definitions and returns the size that metadata declares.
//
// Two sizes are run through the same code so that the answer is shown to track
// the field rather than to be a constant the reader could have produced on its
// own, and the two run in one process against two separate layouts, so neither
// can be the other's cached answer.
func TestT34ScratchMetadataSize(t *testing.T) {
	f := confLoad(t)
	for _, size := range metaSizes {
		t.Run(fmt.Sprintf("size_%#x", size), func(t *testing.T) {
			metaResetFuncWitnessRecord()
			spec := metaDefaultSpec(t, fmt.Sprintf("GoStruct%#x", size), size, metaStridePoison)
			l := metaBuild(t, f, spec)

			got := metaCallLayoutSize(t, f, l.metadata)
			if got != size {
				t.Fatalf("MemoryLayout<T>.size through scratch metadata = %#x, want %#x", got, size)
			}
			if got == metaStridePoison {
				t.Fatalf("answer is the stride poison, so the read was not of the size witness")
			}
			if metaFuncWitnessCalls != 0 {
				t.Fatalf("function value witnesses ran %d times; this probe reads a data witness only", metaFuncWitnessCalls)
			}
			t.Logf("scratch metadata %#x: Swift returned size %#x", l.metadata, got)
		})
	}
}

// TestT34ScratchMetadataName is the second read, and it goes through the other
// half of what was built. swift_getTypeName renders a name from the metadata's
// description — the struct descriptor's Name and its parent module's — so an
// answer here is the runtime having walked context descriptors written out of
// the ABI definitions.
//
// The name carries this process's pid, so the string Swift returns did not
// exist in any image before this process started and cannot have been found in
// one.
func TestT34ScratchMetadataName(t *testing.T) {
	f := confLoad(t)
	rt := openSwiftUI(t)
	getTypeName, err := rt.Symbol("swift_getTypeName")
	if err != nil {
		t.Fatalf("swift_getTypeName: %v", err)
	}

	spec := metaDefaultSpec(t, fmt.Sprintf("GoStruct%d", os.Getpid()), metaSizes[0], metaStridePoison)
	l := metaBuild(t, f, spec)

	// TypeNamePair is a pointer and a length, so the two returns are x0 and x1.
	res, err := swiftcall.Invoke(getTypeName, 0, 0,
		[]swiftcall.Arg{swiftcall.Int(l.metadata), swiftcall.Int(1)})
	if err != nil {
		t.Fatalf("call swift_getTypeName: %v", err)
	}
	if res.R1 == 0 {
		t.Fatal("swift_getTypeName returned a null name for the scratch metadata")
	}
	got := string(unsafe.Slice((*byte)(unsafe.Pointer(res.R1)), res.R2))
	want := spec.Module + "." + spec.Name
	if got != want {
		t.Fatalf("swift_getTypeName = %q, want %q", got, want)
	}
	t.Logf("Swift rendered the scratch type as %q", got)
}

// TestT34ScratchMetadataAdjacentField is the control that distinguishes the
// size witness from its neighbour. The value under test moves to stride, which
// is the next word, and the size slot is left holding the poison. Swift must
// return the poison: an answer of the moved value would mean the read was of
// stride, or of the table generally, rather than of the field this probe
// names.
func TestT34ScratchMetadataAdjacentField(t *testing.T) {
	f := confLoad(t)
	metaResetFuncWitnessRecord()
	size := metaSizes[0]
	spec := metaDefaultSpec(t, "GoStructAdjacent", metaStridePoison, size)
	l := metaBuild(t, f, spec)

	got := metaCallLayoutSize(t, f, l.metadata)
	if got == size {
		t.Fatalf("moving %#x to stride still produced %#x, so the answer does not come from the size witness", size, got)
	}
	if got != metaStridePoison {
		t.Fatalf("size witness holds %#x but Swift returned %#x", uintptr(metaStridePoison), got)
	}
	if metaFuncWitnessCalls != 0 {
		t.Fatalf("function value witnesses ran %d times", metaFuncWitnessCalls)
	}
	t.Logf("with size = %#x and stride = %#x, Swift returned %#x", uintptr(metaStridePoison), size, got)
}

// metaNilVWTReached is printed by the child only once it holds metadata whose
// value witness pointer really is zero, and it carries the address of the
// instruction that is going to read through it. Without the line, a child that
// died for any other reason would be credited as the control.
const metaNilVWTReached = "T34 scratch metadata: value witness pointer is 0x0, size load at "

// TestT34ScratchMetadataNilWitnessTable is the other control, and it has to
// fail differently from the adjacent-field one: that returns a defined wrong
// number, and this cannot return at all. With the value witness pointer zero,
// the reader's second load has nothing to read through.
//
// "It crashed" is not the verdict. The child names the instruction before
// running it, and this requires the crash to be at that instruction and to
// have faulted on the size offset itself — a null value witness table plus
// metaVWSize is exactly the address 0x40. A fatal signal is its own verdict
// here as everywhere in this package, and it is never folded into "Swift did
// not read the metadata".
func TestT34ScratchMetadataNilWitnessTable(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestT34ScratchMetadataNilWitnessTableChild$", "-test.timeout=300s")
	cmd.Env = append(os.Environ(), "SWIFTGO_T34_NIL_VWT=1")
	out, err := cmd.CombinedOutput()

	i := bytes.Index(out, []byte(metaNilVWTReached))
	if i < 0 {
		t.Fatalf("child never held metadata with a null value witness pointer: %v\n%s", err, out)
	}
	line := out[i+len(metaNilVWTReached):]
	loadPC := string(bytes.SplitN(line, []byte("\n"), 2)[0])

	if got := confVerdict(out); got != "trapped" {
		t.Fatalf("null value witness table = %q, want trapped\n%s", got, out)
	}
	if want := []byte("PC=" + loadPC + " "); !bytes.Contains(out, want) {
		t.Fatalf("child trapped somewhere other than the size load at %s\n%s", loadPC, out)
	}
	if want := fmt.Sprintf("addr=%#x", uintptr(metaVWSize)); !bytes.Contains(out, []byte(want)) {
		t.Fatalf("child did not fault on the size offset (%s)\n%s", want, out)
	}
	t.Logf("null value witness table: trapped at the size load %s, faulting on %#x", loadPC, uintptr(metaVWSize))
}

func TestT34ScratchMetadataNilWitnessTableChild(t *testing.T) {
	if os.Getenv("SWIFTGO_T34_NIL_VWT") == "" {
		t.Skip("driven by TestT34ScratchMetadataNilWitnessTable")
	}
	f := confLoad(t)
	spec := metaDefaultSpec(t, "GoStructNilVWT", metaSizes[0], metaStridePoison)
	l := metaBuild(t, f, spec)

	_, _, loadPC, err := metaDecodeLayoutSizeRead(f.sym(metaLayoutSize))
	if err != nil {
		t.Fatalf("decode t1cxLayoutSize: %v", err)
	}

	*(*uintptr)(unsafe.Pointer(l.metadata - metaVWTBack)) = 0
	if got := *(*uintptr)(unsafe.Pointer(l.metadata - metaVWTBack)); got != 0 {
		t.Fatalf("value witness pointer is %#x, want 0", got)
	}
	fmt.Fprintf(os.Stderr, "%s%#x\n", metaNilVWTReached, loadPC)

	got := metaCallLayoutSize(t, f, l.metadata)
	fmt.Fprintf(os.Stderr, "%sreturned %#x\n", confMarkerPrefix, got)
}
