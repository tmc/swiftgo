package coreaidelegates

import (
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// requireCoreAIHost records that these tests describe a framework this host
// does not provide. Strictness cannot make a foreign framework evaluable.
//
// SCOPE EXCLUSION (dated 2026-08-25, records F2923D7E): the 11 CoreAI-host
// skips across f0_gate/f1_gate/verify are excluded from coverage counts until
// a host WITH /System/Library/SubFrameworks/CoreAIDelegates.framework is
// reachable. Named falsifier for revisiting: any of (a) an Apple host or CI
// image shipping that framework, (b) the MacOSX27.0.sdk interface + image
// arriving for coreaidelegates regeneration (which would also lift the G2
// named exemption), or (c) a user direction re-scoping F0/F1 CoreAI arms.
func requireCoreAIHost(t *testing.T, format string, args ...any) {
	t.Helper()
	fixture.Foreign(t, format, args...)
}
