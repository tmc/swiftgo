//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"testing"
	"unsafe"
)

// A T35 scene is a complete set of scratch structures — a type, a protocol, and
// a conformance of the one to the other — laid out in one block and read back
// field by field.
//
// Nothing in this file calls into the Swift runtime. It builds bytes and checks
// them, which is what makes it committable: it registers nothing and mutates no
// process-global state. The probes that hand a scene to libswiftCore live in
// ->.

// protoScratchSize is the block a scene is laid out in: a type in the first page,
// a protocol in the second, a conformance in the third. It is far larger than
// any of them needs, so a layout mistake is a builder error rather than a
// silent overrun.
const protoScratchSize = 0x3000

// scratchScene is one complete set of scratch structures: a type, a protocol, and a
// conformance of the one to the other. Everything in it is written here.
type scratchScene struct {
	mem  uintptr
	ty   metaType
	prot scratchProtocol
	conf scratchConformance
}

// protoName is pid-bearing for the same reason T34's type name was: no image
// on this machine can contain it, so a descriptor answering to it cannot have
// been read out of one.
func protoScratchName() string { return fmt.Sprintf("GoProto%d", os.Getpid()) }

// buildScratchScene lays out a type, a protocol and a conformance in one block and
// reads every field back before returning.
//
// The block is placed near the Go implementations rather than near the Swift
// image, because DefaultImplementation is a relative pointer from a requirement
// row to a function and that is the only edge of this layout that leaves it.
// Nothing here needs to be near libswiftCore: the protocol is not the
// compiler's, so no relative pointer points into any image.
func buildScratchScene(t *testing.T, typeName string, ps protoSpec, mk func(scratchProtocol, metaType) scratchConfSpec) scratchScene {
	t.Helper()
	const page = 0x1000
	mem := confNearAlloc(t, protoDefaultImpl(0), protoScratchSize)

	tspec := metaDefaultSpec(t, typeName, metaSizes[0], metaStridePoison)
	ty, err := metaBuildType(mem, page, tspec)
	if err != nil {
		t.Fatalf("build scratch type: %v", err)
	}
	if got := *(*uintptr)(unsafe.Pointer(ty.metadata + metaDesc)); got != ty.desc {
		t.Fatalf("metadata description = %#x, want the scratch descriptor at %#x", got, ty.desc)
	}
	if got := metaCString(confRel(ty.desc + metaTypeName)); got != tspec.Name {
		t.Fatalf("type name = %q, want %q", got, tspec.Name)
	}

	ps.Parent = ty.module
	p, err := buildScratchProtocol(mem+page, page, ps)
	if err != nil {
		t.Fatalf("build scratch protocol: %v", err)
	}

	// Read the protocol back through the same readers the diagnosis uses. A
	// probe whose answer depends on a field is entitled to fail here rather
	// than in the measurement.
	flags := *(*uint32)(unsafe.Pointer(p.desc + protoFlags))
	if kind := flags & 0x1f; kind != protoKindProtocol {
		t.Fatalf("protocol descriptor kind = %d, want %d (ContextDescriptorKind::Protocol)", kind, protoKindProtocol)
	}
	if flags&0x80 != 0 {
		t.Fatalf("protocol flags %#x claim a generic context that is not laid out", flags)
	}
	if kindSpecific := flags >> 16; kindSpecific != 0 {
		t.Fatalf("protocol kind-specific flags = %#x, want 0 (not class-constrained, not resilient, no special kind)", kindSpecific)
	}
	if got := confRel(p.desc + protoParent); got != ty.module {
		t.Fatalf("protocol parent = %#x, want the scratch module at %#x", got, ty.module)
	}
	if got := metaCString(confRel(p.desc + protoName)); got != ps.Name {
		t.Fatalf("protocol name = %q, want %q", got, ps.Name)
	}
	if got := *(*uint32)(unsafe.Pointer(p.desc + protoNumSigReqs)); got != 0 {
		t.Fatalf("NumRequirementsInSignature = %d, want 0; a non-empty signature moves the requirement array", got)
	}
	if got := *(*uint32)(unsafe.Pointer(p.desc + protoNumReqs)); got != uint32(p.count) {
		t.Fatalf("NumRequirements = %d, want %d", got, p.count)
	}
	for i, want := range ps.Defaults {
		if got := confRel(p.req(i) + protoReqImpl); got != want {
			t.Fatalf("requirement %d DefaultImplementation resolves to %#x, want %#x", i, got, want)
		}
	}

	cs := mk(p, ty)
	conf, err := buildScratchConformance(mem+2*page, page, cs)
	if err != nil {
		t.Fatalf("build scratch conformance: %v", err)
	}
	if got, indirect := confRelIndirectable(conf.desc + confOffProtocol); got != p.desc || indirect {
		t.Fatalf("conformance Protocol resolves to %#x (indirect=%v), want the scratch protocol at %#x direct", got, indirect, p.desc)
	}
	if got := confRel(conf.desc + confOffTypeRef); got != ty.desc {
		t.Fatalf("conformance TypeRef resolves to %#x, want the scratch type descriptor at %#x", got, ty.desc)
	}
	if got := confRel(conf.desc + confOffWitness); got != conf.pattern {
		t.Fatalf("WitnessTablePattern resolves to %#x, want the pattern at %#x", got, conf.pattern)
	}
	cflags := *(*uint32)(unsafe.Pointer(conf.desc + confOffFlags))
	if cflags&protoConfHasGenericWitnessTable == 0 {
		t.Fatalf("conformance flags %#x leave HasGenericWitnessTable clear; getGenericWitnessTable would return null and the pattern would be used verbatim", cflags)
	}
	if k := confTypeKind(cflags); k != 0 {
		t.Fatalf("TypeReferenceKind = %d, want 0 (DirectTypeDescriptor)", k)
	}
	if got := *(*uint16)(unsafe.Pointer(conf.gwt + protoGWTSize)); int(got) != conf.words {
		t.Fatalf("WitnessTableSizeInWords = %d, want %d", got, conf.words)
	}
	if got := confWitnessWord(conf.pattern, 0); got != conf.desc {
		t.Fatalf("pattern word 0 = %#x, want the conformance descriptor at %#x", got, conf.desc)
	}
	return scratchScene{mem: mem, ty: ty, prot: p, conf: conf}
}

