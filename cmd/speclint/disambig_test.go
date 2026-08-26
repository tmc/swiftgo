package main

import "testing"

// TestSoleCandidateNamedBy proves the disambiguator both ways in one run.
//
// The arm that matters is "two candidates answer to the record": a mechanism
// that resolves an ambiguous citation can hide it, and hiding one is worse
// than leaving it visible. An ambiguous citation is reported and looked at; a
// wrongly-resolved one is counted as evidence and never looked at again.
func TestSoleCandidateNamedBy(t *testing.T) {
	candidates := []string{
		"internal/coreaidelegates/conformance.json",
		"internal/cryptokit/conformance.json",
		"swiftgen/testdata/gen1245458277/conformance.json",
	}
	for _, tt := range []struct {
		name string
		spec string
		want string
	}{
		{
			name: "record names exactly one candidate's directory",
			spec: "docs/specs/k2-cryptokit-incremental-2026-08-18.md",
			want: "internal/cryptokit/conformance.json",
		},
		{
			name: "record names none of them stays ambiguous",
			spec: "docs/specs/release-gate-topology-2026-08-16.md",
			want: "",
		},
		{
			name: "record names two candidates stays ambiguous",
			spec: "docs/specs/cryptokit-and-coreaidelegates-2026-08-20.md",
			want: "",
		},
		{
			name: "short components do not match everything",
			spec: "docs/specs/gen-report-2026-08-20.md",
			want: "",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := soleCandidateNamedBy(tt.spec, candidates); got != tt.want {
				t.Errorf("soleCandidateNamedBy(%q) = %q, want %q", tt.spec, got, tt.want)
			}
		})
	}
}
