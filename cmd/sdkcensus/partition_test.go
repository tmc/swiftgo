package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// A censusResult is one walk of the SDK held for every gate in this file.
// Summary is what a partition reads; Details is the per-declaration stream,
// which a population gate needs because a refusal reason on its own cannot
// say which declarations produced it.
type censusResult struct {
	Summary Summary
	Details []Detail
}

// Every integration gate inspects the same live census within a test process.
// A new go test invocation runs the SDK walk again.
var partitionCensus = sync.OnceValues(func() (censusResult, error) {
	var detail bytes.Buffer
	summary, err := censusRun{Target: defaultTarget, Detail: &detail}.census()
	if err != nil {
		return censusResult{}, err
	}
	var rows []Detail
	dec := json.NewDecoder(&detail)
	for dec.More() {
		var row Detail
		if err := dec.Decode(&row); err != nil {
			return censusResult{}, fmt.Errorf("decoding census detail: %w", err)
		}
		rows = append(rows, row)
	}
	return censusResult{Summary: summary, Details: rows}, nil
})

// novelRefusals are refusal strings that do not exist. They are written the
// way a future refusal would be written, and the partition must decline to
// classify every one of them. A partition that classifies text nobody has
// read has a default bucket whether or not it declares one.
var novelRefusals = []string{
	"parameter 0 type Duration: a shape no rule in this table has been written for",
	"result type Regex<Output> is a future refusal string nobody has read",
	"unmeasured: a refusal written after this partition was authored",
	"parameter 1 is borrowing; the borrow scope is unmodeled",
	"result type is a noncopyable struct returned by consuming convention",
	"unmeasured: a borrowing self parameter is not part of the measured convention",
	"parameter pack expansion: variadic generics have no measured lowering here",
}

// looseRules is not this program's rule table. It is the three rules that an
// earlier, unlanded version of this classifier used, reproduced verbatim so
// the failure they cause is demonstrated here rather than described. Each is
// keyed on a bare leading word instead of a whole explanatory clause.
var looseRules = []partitionRule{
	{Mechanism: "type-lowering", All: []string{"unmeasured:"}, Not: []string{"property", "static property", "throws"}},
	{Mechanism: "type-lowering", All: []string{"result type "}, Not: []string{"is resilient but its metadata accessor"}},
	{Mechanism: "type-lowering", All: []string{"parameter "}, Not: nil},
}

// TestNovelReasonsAreNotAbsorbed is the probe the partition exists to pass.
// It first shows the loose rules absorbing all seven invented strings as
// ADDRESSABLE, which is the bug, and then shows this program's rules refusing
// all seven. The first half is what makes the second half mean something:
// without it the test would pass against a table that classifies nothing.
func TestNovelReasonsAreNotAbsorbed(t *testing.T) {
	absorbed := 0
	for _, reason := range novelRefusals {
		for _, rule := range looseRules {
			if rule.matches(reason) {
				absorbed++
				t.Logf("loose rules absorb %q as %s", reason, mechanismsByName[rule.Mechanism].Class)
				break
			}
		}
	}
	if absorbed != len(novelRefusals) {
		t.Fatalf("the loose rules absorbed %d of %d invented strings; this probe is calibrated against a table that absorbs all %d, so it is no longer measuring what it was written to measure",
			absorbed, len(novelRefusals), len(novelRefusals))
	}

	for _, reason := range novelRefusals {
		if m, ok := Classify(reason); ok {
			t.Errorf("Classify(%q) = %s/%s, want unclassified: this text was invented for this test, so any rule matching it matches text nobody has read",
				reason, m.Class, m.Name)
		}
	}
}

