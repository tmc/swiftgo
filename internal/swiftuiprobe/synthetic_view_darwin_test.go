//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"debug/macho"
	"os"
	"testing"
)

// TestT33SwiftRegistrationSections establishes the first Route A boundary.
// The bridge is a compiled Swift image, while the Go test executable is the
// candidate image for a synthetic View descriptor and conformance records.
func TestT33SwiftRegistrationSections(t *testing.T) {
	bridge := bridgePath(t)
	if !hasSwiftRegistrationSections(t, bridge) {
		t.Fatalf("compiled Swift bridge %s has no Swift registration sections", bridge)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if hasSwiftRegistrationSections(t, exe) {
		t.Fatalf("Go test executable %s unexpectedly has Swift registration sections", exe)
	}
}

// TestT33DynamicConformanceRegistration and
// TestT33DynamicConformanceRegistrationRefusal lived here. They were deleted
// because the claim they asserted is false, and the claim is written out here
// in the words it was believed in so that it cannot be re-derived from a gap:
//
//	the Swift runtime refuses a protocol conformance record that lives
//	outside a Mach-O image, so a Go-built record is neither reliably
//	representable with its required relative pointers nor discoverable
//	after registration.
//
// It is discoverable. TestT33ControlWellFormedHeapRecord registers a record on
// non-image memory and the runtime finds it.
//
// The deleted test built its record by cloning a compiler-produced descriptor
// and re-relativizing offsets 4, 8 and 12, then read a nil conformance answer
// as a refusal. Two of those fixups were wrong: offset 0 (Protocol) was never
// re-relativized, and offset 12 is ConformanceFlags rather than a relative
// pointer. Its refusal gate then accepted either of two stderr markers, one of
// which is printed before registration is attempted at all, so a green run did
// not say which had happened. Those two mistakes are reproduced field by field,
// without registering anything, by TestT33DiagnoseClonedRecord and by the
// stale-protocol-offset and relativized-flags rows of TestT33RecordMutations;
// the range wall the second marker named is measured on its own by
// TestT33GoHeapRelativeRange.

// TestT33GoHeapRelativeRange names the first of the two causes the original
// refusal test conflated. A Swift relative pointer stores an int32, so a record
// built on Go-heap memory can only reference a dlopened image when the two land
// within 2GiB of each other. Whether calloc satisfies that is a property of the
// host's address-space layout on the day, not of the Swift runtime, so this
// test asserts the mechanism that removes the hazard rather than the outcome
// that happens to hold: an mmap placed near the image is always in range, and
// the unhinted allocation is only reported.
func TestT33GoHeapRelativeRange(t *testing.T) {
	f := confLoad(t)
	inRange, out := 0, 0
	for i := 0; i < 16; i++ {
		mem := confMalloc(32)
		if mem == 0 {
			t.Fatal("T33 calloc")
		}
		if confFits(int64(f.conformance) - int64(mem)) {
			inRange++
		} else {
			out++
		}
	}
	t.Logf("unhinted calloc within int32 of the image: %d in range, %d out of range", inRange, out)

	near := confNearAlloc(t, f.conformance, 0x1000)
	if d := int64(f.conformance) - int64(near); !confFits(d) {
		t.Fatalf("hinted mapping %#x is %d bytes from the image, outside int32 range", near, d)
	}
}

func hasSwiftRegistrationSections(t *testing.T, path string) bool {
	t.Helper()
	f, err := macho.Open(path)
	if err != nil {
		t.Fatalf("open Mach-O %s: %v", path, err)
	}
	defer f.Close()
	var types, protocols bool
	for _, s := range f.Sections {
		switch s.Name {
		case "__swift5_types":
			types = true
		case "__swift5_proto":
			protocols = true
		}
	}
	return types && protocols
}
