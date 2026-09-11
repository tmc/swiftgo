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

// The T33 record mutations. Each row breaks exactly one field of an otherwise
// well-formed heap-resident conformance record, so that a "not discoverable"
// answer names which field caused it. The wants are derived from the ABI, not
// from a measurement.
var confMutations = []struct {
	name string
	// want is the outcome the ABI predicts, decided before running.
	want string
	why  string
	// apply rewrites the already well-formed descriptor at desc.
	apply func(f confFixture, mem, desc uintptr)
}{
	{
		name:  "well-formed",
		want:  "discovered",
		why:   "every field relativized against its own address; nothing is wrong with it",
		apply: func(confFixture, uintptr, uintptr) {},
	},
	{
		name: "stale-protocol-offset",
		want: "not-discovered",
		// Metadata.h:2881 Protocol is a relative pointer, so copying the
		// image's raw int32 to a different address retargets it.
		why: "Protocol at +0 keeps the image's delta, so it resolves to unrelated memory",
		apply: func(f confFixture, mem, desc uintptr) {
			*(*int32)(unsafe.Pointer(desc + 0)) = *(*int32)(unsafe.Pointer(f.conformance + 0))
		},
	},
	{
		name: "typeref-kind-indirect",
		want: "not-discovered",
		// MetadataValues.h:761-762 puts TypeReferenceKind in Flags bits 3-5;
		// MetadataRef.h:357-358 then reads TypeRef as a pointer to a pointer.
		why: "Flags says IndirectTypeDescriptor while TypeRef holds a direct reference",
		apply: func(f confFixture, mem, desc uintptr) {
			flags := *(*uint32)(unsafe.Pointer(desc + 12))
			*(*uint32)(unsafe.Pointer(desc + 12)) = (flags &^ (0x7 << 3)) | (1 << 3)
		},
	},
	{
		name: "typeref-kind-out-of-range",
		// MetadataValues.h:513 reserves three bits for TypeReferenceKind and
		// :515-516 puts Last_Kind at IndirectObjCClass = 3, so 5 is a value the
		// ABI never assigns. Half the lookup path is defined for it and half is
		// not: MetadataRef.h:352-366, TypeReference::getTypeDescriptor,
		// switches over the four assigned kinds and falls out to
		// `return nullptr` at :365, but ProtocolConformance.cpp:1070 takes that
		// nullptr and falls through to getCanonicalTypeMetadata at :1076, whose
		// switch (:315-344) has no such fallthrough and ends in
		// swift_unreachable at :344. The end of this path is undefined by the
		// runtime's own source, so the want below cannot be derived from it.
		//
		// It was therefore PREDICTED, and the prediction was WRONG. Recorded
		// rather than quietly replaced: reading only the defined half above,
		// this row was expected to be "not-discovered" -- a null type
		// descriptor matching nothing. It traps instead, on the undefined half.
		// What this row establishes is that kind 5 ALONE traps, with Flags
		// 0x00000028 and every other bit the compiler's: relativized-flags
		// corrupts the conditional-requirement count and the witness bits too,
		// so on its own it could not say which field did it.
		want: "trapped",
		// This row exists because relativized-flags cannot carry the claim on
		// its own. That row's Flags word is whatever an address difference
		// happens to be, so what it witnesses is that the deleted experiment's
		// record traps -- not that any particular flag bit does anything. Here
		// the input is invariant by construction: the compiler's Flags with
		// exactly the kind field overwritten, the same kind 5 the accidental
		// corruption produced, and every other bit left alone. If the two rows
		// disagree, the trap is not the kind.
		why: "TypeReferenceKind set to 5, past Last_Kind = 3, with all other flag bits the compiler's",
		apply: func(f confFixture, mem, desc uintptr) {
			flags := *(*uint32)(unsafe.Pointer(desc + 12))
			*(*uint32)(unsafe.Pointer(desc + 12)) = (flags &^ (0x7 << 3)) | (5 << 3)
		},
	},
	{
		name: "relativized-flags",
		want: "trapped",
		// The field at +12 is ConformanceFlags, a uint32. The original
		// experiment's fixup loop treats it as a relative pointer. The delta it
		// writes sets TypeReferenceKind to 5, which MetadataValues.h:515-516
		// bounds at 3, and a three-digit conditional-requirement count that
		// sends the runtime walking trailing objects past the record.
		//
		// The delta depends on where confNearAlloc lands relative to the image,
		// so "trapped" is a measured outcome rather than one the ABI forces:
		// observed on 10 of 10 fresh processes, every one writing Flags
		// 0xfffba168. If placement ever changes this must fail loudly and print
		// the flags word, not be widened to accept a second outcome.
		//
		// The determinism is a property of where the allocator puts the block,
		// not an ABI invariant, which is why typeref-kind-out-of-range exists
		// alongside this row rather than instead of it. This row witnesses that
		// the deleted experiment's record traps; that row varies one named flag
		// field and nothing else.
		why: "Flags at +12 overwritten with a relative delta, corrupting every flag bit",
		apply: func(f confFixture, mem, desc uintptr) {
			old := int64(int32(*(*uint32)(unsafe.Pointer(f.conformance + 12))))
			target := uintptr(int64(f.conformance+12) + old)
			*(*int32)(unsafe.Pointer(desc + 12)) = int32(int64(target) - int64(desc+12))
		},
	},
}

