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

// The SwiftwitnessyShapes requirements this probe dispatches through, and the
// entry points Swift compiled for the same computations. Nothing here is a
// Go-side formula: every expected number is produced by calling Swift.
const (
	confShapesProtocol = "$s12swiftfixture19SwiftwitnessyShapes"

	confReqNullary = confShapesProtocol + "P7nullarySiyF"
	confReqRet1    = confShapesProtocol + "P4ret1SiyF"
	confReqChained = confShapesProtocol + "P7chainedyS2iF"

	// chainedOnImpl is Swift computing chained() through its own dispatch on
	// an equivalent receiver. It is static, so its self register carries type
	// metadata rather than a value.
	confDirChained = "$s12swiftfixture17SwiftwitnessyImplV09chainedOnC0yS2i_SitFZ"
	confDirNullary = "$s12swiftfixture17SwiftwitnessyImplV7nullarySiyF"
	confDirRet1    = "$s12swiftfixture17SwiftwitnessyImplV4ret1SiyF"
)

// confRequirementSize is sizeof(ProtocolRequirement) on a 64-bit target: a
// 4-byte ProtocolRequirementFlags followed by a 4-byte relative pointer union
// (swift/include/swift/ABI/Metadata.h:1849-1858).
const confRequirementSize = 8

// confWitnessIndex computes a requirement's index in a witness table from two
// symbols in the loaded fixture: the protocol's requirements base descriptor
// (TL) and the requirement's method descriptor (Tq). The base symbol is
// emitted already biased by -WitnessTableFirstRequirementOffset
// (lib/IRGen/GenMeta.cpp:1068-1076), so the plain difference is the index.
func confWitnessIndex(t *testing.T, f confFixture, requirement string) int {
	t.Helper()
	base := f.sym(confShapesProtocol + "TL")
	req := f.sym(requirement + "Tq")
	if req < base {
		t.Fatalf("requirement %s (%#x) precedes base (%#x)", requirement, req, base)
	}
	if (req-base)%confRequirementSize != 0 {
		t.Fatalf("requirement offset %d is not a multiple of %d", req-base, confRequirementSize)
	}
	return int((req - base) / confRequirementSize)
}

func confWitnessWord(table uintptr, i int) uintptr {
	return *(*uintptr)(unsafe.Pointer(table + uintptr(i)*8))
}

// confRegisterNonConformer builds a well-formed conformance record on non-image
// memory saying SwiftwitnessyNonConformer conforms to SwiftwitnessyShapes,
// registers it, and returns the witness table the runtime hands back. table is
// the compiler-produced witness table the record points at, which the caller
// needs in order to say whether the runtime returned that one or another.
//
// witness is the pattern the record carries. Passing 0 uses the cloned
// conformance's own witness table; the nil-entry control passes a doctored
// copy.
func confRegisterNonConformer(t *testing.T, f confFixture, witness uintptr) (got, want uintptr) {
	t.Helper()
	before, err := swiftcall.Invoke(f.conformsFn, 0, 0, []swiftcall.Arg{swiftcall.Int(f.nonconfMeta), swiftcall.Int(f.protocol)})
	if err != nil || before.R1 != 0 {
		t.Fatalf("pre-registration conformance = %#x, %v; want nil", before.R1, err)
	}
	if witness == 0 {
		witness = confRel(f.conformance + 8)
	}

	mem := confNearAlloc(t, f.conformance, 0x1000)
	desc := mem + 8
	rel := func(field, target uintptr) {
		d := int64(target) - int64(field)
		if !confFits(d) {
			t.Fatalf("relative pointer %#x -> %#x is outside int32 range", field, target)
		}
		*(*int32)(unsafe.Pointer(field)) = int32(d)
	}
	rel(desc+0, f.protocol)
	rel(desc+4, f.nonconfDesc)
	rel(desc+8, witness)
	*(*uint32)(unsafe.Pointer(desc + 12)) = *(*uint32)(unsafe.Pointer(f.conformance + 12))
	rel(mem, desc)

	if _, err := swiftcall.Invoke(f.registerFn, 0, 0, []swiftcall.Arg{swiftcall.Int(mem), swiftcall.Int(mem + 4)}); err != nil {
		t.Fatalf("swift_registerProtocolConformances: %v", err)
	}
	after, err := swiftcall.Invoke(f.conformsFn, 0, 0, []swiftcall.Arg{swiftcall.Int(f.nonconfMeta), swiftcall.Int(f.protocol)})
	if err != nil {
		t.Fatalf("post-registration conformance: %v", err)
	}
	if after.R1 == 0 {
		t.Fatal("heap record was not discoverable")
	}
	return after.R1, witness
}

