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
// t35_protocol_darwin_test.go.

// t35ScratchSize is the block a scene is laid out in: a type in the first page,
// a protocol in the second, a conformance in the third. It is far larger than
// any of them needs, so a layout mistake is a builder error rather than a
// silent overrun.
const t35ScratchSize = 0x3000

// t35Scene is one complete set of scratch structures: a type, a protocol, and a
// conformance of the one to the other. Everything in it is written here.
type t35Scene struct {
	mem  uintptr
	ty   t34Type
	prot t35Protocol
	conf t35Conformance
}

// t35ProtoName is pid-bearing for the same reason T34's type name was: no image
// on this machine can contain it, so a descriptor answering to it cannot have
// been read out of one.
func t35ScratchProtoName() string { return fmt.Sprintf("GoProto%d", os.Getpid()) }

// t35BuildScene lays out a type, a protocol and a conformance in one block and
// reads every field back before returning.
//
// The block is placed near the Go implementations rather than near the Swift
// image, because DefaultImplementation is a relative pointer from a requirement
// row to a function and that is the only edge of this layout that leaves it.
// Nothing here needs to be near libswiftCore: the protocol is not the
// compiler's, so no relative pointer points into any image.
func t35BuildScene(t *testing.T, typeName string, ps t35ProtoSpec, mk func(t35Protocol, t34Type) t35ConfSpec) t35Scene {
	t.Helper()
	const page = 0x1000
	mem := t33NearAlloc(t, t35DefaultImpl(0), t35ScratchSize)

	tspec := t34DefaultSpec(t, typeName, t34Sizes[0], t34StridePoison)
	ty, err := t34BuildType(mem, page, tspec)
	if err != nil {
		t.Fatalf("build scratch type: %v", err)
	}
	if got := *(*uintptr)(unsafe.Pointer(ty.metadata + t34MetaDesc)); got != ty.desc {
		t.Fatalf("metadata description = %#x, want the scratch descriptor at %#x", got, ty.desc)
	}
	if got := t34CString(t33Rel(ty.desc + t34TypeName)); got != tspec.Name {
		t.Fatalf("type name = %q, want %q", got, tspec.Name)
	}

	ps.Parent = ty.module
	p, err := t35BuildProtocol(mem+page, page, ps)
	if err != nil {
		t.Fatalf("build scratch protocol: %v", err)
	}

	// Read the protocol back through the same readers the diagnosis uses. A
	// probe whose answer depends on a field is entitled to fail here rather
	// than in the measurement.
	flags := *(*uint32)(unsafe.Pointer(p.desc + t35ProtoFlags))
	if kind := flags & 0x1f; kind != t35KindProtocol {
		t.Fatalf("protocol descriptor kind = %d, want %d (ContextDescriptorKind::Protocol)", kind, t35KindProtocol)
	}
	if flags&0x80 != 0 {
		t.Fatalf("protocol flags %#x claim a generic context that is not laid out", flags)
	}
	if kindSpecific := flags >> 16; kindSpecific != 0 {
		t.Fatalf("protocol kind-specific flags = %#x, want 0 (not class-constrained, not resilient, no special kind)", kindSpecific)
	}
	if got := t33Rel(p.desc + t35ProtoParent); got != ty.module {
		t.Fatalf("protocol parent = %#x, want the scratch module at %#x", got, ty.module)
	}
	if got := t34CString(t33Rel(p.desc + t35ProtoName)); got != ps.Name {
		t.Fatalf("protocol name = %q, want %q", got, ps.Name)
	}
	if got := *(*uint32)(unsafe.Pointer(p.desc + t35ProtoNumSigReqs)); got != 0 {
		t.Fatalf("NumRequirementsInSignature = %d, want 0; a non-empty signature moves the requirement array", got)
	}
	if got := *(*uint32)(unsafe.Pointer(p.desc + t35ProtoNumReqs)); got != uint32(p.count) {
		t.Fatalf("NumRequirements = %d, want %d", got, p.count)
	}
	for i, want := range ps.Defaults {
		if got := t33Rel(p.req(i) + t35ReqImpl); got != want {
			t.Fatalf("requirement %d DefaultImplementation resolves to %#x, want %#x", i, got, want)
		}
	}

	cs := mk(p, ty)
	conf, err := t35BuildConformance(mem+2*page, page, cs)
	if err != nil {
		t.Fatalf("build scratch conformance: %v", err)
	}
	if got, indirect := t33RelIndirectable(conf.desc + t33OffProtocol); got != p.desc || indirect {
		t.Fatalf("conformance Protocol resolves to %#x (indirect=%v), want the scratch protocol at %#x direct", got, indirect, p.desc)
	}
	if got := t33Rel(conf.desc + t33OffTypeRef); got != ty.desc {
		t.Fatalf("conformance TypeRef resolves to %#x, want the scratch type descriptor at %#x", got, ty.desc)
	}
	if got := t33Rel(conf.desc + t33OffWitness); got != conf.pattern {
		t.Fatalf("WitnessTablePattern resolves to %#x, want the pattern at %#x", got, conf.pattern)
	}
	cflags := *(*uint32)(unsafe.Pointer(conf.desc + t33OffFlags))
	if cflags&t35ConfHasGenericWitnessTable == 0 {
		t.Fatalf("conformance flags %#x leave HasGenericWitnessTable clear; getGenericWitnessTable would return null and the pattern would be used verbatim", cflags)
	}
	if k := t33TypeKind(cflags); k != 0 {
		t.Fatalf("TypeReferenceKind = %d, want 0 (DirectTypeDescriptor)", k)
	}
	if got := *(*uint16)(unsafe.Pointer(conf.gwt + t35GWTSize)); int(got) != conf.words {
		t.Fatalf("WitnessTableSizeInWords = %d, want %d", got, conf.words)
	}
	if got := t33WitnessWord(conf.pattern, 0); got != conf.desc {
		t.Fatalf("pattern word 0 = %#x, want the conformance descriptor at %#x", got, conf.desc)
	}
	return t35Scene{mem: mem, ty: ty, prot: p, conf: conf}
}