// TestPartitionCoversTheCensus runs the real census and requires the
// partition to cover every refusal in it. A reason left unclassified fails
// the test and is printed, because the alternative -- counting it into a
// class -- is how a partition reports full coverage of a surface it has not
// read.
func TestPartitionCoversTheCensus(t *testing.T) {
	census, err := partitionCensus()
	if err != nil {
		t.Fatalf("census: %v", err)
	}
	summary := census.Summary

	// Vacuity guards. A run that parsed no frameworks reports zero refusals,
	// and a partition over zero refusals is complete for free.
	if summary.TotalFrameworks < 100 {
		t.Fatalf("census walked %d frameworks, want at least 100: this run is not the SDK", summary.TotalFrameworks)
	}
	if summary.Refused < 40000 {
		t.Fatalf("census refused %d declarations, want at least 40000: this run is not the SDK", summary.Refused)
	}
	if len(summary.Refusals) < 1000 {
		t.Fatalf("census produced %d distinct refusal reasons, want at least 1000: too few to exercise the table", len(summary.Refusals))
	}

	// The accepted total the type-lowering basis quotes. A total written
	// into prose beside a derived table is checked by nothing, and five of
	// them in this repo had gone stale in the flattering direction before
	// anyone re-derived one. Quoting the constant into the sentence and
	// asserting it here is what makes the sentence fail with the number.
	if summary.Accepted != acceptedDeclarations {
		t.Errorf("census accepted %d declarations, acceptedDeclarations = %d: repin the constant, which the type-lowering basis quotes", summary.Accepted, acceptedDeclarations)
	}

	p := PartitionRefusals(summary.Refusals)
	t.Logf("partition of %d refused declarations across %d distinct reasons:\n%s",
		summary.Refused, len(summary.Refusals), p.Report())

	if len(p.Unclassified) > 0 {
		t.Errorf("%d reasons covering %d declarations are unclassified; add a rule keyed on the whole clause, do not widen an existing one",
			len(p.Unclassified), p.UnclassifiedRow)
	}
	if p.Total != summary.Refused {
		t.Errorf("partition total = %d, census refused %d: the two disagree, so one of them is counting something the other is not", p.Total, summary.Refused)
	}
	for _, c := range []Class{Impossible, OutOfScope, Addressable} {
		if p.ByClass[c] == 0 {
			t.Errorf("class %s is empty; a three-way partition with an empty class is a two-way partition", c)
		}
	}

	// The two corrections this table was authored to carry. Both are counted
	// so that reverting either one reddens here and not only in a report.
	if n := p.ByMechanism["inlinable"]; n == 0 {
		t.Errorf("inlinable mechanism holds 0 rows; it should hold the @inlinable population, which is ADDRESSABLE and not IMPOSSIBLE")
	} else if got := mechanismsByName["inlinable"].Class; got != Addressable {
		t.Errorf("inlinable is %s over %d rows, want %s: see docs/specs/inlinable-linkage-2026-08-07.md", got, n, Addressable)
	}
	if n := p.ByMechanism["deployment-target"]; n == 0 {
		t.Errorf("deployment-target mechanism holds 0 rows; introduced-later refusals should be separated from genuinely-unavailable ones")
	} else if got := mechanismsByName["deployment-target"].Class; got != Addressable {
		t.Errorf("deployment-target is %s over %d rows, want %s: TestDeploymentTargetAdmitsIntroducedLater shows the knob clearing them", got, n, Addressable)
	}
}

