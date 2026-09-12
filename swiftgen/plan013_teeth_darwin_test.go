//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

func TestPlan013LWCRMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftgen/", []treeMutation{
		{
			name: "the receiver Int64 lowering is removed",
			file: "swiftgen/bind_member.go",
			gate: "TestPlan013LWCRRoundTrip",
			old:  "return \"int64\", true",
			new:  "return \"\", false",
		},
	})
}