// protoBlockHolds reports whether the eight bytes of v appear anywhere in
// [lo, hi). It is how the probe says a witness address is not present in the
// conformance's bytes, so an installed word equal to it came from the protocol.
func protoBlockHolds(lo, hi, v uintptr) bool {
	var want [8]byte
	binary.LittleEndian.PutUint64(want[:], uint64(v))
	return bytes.Contains(unsafe.Slice((*byte)(unsafe.Pointer(lo)), hi-lo), want[:])
}

// protoShape is everything about a scene except NumRequirements, resolved to
// absolute addresses so that two scenes at two addresses can be compared. The
// count measurement claims one field differs; this is how that claim is checked
// rather than asserted.
type protoShape struct {
	ProtoFlags    uint32
	ProtoSigReqs  uint32
	ProtoAssoc    uint32
	ProtoName     string
	ReqFlags      []uint32
	ReqImpls      []uintptr
	ConfFlags     uint32
	PatternWords  []uintptr
	GWTSize       uint16
	GWTPrivate    uint16
	GWTInstantiat uint32
	GWTPrivData   uint32
}

func protoShapeOf(sc scratchScene) protoShape {
	s := protoShape{
		ProtoFlags:    *(*uint32)(unsafe.Pointer(sc.prot.desc + protoFlags)),
		ProtoSigReqs:  *(*uint32)(unsafe.Pointer(sc.prot.desc + protoNumSigReqs)),
		ProtoAssoc:    *(*uint32)(unsafe.Pointer(sc.prot.desc + protoAssocNames)),
		ProtoName:     metaCString(confRel(sc.prot.desc + protoName)),
		ConfFlags:     *(*uint32)(unsafe.Pointer(sc.conf.desc + confOffFlags)),
		GWTSize:       *(*uint16)(unsafe.Pointer(sc.conf.gwt + protoGWTSize)),
		GWTPrivate:    *(*uint16)(unsafe.Pointer(sc.conf.gwt + protoGWTPrivateFlags)),
		GWTInstantiat: *(*uint32)(unsafe.Pointer(sc.conf.gwt + protoGWTInstantiator)),
		GWTPrivData:   *(*uint32)(unsafe.Pointer(sc.conf.gwt + protoGWTPrivateData)),
	}
	for i := 0; i < sc.prot.rows; i++ {
		s.ReqFlags = append(s.ReqFlags, *(*uint32)(unsafe.Pointer(sc.prot.req(i) + protoReqFlags)))
		s.ReqImpls = append(s.ReqImpls, confRel(sc.prot.req(i)+protoReqImpl))
	}
	for i := 1; i < sc.conf.words; i++ {
		s.PatternWords = append(s.PatternWords, confWitnessWord(sc.conf.pattern, i))
	}
	return s
}

