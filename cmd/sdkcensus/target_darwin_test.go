package main

import (
	"strings"
	"testing"
)

// introducedLaterPrefix is the refusal a declaration carries when the SDK
// says it exists but the deployment target the census classifies against
// predates it. Such a row is not unbindable: it is refused by a knob.
const introducedLaterPrefix = "unavailable: introduced in macOS "

// TestDeploymentTargetAdmitsIntroducedLater holds -target to being a real
// knob and not a recorded string. It runs the census over one framework at
// two targets and asserts that raising the target empties the
// introduced-later refusal without refusing anything the lower target
// accepted.
//
// ClassKitUI is the framework because it is small (19 declarations) and
// carries the shape: at macOS 26.0 it accepts nothing and 9 of its rows are
// introduced later, and every one of those 9 is present in the 26.5 SDK this
// census reads. A framework with no introduced-later row would make this
// test pass by having nothing to move, so the count is asserted before the
// move is.
func TestDeploymentTargetAdmitsIntroducedLater(t *testing.T) {
	const module = "ClassKitUI"

	low, err := censusRun{Target: defaultTarget, Only: module}.census()
	if err != nil {
		t.Fatalf("census at %s: %v", defaultTarget, err)
	}
	high, err := censusRun{Target: "26.5", Only: module}.census()
	if err != nil {
		t.Fatalf("census at 26.5: %v", err)
	}

	// Vacuity guards. A run that parsed nothing reports zero of everything
	// and would otherwise satisfy every assertion below.
	if low.TotalFrameworks != 1 || high.TotalFrameworks != 1 {
		t.Fatalf("walked %d and %d frameworks, want 1 each: -only did not select %s", low.TotalFrameworks, high.TotalFrameworks, module)
	}
	if low.TotalDecls == 0 || low.TotalDecls != high.TotalDecls {
		t.Fatalf("%s has %d declarations at %s and %d at 26.5; the target must not change the population",
			module, low.TotalDecls, defaultTarget, high.TotalDecls)
	}
	if low.Target != defaultTarget || high.Target != "26.5" {
		t.Fatalf("summary records targets %q and %q, want %q and 26.5: the flag is not reaching the generator",
			low.Target, high.Target, defaultTarget)
	}

	nLow, nHigh := countIntroducedLater(low), countIntroducedLater(high)
	if nLow == 0 {
		t.Fatalf("%s has 0 introduced-later refusals at macOS %s: there is nothing for the target to move, and this test proves nothing",
			module, defaultTarget)
	}
	if nHigh != 0 {
		t.Errorf("%s still has %d introduced-later refusals at macOS 26.5, want 0 (had %d at %s)", module, nHigh, nLow, defaultTarget)
	}
	if high.Accepted <= low.Accepted {
		t.Errorf("%s accepted %d at macOS %s and %d at 26.5; raising the target past %d introduced-later rows accepted nothing",
			module, low.Accepted, defaultTarget, high.Accepted, nLow)
	}
	if high.Refused >= low.Refused {
		t.Errorf("%s refused %d at macOS %s and %d at 26.5, want fewer", module, low.Refused, defaultTarget, high.Refused)
	}
	t.Logf("%s: %d declarations; accepted %d -> %d, refused %d -> %d, introduced-later %d -> %d",
		module, low.TotalDecls, low.Accepted, high.Accepted, low.Refused, high.Refused, nLow, nHigh)
}

func countIntroducedLater(s Summary) int {
	n := 0
	for reason, count := range s.Refusals {
		if strings.HasPrefix(reason, introducedLaterPrefix) {
			n += count
		}
	}
	return n
}