// TestImpossibleAgreesWithTheCensusVerdict compares the partition against
// reachabilityFor, which this change leaves unchanged. There are five explicit
// differences: introduced-later rows can move with -target, and nameless
// declarations are refused before symbol lookup. Deinitializer refusal records
// an unmeasured ownership-aware call site. Unavailable attributes do not
// establish SDK symbol absence or safe callability. The emit-into-client
// refusal merges AEIC with back deployment. None proves impossibility.
// Every other disagreement is reported reason by reason.
func TestImpossibleAgreesWithTheCensusVerdict(t *testing.T) {
	census, err := partitionCensus()
	if err != nil {
		t.Fatalf("census: %v", err)
	}
	summary := census.Summary
	if len(summary.Refusals) < 1000 {
		t.Fatalf("census produced %d distinct refusal reasons, want at least 1000", len(summary.Refusals))
	}

	var impossible, unreachable, deployment, nameless, deinitializers, unavailable, emitted, compared int
	for reason, count := range summary.Refusals {
		m, ok := Classify(reason)
		if !ok {
			continue // TestPartitionCoversTheCensus owns this failure
		}
		compared++
		reachable, _ := reachabilityFor(reason)
		isImpossible := m.Class == Impossible
		isDeployment := m.Name == "deployment-target"
		isNotFound := m.Name == "no-symbol"
		isDeinitializer := m.Name == "deinitializer"
		isUnavailable := m.Name == "not-on-this-platform"
		isEmitted := m.Name == "emit-into-client"
		if isImpossible {
			impossible += count
		}
		if !reachable {
			unreachable += count
		}
		if isDeployment {
			deployment += count
		}
		if isNotFound {
			nameless += count
		}
		if isDeinitializer {
			deinitializers += count
		}
		if isUnavailable {
			unavailable += count
		}
		if isEmitted {
			emitted += count
		}
		if want := !reachable && !isDeployment && !isNotFound && !isDeinitializer && !isUnavailable && !isEmitted; isImpossible != want {
			t.Errorf("reason %q: partition says IMPOSSIBLE=%v, census says unreachable=%v, deployment-target=%v (%d declarations)",
				reason, isImpossible, !reachable, isDeployment, count)
		}
	}
	if compared == 0 {
		t.Fatal("compared 0 reasons: nothing was checked and this test would pass on an empty table")
	}
	if nameless == 0 {
		t.Fatal("no-symbol comparison touched 0 rows")
	}
	if deinitializers == 0 {
		t.Fatal("deinitializer comparison touched 0 rows")
	}
	if unavailable == 0 {
		t.Fatal("unavailable comparison touched 0 rows")
	}
	if emitted == 0 {
		t.Fatal("emit-into-client comparison touched 0 rows")
	}
	t.Logf("compared %d reasons: IMPOSSIBLE %d + deployment-target %d + nameless %d + deinitializers %d + unavailable %d + emit-into-client %d = %d, census unreachable %d",
		compared, impossible, deployment, nameless, deinitializers, unavailable, emitted, impossible+deployment+nameless+deinitializers+unavailable+emitted, unreachable)
	if impossible+deployment+nameless+deinitializers+unavailable+emitted != unreachable {
		t.Errorf("partition corrections total %d, census unreachable %d", impossible+deployment+nameless+deinitializers+unavailable+emitted, unreachable)
	}
}

// TestEveryRuleNamesAMechanism holds the two tables to each other. A rule
// naming an absent mechanism would classify rows with an empty basis, and a
// mechanism no rule reaches is a verdict recorded about nothing.
func TestEveryRuleNamesAMechanism(t *testing.T) {
	reached := make(map[string]bool)
	for _, r := range rules {
		if _, ok := mechanismsByName[r.Mechanism]; !ok {
			t.Errorf("rule %v names mechanism %q, which is not declared", r.All, r.Mechanism)
			continue
		}
		reached[r.Mechanism] = true
		if len(r.All) == 0 {
			t.Errorf("rule for %q has no All strings and matches every reason", r.Mechanism)
		}
	}
	for _, m := range mechanisms {
		if !reached[m.Name] {
			t.Errorf("mechanism %q is reached by no rule", m.Name)
		}
		if len(strings.Fields(m.Basis)) < 20 {
			t.Errorf("mechanism %q has a %d-word basis; a class verdict states the fact it rests on, and for IMPOSSIBLE that means exhibiting a mechanism rather than reporting a failed search",
				m.Name, len(strings.Fields(m.Basis)))
		}
	}
}

