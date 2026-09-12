//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"testing"
)

func TestS1GeneratedCallPlanTeeth(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	// Default the sibling to the checkout beside this one, but never override an
	// operator who named a different one. This test spawns go test ./swiftui/ in
	// a mutated copy, and the child resolves the oracle from this variable, so
	// hardcoding it here silently discarded a -SWIFTUI_SIBLING_REPO pointed at a
	// clean clone and sent the run at the default checkout instead. That is
	// invisible while the default happens to be clean: the run passes, for the
	// wrong tree.
	if os.Getenv("SWIFTUI_SIBLING_REPO") == "" {
		t.Setenv("SWIFTUI_SIBLING_REPO", filepath.Join(filepath.Dir(root), "swiftui"))
	}
	runTreeMutationTeeth(t, "./swiftui/", []treeMutation{
		{
			name: "the bold and italic modifier symbols are swapped",
			file: "swiftui/callplans.gen.go",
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
			file: "swiftui/callplans.gen.go",
			gate: "TestS1GenericOrderGate",
			old: `Descriptor:   s1DescriptorModifierForeground,
	Hidden:       []string{"receiver-metadata", "style-metadata", "receiver-witness", "style-witness"}`,
			new: `Descriptor:   s1DescriptorModifierForeground,
	Hidden:       []string{"receiver-metadata", "receiver-witness", "style-metadata", "style-witness"}`,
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
