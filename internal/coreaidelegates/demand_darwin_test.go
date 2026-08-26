package coreaidelegates

import (
	"os"
	"testing"
)

// requireCoreAIHost routes CoreAI host-availability skips through the demand
// variable, mirroring SWIFTUI_ORACLE_REQUIRED in internal/census.
//
// COREAI_ORACLE_REQUIRED=1 turns every skip into a failure naming what is
// missing: a release-candidate run must be able to assert that these gates
// actually executed rather than silently declining. Without the variable the
// skips remain — this host has no CoreAIDelegates framework, and that is an
// honest environment fact, not a pass.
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
	if os.Getenv("COREAI_ORACLE_REQUIRED") == "1" {
		t.Fatalf("COREAI_ORACLE_REQUIRED=1: "+format, args...)
	}
	t.Skipf(format, args...)
}
