//go:build darwin && arm64

package swiftgen

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// paramShapeCensus is the committed decomposition of the instance extension
// properties that no receiver could be built for because every initializer of
// their nominal was refused at parameter lowering.
type paramShapeCensus struct {
	SDK string `json:"sdk"`
	// Population is every refused instance extension var. It is defined
	// by identity and never by a refusal reason: the reason strings are
	// being rewritten, and a population keyed on one silently empties.
	Population int `json:"population"`
	// Blocked is the subset whose nominal's every considered initializer
	// was dropped at the parameter-shape step, observed at the step
	// itself.
	Blocked int `json:"blocked"`
	// BlockedNominals is that subset's distinct nominals.
	BlockedNominals int `json:"blockedNominals"`
	// Reach counts, per parameter shape, the blocked rows whose nominal
	// has some initializer that shape refused. It is an upper bound on
	// what lowering that shape is worth: an initializer refused for two
	// shapes is counted under both and unlocked by neither alone.
	Reach map[string]int `json:"reach"`
	// WideReach counts, per lowering the wider top-level parameter path
	// gives a refused parameter, the blocked rows some initializer of
	// whose nominal has such a parameter. "refused" is the band that
	// needs a new lowering; every other key names one this tree already
	// emits somewhere.
	WideReach map[string]int `json:"wideReach"`
	// WideUnlocks counts the blocked rows that would have a buildable
	// initializer if the receiver path admitted every parameter the wider
	// path already lowers.
	WideUnlocks int `json:"wideUnlocks"`
	// WideUnlockTypes names, for the wide-unlockable rows, the parameter
	// shapes on the initializer that would become buildable.
	WideUnlockTypes map[string]int `json:"wideUnlockTypes"`
	// ArgConstructibility classifies, per argument nominal the
	// wide-unlockable rows need a value of, the blocked rows reaching it.
	// The key carries the verdict and the nominal, because the question
	// this population turns on is not what shape a parameter has but
	// whether anything can produce one.
	ArgConstructibility map[string]int `json:"argConstructibility"`
	// Depth1Unlocks counts the blocked rows whose initializer becomes
	// buildable if the receiver path admits a resilient struct parameter
	// AND every nominal such a parameter names is itself constructible
	// one level down. It is a ceiling: the chain is not followed further.
	Depth1Unlocks int `json:"depth1Unlocks"`
	// FoundationDepth1 is Depth1Unlocks restricted to Foundation, by the
	// nominal whose receiver was not built.
	FoundationDepth1 map[string]int `json:"foundationDepth1"`
	// FoundationRows is the blocked rows of Foundation alone, by the
	// nominal whose receiver was not built. Parity is measured against
	// Foundation, so these are the rows a lever here would have to move,
	// and they are pinned rather than written down in prose.
	FoundationRows map[string]int `json:"foundationRows"`
	// FoundationNeeds counts, per type a Foundation blocked row's nominal
	// needs a value of, the rows that reach it. Parity is measured against
	// Foundation, so this is the actionable form of Reach: it names the
	// types something would have to be able to produce, and how many rows
	// follow each one. Like Reach it is an upper bound -- a row wanting two
	// types appears under both and is unlocked by neither alone.
	FoundationNeeds map[string]int `json:"foundationNeeds"`
	// ResilientStructUnlocks is the counterfactual this population has been
	// re-sized off five times: the blocked rows that would gain a buildable
	// initializer if the receiver path admitted a resilient struct
	// parameter that is not inout, is borrowed under this tree's own
	// ownership rule, and names a nominal this same module builds a
	// receiver for -- the only source of such a value generated code has.
	// It is the whole reach of the widening, before mangling, the symbol
	// probe, initResult, constructor naming, or the property's own binding
	// have had a say; it is not a count of rows that would bind.
	ResilientStructUnlocks int `json:"resilientStructUnlocks"`
	// ResilientStructShaped is the same counterfactual with its
	// constructibility clause removed: rows with an initializer whose every
	// refused parameter is a resilient struct, regardless of whether
	// anything can produce one. The gap between it and
	// ResilientStructUnlocks is the measurement this lane exists to report.
	ResilientStructShaped int `json:"resilientStructShaped"`
	// ResilientStructNominals names those rows, by the nominal whose
	// receiver was not built, so the pin is an identity and not only a
	// total. Foundation is absent from it, which is the number parity is
	// measured against.
	ResilientStructNominals map[string]int `json:"resilientStructNominals"`
	// CrossModuleUnlocks counts the blocked rows with an initializer whose
	// every refused parameter is a bare nominal, borrowed and not inout,
	// that SOME framework's own run builds a receiver for. It is the
	// ceiling on receiver reuse across modules: the wider parameter path
	// refuses a nominal defined outside the module being generated, so a
	// type this tree constructs elsewhere is invisible where it is wanted.
	CrossModuleUnlocks int `json:"crossModuleUnlocks"`
	// CrossModuleCrossOnly is the subset needing at least one nominal from
	// a DIFFERENT module than the row, which is the part in-module work
	// cannot reach.
	CrossModuleCrossOnly int `json:"crossModuleCrossOnly"`
	// CrossModuleRows names those rows by the nominal whose receiver was
	// not built, and CrossModuleTypes the nominals they need a value of.
	CrossModuleRows  map[string]int `json:"crossModuleRows"`
	CrossModuleTypes map[string]int `json:"crossModuleTypes"`
	// FoundationOneAway counts the Foundation blocked rows with an
	// initializer every argument of which is satisfiable today except
	// exactly one. Satisfiable means the receiver path already lowers the
	// parameter, or it is a resilient struct, borrowed, whose nominal this
	// module builds a receiver for -- a value the generated code could
	// actually hold.
	FoundationOneAway int `json:"foundationOneAway"`
	// FoundationOneAwayRows names those rows as "nominal needs type", so
	// the initializers that are one argument away are legible without
	// re-running anything. A row with two such initializers appears twice.
	FoundationOneAwayRows map[string]int `json:"foundationOneAwayRows"`
	// FoundationBlockers ranks the single blocking type: how many
	// Foundation blocked rows would have a satisfiable initializer if that
	// one type alone became producible. It is an upper bound per key, and
	// the keys do not partition -- a row one argument away on two
	// different initializers is counted under both.
	FoundationBlockers map[string]int `json:"foundationBlockers"`
	// FoundationDistance buckets every Foundation blocked row by the
	// FEWEST unsatisfiable arguments any of its initializers has. It is
	// the shape of the gap: how much of Foundation is one argument away
	// against how much needs a capability nobody has.
	FoundationDistance map[string]int `json:"foundationDistance"`
	// FoundationUnmet counts, over each Foundation blocked row's CLOSEST
	// initializer, every argument spelling that row still cannot be
	// handed. It is the answer to "what actually holds this row", and it
	// distinguishes a nominal from an Optional of the same nominal, which
	// are different lowerings and only one of them exists.
	FoundationUnmet map[string]int `json:"foundationUnmet"`
	// Unlocks counts, per parameter shape, the blocked rows that would
	// have a buildable initializer if that shape alone were lowered --
	// some initializer of the nominal whose every refusal is that one
	// shape. This is the number a lever is sized off.
	Unlocks map[string]int `json:"unlocks"`
}

