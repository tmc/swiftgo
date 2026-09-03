//go:build darwin

package swiftmangle

import (
	"os"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
)

// TestForeignAliasAgainstSDK pins the alias table to the SDK's own export
// tables. Each want is a symbol read out of the framework's .tbd stub, and the
// image is asked for it as well, so the row fails if the alias resolves to the
// wrong type, the wrong module, or a spelling the shipped library does not
// export.
//
// Before the table, every row was refused with `type "Foundation.TimeInterval"
// needs a nominal kind` (159 accessor refusals in the 147-framework census,
// 73 TimeInterval and 86 CGFloat).
func TestForeignAliasAgainstSDK(t *testing.T) {
	tests := []struct {
		name  string
		image string
		prop  Property
		acc   Accessor
		want  string
	}{
		{
			name:  "TimeInterval getter of a struct",
			image: "/System/Library/Frameworks/CreateML.framework/CreateML",
			prop:  Property{Module: "CreateML", Nominal: "MLProgress", NominalKind: Struct, Name: "elapsedTime", Type: "Foundation.TimeInterval"},
			acc:   Get,
			want:  "$s8CreateML10MLProgressV11elapsedTimeSdvg",
		},
		{
			name:  "TimeInterval setter of a struct",
			image: "/System/Library/Frameworks/CreateML.framework/CreateML",
			prop:  Property{Module: "CreateML", Nominal: "MLProgress", NominalKind: Struct, Name: "elapsedTime", Type: "Foundation.TimeInterval"},
			acc:   Set,
			want:  "$s8CreateML10MLProgressV11elapsedTimeSdvs",
		},
		{
			name:  "TimeInterval getter of a struct nested in a class",
			image: "/System/Library/Frameworks/Network.framework/Network",
			prop: Property{Module: "Network", Nominal: "NWConnection.DataTransferReport", NominalKind: Struct, Name: "duration", Type: "Foundation.TimeInterval",
				TypeKinds: map[string]Nominal{"Network.NWConnection": Class, "Network.NWConnection.DataTransferReport": Struct}},
			acc:  Get,
			want: "$s7Network12NWConnectionC18DataTransferReportV8durationSdvg",
		},
		{
			name:  "CGFloat getter of a struct",
			image: "/System/Library/Frameworks/PencilKit.framework/PencilKit",
			prop:  Property{Module: "PencilKit", Nominal: "InkSmoothing", NominalKind: Struct, Name: "radius", Type: "CoreFoundation.CGFloat"},
			acc:   Get,
			want:  "$s9PencilKit12InkSmoothingV6radius12CoreGraphics7CGFloatVvg",
		},
		{
			name:  "CGFloat getter of a struct, CoreGraphics spelling",
			image: "/System/Library/Frameworks/PencilKit.framework/PencilKit",
			prop:  Property{Module: "PencilKit", Nominal: "InkSmoothing", NominalKind: Struct, Name: "radius", Type: "CoreGraphics.CGFloat"},
			acc:   Get,
			want:  "$s9PencilKit12InkSmoothingV6radius12CoreGraphics7CGFloatVvg",
		},
		{
			name:  "CGFloat getter of an enum nested in a struct",
			image: "/System/Library/Frameworks/PencilKit.framework/PencilKit",
			prop: Property{Module: "PencilKit", Nominal: "PKEraserTool.EraserType", NominalKind: Enum, Name: "defaultWidth", Type: "CoreFoundation.CGFloat",
				TypeKinds: map[string]Nominal{"PencilKit.PKEraserTool": Struct, "PencilKit.PKEraserTool.EraserType": Enum}},
			acc:  Get,
			want: "$s9PencilKit12PKEraserToolV10EraserTypeO12defaultWidth12CoreGraphics7CGFloatVvg",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MangleAccessor(tt.prop, tt.acc)
			if err != nil {
				t.Fatalf("MangleAccessor: %v", err)
			}
			if got != tt.want {
				t.Fatalf("MangleAccessor = %s, want %s", got, tt.want)
			}
			if _, err := os.Stat(tt.image); err != nil {
				fixture.Foreign(t, "%s image unavailable on this host: %v", tt.image, err)
			}
			h, err := dl.Dlopen(tt.image, dl.RTLD_LAZY)
			if err != nil {
				fixture.Foreign(t, "%s did not open on this host: %v", tt.image, err)
			}
			defer dl.Dlclose(h)
			if _, err := dl.Dlsym(h, got); err != nil {
				t.Fatalf("dlsym %s: %v", got, err)
			}
		})
	}
}

// TestForeignAliasIsNotAGuess is the control: a foreign type the table does
// not name is still refused for want of a kind, so the table admits exactly
// what it measured.
func TestForeignAliasIsNotAGuess(t *testing.T) {
	_, err := MangleAccessor(Property{Module: "CreateML", Nominal: "MLProgress", NominalKind: Struct, Name: "x", Type: "Foundation.Date"}, Get)
	if err == nil {
		t.Fatal("Foundation.Date mangled without a nominal kind")
	}
}
