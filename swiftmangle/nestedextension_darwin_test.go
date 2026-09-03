//go:build darwin

package swiftmangle

import (
	"os"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
)

// TestNestedExtensionReceiverPath pins the receiver path swiftinterface now
// hands the mangler for the two nested-extension shapes admitted on
// 2026-09-02: an enum declared in a same-module extension of a top-level
// nominal, and a nominal declared in a same-module extension of a nested
// nominal (`extension M.Outer.Inner { ... }`). Swift mangles a nominal
// declared in an extension of its own module exactly as one declared in the
// parent's body, so the receiver path is the parent chain and nothing marks
// the extension. Each want is a symbol read from the framework's .tbd stub and
// each is asked of the shipped image.
func TestNestedExtensionReceiverPath(t *testing.T) {
	tests := []struct {
		name  string
		image string
		prop  Property
		acc   Accessor
		want  string
	}{
		{
			name:  "enum declared in an extension of a top-level struct",
			image: "/System/Library/Frameworks/CoreML.framework/CoreML",
			prop: Property{Module: "CoreML", Nominal: "MLTensor.ResizeMethod", NominalKind: Enum, Name: "hashValue", Type: "Swift.Int",
				TypeKinds: map[string]Nominal{"CoreML.MLTensor": Struct, "CoreML.MLTensor.ResizeMethod": Enum}},
			acc:  Get,
			want: "$s6CoreML8MLTensorV12ResizeMethodO9hashValueSivg",
		},
		{
			name:  "enum declared in an extension of a top-level struct, second module",
			image: "/System/Library/Frameworks/CreateML.framework/CreateML",
			prop: Property{Module: "CreateML", Nominal: "MLRecommender.SimilarityType", NominalKind: Enum, Name: "hashValue", Type: "Swift.Int",
				TypeKinds: map[string]Nominal{"CreateML.MLRecommender": Struct, "CreateML.MLRecommender.SimilarityType": Enum}},
			acc:  Get,
			want: "$s8CreateML13MLRecommenderV14SimilarityTypeO9hashValueSivg",
		},
		{
			name:  "struct declared in an extension of a nested struct",
			image: "/System/Library/Frameworks/CreateML.framework/CreateML",
			prop: Property{Module: "CreateML", Nominal: "MLDataTable.Row.Values", NominalKind: Struct, Name: "startIndex", Type: "Swift.Int",
				TypeKinds: map[string]Nominal{"CreateML.MLDataTable": Struct, "CreateML.MLDataTable.Row": Struct, "CreateML.MLDataTable.Row.Values": Struct}},
			acc:  Get,
			want: "$s8CreateML11MLDataTableV3RowV6ValuesV10startIndexSivg",
		},
		{
			name:  "enum declared in an extension of a nested struct, word substituted",
			image: "/System/Library/Frameworks/CreateML.framework/CreateML",
			prop: Property{Module: "CreateML", Nominal: "MLSoundClassifier.ModelParameters.ClassifierType", NominalKind: Enum, Name: "description", Type: "Swift.String",
				TypeKinds: map[string]Nominal{"CreateML.MLSoundClassifier": Struct, "CreateML.MLSoundClassifier.ModelParameters": Struct, "CreateML.MLSoundClassifier.ModelParameters.ClassifierType": Enum}},
			acc:  Get,
			want: "$s8CreateML17MLSoundClassifierV15ModelParametersV0D4TypeO11descriptionSSvg",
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
