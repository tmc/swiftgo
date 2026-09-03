//go:build darwin && arm64

package swiftgen

import (
	"testing"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftruntime"
)

// TestGroup1AlignmentTypeLayouts pins the value-witness layout of the six
// SwiftUI geometry types Group 1 binds. The layouts are the oracle for the
// return-register class the generator must plan, so a change to any of them
// invalidates the plan rather than merely shifting a number:
//
//	8 bytes  → returned whole in x0
//	16 bytes → returned in x0 and x1
//	24 bytes → returned indirectly through the x8 buffer
//
// The wants below were measured against the macOS SDK's live SwiftUICore on
// 2026-09-02. They are not derived from anything swiftgen computes; if the SDK
// moves a size, this test goes red before the differential tests do and names
// the type that moved.
func TestGroup1AlignmentTypeLayouts(t *testing.T) {
	// SwiftUICore must be mapped before its metadata accessors resolve.
	coreHandle, err := dl.Dlopen("/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore", dl.RTLD_LAZY|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("open SwiftUICore: %v", err)
	}
	defer dl.Dlclose(coreHandle)

	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("open swift runtime: %v", err)
	}
	defer rt.Close()

	tests := []struct {
		name     string
		accessor string
		size     uintptr
		stride   uintptr
		align    uintptr
	}{
		{"UnitPoint", "$s7SwiftUI9UnitPointVMa", 16, 16, 8},
		{"HorizontalAlignment", "$s7SwiftUI19HorizontalAlignmentVMa", 8, 8, 8},
		{"VerticalAlignment", "$s7SwiftUI17VerticalAlignmentVMa", 8, 8, 8},
		{"DepthAlignment", "$s7SwiftUI14DepthAlignmentVMa", 8, 8, 8},
		{"Alignment", "$s7SwiftUI9AlignmentVMa", 16, 16, 8},
		{"Alignment3D", "$s7SwiftUI11Alignment3DVMa", 24, 24, 8},
	}

	for _, tt := range tests {
		sym, err := dl.Dlsym(coreHandle, tt.accessor)
		if err != nil {
			t.Errorf("%s: dlsym %s: %v", tt.name, tt.accessor, err)
			continue
		}
		var accessor func(uintptr) uintptr
		purego.RegisterFunc(&accessor, sym)
		meta := accessor(0)
		if meta == 0 {
			t.Errorf("%s: metadata accessor returned nil", tt.name)
			continue
		}
		typ, err := rt.TypeFromPointer(meta)
		if err != nil {
			t.Errorf("%s: metadata %#x: %v", tt.name, meta, err)
			continue
		}
		got := typ.Layout()
		if got.Size != tt.size || got.Stride != tt.stride || got.Alignment != tt.align {
			t.Errorf("%s layout = size %d stride %d align %d, want size %d stride %d align %d",
				tt.name, got.Size, got.Stride, got.Alignment, tt.size, tt.stride, tt.align)
		}
		// Every Group 1 type is a plain aggregate of trivial scalars. A type
		// that stopped being trivial or bitwise-takable could no longer be
		// returned in registers at all, whatever its size says.
		if !got.Trivial || !got.BitwiseTakable || !got.Inline {
			t.Errorf("%s: trivial=%v bitwiseTakable=%v inline=%v, want all true",
				tt.name, got.Trivial, got.BitwiseTakable, got.Inline)
		}
	}
}