// TestReceiverParamShapeCensus measures, at the step that takes it, how much
// of the SDK's largest refusal is held by receiver parameter lowering.
//
// The decomposition in docs/specs/receiver-construction-root-causes-2026-09-15.md
// was derived by replaying [Generator.buildReceiverBinding]'s filters in a
// second implementation. A replayed filter can disagree with the pass it
// describes without either one noticing, so this test installs
// [receiverInitTrace] and reads the answer out of the pass itself: every
// initializer that pass considered, and the step that dropped it.
//
// The population is defined by identity -- every refused non-static instance
// extension var -- and never by a refusal reason. A census keyed on a reason
// empties the moment the reason is reworded, which happened to the
// predecessor's reason mid-measurement. The cost is that a neighbouring lane
// which changes WHICH declarations are refused moves these counts: re-derive
// the pin from a live run, never merge it.
//
// The trace arms below are the control. A hook that never fires, or that only
// ever reports drops, would make every count here free.
func TestReceiverParamShapeCensus(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		fixture.SkipOrFail(t, "xcrun --show-sdk-path: %v", err)
		return
	}
	sdk := strings.TrimSpace(string(sdkOut))
	sdkVersion, _ := exec.Command("xcrun", "--show-sdk-version").Output()
	found, err := exec.Command("sh", "-c",
		"find "+sdk+"/System/Library/Frameworks -name arm64e-apple-macos.swiftinterface").Output()
	if err != nil {
		fixture.SkipOrFail(t, "finding swiftinterfaces under %s: %v", sdk, err)
		return
	}
	interfaces := strings.Split(strings.TrimSpace(string(found)), "\n")
	sort.Strings(interfaces)

	type traced struct {
		step, detail string
		wide         []string
		// args is the argument nominal of every refused parameter,
		// empty where the parameter is not one, and argClass is that
		// nominal's constructibility verdict.
		args     []string
		argClass []string
		// argAdmissible reports, per refused parameter, whether the
		// counterfactual widening would admit it on everything the
		// hook can see: a resilient struct, borrowed, not inout.
		// Whether this module builds a receiver for the nominal is
		// answered after the walk, where that is known.
		argAdmissible []bool
		// rawTypes is the spelling of every refused parameter, which
		// argumentNominal cannot report for a type the wider path
		// refuses -- and it refuses every nominal defined outside the
		// module being generated.
		rawTypes []string
		// facts covers EVERY parameter of the initializer, not only the
		// refused ones: the co-argument question is which arguments an
		// initializer could already be handed and which it could not,
		// and the satisfied ones are half of that answer.
		facts []paramFact
	}
	var seen map[string][]traced
	var tracing *Generator
	receiverInitTrace = func(nominal string, in *swiftinterface.Decl, step, detail string) {
		e := traced{step: step, detail: detail}
		if tracing != nil {
			for i, p := range in.Params {
				f := paramFact{raw: strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p.Type), "sending "))}
				if _, why := tracing.receiverParamWhy(nominal, i, p); why == "" {
					f.lowered = true
				}
				if !p.InOut && paramOwnershipReason(i, p) == "" {
					f.borrowed = true
					f.structNominal = tracing.argumentNominal(p)
				}
				e.facts = append(e.facts, f)
			}
		}
		if step == "param shapes refused" && tracing != nil {
			e.wide = tracing.receiverParamWideKinds(nominal, in.Params)
			for i, p := range in.Params {
				if _, why := tracing.receiverParamWhy(nominal, i, p); why == "" {
					continue
				}
				a := tracing.argumentNominal(p)
				e.args = append(e.args, a)
				e.argAdmissible = append(e.argAdmissible,
					a != "" && !p.InOut && paramOwnershipReason(i, p) == "")
				raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p.Type), "sending "))
				if p.InOut || paramOwnershipReason(i, p) != "" {
					raw = "" // not a borrow this path could take
				}
				e.rawTypes = append(e.rawTypes, raw)
				switch {
				case a == "":
					e.argClass = append(e.argClass, "not a struct parameter")
				case tracing.argumentDepth1Constructible(a):
					e.argClass = append(e.argClass, "constructible one level down")
				default:
					e.argClass = append(e.argClass, "no initializer of its own lowers")
				}
			}
		}
		seen[nominal] = append(seen[nominal], e)
	}
	defer func() { receiverInitTrace = nil }()

	got := paramShapeCensus{
		SDK:                     strings.TrimSpace(string(sdkVersion)),
		Reach:                   map[string]int{},
		Unlocks:                 map[string]int{},
		WideReach:               map[string]int{},
		WideUnlockTypes:         map[string]int{},
		FoundationRows:          map[string]int{},
		ArgConstructibility:     map[string]int{},
		FoundationDepth1:        map[string]int{},
		FoundationNeeds:         map[string]int{},
		ResilientStructNominals: map[string]int{},
		CrossModuleRows:         map[string]int{},
		CrossModuleTypes:        map[string]int{},
		FoundationOneAwayRows:   map[string]int{},
		FoundationBlockers:      map[string]int{},
		FoundationDistance:      map[string]int{},
		FoundationUnmet:         map[string]int{},
	}
	frameworks, tracedInits, admittedInits, factful := 0, 0, 0, 0
	// globalBuilt is every receiver ANY framework's run builds, keyed
	// Module.TypeName. The per-row cross-module question cannot be asked
	// until the whole SDK has been walked, so the rows are held here and
	// answered after the loop.
	globalBuilt := map[string]bool{}
	type pendingRow struct {
		module, nominal string
		inits           [][]string
	}
	var pending []pendingRow
	for _, iface := range interfaces {
		if iface == "" {
			continue
		}
		module := strings.TrimSuffix(filepath.Base(filepath.Dir(iface)), ".swiftmodule")
		g, ok := paramShapeGenerator(iface, module)
		if !ok {
			continue
		}
		seen = map[string][]traced{}
		tracing = &g
		res, err := g.Generate()
		if err != nil {
			continue
		}
		frameworks++
		refused := make(map[int]bool)
		for _, ref := range res.Refused {
			refused[ref.Index] = true
		}
		seen = map[string][]traced{}
		receivers, _ := g.receiverBindings()
		built := make(map[string]bool, len(receivers))
		for _, r := range receivers {
			built[r.TypeName] = true
			globalBuilt[module+"."+r.TypeName] = true
		}
		for _, entries := range seen {
			for _, e := range entries {
				tracedInits++
				if e.step == "" {
					admittedInits++
				}
			}
		}

		nominals := map[string]bool{}
		for i := range g.Decls {
			d := &g.Decls[i]
			if d.Kind != swiftinterface.KindVar || d.Scope != swiftinterface.ScopeExtension || d.IsStatic || !refused[i] {
				continue
			}
			got.Population++
			entries := seen[d.ExtensionNominal]
			if len(entries) == 0 {
				continue
			}
			allParamShapes := true
			for _, e := range entries {
				if e.step != "param shapes refused" {
					allParamShapes = false
				}
			}
			if !allParamShapes {
				continue
			}
			got.Blocked++
			if module == "Foundation" {
				got.FoundationRows[d.ExtensionNominal]++
			}
			if !nominals[module+"."+d.ExtensionNominal] {
				nominals[module+"."+d.ExtensionNominal] = true
				got.BlockedNominals++
			}
			reach, unlocks := map[string]bool{}, map[string]bool{}
			wideReach, wideUnlocked := map[string]bool{}, false
			wideTypes := map[string]bool{}
			argClasses, depth1 := map[string]bool{}, false
			row := pendingRow{module: module, nominal: d.ExtensionNominal}
			for _, e := range entries {
				if len(e.rawTypes) > 0 {
					row.inits = append(row.inits, e.rawTypes)
				}
			}
			pending = append(pending, row)
			if module == "Foundation" {
				best, blockers := -1, map[string]bool{}
				var bestUnmet []string
				for _, e := range entries {
					if len(e.facts) == 0 {
						continue // a nullary initializer says nothing about co-arguments
					}
					factful++
					unmet := 0
					last := ""
					for _, f := range e.facts {
						if f.satisfiable(built, module) {
							continue
						}
						unmet++
						last = f.raw
					}
					if best < 0 || unmet < best {
						best = unmet
						bestUnmet = nil
						for _, f := range e.facts {
							if !f.satisfiable(built, module) {
								bestUnmet = append(bestUnmet, f.raw)
							}
						}
					}
					if unmet == 1 {
						blockers[last] = true
					}
				}
				if best >= 0 {
					got.FoundationDistance[fmt.Sprintf("%d unsatisfiable arguments", best)]++
					for _, u := range bestUnmet {
						got.FoundationUnmet[u]++
					}
				}
				if len(blockers) > 0 {
					got.FoundationOneAway++
					for b := range blockers {
						got.FoundationBlockers[b]++
						got.FoundationOneAwayRows[d.ExtensionNominal+" needs "+b]++
					}
				}
			}
			resilient, shaped := false, false
			for _, e := range entries {
				if len(e.args) > 0 {
					allStruct := true
					for _, a := range e.args {
						if a == "" {
							allStruct = false
						}
					}
					shaped = shaped || allStruct
				}
				if len(e.args) > 0 && receiverBuiltForAll(built, module, e.args, e.argAdmissible) {
					resilient = true
				}
				allWide := true
				for _, w := range e.wide {
					wideReach[w] = true
					if w == "refused" {
						allWide = false
					}
				}
				if allWide && len(e.wide) > 0 {
					wideUnlocked = true
					for _, t := range strings.Split(e.detail, "; ") {
						wideTypes[t] = true
					}
					allDepth1 := true
					for i, a := range e.args {
						if a == "" {
							continue
						}
						argClasses[e.argClass[i]+": "+a] = true
						if e.argClass[i] != "constructible one level down" {
							allDepth1 = false
						}
					}
					if allDepth1 {
						depth1 = true
					}
				}
				shapes := strings.Split(e.detail, "; ")
				distinct := map[string]bool{}
				for _, s := range shapes {
					reach[s] = true
					distinct[s] = true
				}
				if len(distinct) == 1 {
					unlocks[shapes[0]] = true
				}
			}
			for s := range reach {
				got.Reach[s]++
				if module == "Foundation" {
					got.FoundationNeeds[strings.TrimPrefix(s, "parameter type ")]++
				}
			}
			if shaped {
				got.ResilientStructShaped++
			}
			if resilient {
				got.ResilientStructUnlocks++
				got.ResilientStructNominals[module+"."+d.ExtensionNominal]++
			}
			for s := range unlocks {
				got.Unlocks[s]++
			}
			for s := range wideReach {
				got.WideReach[s]++
			}
			if depth1 {
				got.Depth1Unlocks++
				if module == "Foundation" {
					got.FoundationDepth1[d.ExtensionNominal]++
				}
			}
			for c := range argClasses {
				got.ArgConstructibility[c]++
			}
			if wideUnlocked {
				got.WideUnlocks++
				for t := range wideTypes {
					got.WideUnlockTypes[t]++
				}
			}
		}
	}

	for _, row := range pending {
		for _, in := range row.inits {
			ok, cross := true, false
			var needs []string
			for _, raw := range in {
				if !bareNominal(raw) {
					ok = false
					break
				}
				if !globalBuilt[raw] {
					ok = false
					break
				}
				needs = append(needs, raw)
				if !strings.HasPrefix(raw, row.module+".") {
					cross = true
				}
			}
			if !ok || len(needs) == 0 {
				continue
			}
			got.CrossModuleUnlocks++
			if cross {
				got.CrossModuleCrossOnly++
			}
			got.CrossModuleRows[row.module+"."+row.nominal]++
			for _, n := range needs {
				got.CrossModuleTypes[n]++
			}
			break
		}
	}

	fRows := 0
	for _, n := range got.FoundationRows {
		fRows += n
	}
	t.Logf("Foundation: %d blocked rows over %d nominals, %d one argument away, distance %v",
		fRows, len(got.FoundationRows), got.FoundationOneAway, got.FoundationDistance)
	t.Logf("cross-module band: %d blocked rows over %d nominals, %d of them needing a nominal from another module",
		got.CrossModuleUnlocks, len(got.CrossModuleRows), got.CrossModuleCrossOnly)
	t.Logf("%d frameworks, %d refused instance extension vars, %d traced initializers (%d admitted), %d blocked rows over %d nominals",
		frameworks, got.Population, tracedInits, admittedInits, got.Blocked, got.BlockedNominals)
	if frameworks == 0 || got.Population == 0 {
		t.Fatalf("empty population: %d frameworks, %d declarations", frameworks, got.Population)
	}
	if tracedInits == 0 {
		t.Fatalf("receiverInitTrace never fired; every count below is about a hook that is not installed")
	}
	if got.FoundationRows != nil && len(got.FoundationRows) > 0 && factful == 0 {
		t.Fatalf("%d Foundation blocked rows and not one initializer carried parameter facts; the co-argument decomposition below is about an empty walk", got.Blocked)
	}
	if admittedInits == 0 {
		t.Fatalf("receiverInitTrace reported %d drops and no admission; it is installed on one arm only", tracedInits)
	}

	path := filepath.Join("testdata", "receiver-param-shapes.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var want paramShapeCensus
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	if want.SDK != got.SDK {
		t.Fatalf("%s records SDK %s, this host has %s; re-pin before reading the counts", path, want.SDK, got.SDK)
	}
	var diff []string
	if want.Population != got.Population {
		diff = append(diff, fmt.Sprintf("population %d, want %d", got.Population, want.Population))
	}
	if want.Blocked != got.Blocked {
		diff = append(diff, fmt.Sprintf("blocked %d, want %d", got.Blocked, want.Blocked))
	}
	if want.BlockedNominals != got.BlockedNominals {
		diff = append(diff, fmt.Sprintf("blockedNominals %d, want %d", got.BlockedNominals, want.BlockedNominals))
	}
	if want.WideUnlocks != got.WideUnlocks {
		diff = append(diff, fmt.Sprintf("wideUnlocks %d, want %d", got.WideUnlocks, want.WideUnlocks))
	}
	if want.ResilientStructUnlocks != got.ResilientStructUnlocks {
		t.Fatalf(`the resilient-struct widening reaches %d rows, and %s pins %d.

That is a result, not a breakage. This counterfactual admits a resilient struct
parameter that is not inout, is borrowed, and names a nominal the same module
builds a receiver for. It stays small because almost no parameter in the blocked
population names a nominal this generator can construct -- the population is
held by constructibility, not by parameter shape: %d of the %d blocked rows
already have an initializer whose every refused parameter is a resilient
struct, and only these %d name a nominal anything can produce.
A number that GREW means someone made such a nominal constructible and the
receiver-construction lever is live again for those rows: size it, then re-pin.

It is not wideUnlocks (%d), which is an upper bound measured at the
parameter-shape step alone and accounts for none of the mangling module, the
symbol probe, initResult, constructor naming, or the property's own binding.
Neither number is a count of rows that would bind.`,
			got.ResilientStructUnlocks, path, want.ResilientStructUnlocks,
			got.ResilientStructShaped, got.Blocked, got.ResilientStructUnlocks,
			got.WideUnlocks)
	}
	if want.FoundationOneAway != got.FoundationOneAway {
		diff = append(diff, fmt.Sprintf("foundationOneAway %d, want %d", got.FoundationOneAway, want.FoundationOneAway))
	}
	if want.CrossModuleUnlocks != got.CrossModuleUnlocks {
		diff = append(diff, fmt.Sprintf("crossModuleUnlocks %d, want %d", got.CrossModuleUnlocks, want.CrossModuleUnlocks))
	}
	if want.CrossModuleCrossOnly != got.CrossModuleCrossOnly {
		diff = append(diff, fmt.Sprintf("crossModuleCrossOnly %d, want %d", got.CrossModuleCrossOnly, want.CrossModuleCrossOnly))
	}
	if want.ResilientStructShaped != got.ResilientStructShaped {
		diff = append(diff, fmt.Sprintf("resilientStructShaped %d, want %d", got.ResilientStructShaped, want.ResilientStructShaped))
	}
	if want.Depth1Unlocks != got.Depth1Unlocks {
		diff = append(diff, fmt.Sprintf("depth1Unlocks %d, want %d", got.Depth1Unlocks, want.Depth1Unlocks))
	}
	for _, pair := range []struct {
		label     string
		want, got map[string]int
	}{{"reach", want.Reach, got.Reach}, {"unlocks", want.Unlocks, got.Unlocks}, {"wideReach", want.WideReach, got.WideReach}, {"wideUnlockTypes", want.WideUnlockTypes, got.WideUnlockTypes}, {"foundationRows", want.FoundationRows, got.FoundationRows}, {"argConstructibility", want.ArgConstructibility, got.ArgConstructibility}, {"foundationDepth1", want.FoundationDepth1, got.FoundationDepth1}, {"foundationNeeds", want.FoundationNeeds, got.FoundationNeeds}, {"resilientStructNominals", want.ResilientStructNominals, got.ResilientStructNominals}, {"crossModuleRows", want.CrossModuleRows, got.CrossModuleRows}, {"crossModuleTypes", want.CrossModuleTypes, got.CrossModuleTypes}, {"foundationOneAwayRows", want.FoundationOneAwayRows, got.FoundationOneAwayRows}, {"foundationBlockers", want.FoundationBlockers, got.FoundationBlockers}, {"foundationDistance", want.FoundationDistance, got.FoundationDistance}, {"foundationUnmet", want.FoundationUnmet, got.FoundationUnmet}} {
		keys := map[string]bool{}
		for k := range pair.want {
			keys[k] = true
		}
		for k := range pair.got {
			keys[k] = true
		}
		var sorted []string
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			if pair.want[k] != pair.got[k] {
				diff = append(diff, fmt.Sprintf("%s %q: %d, want %d", pair.label, k, pair.got[k], pair.want[k]))
			}
		}
	}
	if len(diff) != 0 {
		encoded, _ := json.MarshalIndent(got, "", "\t")
		t.Fatalf(`%s is stale:
%s
A lane that changes WHICH declarations are refused moves population and blocked
without anything here regressing -- both have drifted mid-campaign. Re-derive
rather than merge:
	SWIFTUI_SIBLING_REPO=... go test ./swiftgen/ -run TestReceiverParamShapeCensus -v
re-pin with:
%s`, path, strings.Join(diff, "\n"), encoded)
	}
}