// TestT33RecordMutations runs each mutation in its own child process.
// Registration is global and irreversible within a process, and a corrupted
// Flags word makes the runtime read trailing objects past the record, so the
// child is an isolation requirement rather than a convenience.
func TestT33RecordMutations(t *testing.T) {
	for _, m := range confMutations {
		t.Run(m.name, func(t *testing.T) {
			// -test.v is load-bearing, not noise. The child dumps the mutated
			// descriptor with t.Logf, and a child that reaches its own verdict
			// PASSES -- so without -test.v Go discards exactly the diagnostic
			// the failing row needs. relativized-flags asks the reader to
			// "fail loudly and print the flags word"; the flags word was being
			// thrown away by the spawn.
			cmd := exec.Command(os.Args[0], "-test.run=^TestT33MutationChild$", "-test.timeout=300s", "-test.v")
			cmd.Env = append(os.Environ(), "SWIFTUI_T33_MUTATION="+m.name)
			out, err := cmd.CombinedOutput()
			got := confVerdict(out)
			if got == "" {
				t.Fatalf("mutation %q (%s) produced no verdict: %v\n%s", m.name, m.why, err, out)
			}
			if got != m.want {
				t.Fatalf("mutation %q (%s) = %s, want %s\n%s", m.name, m.why, got, m.want, out)
			}
		})
	}
}

const confMarkerPrefix = "swiftgo T33 mutation verdict: "

// confVerdict reduces a child's output to exactly one outcome. A child that
// reaches its own conclusion prints it; a child the Swift runtime kills cannot,
// so a fatal signal is its own named verdict rather than being folded into
// "not-discovered". A record that traps the runtime and a record the runtime
// declines to match are different findings.
func confVerdict(out []byte) string {
	for _, line := range bytes.Split(out, []byte("\n")) {
		if bytes.HasPrefix(line, []byte(confMarkerPrefix)) {
			return string(bytes.TrimPrefix(line, []byte(confMarkerPrefix)))
		}
	}
	if bytes.Contains(out, []byte("SIGTRAP")) || bytes.Contains(out, []byte("SIGSEGV")) || bytes.Contains(out, []byte("SIGBUS")) {
		return "trapped"
	}
	return ""
}

