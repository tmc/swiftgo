package gateledger

import "testing"

// TestStampPlantedPositives proves the freshness-stamp guard fires on demand,
// both arms: a bogus commit hash is RED, a current commit hash is GREEN.
func TestStampPlantedPositives(t *testing.T) {
	head, err := HeadCommit()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		reason  string
		wantRed bool
	}{
		{"bogus stamp", "[verified banana-not-a-commit]", true},
		{"ancient stamp (pre-dates repo)", "[verified 0000000]", true},
		{"current stamp", "[verified " + head[:7] + "]", false},
	}
	for _, tc := range cases {
		commit := ""
		start := index(tc.reason, "[verified ")
		if start >= 0 {
			s := tc.reason[start+len("[verified "):]
			end := index(s, "]")
			if end >= 0 {
				commit = s[:end]
			}
		}
		full, rerr := ResolveCommit(commit)
		gotRed := rerr != nil || !IsAncestor(full, head)
		if gotRed != tc.wantRed {
			t.Errorf("%s: gotRed=%v want %v (commit=%q resolveErr=%v)", tc.name, gotRed, tc.wantRed, commit, rerr)
		}
	}
}

func index(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
