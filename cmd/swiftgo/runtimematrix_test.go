package main

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/runtimematrix"
)

// TestBlockedMessageNamesTheRealBlocker proves the K<2 explanation both ways.
//
// The arm that matters is the second. For as long as only one host existed,
// "supply a second distinct arm64 macOS host" was both true and the correct
// next action, so nobody had reason to check it. When a second arm64 macOS
// host did arrive and its identity was recorded, K stayed at 0 -- K counts
// COMPLETE rows -- and the message went on asking for hardware that was by
// then sitting in the record directory. A blocked gate that misnames its own
// blocker is worse than one that says nothing, because it is followed.
func TestBlockedMessageNamesTheRealBlocker(t *testing.T) {
	host := func(version, build, hw string) *runtimematrix.Record {
		return &runtimematrix.Record{
			Status:         runtimematrix.StatusSkeleton,
			ProductVersion: version,
			Build:          build,
			Hardware:       hw,
		}
	}
	one := host("26.6.2", "25G83", "Mac16,6")
	two := host("27.0", "26A5416b", "Mac16,8")

	for _, tt := range []struct {
		name      string
		records   []*runtimematrix.Record
		wantHost  bool // asks for a second host
		wantHuman bool // asks for the physical observations
	}{
		{
			name:     "one host on record asks for a second",
			records:  []*runtimematrix.Record{one},
			wantHost: true,
		},
		{
			name:      "two distinct hosts stop asking for hardware",
			records:   []*runtimematrix.Record{one, two},
			wantHuman: true,
		},
		{
			// Two files, one machine. RowKey is version+build+hardware,
			// so measuring the same host twice must not read as two.
			name:     "the same host recorded twice is still one host",
			records:  []*runtimematrix.Record{one, host("26.6.2", "25G83", "Mac16,6")},
			wantHost: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := blockedMessage(0, tt.records)
			asksHost := strings.Contains(got, "supply a second distinct arm64 macOS host")
			asksHuman := strings.Contains(got, "physical counter observations")
			if asksHost != tt.wantHost {
				t.Errorf("asks for a second host = %v, want %v\nmessage: %s", asksHost, tt.wantHost, got)
			}
			if asksHuman != tt.wantHuman {
				t.Errorf("asks for physical observations = %v, want %v\nmessage: %s", asksHuman, tt.wantHuman, got)
			}
		})
	}
}
