package main

import "testing"

// TestSuffixPatternsHideOnlySuffixes proves the exclusion list both ways.
//
// The arm that matters is the second: an exclusion mechanism that over-matches
// hides citations, and a hidden citation is worse than a reported one because
// the reported one gets looked at. Every entry must be a suffix nobody could
// mistake for a file, and every real filename that merely resembles one must
// still be reported.
func TestSuffixPatternsHideOnlySuffixes(t *testing.T) {
	for _, want := range []string{
		"_arm64.go", "_darwin.go", "_darwin_test.go", "_test.go", ".gen.go", ".gen_test.go",
	} {
		if !suffixPatterns[want] {
			t.Errorf("%q is not listed; the six prose suffixes must all be excluded", want)
		}
	}

	// Real files that start with "_" or "." and must NOT be swallowed. The
	// first was carried under a leading underscore for part of a day; the
	// second is an ordinary dotfile name cited by g2m-manifests.
	for _, real := range []string{
		"_tmp__yield-chain__ck__cryptokit.go",
		".swiftgen-commit.json",
		"_tmp__claude-tmp__survey__main.go",
	} {
		if suffixPatterns[real] {
			t.Errorf("%q is a real file name and must stay reported, not excluded", real)
		}
	}

	// The list must not grow into a pattern by accident.
	if len(suffixPatterns) != 6 {
		t.Errorf("suffixPatterns has %d entries, want 6; every addition is a decision to hide a citation and belongs in a reviewed diff", len(suffixPatterns))
	}
}
