//go:build darwin && swiftgenmutation

package swiftgen

import (
	"path/filepath"
	"testing"
)

func TestS1GeneratedCallPlanTeeth(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SWIFTUI_SIBLING_REPO", filepath.Join(filepath.Dir(root), "swiftui"))
	runTreeMutationTeeth(t, "./swiftui/", []treeMutation{
		{
			name: "the bold and italic modifier symbols are swapped",
			file: "swiftui/s1_callplans_gen.go",
			gate: "TestS1ModifierSymbolsGate",
			old: "const s1SymbolModifierBold = \"$s7SwiftUI4ViewPAAE4boldyQrSbF\"\n" +
				"const s1DescriptorModifierBold = \"$s7SwiftUI4ViewPAAE4boldyQrSbFQOMQ\"\n" +
				"const s1SymbolModifierItalic = \"$s7SwiftUI4ViewPAAE6italicyQrSbF\"",
			new: "const s1SymbolModifierBold = \"$s7SwiftUI4ViewPAAE6italicyQrSbF\"\n" +
				"const s1DescriptorModifierBold = \"$s7SwiftUI4ViewPAAE4boldyQrSbFQOMQ\"\n" +
				"const s1SymbolModifierItalic = \"$s7SwiftUI4ViewPAAE4boldyQrSbF\"",
		},
		{
			name: "foreground generic metadata precedes the receiver witness",
			file: "swiftui/s1_callplans_gen.go",
			gate: "TestS1GenericOrderGate",
			old:  `Hidden:       []string{"receiver-metadata", "style-metadata", "receiver-witness", "style-witness"}`,
			new:  `Hidden:       []string{"receiver-metadata", "receiver-witness", "style-metadata", "style-witness"}`,
		},
		{
			name: "the shadow color temporary is not destroyed",
			file: "swiftui/swiftui_darwin_arm64.go",
			gate: "TestS1DestroyGate",
			old:  "\tdefer color.Destroy()\n\treturn v.modify(\"shadow\"",
			new:  "\treturn v.modify(\"shadow\"",
		},
	})
}
