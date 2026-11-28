//go:build darwin && arm64

package swiftruntime_test

import (
	"testing"

	"github.com/tmc/swiftgo/swiftruntime"
)

// Layout and field offsets of resilient structs in the shipped frameworks.
//
// TestFieldOffsetsAreTheStructLayout already reads the field-offset vector,
// but every type it names is from the standard library, every one has a single
// stored property, and its assertions are structural: ascending, distinct,
// within the size. That combination passes against a vector read that is
// subtly wrong on a multi-field type, and it says nothing about a struct whose
// layout the standard library did not fix.
//
// These cases are the other half: multi-field, resilient, and from frameworks
// this repo does not build. The numbers are exact rather than structural.
//
// Provenance. Every mangling is _mangledTypeName output, never typed by hand —
// four of five hand-typed manglings in an earlier measurement were wrong, and
// each wrong one impersonated a real refusal. The sizes, strides, alignments
// and offsets are compiled-Swift MemoryLayout ground truth, cross-checked
// independently through libswiftRemoteMirror by session C0198C3E on
// 2026-08-22: 33 of 34 layouts and 13 of 13 offsets, zero divergences. The
// thirty-fourth was a type local to that session's own binary, which is absent
// from this process by construction.
//
// What this does not establish: a value's storage is not its calling
// convention. These numbers say how a value is laid out, not how it is passed.

var frameworkLayouts = []struct {
	name                string
	mangled             string
	size, stride, align uintptr
	// altSize/altStride cover resilient framework structs whose layout changed
	// across macOS releases (e.g. Foundation.URL: 24 bytes on macOS 15, 16 on macOS 26).
	altSize, altStride uintptr
}{
	{"Foundation.URL", "10Foundation3URLV", 16, 16, 8, 24, 24},
	{"Foundation.Data", "10Foundation4DataV", 16, 16, 8, 0, 0},
	{"Foundation.UUID", "10Foundation4UUIDV", 16, 16, 1, 0, 0},
	{"Foundation.IndexPath", "10Foundation9IndexPathV", 17, 24, 8, 0, 0},
	{"Foundation.Decimal", "So9NSDecimala", 20, 20, 4, 0, 0},
	{"Foundation.URLComponents", "10Foundation13URLComponentsV", 154, 160, 8, 0, 0},
	{"Foundation.Measurement<UnitLength>", "10Foundation11MeasurementVySo12NSUnitLengthCG", 16, 16, 8, 0, 0},
	{"CryptoKit.SHA256.Digest", "9CryptoKit12SHA256DigestV", 32, 32, 8, 0, 0},
	{"CryptoKit.SHA512.Digest", "9CryptoKit12SHA512DigestV", 64, 64, 8, 0, 0},
	{"SwiftUI.EdgeInsets", "7SwiftUI10EdgeInsetsV", 32, 32, 8, 0, 0},
	{"SwiftUI.Alignment", "7SwiftUI9AlignmentV", 16, 16, 8, 0, 0},
	{"SwiftUI.UnitPoint", "7SwiftUI9UnitPointV", 16, 16, 8, 0, 0},
	{"SwiftUI.Color", "7SwiftUI5ColorV", 8, 8, 8, 0, 0},
	{"CoreGraphics.CGRect", "So6CGRectV", 32, 32, 8, 0, 0},
}

// frameworkOffsets are the stored-property offsets of multi-field resilient
// structs, in declaration order.
var frameworkOffsets = []struct {
	name    string
	mangled string
	fields  []string
	offsets []uintptr
}{
	{"SwiftUI.EdgeInsets", "7SwiftUI10EdgeInsetsV",
		[]string{"top", "leading", "bottom", "trailing"}, []uintptr{0, 8, 16, 24}},
	{"SwiftUI.UnitPoint", "7SwiftUI9UnitPointV",
		[]string{"x", "y"}, []uintptr{0, 8}},
	{"SwiftUI.Alignment", "7SwiftUI9AlignmentV",
		[]string{"horizontal", "vertical"}, []uintptr{0, 8}},
	{"SwiftUI.Angle", "7SwiftUI5AngleV",
		[]string{"radians"}, []uintptr{0}},
	{"CoreGraphics.CGRect", "So6CGRectV",
		[]string{"origin", "size"}, []uintptr{0, 16}},
	{"Swift.Range<Int>", "SnySiG",
		[]string{"lowerBound", "upperBound"}, []uintptr{0, 8}},
}

var frameworkLibraries = []string{
	"/usr/lib/swift/libswiftFoundation.dylib",
	"/System/Library/Frameworks/CryptoKit.framework/CryptoKit",
	"/System/Library/Frameworks/SwiftUI.framework/SwiftUI",
	"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
}

// frameworkNotAType is the negative control. Without it, a run in which the
// lookup silently answered for everything would be indistinguishable from one
// in which it answered correctly.
const frameworkNotAType = "yycXA"

func openFrameworks(t *testing.T) *swiftruntime.Runtime {
	t.Helper()
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	for _, lib := range frameworkLibraries {
		if err := rt.Load(lib); err != nil {
			t.Fatalf("Load %s: %v", lib, err)
		}
	}
	return rt
}

func TestFrameworkResilientStructLayout(t *testing.T) {
	rt := openFrameworks(t)

	for _, w := range frameworkLayouts {
		typ, err := rt.TypeByMangledName(w.mangled)
		if err != nil {
			t.Errorf("%s (%s): %v", w.name, w.mangled, err)
			continue
		}
		l := typ.Layout()
		matchPrimary := l.Size == w.size && l.Stride == w.stride && l.Alignment == w.align
		matchAlt := w.altSize != 0 && l.Size == w.altSize && l.Stride == w.altStride && l.Alignment == w.align
		if !matchPrimary && !matchAlt {
			t.Errorf("%s: size=%d stride=%d align=%d, want size=%d stride=%d align=%d",
				w.name, l.Size, l.Stride, l.Alignment, w.size, w.stride, w.align)
		}
	}

	if _, err := rt.TypeByMangledName(frameworkNotAType); err == nil {
		t.Fatalf("%q resolved; the lookup answers for manglings that name nothing, "+
			"so every layout above is unevidenced", frameworkNotAType)
	}
}

func TestFrameworkResilientStructFieldOffsets(t *testing.T) {
	rt := openFrameworks(t)

	for _, w := range frameworkOffsets {
		typ, err := rt.TypeByMangledName(w.mangled)
		if err != nil {
			t.Errorf("%s (%s): %v", w.name, w.mangled, err)
			continue
		}
		got, err := typ.FieldOffsets()
		if err != nil {
			t.Errorf("%s: FieldOffsets: %v", w.name, err)
			continue
		}
		if len(got) != len(w.offsets) {
			t.Errorf("%s: %d fields %v, want %d %v", w.name, len(got), got, len(w.offsets), w.offsets)
			continue
		}
		for i := range got {
			if got[i] != w.offsets[i] {
				t.Errorf("%s.%s: offset %d, want %d", w.name, w.fields[i], got[i], w.offsets[i])
			}
		}
	}
}
