//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// confExtChained is SwiftwitnessyShapes.chained(_:), the protocol extension's
// default implementation. It is generic over Self, so its body loads
// nullary() out of whatever Self witness table it is handed and calls it.
// This probe calls it directly rather than through a witness slot, which is
// how the dispatch is left to Swift: nothing in the table below is a
// compiler-produced witness, and the caller that reads the table is not Go.
const confExtChained = "$s12swiftfixture19SwiftwitnessyShapesPAAE7chainedyS2iF"

// confScratchSize is the block each probe lays its record, descriptor and
// table out in. SwiftwitnessyShapes has twelve requirements, so the table is
// thirteen words; the block is far larger so that a protocol gaining a
// requirement is a confBuildScratch error rather than a silent overrun.
const confScratchSize = 0x1000

// confSwiftChainedDelta measures what Swift's chained(_:) adds to whatever
// nullary() returned, using the compiler's own conformance for
// SwiftwitnessyImpl. The Go side never writes chained's formula down: it
// subtracts Swift's own nullary() from Swift's own chained(), and the
// difference is the part of the answer Swift contributes.
//
// It doubles as the control for the calling convention. chainedOnImpl is
// Swift reaching the same extension body through its own dispatch, so if the
// direct call below were passing Self metadata or the Self witness table in
// the wrong register, the two would disagree here rather than in the probe.
func confSwiftChainedDelta(t *testing.T, f confFixture, base, a int64) int64 {
	t.Helper()
	var pin runtime.Pinner
	defer pin.Unpin()
	self := new(int64)
	pin.Pin(self)

	implTable := confRel(f.conformance + 8)
	*self = base
	chained := confCallWitness(t, f.sym(confExtChained), self, f.implMeta, implTable, a)

	res, err := swiftcall.Invoke(f.sym(confDirChained), f.implMeta, 0,
		[]swiftcall.Arg{swiftcall.Int(uintptr(base)), swiftcall.Int(uintptr(a))})
	if err != nil {
		t.Fatalf("chainedOnImpl: %v", err)
	}
	if want := int64(res.R1); chained != want {
		t.Fatalf("extension chained(%d) on base %d = %d, Swift's own dispatch produced %d; "+
			"the direct call's convention is wrong and nothing measured through it can be trusted", a, base, chained, want)
	}

	*self = base
	res, err = swiftcall.Invoke(f.sym(confDirNullary), uintptr(unsafe.Pointer(self)), 0, nil)
	if err != nil {
		t.Fatalf("direct nullary: %v", err)
	}
	runtime.KeepAlive(self)
	return chained - int64(res.R1)
}

// confScratchWitnesses returns one witness per requirement of the protocol,
// every slot poisoned, so that a caller only has to name the one slot it
// means to be reached.
func confScratchWitnesses(t *testing.T, f confFixture) []uintptr {
	t.Helper()
	n := confNumRequirements(f.protocol)
	if n <= 0 || n > 64 {
		t.Fatalf("protocol descriptor reports %d requirements", n)
	}
	w := make([]uintptr, n)
	for i := range w {
		w[i] = confGoPoisonWitness()
	}
	return w
}

// confRegisterScratch builds a conformance record, descriptor and witness
// table out of the ABI definitions, registers the record, and returns the
// witness table the runtime hands back for it.
//
// Nothing here is copied from a compiler-produced conformance. What is
// borrowed, and is named in the report rather than only here: the protocol
// descriptor and the conforming type's metadata and context descriptor, all
// three read out of the loaded image; the requirement count, read out of that
// protocol descriptor; and the requirement's index, computed from the
// image's TL and Tq symbols.
func confRegisterScratch(t *testing.T, f confFixture, witnesses []uintptr) confScratchLayout {
	t.Helper()
	before, err := swiftcall.Invoke(f.conformsFn, 0, 0, []swiftcall.Arg{swiftcall.Int(f.nonconfMeta), swiftcall.Int(f.protocol)})
	if err != nil || before.R1 != 0 {
		t.Fatalf("pre-registration conformance = %#x, %v; want nil", before.R1, err)
	}

	mem := confNearAlloc(t, f.conformance, confScratchSize)
	l, err := confBuildScratch(mem, confScratchSize, f.protocol, f.nonconfDesc, witnesses)
	if err != nil {
		t.Fatalf("build scratch conformance: %v", err)
	}
	t.Logf("scratch record = %#x descriptor = %#x table = %#x (%d words)", l.record, l.desc, l.table, l.entries)
	confDumpDescriptor(t, "scratch conformance descriptor", l.desc)

	// Read every field back through the readers the diagnosis uses, rather
	// than trusting the writes. Protocol is a relative INDIRECTABLE pointer,
	// so a delta that happened to be odd would be read as a pointer to load.
	if raw := *(*int32)(unsafe.Pointer(l.desc + confOffProtocol)); raw&1 != 0 {
		t.Fatalf("Protocol relative offset %#x has the indirect bit set", raw)
	}
	if got, indirect := confRelIndirectable(l.desc + confOffProtocol); got != f.protocol || indirect {
		t.Fatalf("Protocol resolves to %#x (indirect=%v), want %#x direct", got, indirect, f.protocol)
	}
	if got := confRel(l.desc + confOffTypeRef); got != f.nonconfDesc {
		t.Fatalf("TypeRef resolves to %#x, want %#x", got, f.nonconfDesc)
	}
	if got := confRel(l.desc + confOffWitness); got != l.table {
		t.Fatalf("WitnessTablePattern resolves to %#x, want the table at %#x", got, l.table)
	}
	if got := confRel(l.record); got != l.desc {
		t.Fatalf("record resolves to %#x, want the descriptor at %#x", got, l.desc)
	}
	flags := *(*uint32)(unsafe.Pointer(l.desc + confOffFlags))
	if k := confTypeKind(flags); k != 0 {
		t.Fatalf("TypeReferenceKind = %d, want 0 (DirectTypeDescriptor)", k)
	}
	if got := confWitnessWord(l.table, 0); got != l.desc {
		t.Fatalf("witness table word 0 = %#x, want the descriptor at %#x", got, l.desc)
	}

	if _, err := swiftcall.Invoke(f.registerFn, 0, 0, []swiftcall.Arg{swiftcall.Int(l.record), swiftcall.Int(l.record + 4)}); err != nil {
		t.Fatalf("swift_registerProtocolConformances: %v", err)
	}
	after, err := swiftcall.Invoke(f.conformsFn, 0, 0, []swiftcall.Arg{swiftcall.Int(f.nonconfMeta), swiftcall.Int(f.protocol)})
	if err != nil {
		t.Fatalf("post-registration conformance: %v", err)
	}
	if after.R1 != l.table {
		t.Fatalf("runtime returned witness table %#x, want the one built here at %#x", after.R1, l.table)
	}
	return l
}

