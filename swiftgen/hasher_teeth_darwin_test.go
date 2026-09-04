//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestHasherIntoMutationTeeth disables each step of the hash(into:) binding
// in a copy of the tree and requires the gate that guards it to go red.
//
// The differential gate runs the generated TestHashIntoDifferential in two
// regimes; the "finalize skipped" and "init skipped" arms make the Go side
// answer something other than Hasher.finalize() of a Hasher.init() state, so
// the deterministic regime, where Go and Swift must agree, goes red. The
// "storage too small" arm shrinks the generator's Hasher storage below the
// measured MemoryLayout<Hasher>.size, which TestHasherStorageMeasured reads
// from the fixture.
func TestHasherIntoMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftgen/", []treeMutation{
		{
			name: "the hash(into:) finalize call is skipped",
			file: "swiftgen/hasher.go",
			gate: "TestHasherIntoDifferential",
			old:  `"\tresult, err := %s.Execute(v.lib.%s, hasherAddr, 0, nil)\n"`,
			new:  `"\tresult, err := swiftcall.Result{R1: (*hasher)[0]}, error(nil)\n\t_, _ = %s, v.lib.%s\n"`,
		},
		{
			name: "the hash(into:) Hasher.init call is skipped",
			file: "swiftgen/hasher.go",
			gate: "TestHasherIntoDifferential",
			old:  `"\tif _, err := %s.Execute(v.lib.%s, 0, hasherAddr, nil); err != nil { return 0, err }\n"`,
			new:  `"\t_, _ = %s, v.lib.%s\n"`,
		},
		{
			name: "the Hasher storage is smaller than MemoryLayout<Hasher>.size",
			file: "swiftgen/hasher.go",
			gate: "TestHasherStorageMeasured",
			old:  "hasherStorageWords = 9",
			new:  "hasherStorageWords = 1",
		},
	})
}
