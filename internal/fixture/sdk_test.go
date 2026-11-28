package fixture

import (
	"reflect"
	"testing"
)

// Synthetic SDK roots. rankSDKs is a pure function over paths, so the
// preference can be tested without depending on what this host has installed:
// a ranking exercised only by the local Xcode layout is not tested at all.
// DEV really does carry all five of these Xcode bundles at once.
const (
	devStable  = "/Applications/Xcode.app/Contents/Developer"
	sdkStable  = devStable + "/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk"
	sdkStable2 = devStable + "/Platforms/MacOSX.platform/Developer/SDKs/MacOSX26.5.sdk"
	sdkBeta    = "/Applications/Xcode-beta.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk"
	sdkOld     = "/Applications/Xcode-old.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk"
	sdkRC      = "/Applications/Xcode-rc.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk"
	sdkTools   = "/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk"
)

func TestRankSDKs(t *testing.T) {
	tests := []struct {
		name       string
		candidates []string
		prefer     string
		active     string
		want       []string
	}{{
		// The defect this ranking exists to fix: filepath.Glob returns
		// "Xcode-beta.app" before "Xcode.app" because '-' sorts below '.',
		// so discovery order alone hands the suite a prerelease SDK.
		name:       "stable beats beta despite discovery order",
		candidates: []string{sdkBeta, sdkStable},
		want:       []string{sdkStable, sdkBeta},
	}, {
		// The second defect, found only after fixing the first: excluding
		// betas still left Xcode-old.app winning on alphabetical order.
		name:       "stable beats every prerelease and superseded bundle",
		candidates: []string{sdkBeta, sdkOld, sdkRC, sdkStable},
		want:       []string{sdkStable, sdkBeta, sdkOld, sdkRC},
	}, {
		name:       "active toolchain beats another shipping SDK",
		candidates: []string{sdkTools, sdkStable},
		active:     devStable,
		want:       []string{sdkStable, sdkTools},
	}, {
		// Without the active hint, CommandLineTools would win a tie only by
		// discovery order; with it, the compiler's own SDK is chosen.
		name:       "active toolchain beats discovery order",
		candidates: []string{sdkTools, sdkStable2},
		active:     devStable,
		want:       []string{sdkStable2, sdkTools},
	}, {
		name:       "prerelease is still used when it is all there is",
		candidates: []string{sdkBeta},
		want:       []string{sdkBeta},
	}, {
		name:       "override wins over the active toolchain",
		candidates: []string{sdkStable, sdkBeta},
		prefer:     "Xcode-beta",
		active:     devStable,
		want:       []string{sdkBeta, sdkStable},
	}, {
		name:       "override by full path",
		candidates: []string{sdkStable, sdkBeta, sdkTools},
		prefer:     sdkTools,
		want:       []string{sdkTools, sdkStable, sdkBeta},
	}, {
		name:       "override matching nothing falls back to the normal order",
		candidates: []string{sdkBeta, sdkStable},
		prefer:     "/no/such/sdk",
		want:       []string{sdkStable, sdkBeta},
	}, {
		name:       "discovery order breaks ties among equal SDKs",
		candidates: []string{sdkStable, sdkTools},
		want:       []string{sdkStable, sdkTools},
	}, {
		name:       "empty input",
		candidates: nil,
		want:       nil,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rankSDKs(tt.candidates, tt.prefer, tt.active)
			if len(got) == 0 && len(tt.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("rankSDKs(%v, %q, %q):\n got %v\nwant %v", tt.candidates, tt.prefer, tt.active, got, tt.want)
			}
		})
	}
}

// TestRankSDKsIgnoresInputOrder checks that the winner does not depend on the
// order candidates arrive in, since filepath.Glob's order is not a contract.
func TestRankSDKsIgnoresInputOrder(t *testing.T) {
	for _, in := range [][]string{
		{sdkBeta, sdkOld, sdkStable, sdkRC},
		{sdkStable, sdkBeta, sdkRC, sdkOld},
		{sdkRC, sdkStable, sdkOld, sdkBeta},
	} {
		if got := rankSDKs(in, "", ""); got[0] != sdkStable {
			t.Errorf("rankSDKs(%v)[0] = %q, want the shipping SDK %q", in, got[0], sdkStable)
		}
	}
}

func TestIsPrereleaseSDK(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{sdkStable, false},
		{sdkStable2, false},
		{sdkTools, false},
		{sdkBeta, true},
		{sdkOld, true},
		{sdkRC, true},
	}
	for _, tt := range tests {
		if got := isPrereleaseSDK(tt.path); got != tt.want {
			t.Errorf("isPrereleaseSDK(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}
