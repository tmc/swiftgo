//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestG1SDKDeterminismMutationTeeth makes the parser order-dependent and
// requires the determinism gate to see it.
//
// The mutation routes the parsed declarations through a Go map on the way out
// of ParseModuleFile. Go randomizes map iteration per range, so the same bytes
// parsed twice come back in two orders, which is exactly the defect the row's
// word "deterministically" names. It builds, it loses no declaration and
// changes no fact -- a count of declarations, a set comparison, or a check
// that every expected name is present all stay green under it. Only the
// element-wise comparison between two runs sees it.
//
// The gate this reddens lives in this package, and the mutation lands in
// another (swiftinterface). That is deliberate: the property belongs to the
// parser and the measurement belongs where the selection manifest is.
func TestG1SDKDeterminismMutationTeeth(t *testing.T) {
	// A skip is not evidence. The gate skips when this host carries no SDK
	// with the pinned build, and a skipped gate passes, which the tooth
	// would report as "still passed, so it has no teeth" -- a true
	// statement about a gate that never ran. Resolve the SDK here first so
	// the failure names the real reason.
	man := readSelectionManifestFile(t, selectionManifestPath)
	if _, err := resolveSelectionSDK(man); err != nil {
		t.Fatalf("the pinned SDK is unavailable (%v), so the gate below would skip and a skip is not evidence", err)
	}

	runTreeMutationTeeth(t, "./swiftgen/", []treeMutation{
		{
			name: "the parser returns its declarations in map iteration order",
			file: "swiftinterface/swiftinterface.go",
			gate: "TestG1SelectedSDKInputsParseDeterministically",
			old:  "\tparsed, err := Parse(f, module)\n\tif err != nil {\n\t\treturn nil, err\n\t}\n\tif parsed.Grammar.Fallback != \"\" {",
			new: "\tparsed, err := Parse(f, module)\n\tif err != nil {\n\t\treturn nil, err\n\t}\n" +
				"\tbyIndex := make(map[int]Decl, len(parsed.Decls))\n" +
				"\tfor i, d := range parsed.Decls {\n\t\tbyIndex[i] = d\n\t}\n" +
				"\treordered := make([]Decl, 0, len(byIndex))\n" +
				"\tfor _, d := range byIndex {\n\t\treordered = append(reordered, d)\n\t}\n" +
				"\tparsed.Decls = reordered\n" +
				"\tif parsed.Grammar.Fallback != \"\" {",
		},
	})
}