// confNullarySlot returns the index of nullary() in a witness table for
// SwiftwitnessyShapes, checked against the requirement count the protocol
// descriptor reports so that an index past the end of the table is a failure
// here rather than an overrun later.
func confNullarySlot(t *testing.T, f confFixture) int {
	t.Helper()
	idx := confWitnessIndex(t, f, confReqNullary)
	n := confNumRequirements(f.protocol)
	if idx < 1 || idx > n {
		t.Fatalf("nullary resolved to witness index %d, outside 1..%d", idx, n)
	}
	return idx
}

// TestT33ScratchWitnessTable is the result the cloned-table probes could not
// reach. Every byte of the conformance record, its descriptor and the witness
// table is written here from the ABI definitions, and every entry in the
// table is Go code. Swift performs the dispatch: the caller is the protocol
// extension's generic body, which loads nullary() out of the Self witness
// table it is handed.
//
// What is still borrowed is named in confRegisterScratch. In particular the
// conforming type is a compiler-produced SwiftwitnessyNonConformer: its
// metadata and context descriptor come from the image, and nothing here
// builds type metadata.
func TestT33ScratchWitnessTable(t *testing.T) {
	f := confLoad(t)
	idx := confNullarySlot(t, f)
	t.Logf("protocol reports %d requirements; nullary is witness index %d", confNumRequirements(f.protocol), idx)

	witnesses := confScratchWitnesses(t, f)
	witnesses[idx-1] = confGoNullaryWitness()
	l := confRegisterScratch(t, f, witnesses)
	if got := confWitnessWord(l.table, idx); got != confGoNullaryWitness() {
		t.Fatalf("witness slot %d holds %#x, want the Go witness at %#x", idx, got, confGoNullaryWitness())
	}

	var pin runtime.Pinner
	defer pin.Unpin()
	self := new(int64)
	pin.Pin(self)

	// Two receivers and two arguments, chosen here at run time, for the same
	// reason the cloned-table probe chose them: no value read out of the
	// image can vary with a base this test picks, so an answer that tracks
	// both inputs had to be computed during the call.
	for _, tc := range []struct{ base, arg int64 }{{7, 9}, {41, 3}} {
		delta := confSwiftChainedDelta(t, f, tc.base, tc.arg)

		confResetWitnessRecord()
		*self = tc.base
		got := confCallWitness(t, f.sym(confExtChained), self, f.nonconfMeta, l.table, tc.arg)

		// "It returned a number" is not the verdict. The Go witness records
		// what it was handed, and all three have to be right before the
		// number means anything.
		if confNullaryCalls != 1 {
			t.Fatalf("the Go witness ran %d times, want exactly 1", confNullaryCalls)
		}
		if confPoisonCalls != 0 {
			t.Fatalf("a poisoned slot ran %d times; Swift dispatched a requirement this probe did not name", confPoisonCalls)
		}
		if want := uintptr(unsafe.Pointer(self)); confNullarySelf != want {
			t.Errorf("the Go witness saw self %#x, want %#x", confNullarySelf, want)
		}
		if confNullaryMetadata != f.nonconfMeta {
			t.Errorf("the Go witness saw Self metadata %#x, want %#x", confNullaryMetadata, f.nonconfMeta)
		}
		if confNullaryTable != l.table {
			t.Errorf("the Go witness saw Self witness table %#x, want %#x", confNullaryTable, l.table)
		}

		want := confGoNullaryValue(tc.base) + delta
		if got != want {
			t.Errorf("chained(%d) on base %d = %d, want %d (the Go witness returned %d and Swift added %d)",
				tc.arg, tc.base, got, want, confGoNullaryValue(tc.base), delta)
		}
		if *self != tc.base {
			t.Errorf("receiver changed to %d; a non-mutating requirement must not write through self", *self)
		}
		t.Logf("chained(%d) on base %d = %d: Go's witness returned %d, Swift added %d",
			tc.arg, tc.base, got, confGoNullaryValue(tc.base), delta)
	}
}

