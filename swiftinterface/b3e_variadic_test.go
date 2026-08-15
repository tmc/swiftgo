package swiftinterface

import (
	"strings"
	"testing"
)

// TestB3eVariadicVerdicts states what a variadic parameter is worth at the
// interface layer after B3e, verdict and reason together.
//
// The reason matters as much as the verdict here. Before B3e every variadic
// was refused with one sentence about the ellipsis, which said nothing about
// what would unblock it. Swift passes a variadic as an Array, so the element
// is what decides, and a refusal that names the element says which measurement
// is missing.
func TestB3eVariadicVerdicts(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		want       Verdict
		wantReason string
	}{
		{
			name:       "Int is a measured element",
			input:      "public func sum(_ xs: Swift.Int...) -> Swift.Int",
			want:       VerdictDirect,
			wantReason: "direct call",
		},
		{
			name:       "a labelled variadic is the same shape",
			input:      "public func sum(values xs: Swift.Double...) -> Swift.Double",
			want:       VerdictDirect,
			wantReason: "direct call",
		},
		{
			name:       "a variadic between two scalars is the same shape",
			input:      "public func mix(_ a: Swift.Int, _ xs: Swift.Int..., tail b: Swift.Int) -> Swift.Int",
			want:       VerdictDirect,
			wantReason: "direct call",
		},
		{
			name:       "UInt8 is not a measured element",
			input:      "public func append(_ midiBytes: Swift.UInt8...) -> Swift.Int",
			want:       VerdictUnmeasured,
			wantReason: "unmeasured: variadic of Swift.UInt8, which Swift passes as an Array: Array of Swift.UInt8 parameter; the measured elements are Int, Int64, Double and Float",
		},
		{
			name:       "String carries its own storage",
			input:      "public func join(_ parts: Swift.String...) -> Swift.Int",
			want:       VerdictUnmeasured,
			wantReason: "unmeasured: variadic of Swift.String, which Swift passes as an Array: Array of String parameter",
		},
		{
			name:       "an Array element is itself a buffer",
			input:      "public func flatten(_ rows: [Swift.Int]...) -> Swift.Int",
			want:       VerdictUnmeasured,
			wantReason: "unmeasured: variadic of [Swift.Int], which Swift passes as an Array: Array of Array parameter",
		},
		{
			name:       "a nominal element has no ABI stride",
			input:      "public func appendAll(_ times: CoreMedia.CMTime...) -> Swift.Int",
			want:       VerdictUnmeasured,
			wantReason: "unmeasured: variadic of CoreMedia.CMTime, which Swift passes as an Array: array of the nominal CoreMedia.CMTime: its element stride is not part of its ABI",
		},
		{
			name:       "an existential element is not a value this builds",
			input:      "public func log(_ args: any Swift.CVarArg...) -> Swift.Int",
			want:       VerdictUnmeasured,
			wantReason: "unmeasured: variadic of any Swift.CVarArg, which Swift passes as an Array: Array parameter",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader(tt.input+"\n"), "Corpus")
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if len(parsed.Decls) != 1 {
				t.Fatalf("Parse produced %d decls, want 1", len(parsed.Decls))
			}
			d := &parsed.Decls[0]
			Classify(d, 0)
			if d.Verdict != tt.want {
				t.Fatalf("verdict %q (%s), want %q", d.Verdict, d.Reason, tt.want)
			}
			if d.Reason != tt.wantReason {
				t.Errorf("reason %q,\n    want %q", d.Reason, tt.wantReason)
			}
		})
	}
}