// TestOutOfScopeCitesATrackedDecision holds the rule that a class is
// OUT-OF-SCOPE only with a cited decision. The citation must be a tracked
// file -- an untracked worktree file is not program state, which is the
// failure that produced the previous version of this classifier -- and the
// quote must still be in it, so that editing the decision out of the record
// reddens here.
func TestOutOfScopeCitesATrackedDecision(t *testing.T) {
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("locating the repository root: %v", err)
	}
	repo := strings.TrimSpace(string(root))

	checked := 0
	for _, m := range mechanisms {
		if m.Class != OutOfScope {
			if m.Decision != "" || m.Quote != "" {
				t.Errorf("mechanism %q is %s but cites %q; only OUT-OF-SCOPE rests on a decision", m.Name, m.Class, m.Decision)
			}
			continue
		}
		if m.Decision == "" || m.Quote == "" {
			t.Errorf("mechanism %q is OUT-OF-SCOPE with decision=%q quote=%q; without a cited decision these rows are ADDRESSABLE with an unrecorded reason", m.Name, m.Decision, m.Quote)
			continue
		}
		out, err := exec.Command("git", "-C", repo, "ls-files", "--error-unmatch", "--", m.Decision).Output()
		if err != nil || strings.TrimSpace(string(out)) != m.Decision {
			t.Errorf("mechanism %q cites %q, which git does not track: a file in a worktree is not a recorded decision", m.Name, m.Decision)
			continue
		}
		body, err := exec.Command("git", "-C", repo, "show", "HEAD:"+m.Decision).Output()
		if err != nil {
			t.Errorf("reading %q at HEAD: %v", m.Decision, err)
			continue
		}
		if !strings.Contains(string(body), m.Quote) {
			t.Errorf("mechanism %q quotes %q, which is not in %s at HEAD", m.Name, m.Quote, m.Decision)
			continue
		}
		checked++
	}
	if checked != 3 {
		t.Errorf("verified %d OUT-OF-SCOPE citations, want 3 (async, actor-isolated, foreign-module-extension); a citation check that verifies nothing passes silently", checked)
	}
}

func TestNoSymbolIsNotProofOfImpossibility(t *testing.T) {
	m, ok := Classify("no-symbol: no declaration name")
	if !ok || m.Name != "no-symbol" || m.Class != Addressable {
		t.Fatalf("no-symbol = %+v, classified=%t; an unread name is not proof that no symbol exists", m, ok)
	}
}

// The four clauses swiftgen's extensionInitializerRefusal can return, keyed
// on the whole clause the way a partition rule is. A spelling change in the
// generator empties the bucket it renamed rather than silently rebucketing
// it, and the total then disagrees with the recorded band.
//
// The symbol-absent bucket has two spellings. The record's two rows were
// both "initializer is ambiguous or unsupported" when it was frozen; since
// the refusal path reports what the receiver pass recorded before it falls
// back, RealityFoundation.ext:UnlitMaterial.init(applyPostProcessToneMap:)
// says "initializer symbol does not resolve in the image" -- the fact the
// bucket is named for -- and OcclusionMaterial.init(), for which the pass
// recorded nothing, keeps the default. Measured 2026-09-24: 2 -> 1 + 1,
// every other bucket and the accepted count unchanged.
var (
	extInitParameterLowering = regexp.MustCompile(`^parameter \d+ has type "[^"]+": `)
	extInitNoReceiverWrapper = regexp.MustCompile(`^member of extension [^;\n]+; no receiver wrapper is built for that type$`)
	extInitConstructorArgs   = regexp.MustCompile(`^initializer of extension [^;\n]+; a receiver constructor's arguments are `)
	extInitSymbolAbsent      = regexp.MustCompile(`^(initializer is ambiguous or unsupported|initializer symbol does not resolve in the image)$`)
)

