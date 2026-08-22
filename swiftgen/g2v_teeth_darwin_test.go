//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestG2VersionMutationTeeth are the teeth over G2's version half.
//
// Three mutations, and the second is the one the coordinator asked for by
// name: a check that refuses everything satisfies "a host below the minimum is
// refused" while breaking every host, so the gate must be red under it too.
//
// The third is the ordering. Emitting the check AFTER the image is loaded
// leaves a generated Open that still returns an error on an old host, and a
// gate that grepped for the call would stay green -- the image and every
// symbol would already have been resolved by then, which is the work the check
// exists to precede.
func TestG2VersionMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftcall/", []treeMutation{
		{
			// Delete the comparison. Everything else about the check
			// stays: the host is still read, the versions are still
			// parsed, the error is still spelled out in the source.
			name: "the host is read and never compared with the recorded target",
			file: "swiftcall/minimumos_darwin.go",
			gate: "TestRequireMacOSComparesBothDirections",
			old:  "\tif compareMacOSVersion(got, want) < 0 {",
			new:  "\tif false && compareMacOSVersion(got, want) < 0 {",
		},
		{
			// Refuse everything. The refusing direction alone cannot
			// tell this from a working check.
			name: "every host is refused, whatever the recorded target",
			file: "swiftcall/minimumos_darwin.go",
			gate: "TestRequireMacOSComparesBothDirections",
			old:  "\tif compareMacOSVersion(got, want) < 0 {",
			new:  "\tif compareMacOSVersion(got, want) <= 0 || true {",
		},
	})
	// The ordering tooth lands on the COMMITTED generated file, because that
	// is what this gate reads and what a caller compiles. The emitter is tied
	// to it from the other side: TestCommittedOutputIsCurrent requires the
	// committed bytes to be exactly what the generator emits now, so an
	// emitter that stopped emitting the check, or emitted it after the load,
	// reaches this gate as soon as the package is regenerated.
	runTreeMutationTeeth(t, "./swiftgen/", []treeMutation{
		{
			name: "the generated Open checks the host after it has loaded the image",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestGeneratedOpenChecksTheHostBeforeLoading",
			old: "\tif err := swiftcall.RequireMacOS(minimumMacOS); err != nil {\n" +
				"\t\treturn nil, fmt.Errorf(\"cryptokit: open: %w\", err)\n\t}\n" +
				"\timage, err := swiftcall.Open(path)\n",
			new: "\timage, err := swiftcall.Open(path)\n" +
				"\tif err := swiftcall.RequireMacOS(minimumMacOS); err != nil {\n" +
				"\t\treturn nil, fmt.Errorf(\"cryptokit: open: %w\", err)\n\t}\n",
		},
	})
}