// TestT35SceneLayout builds a scene and checks every field, so that a probe
// whose answer depends on one of them fails here rather than in the
// measurement. It is also what keeps the layout machinery from sitting in the
// tree unexercised.
//
// Two rows are declared and four are laid out, because the count and the array
// are different things in the ABI and the probes that vary one without moving
// the other need this builder to keep them separable.
func TestT35SceneLayout(t *testing.T) {
	defaults := []uintptr{protoDefaultImpl(0), protoDefaultImpl(1), protoDefaultImpl(2), protoDefaultImpl(3)}
	pattern := []uintptr{protoDefaultImpl(10), protoDefaultImpl(11)}

	sc := buildScratchScene(t, "GoLayoutConformer",
		protoSpec{Name: protoScratchName(), Defaults: defaults, DeclaredCount: 2},
		func(p scratchProtocol, ty metaType) scratchConfSpec {
			return scratchConfSpec{
				Protocol: p.desc,
				TypeDesc: ty.desc,
				Pattern:  pattern,
				Resilient: []protoResilientWitness{
					{Requirement: 0, Impl: protoPoisonImpl()},
					{Requirement: p.req(1), Impl: protoPoisonImpl()},
				},
				RequiresInstantiation: true,
			}
		})

	if sc.prot.rows != 4 || sc.prot.count != 2 {
		t.Fatalf("laid out %d rows and declared %d, want 4 and 2", sc.prot.rows, sc.prot.count)
	}
	if sc.conf.words != len(pattern)+1 {
		t.Fatalf("pattern is %d words, want %d", sc.conf.words, len(pattern)+1)
	}
	// Every piece has to fit inside the block it was given, or a later write
	// would land in the next structure rather than failing.
	for _, r := range []struct {
		name   string
		lo, hi uintptr
		base   uintptr
	}{
		{"type", sc.mem, sc.ty.end, sc.mem},
		{"protocol", sc.mem + 0x1000, sc.prot.end, sc.mem + 0x1000},
		{"conformance", sc.mem + 0x2000, sc.conf.end, sc.mem + 0x2000},
	} {
		if r.hi > r.base+0x1000 {
			t.Errorf("the %s ends at %#x, past its page at %#x", r.name, r.hi, r.base+0x1000)
		}
	}

	// The two resilient witnesses the probes rely on: one null requirement
	// pointer, one pointing at a real row, both with the indirect bit clear so
	// the runtime reads them as direct references (RelativePointer.h:242-243).
	res := sc.conf.desc + confDescSize + 4
	if got := *(*uint32)(unsafe.Pointer(sc.conf.desc + confDescSize)); got != 2 {
		t.Fatalf("ResilientWitnessesHeader.NumWitnesses = %d, want 2", got)
	}
	if got := *(*int32)(unsafe.Pointer(res + protoResReq)); got != 0 {
		t.Errorf("resilient witness 0 Requirement = %#x, want a null relative pointer", got)
	}
	if got := confRel(res + protoResBytes + protoResReq); got != sc.prot.req(1) {
		t.Errorf("resilient witness 1 Requirement resolves to %#x, want row 1 at %#x", got, sc.prot.req(1))
	}
	if got := confRel(res + protoResBytes + protoResImpl); got != protoPoisonImpl() {
		t.Errorf("resilient witness 1 Impl resolves to %#x, want %#x", got, protoPoisonImpl())
	}

	// The generic witness table, whose four fields decide the instantiation path.
	if got := *(*uint16)(unsafe.Pointer(sc.conf.gwt + protoGWTPrivateFlags)); got != 1 {
		t.Errorf("private-size word = %#x, want 1 (requiresInstantiation set, no private storage)", got)
	}
	if got := *(*uint32)(unsafe.Pointer(sc.conf.gwt + protoGWTInstantiator)); got != 0 {
		t.Errorf("Instantiator = %#x, want null", got)
	}
	if got := *(*uint32)(unsafe.Pointer(sc.conf.gwt + protoGWTPrivateData)); got != 0 {
		t.Errorf("PrivateData = %#x, want null", got)
	}

	// Two scenes differing in nothing but the declared count must have equal
	// shapes. This is what the count measurement's "only one field differs"
	// rests on, so it is checked here rather than asserted there.
	other := buildScratchScene(t, "GoLayoutConformerB",
		protoSpec{Name: protoScratchName(), Defaults: defaults, DeclaredCount: 3},
		func(p scratchProtocol, ty metaType) scratchConfSpec {
			return scratchConfSpec{
				Protocol: p.desc,
				TypeDesc: ty.desc,
				Pattern:  pattern,
				Resilient: []protoResilientWitness{
					{Requirement: 0, Impl: protoPoisonImpl()},
					{Requirement: p.req(1), Impl: protoPoisonImpl()},
				},
				RequiresInstantiation: true,
			}
		})
	if a, b := fmt.Sprint(protoShapeOf(sc)), fmt.Sprint(protoShapeOf(other)); a != b {
		t.Fatalf("scenes differing only in DeclaredCount have different shapes:\n A = %s\n B = %s", a, b)
	}

	// And protoBlockHolds must be able to say both yes and no, or the probe's
	// "this address is not in the conformance" check would be decoration.
	if !protoBlockHolds(sc.conf.record, sc.conf.end, sc.conf.desc) {
		t.Error("protoBlockHolds did not find the conformance descriptor in the pattern's first word")
	}
	if protoBlockHolds(sc.conf.record, sc.conf.end, protoDefaultImpl(0)) {
		t.Error("a default implementation address appears in the conformance's bytes")
	}
	t.Logf("scene at %#x: type %#x, protocol %#x (%d rows, %d declared), conformance %#x, pattern %#x",
		sc.mem, sc.ty.metadata, sc.prot.desc, sc.prot.rows, sc.prot.count, sc.conf.desc, sc.conf.pattern)
}