// paramShapeGenerator builds the census's own generator for one framework, and
// reports false for a framework the census itself skips. It is this test's
// own copy on purpose: the census walk must not move when a neighbouring
// test's helper does.
func paramShapeGenerator(iface, module string) (Generator, bool) {
	parsed, err := swiftinterface.ParseModuleFile(iface, module)
	if err != nil {
		return Generator{}, false
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = module
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	library := "/System/Library/Frameworks/" + module + ".framework/" + module
	probe, err := ProbeImage(library)
	if err != nil {
		return Generator{}, false
	}
	require, err := RequirementsFor(module, "arm64e")
	if err != nil {
		require = Requirements(module)
	}
	return Generator{
		Module: module, Library: library, Interface: iface, Header: parsed.Header,
		MinimumMacOS: "26.0", Decls: parsed.Decls, Protocols: parsed.Protocols,
		Typealiases: parsed.Typealiases, Probe: probe, Require: &require,
		skipSoleMetrics: true,
	}, true
}

// receiverBuiltForAll reports whether every refused parameter of one
// initializer would be admitted by the resilient-struct counterfactual: each
// one is a resilient struct, borrowed and not inout, naming a nominal this
// module builds a receiver for -- the only source of such a value the
// generated code would have. The nominal is matched generously (qualified,
// module-stripped, and trailing component) because a match makes the
// counterfactual larger, and this gate's claim is that it is empty.
func receiverBuiltForAll(built map[string]bool, module string, args []string, admissible []bool) bool {
	for i, a := range args {
		if a == "" || !admissible[i] {
			return false
		}
		name := strings.TrimPrefix(strings.TrimSpace(a), "sending ")
		if !built[name] && !built[strings.TrimPrefix(name, module+".")] &&
			!built[name[strings.LastIndex(name, ".")+1:]] {
			return false
		}
	}
	return true
}

// bareNominal reports whether a parameter spelling is a plain nominal type --
// no Optional, no Array, no existential, no function type, no generic
// argument list. Those spellings each need a lowering of their own, and this
// band is about the nominal case alone.
func bareNominal(s string) bool {
	if s == "" || strings.ContainsAny(s, "?[]<>()&,:") || strings.Contains(s, " ") {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool {
		return !(r == '.' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'))
	}) < 0
}

// paramFact is what the census needs to know about one parameter of one
// refused initializer, recorded while the pass still has it.
type paramFact struct {
	raw           string // the type as spelled, minus any sending
	lowered       bool   // the receiver path admits it as it stands
	borrowed      bool   // not inout, and an ownership this path can take
	structNominal string // the nominal it names, for a resilient struct
}

// satisfiable reports whether generated code could hand this parameter a
// value today: the receiver path already lowers it, or it is a borrowed
// resilient struct whose nominal this module builds a receiver for. It does
// not ask whether such a value is reachable from any particular Go call,
// only that the wrapper type exists.
func (f paramFact) satisfiable(built map[string]bool, module string) bool {
	if f.lowered {
		return true
	}
	if f.structNominal == "" || !f.borrowed {
		return false
	}
	name := f.structNominal
	return built[name] || built[strings.TrimPrefix(name, module+".")]
}