// confCallWitness invokes a witness_method entry point. SwiftwitnessyImpl and
// SwiftwitnessyNonConformer are both built with library evolution, so self
// travels indirectly: the self register holds its address. Self metadata and
// the Self witness table are trailing parameters, after the formal arguments.
func confCallWitness(t *testing.T, fn uintptr, self *int64, metadata, table uintptr, formal ...int64) int64 {
	t.Helper()
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(self)

	args := make([]swiftcall.Arg, 0, len(formal)+2)
	for _, v := range formal {
		args = append(args, swiftcall.Int(uintptr(v)))
	}
	args = append(args, swiftcall.Int(metadata), swiftcall.Int(table))

	res, err := swiftcall.Invoke(fn, uintptr(unsafe.Pointer(self)), 0, args)
	if err != nil {
		t.Fatalf("Invoke witness %#x: %v", fn, err)
	}
	runtime.KeepAlive(self)
	return int64(res.R1)
}

// TestT33WitnessDispatch closes the gap the registration control leaves open.
// The control proves a heap-resident conformance record is DISCOVERABLE; being
// found is not the same as being usable, and a witness table that is returned
// but cannot be dispatched through would be a wall in a different place rather
// than no wall at all. This test calls through the table the runtime returned.
//
// The record's witness table is CLONED: it is the compiler-produced table for
// SwiftwitnessyImpl : SwiftwitnessyShapes, reached through the registered
// record's WitnessTablePattern. So what is established here is that a table
// reached through a Go-built record on non-image memory dispatches. A witness
// table built from scratch remains unevidenced, and this test says nothing
// about one.
func TestT33WitnessDispatch(t *testing.T) {
	f := confLoad(t)
	table, pattern := confRegisterNonConformer(t, f, 0)
	if table != pattern {
		t.Fatalf("runtime returned witness table %#x, the registered record points at %#x", table, pattern)
	}
	t.Logf("witness table = %#x (record's pattern)", table)

	// chained() is the one requirement that cannot be satisfied by reading
	// memory or by a thunk that ignores Self. It is witnessed by the protocol
	// extension's generic body, which re-dispatches nullary() through the Self
	// witness table it is handed, so a correct answer requires the trailing
	// word to be a usable witness table for this conformance.
	idx := confWitnessIndex(t, f, confReqChained)
	fn := confWitnessWord(table, idx)
	if fn == 0 {
		t.Fatalf("witness for chained at index %d is nil", idx)
	}

	// Two receivers and two arguments, chosen here at run time. This is how
	// reading the answer out of the cloned original is ruled out: the cloned
	// descriptor and its witness table are fixed bytes in the image, and no
	// value read out of them can vary with a base this test picks. A result
	// that tracks both inputs had to be computed by the witness.
	for _, tc := range []struct{ base, arg int64 }{{7, 9}, {41, 3}} {
		self := tc.base
		got := confCallWitness(t, fn, &self, f.nonconfMeta, table, tc.arg)

		// Swift's own answer for the same computation, through its own
		// dispatch. The expectation is never written in Go.
		res, err := swiftcall.Invoke(f.sym(confDirChained), f.implMeta, 0,
			[]swiftcall.Arg{swiftcall.Int(uintptr(tc.base)), swiftcall.Int(uintptr(tc.arg))})
		if err != nil {
			t.Fatalf("chainedOnImpl: %v", err)
		}
		want := int64(res.R1)
		if got != want {
			t.Errorf("witness chained(%d) on base %d = %d, Swift computed %d", tc.arg, tc.base, got, want)
		}
		if self != tc.base {
			t.Errorf("receiver changed to %d; a non-mutating witness must not write through self", self)
		}
		t.Logf("chained(%d) on base %d = %d, matching Swift", tc.arg, tc.base, got)
	}

	// The adjacent-slot control. Without it, "the call returned something" is
	// the verdict, and a table whose slots were resolved wrongly could still
	// return a plausible Int. nullary() and ret1() are both nullary and both
	// return Int, and they differ only by the constant Swift adds, so reading
	// the neighbouring slot is a specific wrong number rather than a crash.
	nullaryIdx := confWitnessIndex(t, f, confReqNullary)
	ret1Idx := confWitnessIndex(t, f, confReqRet1)
	if ret1Idx == nullaryIdx {
		t.Fatalf("nullary and ret1 resolved to the same index %d", nullaryIdx)
	}
	const base int64 = 7
	self := base
	gotNullary := confCallWitness(t, confWitnessWord(table, nullaryIdx), &self, f.nonconfMeta, table)
	self = base
	gotRet1 := confCallWitness(t, confWitnessWord(table, ret1Idx), &self, f.nonconfMeta, table)

	direct := func(symbol string) int64 {
		self := base
		var pin runtime.Pinner
		defer pin.Unpin()
		pin.Pin(&self)
		res, err := swiftcall.Invoke(f.sym(symbol), uintptr(unsafe.Pointer(&self)), 0, nil)
		if err != nil {
			t.Fatalf("direct %s: %v", symbol, err)
		}
		return int64(res.R1)
	}
	wantNullary, wantRet1 := direct(confDirNullary), direct(confDirRet1)
	if wantNullary == wantRet1 {
		t.Fatalf("nullary and ret1 return the same value %d; neither can control for the other", wantNullary)
	}
	if gotNullary != wantNullary {
		t.Errorf("witness nullary() = %d, Swift's direct entry returned %d", gotNullary, wantNullary)
	}
	if gotRet1 != wantRet1 {
		t.Errorf("witness ret1() = %d, Swift's direct entry returned %d", gotRet1, wantRet1)
	}
	if gotNullary == wantRet1 {
		t.Errorf("the nullary slot returned ret1's answer %d; the slots are not being resolved", gotNullary)
	}
	t.Logf("adjacent-slot control: nullary=%d ret1=%d, distinct and each matching Swift", gotNullary, gotRet1)
}

