//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestT33ControlWellFormedHeapRecord is the control the existing refusal
// experiment lacks. It builds a conformance record on non-image memory with
// every one of its four fields relativized against the record's own address,
// registers it, and asks whether the runtime finds it.
//
// The record's shape is cloned from a compiler-produced descriptor
// ($s12swiftfixture17SwiftwitnessyImplVAA0B6ShapesAAMc) and its witness table
// is that conformance's. That is a diagnostic shortcut, not the production
// path: a conclusion drawn here transfers to a constructed record only for the
// fields this test actually rewrites.
func TestT33ControlWellFormedHeapRecord(t *testing.T) {
	f := confLoad(t)

	// Pre-registration: the nonconformer must genuinely not conform, so that a
	// later positive answer can only have come from the registered record.
	before, err := swiftcall.Invoke(f.conformsFn, 0, 0, []swiftcall.Arg{swiftcall.Int(f.nonconfMeta), swiftcall.Int(f.protocol)})
	if err != nil || before.R1 != 0 {
		t.Fatalf("pre-registration conformance = %#x, %v; want nil", before.R1, err)
	}

	mem := confNearAlloc(t, f.conformance, 0x1000)
	desc := mem + 8
	t.Logf("record = %#x descriptor = %#x image conformance = %#x", mem, desc, f.conformance)

	rel := func(field, target uintptr) {
		t.Helper()
		d := int64(target) - int64(field)
		if !confFits(d) {
			t.Fatalf("relative pointer %#x -> %#x is outside int32 range", field, target)
		}
		*(*int32)(unsafe.Pointer(field)) = int32(d)
	}
	// ProtocolConformanceDescriptor, per swift/include/swift/ABI/Metadata.h:
	// Protocol at +0 (:2881, a relative indirectable context pointer), TypeRef
	// at +4 (:2884), WitnessTablePattern at +8 (:2887), Flags at +12 (:2890).
	// Flags is a uint32, not a pointer; it is copied, never relativized.
	rel(desc+0, f.protocol)
	if raw := *(*int32)(unsafe.Pointer(desc + 0)); raw&1 != 0 {
		t.Fatalf("Protocol relative offset %#x has the indirect bit set", raw)
	}
	rel(desc+4, f.nonconfDesc)
	rel(desc+8, confRel(f.conformance+8))
	*(*uint32)(unsafe.Pointer(desc + 12)) = *(*uint32)(unsafe.Pointer(f.conformance + 12))
	rel(mem, desc)

	confDumpDescriptor(t, "well-formed heap descriptor", desc)
	if got, _ := confRelIndirectable(desc + 0); got != f.protocol {
		t.Fatalf("Protocol resolves to %#x, want %#x", got, f.protocol)
	}
	if got := confRel(desc + 4); got != f.nonconfDesc {
		t.Fatalf("TypeRef resolves to %#x, want %#x", got, f.nonconfDesc)
	}
	if got := confRel(mem); got != desc {
		t.Fatalf("record entry resolves to %#x, want %#x", got, desc)
	}

	if _, err := swiftcall.Invoke(f.registerFn, 0, 0, []swiftcall.Arg{swiftcall.Int(mem), swiftcall.Int(mem + 4)}); err != nil {
		t.Fatalf("swift_registerProtocolConformances: %v", err)
	}
	after, err := swiftcall.Invoke(f.conformsFn, 0, 0, []swiftcall.Arg{swiftcall.Int(f.nonconfMeta), swiftcall.Int(f.protocol)})
	if err != nil {
		t.Fatalf("post-registration conformance: %v", err)
	}
	if after.R1 == 0 {
		t.Fatalf("well-formed heap record was not discoverable")
	}
	t.Logf("post-registration witness table = %#x", after.R1)
	if want := confRel(f.conformance + 8); after.R1 != want {
		t.Logf("note: witness table %#x differs from the cloned conformance's %#x", after.R1, want)
	}
}