// t35BlockHolds reports whether the eight bytes of v appear anywhere in
// [lo, hi). It is how the probe says a witness address is not present in the
// conformance's bytes, so an installed word equal to it came from the protocol.
func t35BlockHolds(lo, hi, v uintptr) bool {
	var want [8]byte
	binary.LittleEndian.PutUint64(want[:], uint64(v))
	return bytes.Contains(unsafe.Slice((*byte)(unsafe.Pointer(lo)), hi-lo), want[:])
}

// t35Shape is everything about a scene except NumRequirements, resolved to
// absolute addresses so that two scenes at two addresses can be compared. The
// count measurement claims one field differs; this is how that claim is checked
// rather than asserted.
type t35Shape struct {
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

func t35ShapeOf(sc t35Scene) t35Shape {
	s := t35Shape{
		ProtoFlags:    *(*uint32)(unsafe.Pointer(sc.prot.desc + t35ProtoFlags)),
		ProtoSigReqs:  *(*uint32)(unsafe.Pointer(sc.prot.desc + t35ProtoNumSigReqs)),
		ProtoAssoc:    *(*uint32)(unsafe.Pointer(sc.prot.desc + t35ProtoAssocNames)),
		ProtoName:     t34CString(t33Rel(sc.prot.desc + t35ProtoName)),
		ConfFlags:     *(*uint32)(unsafe.Pointer(sc.conf.desc + t33OffFlags)),
		GWTSize:       *(*uint16)(unsafe.Pointer(sc.conf.gwt + t35GWTSize)),
		GWTPrivate:    *(*uint16)(unsafe.Pointer(sc.conf.gwt + t35GWTPrivateFlags)),
		GWTInstantiat: *(*uint32)(unsafe.Pointer(sc.conf.gwt + t35GWTInstantiator)),
		GWTPrivData:   *(*uint32)(unsafe.Pointer(sc.conf.gwt + t35GWTPrivateData)),
	}
	for i := 0; i < sc.prot.rows; i++ {
		s.ReqFlags = append(s.ReqFlags, *(*uint32)(unsafe.Pointer(sc.prot.req(i) + t35ReqFlags)))
		s.ReqImpls = append(s.ReqImpls, t33Rel(sc.prot.req(i)+t35ReqImpl))
	}
	for i := 1; i < sc.conf.words; i++ {
		s.PatternWords = append(s.PatternWords, t33WitnessWord(sc.conf.pattern, i))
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
	defaults := []uintptr{t35DefaultImpl(0), t35DefaultImpl(1), t35DefaultImpl(2), t35DefaultImpl(3)}
	pattern := []uintptr{t35DefaultImpl(10), t35DefaultImpl(11)}

	sc := t35BuildScene(t, "GoLayoutConformer",
		t35ProtoSpec{Name: t35ScratchProtoName(), Defaults: defaults, DeclaredCount: 2},
		func(p t35Protocol, ty t34Type) t35ConfSpec {
			return t35ConfSpec{
				Protocol: p.desc,
				TypeDesc: ty.desc,
				Pattern:  pattern,
				Resilient: []t35ResilientWitness{
					{Requirement: 0, Impl: t35PoisonImpl()},
					{Requirement: p.req(1), Impl: t35PoisonImpl()},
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
	res := sc.conf.desc + t33DescSize + 4
	if got := *(*uint32)(unsafe.Pointer(sc.conf.desc + t33DescSize)); got != 2 {
		t.Fatalf("ResilientWitnessesHeader.NumWitnesses = %d, want 2", got)
	}
	if got := *(*int32)(unsafe.Pointer(res + t35ResReq)); got != 0 {
		t.Errorf("resilient witness 0 Requirement = %#x, want a null relative pointer", got)
	}
	if got := t33Rel(res + t35ResBytes + t35ResReq); got != sc.prot.req(1) {
		t.Errorf("resilient witness 1 Requirement resolves to %#x, want row 1 at %#x", got, sc.prot.req(1))
	}
	if got := t33Rel(res + t35ResBytes + t35ResImpl); got != t35PoisonImpl() {
		t.Errorf("resilient witness 1 Impl resolves to %#x, want %#x", got, t35PoisonImpl())
	}

	// The generic witness table, whose four fields decide the instantiation path.
	if got := *(*uint16)(unsafe.Pointer(sc.conf.gwt + t35GWTPrivateFlags)); got != 1 {
		t.Errorf("private-size word = %#x, want 1 (requiresInstantiation set, no private storage)", got)
	}
	if got := *(*uint32)(unsafe.Pointer(sc.conf.gwt + t35GWTInstantiator)); got != 0 {
		t.Errorf("Instantiator = %#x, want null", got)
	}
	if got := *(*uint32)(unsafe.Pointer(sc.conf.gwt + t35GWTPrivateData)); got != 0 {
		t.Errorf("PrivateData = %#x, want null", got)
	}

	// Two scenes differing in nothing but the declared count must have equal
	// shapes. This is what the count measurement's "only one field differs"
	// rests on, so it is checked here rather than asserted there.
	other := t35BuildScene(t, "GoLayoutConformerB",
		t35ProtoSpec{Name: t35ScratchProtoName(), Defaults: defaults, DeclaredCount: 3},
		func(p t35Protocol, ty t34Type) t35ConfSpec {
			return t35ConfSpec{
				Protocol: p.desc,
				TypeDesc: ty.desc,
				Pattern:  pattern,
				Resilient: []t35ResilientWitness{
					{Requirement: 0, Impl: t35PoisonImpl()},
					{Requirement: p.req(1), Impl: t35PoisonImpl()},
				},
				RequiresInstantiation: true,
			}
		})
	if a, b := fmt.Sprint(t35ShapeOf(sc)), fmt.Sprint(t35ShapeOf(other)); a != b {
		t.Fatalf("scenes differing only in DeclaredCount have different shapes:\n A = %s\n B = %s", a, b)
	}

	// And t35BlockHolds must be able to say both yes and no, or the probe's
	// "this address is not in the conformance" check would be decoration.
	if !t35BlockHolds(sc.conf.record, sc.conf.end, sc.conf.desc) {
		t.Error("t35BlockHolds did not find the conformance descriptor in the pattern's first word")
	}
	if t35BlockHolds(sc.conf.record, sc.conf.end, t35DefaultImpl(0)) {
		t.Error("a default implementation address appears in the conformance's bytes")
	}
	t.Logf("scene at %#x: type %#x, protocol %#x (%d rows, %d declared), conformance %#x, pattern %#x",
		sc.mem, sc.ty.metadata, sc.prot.desc, sc.prot.rows, sc.prot.count, sc.conf.desc, sc.conf.pattern)
}