// TestT33ScratchAdjacentSlot is the control that stops "Swift called Go" from
// being credited to anything other than the table. The Go witness moves one
// slot along and the slot Swift reads is left poisoned: if Swift reached the
// Go witness by any route other than reading index nullaryIdx out of this
// table, the answer would not change, and it must.
//
// It runs against its own freshly built and loaded fixture, because a
// conformance is cached against the conforming type's metadata and this
// process has already registered one for the other test's copy.
func TestT33ScratchAdjacentSlot(t *testing.T) {
	f := confLoad(t)
	idx := confNullarySlot(t, f)
	witnesses := confScratchWitnesses(t, f)
	if idx >= len(witnesses) {
		t.Skipf("nullary is the last of %d requirements; there is no following slot to move it to", len(witnesses))
	}
	// Slot idx stays poisoned; the Go witness goes to the one after it.
	witnesses[idx] = confGoNullaryWitness()
	l := confRegisterScratch(t, f, witnesses)

	var pin runtime.Pinner
	defer pin.Unpin()
	self := new(int64)
	pin.Pin(self)

	const base, arg int64 = 7, 9
	delta := confSwiftChainedDelta(t, f, base, arg)
	confResetWitnessRecord()
	*self = base
	got := confCallWitness(t, f.sym(confExtChained), self, f.nonconfMeta, l.table, arg)

	if confNullaryCalls != 0 {
		t.Errorf("the Go nullary witness ran %d times from slot %d; Swift is not reading slot %d", confNullaryCalls, idx+1, idx)
	}
	if confPoisonCalls != 1 {
		t.Fatalf("the poisoned slot ran %d times, want exactly 1", confPoisonCalls)
	}
	if want := confPoisonValue + delta; got != want {
		t.Errorf("chained(%d) with the witness moved one slot along = %d, want %d", arg, got, want)
	}
	t.Logf("moving the Go witness from slot %d to %d changed the answer to %d, the poison value plus Swift's %d",
		idx, idx+1, got, delta)
}

// confScratchNilReached is the child's progress line, printed only once it has
// registered a table the runtime returned and confirmed the slot is zero.
const confScratchNilReached = "T33 scratch nil-witness: table registered, nullary slot is 0x0"

// TestT33ScratchNilSlot is the other half of the negative control. A slot
// left null must fail to dispatch, and failing to dispatch has to be
// distinguishable from dispatching wrongly, which the adjacent-slot control
// covers: that one returns a specific wrong number and this one dies.
//
// The child prints what it saw before calling, so a fatal signal cannot be
// credited to something other than the null slot: a run that never reached a
// registered table with a zero slot fails here rather than passing as a trap.
func TestT33ScratchNilSlot(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestT33ScratchNilSlotChild$", "-test.timeout=300s")
	cmd.Env = append(os.Environ(), "SWIFTGO_T33_SCRATCH_NIL=1")
	out, err := cmd.CombinedOutput()

	if !bytes.Contains(out, []byte(confScratchNilReached)) {
		t.Fatalf("child never reached a registered table with a null witness slot: %v\n%s", err, out)
	}
	if got := confVerdict(out); got != "trapped" {
		t.Fatalf("null witness slot = %q, want trapped\n%s", got, out)
	}
}

func TestT33ScratchNilSlotChild(t *testing.T) {
	if os.Getenv("SWIFTGO_T33_SCRATCH_NIL") == "" {
		t.Skip("driven by TestT33ScratchNilSlot")
	}
	f := confLoad(t)
	idx := confNullarySlot(t, f)
	witnesses := confScratchWitnesses(t, f)
	witnesses[idx-1] = 0
	l := confRegisterScratch(t, f, witnesses)
	if w := confWitnessWord(l.table, idx); w != 0 {
		t.Fatalf("witness slot %d is %#x, want 0", idx, w)
	}
	fmt.Fprintln(os.Stderr, confScratchNilReached)

	var pin runtime.Pinner
	defer pin.Unpin()
	self := new(int64)
	pin.Pin(self)
	*self = 7
	got := confCallWitness(t, f.sym(confExtChained), self, f.nonconfMeta, l.table, 9)
	fmt.Fprintf(os.Stderr, "%sdispatched %d\n", confMarkerPrefix, got)
}
