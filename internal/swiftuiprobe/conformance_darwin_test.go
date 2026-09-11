//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"runtime"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// The T33 slice left one thing borrowed: the conforming type. Its witness
// table was written out of the ABI definitions, but the type it conformed was
// SwiftwitnessyNonConformer, whose metadata and type context descriptor the
// compiler produced and which was handed in as Self metadata on every call.
//
// This probe hands the runtime a conformance whose conforming type is the
// struct built by metaBuildType instead, and asks whether the runtime finds it.
// Nothing here is a new capability: it is the T33 record and the T34 type,
// pointed at each other.
//
// It registers a conformance, so it is not committable under the standing rule.

// TestT34GoTypeConformance asks swift_conformsToProtocol about a type no
// compiler produced.
//
// The answer travels through two fields. The record's TypeRef is a relative
// pointer to the struct type context descriptor written here, and the metadata
// handed to the lookup carries that same descriptor in its Description word —
// so a hit means the runtime read the descriptor out of scratch metadata and
// matched it against the one in a scratch record. Neither is in any image.
//
// The pre-registration check is what makes a hit mean something: the same
// question is asked before the record exists and has to come back nil.
func TestT34GoTypeConformance(t *testing.T) {
	f := confLoad(t)
	spec := metaDefaultSpec(t, "GoConformer", metaSizes[0], metaStridePoison)
	ty := metaBuild(t, f, spec)

	before, err := swiftcall.Invoke(f.conformsFn, 0, 0,
		[]swiftcall.Arg{swiftcall.Int(ty.metadata), swiftcall.Int(f.protocol)})
	if err != nil || before.R1 != 0 {
		t.Fatalf("pre-registration conformance for the scratch type = %#x, %v; want nil", before.R1, err)
	}

	idx := confNullarySlot(t, f)
	witnesses := confScratchWitnesses(t, f)
	witnesses[idx-1] = confGoNullaryWitness()

	mem := confNearAlloc(t, f.conformance, confScratchSize)
	l, err := confBuildScratch(mem, confScratchSize, f.protocol, ty.desc, witnesses)
	if err != nil {
		t.Fatalf("build scratch conformance: %v", err)
	}
	if got := confRel(l.desc + confOffTypeRef); got != ty.desc {
		t.Fatalf("TypeRef resolves to %#x, want the scratch type descriptor at %#x", got, ty.desc)
	}

	if _, err := swiftcall.Invoke(f.registerFn, 0, 0,
		[]swiftcall.Arg{swiftcall.Int(l.record), swiftcall.Int(l.record + 4)}); err != nil {
		t.Fatalf("swift_registerProtocolConformances: %v", err)
	}
	after, err := swiftcall.Invoke(f.conformsFn, 0, 0,
		[]swiftcall.Arg{swiftcall.Int(ty.metadata), swiftcall.Int(f.protocol)})
	if err != nil {
		t.Fatalf("swift_conformsToProtocol: %v", err)
	}
	if after.R1 != l.table {
		t.Fatalf("conformance for the scratch type = %#x, want the scratch table at %#x", after.R1, l.table)
	}
	t.Logf("swift_conformsToProtocol(%q, SwiftwitnessyShapes) = the scratch table at %#x",
		spec.Module+"."+spec.Name, after.R1)

	// The lookup found the table; dispatch through it, with the scratch type's
	// metadata as Self. Nothing in this call is compiler-produced except the
	// extension body doing the dispatching.
	confResetWitnessRecord()
	var pin runtime.Pinner
	defer pin.Unpin()
	self := new(int64)
	pin.Pin(self)
	const base, arg = 7, 9
	*self = base

	got := confCallWitness(t, f.sym(confExtChained), self, ty.metadata, after.R1, arg)

	if confNullaryCalls != 1 {
		t.Fatalf("the Go witness ran %d times, want exactly 1", confNullaryCalls)
	}
	if confPoisonCalls != 0 {
		t.Fatalf("a poisoned witness ran %d times", confPoisonCalls)
	}
	if confNullaryMetadata != ty.metadata {
		t.Fatalf("the Go witness saw Self metadata %#x, want the scratch metadata %#x", confNullaryMetadata, ty.metadata)
	}
	if confNullaryTable != after.R1 {
		t.Fatalf("the Go witness saw Self witness table %#x, want %#x", confNullaryTable, after.R1)
	}
	delta := confSwiftChainedDelta(t, f, base, arg)
	if want := confGoNullaryValue(base) + delta; got != want {
		t.Fatalf("chained(%d) on base %d = %d, want %d", arg, base, got, want)
	}
	t.Logf("chained(%d) on base %d through a scratch type and a scratch table = %d", arg, base, got)
}