// TestExtensionInitializerSplitIsRecorded re-derives the decomposition of the
// refused extension initializers from a live walk and holds it to the numbers
// in the retirement record.
//
// The decomposition is the evidence that retired lineages 18 and 19: it is
// what showed the mangler was not the blocker. Its natural home is the doc
// comment on swiftgen.Generator.extensionInitializerRefusal, and that is
// exactly where it must not be written, because a count in a doc comment is
// compared to nothing. Five totals in this repo had gone stale that way, all
// in the flattering direction, each beside a gate that passed while
// disclosing nothing about the population it read. So the counts live in one
// sha256-pinned record, the comment names the record, and this test re-derives
// them -- which makes the record fail with the census instead of aging with it.
func TestExtensionInitializerSplitIsRecorded(t *testing.T) {
	census, err := partitionCensus()
	if err != nil {
		t.Fatalf("census: %v", err)
	}

	var record struct {
		Measurement struct {
			BandRows      int `json:"band_rows"`
			Decomposition struct {
				ParameterLowering           int `json:"parameter_lowering"`
				NoReceiverWrapper           int `json:"no_receiver_wrapper"`
				ReceiverConstructorArgument int `json:"receiver_constructor_argument_set"`
				InitializerSymbolAbsent     int `json:"initializer_symbol_absent"`
			} `json:"band_decomposition"`
			AcceptedExtensionInitializers int `json:"accepted_extension_initializers"`
		} `json:"measurement"`
	}
	controlFixture(t, manglerRetirementRecord, manglerRetirementSHA256, &record)

	var lowering, wrapper, ctorArgs, absent, accepted, refused int
	for _, d := range census.Details {
		if d.Kind != string(swiftinterface.KindInit) || d.Scope != string(swiftinterface.ScopeExtension) {
			continue
		}
		if d.Reason == "" {
			accepted++
			continue
		}
		refused++
		switch {
		case extInitParameterLowering.MatchString(d.Reason):
			lowering++
		case extInitNoReceiverWrapper.MatchString(d.Reason):
			wrapper++
		case extInitConstructorArgs.MatchString(d.Reason):
			ctorArgs++
		case extInitSymbolAbsent.MatchString(d.Reason):
			absent++
		}
	}

	// Vacuity guard. Every count below is a count of rows that matched, so a
	// walk that produced no extension initializers at all would satisfy a
	// pinned zero for free.
	if refused < 1000 {
		t.Fatalf("census refused %d extension initializers, want at least 1000: this run is not the SDK", refused)
	}

	m := record.Measurement
	for _, c := range []struct {
		name       string
		got, want  int
		derivation string
	}{
		{"parameter_lowering", lowering, m.Decomposition.ParameterLowering, "a parameter has no measured Go lowering"},
		{"no_receiver_wrapper", wrapper, m.Decomposition.NoReceiverWrapper, "the extended type has no receiver wrapper"},
		{"receiver_constructor_argument_set", ctorArgs, m.Decomposition.ReceiverConstructorArgument, "the parameter list is outside a receiver constructor's argument set"},
		{"initializer_symbol_absent", absent, m.Decomposition.InitializerSymbolAbsent, "neither; the initializer symbol is absent from the image"},
	} {
		if c.got != c.want {
			t.Errorf("%s: census says %d extension initializers refused because %s, %s records %d: repin the record, which swiftgen's extensionInitializerRefusal comment names",
				c.name, c.got, c.derivation, manglerRetirementRecord, c.want)
		}
	}

	// The band is the sum by construction, so this catches a clause whose
	// spelling moved out from under all four patterns: its rows leave every
	// bucket at once and land nowhere.
	if band := lowering + wrapper + ctorArgs + absent; band != m.BandRows {
		t.Errorf("the four clauses account for %d of %d refused extension initializers, %s records a band of %d: a clause in swiftgen's extensionInitializerRefusal was reworded without repinning",
			band, refused, manglerRetirementRecord, m.BandRows)
	}
	if accepted != m.AcceptedExtensionInitializers {
		t.Errorf("census accepts %d extension initializers, %s records %d: this count is the record's whole finding, since it is what falsified the mangler claim",
			accepted, manglerRetirementRecord, m.AcceptedExtensionInitializers)
	}
}
