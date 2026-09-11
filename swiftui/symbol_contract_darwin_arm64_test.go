//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

// TestS1SymbolContractGate witnesses Family-A identity by NAME CONTRACT:
// zero-size initializers are extensionally equal (nothing written, read, or
// returned), so no execution-based tooth can tell which symbol ran; the name
// is the only distinguishing property. Class membership is decided by
// RUNTIME-MEASURED layout size (VWT), not manifest syntax: Divider.init()
// carries indirect_result:true in the manifest yet measures size 0.
//
// Population residual (prereg addendum 6361ca4): this gate sees only
// identities the manifest declares. Generic types need OpaqueType argument
// binding (scoped, not built) and are not covered by this landing.
func TestS1SymbolContractGate(t *testing.T) {
	onMain(t, func(t testT) {
		if err := Run(runSymbolContractGate); err != nil {
			t.Fatal(err)
		}
	})
}

func runSymbolContractGate(a *App) error {
	b, err := os.ReadFile("../internal/swiftuiprobe/testdata/s1/callplans.json")
	if err != nil {
		return err
	}
	var m struct {
		Calls []struct {
			Identity string `json:"identity"`
			Symbol   string `json:"symbol"`
		} `json:"calls"`
		Lookups []struct {
			Identity string `json:"identity"`
			Kind     string `json:"kind"`
			Value    string `json:"value"`
		} `json:"lookups"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}

	callSym := make(map[string]string)
	for _, c := range m.Calls {
		callSym[c.Identity] = c.Symbol
	}

	measuredZero := make(map[string]bool)
	for _, l := range m.Lookups {
		if l.Kind != "type" {
			continue
		}
		typ, err := a.rt.TypeByMangledName(l.Value)
		if err != nil {
			return fmt.Errorf("swiftui: contract gate: %s (%s): %w", l.Identity, l.Value, err)
		}
		vwt, ok := typ.VWT()
		if !ok {
			return fmt.Errorf("swiftui: contract gate: %s: VWT unavailable for layout measurement", l.Identity)
		}
		if vwt.Size == 0 {
			measuredZero[l.Identity] = true
		}
	}

	pinnedTypes := make(map[string]string)
	for pinID, want := range s1SymbolContractPins {
		sym, ok := callSym[pinID]
		if !ok {
			return fmt.Errorf("swiftui: contract gate: pin %q names no manifest call", pinID)
		}
		if sym != want {
			return fmt.Errorf("swiftui: contract gate: %q pin is %q, manifest carries %q", pinID, want, sym)
		}
		pinnedTypes[strings.TrimSuffix(pinID, ".init()")] = pinID
	}

	var extra, stale []string
	for ti := range measuredZero {
		if _, ok := pinnedTypes[ti]; !ok {
			extra = append(extra, ti)
		}
	}
	for ti := range pinnedTypes {
		if !measuredZero[ti] {
			stale = append(stale, ti)
		}
	}
	sort.Strings(extra)
	sort.Strings(stale)
	if len(extra) > 0 {
		return fmt.Errorf("swiftui: contract gate: %v measures layout size 0 but carries no pin: unpinned members of the inert class are refused (identity-addition review required)", extra)
	}
	if len(stale) > 0 {
		return fmt.Errorf("swiftui: contract gate: pins %v are stale: types no longer measure zero", stale)
	}
	return nil
}
