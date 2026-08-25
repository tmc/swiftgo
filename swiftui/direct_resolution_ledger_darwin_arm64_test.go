package swiftui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDirectResolutionLedger pins the SECOND ledger: identities resolved and
// invoked WITHOUT executeS1 (direct rt.Symbol/TypeByMangledName/
// ProtocolBySymbol sites in planner-free code). b4104d4 requires this ledger
// to travel with the planner ledger (callplans.json 57/25) — neither number
// may be reported without the other.
//
// What makes it go red:
//   - a direct-resolution identity string disappears from its anchored file
//     (dropped call) — content-checked, not count-only;
//   - a NEW rt.* resolution site appears in a ledgered file without the
//     manifest being updated (count mismatch, both directions);
//   - a ledgered operation name vanishes from operations.json (cross-ledger
//     join drift).
//
// Untagged: reads source files and JSON only; no runtime, no window.
func TestDirectResolutionLedger(t *testing.T) {
	const manifestPath = "../internal/swiftuiprobe/testdata/v2/direct_resolution.json"
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var man struct {
		Files map[string]struct {
			TotalRTSites int      `json:"total_rt_sites"`
			Identities   []string `json:"identities"`
			Operation    string   `json:"operation"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &man); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}

	opRaw, err := os.ReadFile(filepath.Join("..", "internal", "swiftuiprobe", "testdata", "v2", "operations.json"))
	if err != nil {
		t.Fatalf("read operations.json: %v", err)
	}
	plRaw, err := os.ReadFile(filepath.Join("..", "internal", "swiftuiprobe", "testdata", "s1", "callplans.json"))
	if err != nil {
		t.Fatalf("read callplans.json: %v", err)
	}

	for file, spec := range man.Files {
		src, err := os.ReadFile(strings.TrimPrefix(file, "swiftui/"))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		got := strings.Count(string(src), "a.rt.Symbol(") +
			strings.Count(string(src), "a.rt.TypeByMangledName(") +
			strings.Count(string(src), "a.rt.ProtocolBySymbol(")
		if got != spec.TotalRTSites {
			t.Errorf("%s: resolution-site count = %d, manifest pins %d — a direct-resolution identity was added or dropped without updating the second ledger", file, got, spec.TotalRTSites)
		}
		for _, id := range spec.Identities {
			if !strings.Contains(string(src), id) {
				t.Errorf("%s: pinned identity %q not found in source — direct-resolution identity DROPPED", file, id)
			}
		}
		// Cross-ledger join on the primary operation name (first token).
		name := strings.Fields(spec.Operation)[0]
		if name != "" && name != "TEST-SUPPORT" && !strings.Contains(string(opRaw), "\""+name+"\"") {
			t.Errorf("%s: operation %q missing from operations.json — ledgers drifted apart", file, name)
		}
	}

	// Planner-side anchor: the other half of the pair must still be pinned.
	if !strings.Contains(string(plRaw), "\"calls\"") || !strings.Contains(string(plRaw), "\"lookups\"") {
		t.Fatalf("callplans.json missing planner pins — planner ledger drifted")
	}
}