// TestT33MutationChild is the single-mutation body TestT33RecordMutations
// spawns. It prints exactly one verdict line, so a passing parent assertion
// names one cause rather than accepting any of several.
func TestT33MutationChild(t *testing.T) {
	name := os.Getenv("SWIFTUI_T33_MUTATION")
	if name == "" {
		t.Skip("driven by TestT33RecordMutations")
	}
	var apply func(confFixture, uintptr, uintptr)
	for _, m := range confMutations {
		if m.name == name {
			apply = m.apply
		}
	}
	if apply == nil {
		t.Fatalf("unknown T33 mutation %q", name)
	}

	f := confLoad(t)
	before, err := swiftcall.Invoke(f.conformsFn, 0, 0, []swiftcall.Arg{swiftcall.Int(f.nonconfMeta), swiftcall.Int(f.protocol)})
	if err != nil || before.R1 != 0 {
		t.Fatalf("pre-registration conformance = %#x, %v; want nil", before.R1, err)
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
	rel(desc+8, confRel(f.conformance+8))
	*(*uint32)(unsafe.Pointer(desc + 12)) = *(*uint32)(unsafe.Pointer(f.conformance + 12))
	rel(mem, desc)

	apply(f, mem, desc)
	confDumpDescriptor(t, "mutated descriptor "+name, desc)
	// A row whose verdict is "trapped" needs to say what trapped. This anchor
	// is a libswiftCore symbol, so the fault pc the Go runtime prints can be
	// placed inside that image or outside it; without it, a crash anywhere in
	// the process would read as the Swift runtime rejecting the record.
	t.Logf("libswiftCore anchor: swift_conformsToProtocol = %#x", f.conformsFn)

	if _, err := swiftcall.Invoke(f.registerFn, 0, 0, []swiftcall.Arg{swiftcall.Int(mem), swiftcall.Int(mem + 4)}); err != nil {
		t.Fatalf("swift_registerProtocolConformances: %v", err)
	}
	after, err := swiftcall.Invoke(f.conformsFn, 0, 0, []swiftcall.Arg{swiftcall.Int(f.nonconfMeta), swiftcall.Int(f.protocol)})
	if err != nil {
		t.Fatalf("post-registration conformance: %v", err)
	}
	verdict := "not-discovered"
	if after.R1 != 0 {
		verdict = "discovered"
		if want := confRel(f.conformance + 8); after.R1 != want {
			t.Fatalf("witness table %#x is not the registered record's %#x", after.R1, want)
		}
	}
	fmt.Fprintln(os.Stderr, confMarkerPrefix+verdict)
}

// REFUTED 2026-08-26 at d1ccaf6, on m4max.local/darwin/arm64.
//
// The relativized-flags row above predicts "trapped" and records the basis:
// observed on 10 of 10 fresh processes, every one writing Flags 0xfffba168.
// It now fails deterministically -- 5 of 5 runs, and 1 of 1 inside a full
// -tags swiftuioracle run of the package.
//
//	recorded   Flags +12 = 0xfffba168   typeRefKind = 5   past Last_Kind = 3
//	observed   Flags +12 = 0xfffb39c0   typeRefKind = 0   valid
//
// The row writes an address delta into a flag word, so what the kind field
// ends up holding is a function of where confNearAlloc lands relative to the
// image. Placement moved, the delta changed, and the kind it happens to
// write is now in range -- so the record is no longer malformed and the
// runtime has nothing to reject. The mutation stopped being a mutation.
//
// The prediction and its refutation are both kept, and `want` is NOT changed.
// The row's own comment gives the instruction for this moment: "If placement
// ever changes this must fail loudly and print the flags word, not be widened
// to accept a second outcome." Widening it to accept "not-discovered" would
// leave a row that passes on every placement and witnesses nothing.
//
// Nothing about T33's claim is in doubt. typeref-kind-out-of-range exists
// precisely because this row cannot carry the claim alone: it sets kind 5 by
// construction rather than by accident, and it still passes. What is lost is
// the reproduction of the original experiment's accident, which was never an
// ABI invariant and was always documented as a measured outcome.
