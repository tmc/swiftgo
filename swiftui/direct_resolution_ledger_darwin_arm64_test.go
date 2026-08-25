package swiftui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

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
	// SCOPE: this ledger pins the darwin/arm64 build of swiftui. go list's
	// .GoFiles is target-specific; if the sweep runs on another GOOS/GOARCH
	// its population would quietly narrow instead of failing. Fail loudly.
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Fatalf("second-ledger sweep is scoped to darwin/arm64, running on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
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
			Class        string   `json:"class"`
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

	// New-FILE door v3: the population comes from THE TOOLCHAIN, not from a
	// glob or the manifest. go list returns exactly the files that compile
	// into this package, so by construction it cannot disagree with what
	// builds. (v1 hardcoded a receiver spelling; v2 globbed *_darwin_arm64.go
	// and was blind to differently-named files in the same package — both
	// found by session-analyzer 8A8CFC97.)
	out, err := exec.Command("go", "list", "-f", "{{range .GoFiles}}{{.}}\n{{end}}", ".").Output()
	if err != nil {
		t.Fatalf("go list .: %v", err)
	}
	manifestFiles := map[string]bool{}
	for file := range man.Files {
		manifestFiles[strings.TrimPrefix(file, "swiftui/")] = true
	}
	for _, f := range strings.Fields(string(out)) {
		if strings.HasSuffix(f, "_test.go") || manifestFiles[f] {
			continue
		}
		fsrc, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if n := countRTSites(string(fsrc)); n > 0 {
			t.Errorf("%s: carries %d rt.* resolution sites but has NO manifest entry — unledgered file (toolchain-derived population)", f, n)
		}
	}

	for file, spec := range man.Files {
		src, err := os.ReadFile(strings.TrimPrefix(file, "swiftui/"))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		got := countRTSites(string(src)) // receiver-agnostic since v2
		if got != spec.TotalRTSites {
			t.Errorf("%s: resolution-site count = %d, manifest pins %d — a direct-resolution identity was added or dropped without updating the second ledger", file, got, spec.TotalRTSites)
		}
		for _, id := range spec.Identities {
			if !strings.Contains(string(src), id) {
				t.Errorf("%s: pinned identity %q not found in source — direct-resolution identity DROPPED", file, id)
			}
		}
		// Cross-ledger join applies only to DIRECT-class entries; the
		// planner-support/execution classes are joined via callplans.json.
		name := strings.Fields(spec.Operation)[0]
		if spec.Class == "DIRECT" && !strings.Contains(string(opRaw), "\""+name+"\"") {
			t.Errorf("%s: operation %q missing from operations.json — ledgers drifted apart", file, name)
		}
	}

	// Planner-side anchor: the other half of the pair must still be pinned.
	if !strings.Contains(string(plRaw), "\"calls\"") || !strings.Contains(string(plRaw), "\"lookups\"") {
		t.Fatalf("callplans.json missing planner pins — planner ledger drifted")
	}
}

// countRTSites is receiver-agnostic: matches \.rt\.<method>( for ANY receiver
// expression (a, b.app, v.app, h.app, ...). v1 matched the literal "a.rt" and
// was blind to 12 app.rt sites — caught by session-analyzer 8A8CFC97.
func countRTSites(src string) int {
	n := 0
	for _, m := range []string{"Symbol", "TypeByMangledName", "ProtocolBySymbol"} {
		n += strings.Count(src, ".rt."+m+"(")
	}
	return n
}