// confNilWitnessReached is the child's progress line, printed only once it has
// a found table whose nullary slot really is zero.
const confNilWitnessReached = "T33 nil-witness: table found, nullary slot is 0x0"

// TestT33NilWitnessEntry is the other half of the negative control: a
// conformance the runtime finds, whose witness entry is nil, must fail to
// dispatch — and failing to dispatch has to be distinguishable from
// dispatching wrongly, which the adjacent-slot control in TestT33WitnessDispatch
// covers. A nil entry cannot be called, so the child dies and its verdict is
// the signal, exactly as in TestT33RecordMutations.
//
// The child also prints what it saw before calling, so "trapped" cannot be
// credited to something other than the nil entry: a run that never reached a
// found table with a zero slot fails here rather than passing as a trap.
func TestT33NilWitnessEntry(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestT33NilWitnessEntryChild$", "-test.timeout=300s")
	cmd.Env = append(os.Environ(), "SWIFTGO_T33_NIL_WITNESS=1")
	out, err := cmd.CombinedOutput()

	if !bytes.Contains(out, []byte(confNilWitnessReached)) {
		t.Fatalf("child never reached a found table with a nil witness entry: %v\n%s", err, out)
	}
	if got := confVerdict(out); got != "trapped" {
		t.Fatalf("nil witness entry = %q, want trapped\n%s", got, out)
	}
}

// TestT33NilWitnessEntryChild registers a conformance whose witness table is a
// copy with the nullary slot zeroed, then dispatches chained(), whose body
// re-dispatches nullary() through that table.
func TestT33NilWitnessEntryChild(t *testing.T) {
	if os.Getenv("SWIFTGO_T33_NIL_WITNESS") == "" {
		t.Skip("driven by TestT33NilWitnessEntry")
	}
	f := confLoad(t)

	original := confRel(f.conformance + 8)
	nullaryIdx := confWitnessIndex(t, f, confReqNullary)
	chainedIdx := confWitnessIndex(t, f, confReqChained)
	// Copy only as far as the last slot this probe reads. Copying a fixed
	// larger count would read past the table for no reason.
	words := chainedIdx + 1
	copyTable := confNearAlloc(t, f.conformance, uintptr(words)*8)
	copy(unsafe.Slice((*byte)(unsafe.Pointer(copyTable)), words*8),
		unsafe.Slice((*byte)(unsafe.Pointer(original)), words*8))
	*(*uintptr)(unsafe.Pointer(copyTable + uintptr(nullaryIdx)*8)) = 0

	table, _ := confRegisterNonConformer(t, f, copyTable)
	if table != copyTable {
		t.Fatalf("runtime returned witness table %#x, want the doctored copy %#x", table, copyTable)
	}
	if w := confWitnessWord(table, nullaryIdx); w != 0 {
		t.Fatalf("nullary slot is %#x, want 0", w)
	}
	fmt.Fprintln(os.Stderr, confNilWitnessReached)

	self := int64(7)
	got := confCallWitness(t, confWitnessWord(table, chainedIdx), &self, f.nonconfMeta, table, 9)
	fmt.Fprintf(os.Stderr, "%sdispatched %d\n", confMarkerPrefix, got)
}
