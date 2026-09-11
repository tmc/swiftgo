// Package gateledger derives machine-verifiable state for rows of the
// section-5/6 gate ledger (docs/specs/section5-gate-ledger-2026-08-25.md).
//
// The ledger's STATUS column is hand-written. This package computes a
// DERIVED column beside it for the small set of rows whose gate is an
// executable test runnable without a lane, a second host, or a judged
// criterion. Most rows are NOT derivable — that is by design: runtime-matrix
// needs two complete physical observations, CoreML was ruled unsound
// because "a useful scenario" is judged not measured, and several gates shell
// out to compilers or live processes. A deriver that guessed would flatten a
// vacuous green and a real pass into the same word.
//
// The consumer (cmd/gateledger) runs each derivable row's command, compares
// derived against hand-written status, and treats DISAGREEMENT as an error:
// either the evidence rotted or the ledger misdescribes it. Both matter.
package gateledger

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// RowID identifies a ledger row (section + slug, matching the ledger table).
type RowID string

// State is the machine-derived outcome for one row.
type State string

const (
	// Pass means the row's executable control ran and passed in this run.
	Pass State = "DERIVED-PASS"
	// Fail means the row's executable control ran and FAILED — disagreement
	// with a hand-written EVIDENCE/PARTIAL status, or confirmation of an
	// UNMET/NO-EVIDENCE one.
	Fail State = "DERIVED-FAIL"
	// Skipped means the control ran but declined — a missing sibling oracle,
	// absent hardware, an SDK guard. A skip is "never ran", which is neither
	// Pass nor Fail: scoring it as Pass would certify gates that did not
	// execute (this project's signature failure mode), and scoring it as Fail
	// would erase the difference between "ran and lost" and "never ran".
	Skipped State = "SKIPPED"
	// NotDerivable means no executable control is wired for this row. It is a
	// first-class output, never a guess.
	NotDerivable State = "NOT-DERIVABLE"
)

// Row binds a ledger row to its executable control, if it has one.
type Row struct {
	ID   RowID
	Note string // what the command is, for the report line
	Cmd  *exec.Cmd

	// Heavy marks rows whose controls take tens of minutes (tagged mutation
	// teeth suites). Heavy rows are skipped by the default derivation and run
	// by the scheduled heavy lane; both write derivation records, and the
	// merged report fails any row whose record is missing or stale (see
	// Report).
	Heavy bool

	// Cmds holds MULTIPLE controls when a milestone's evidence lives behind
	// different build tags or in different packages. Derive runs every command
	// and requires each ExpectPass group to produce its own --- PASS markers;
	// any failure fails the row. A row may set Cmd, or Cmds, not both.
	Cmds []*exec.Cmd

	// ExpectPass marks rows whose control must print at least one --- PASS on
	// success. Guards against pass-by-finding-nothing: exit 0 from -run with
	// no matching tests exits clean without running anything.
	ExpectPass bool

	// ExpectedRed marks rows wired specifically to fail at HEAD — an honest
	// red is this row's correct derived state. The null control must not
	// treat these as failures of the derivation machinery.
	ExpectedRed bool

	// Subjects names the paths whose last-touch commits decide whether a
	// NOT-DERIVABLE row's reason is stale. If any subject path was touched
	// AFTER the reason's verification commit, the reason no longer describes
	// the tree and the row is RED (re-derive or re-verify). Without subjects
	// a NoControl reason can decline forever on prose that went stale.
	Subjects []string

	// NoControl records why a row is not wired: judged criterion, blocked on
	// absent hardware, shells out beyond budget, or simply not wired yet.
	NoControl string
}

// Table returns the derivation table. Rows absent from it are NOT-DERIVABLE.
//
// Wired today (all untagged, all -count=1, budgets bounded):
//   - 5.2 runtime compatibility: the named-exemption gate plus its mutation
//     tooth must BOTH pass; exemption staleness is part of the contract.
//   - 5.2 complete accounting: B0 ledger gate over the fixture library.
//   - 5.3 frozen target: M0 census byte-compare gate.
//   - second-ledger hygiene: the direct-resolution pins (not a roadmap row,
//     but load-bearing for several ledger citations).
func Table() []Row {
	goTest := func(pkg, pattern string) *exec.Cmd {
		c := exec.Command("go", "test", "./"+pkg, "-run", pattern, "-count=1", "-timeout", "90m", "-v")
		c.Dir = ModuleRoot()
		return c
	}
	// goTestTagged adds the swiftgenmutation tag: the B4/C1/C2/D1/T1/T2/T3
	// teeth files are //go:build darwin && swiftgenmutation (the mutation
	// arms mutate live generator state, so they are opt-in by tag). Without
	// the tag these rows would report "no tests to run" — pass-by-finding-
	// nothing, the exact shape ExpectPass exists to kill.
	goTestTagged := func(pkg, pattern string) *exec.Cmd {
		c := exec.Command("go", "test", "-tags", "swiftgenmutation", "./"+pkg, "-run", pattern, "-count=1", "-timeout", "90m", "-v")
		c.Dir = ModuleRoot()
		return c
	}
	return []Row{
		{
			ID:         "5.2 runtime compatibility",
			Note:       "TestG2RuntimeCompatibilityGate + Mutation (swiftgen)",
			Cmd:        goTest("./swiftgen", "TestG2RuntimeCompatibility"),
			ExpectPass: true,
		},
		{
			ID:         "5.2 complete accounting",
			Note:       "TestB0LedgerGate (fixture library build)",
			Cmd:        goTest("./swiftgen", "TestB0LedgerGate$"),
			ExpectPass: true,
		},
		{
			ID:         "5.3 frozen target",
			Note:       "TestM0CensusGate (census byte-compare)",
			Cmd:        goTest("./internal/census", "TestM0CensusGate"),
			ExpectPass: true,
		},
		{
			ID:       "5.1 typed lowering",
			Subjects: []string{"swiftgen/ledger_gate_test.go", "swiftgen/testdata"},
			// Re-derived at f89bd54 after bf93229 touched swiftgen/ledger_gate_test.go.
			// The premise was re-run, not re-stamped: SWIFTGO_STRICT=1 go test
			// ./swiftgen -run TestB0Ledger passes all three tests with zero skips,
			// and all three still gate on fixtureLib, so they remain one build.
			// bf93229 added TestB0LedgerProvenanceTeeth, which no row ran; it is
			// wired into B0 below rather than here, because it checks the ledger's
			// recorded compiler and SDK inputs and says nothing about typed
			// lowering. Wiring 5.1 to it would make this row green for a reason it
			// does not claim.
			//
			// Re-derived again at 79db9f3, which switched this file's two
			// foreign-SDK abstentions from fixture.SkipOrFail to fixture.Foreign.
			// The premise was re-run, not re-stamped: the same command still
			// passes all three tests with zero skips on the recording host. The
			// change is confined to what happens on a host whose SDK differs
			// from the corpus, which is a state 5.1 has never been verified in,
			// so it neither strengthens nor weakens this reason.
			//
			// Re-derived again at 234eaaf, after 37a34ca and 234eaaf both wrote
			// swiftgen/testdata/f2-discovery-baseline.json, which is inside this
			// row's subject directory. The premise was re-run, not re-stamped:
			// the same command still passes all three tests with zero skips, and
			// fixtureLib still guards all three, so they remain one build.
			//
			// The touch is orthogonal, and that was checked rather than assumed.
			// The F2 baseline is embedded only by f2_sdkwide_accounting_darwin_test.go;
			// ledger_gate_test.go reads testdata/swiftfixture.ledger.json and
			// nothing else. A subject directory is coarser than the files a row
			// depends on, so this row will keep going stale on unrelated testdata
			// writes. That is the safe direction to be wrong in: it forces a
			// re-run rather than letting a real change pass unnoticed.
			// Re-derived again at b40919d, after e427972 deleted
			// swiftgen/testdata/v1url/zz_v1url_test.go, which is inside this
			// row's subject directory. The premise was re-run, not re-stamped:
			// SWIFTGO_STRICT=1 go test ./swiftgen -run TestB0Ledger passes with
			// zero skips. The count is now FOUR tests, not three: 7655588's
			// TestB0LedgerProvenanceNamesItsSource landed since the last
			// derivation and this row had never counted it.
			//
			// That fourth test changes a clause of the reason and does not
			// change the ruling. It is the one B0 test that does NOT gate on
			// fixtureLib -- it gates on git, and compares a committed blob's
			// hash to the ledger's recorded source_sha256 -- so "all still gate
			// on fixtureLib, so they remain one build" is now false as written.
			// The transitive-coverage claim survives it anyway, and for a
			// stronger reason than sharing a build: a hash equality between a
			// ledger field and a git blob observes no lowering at all. Three
			// tests share one build and the fourth measures provenance; none of
			// the four measures typed lowering.
			//
			// The touch is orthogonal for the reason recorded above: only
			// f2_sdkwide_accounting_darwin_test.go embeds anything else under
			// testdata, and the deleted file was a generated v1url suite that
			// ledger_gate_test.go never read. testdata/swiftfixture.ledger.json
			// is still the sole path this row's tests open.
			//
			// Re-derived again at 37c08ca. Since b40919d the subject
			// directory took writes and ledger_gate_test.go took none:
			// the fixture ledger was refrozen for the enum-prop merge
			// (0fb7de2, 9b3bbe1), for the hashValue pins (c265c39), and
			// for the census-hygiene relabel (19a0489, e2e7348), and the
			// directory gained an oracle-factory file and an enum-prop
			// suite besides. The premise was re-run, not re-stamped:
			// SWIFTGO_STRICT=1 go test ./swiftgen -run TestB0Ledger
			// passes all four tests with zero skips.
			//
			// The touch is orthogonal for a narrower reason than before.
			// Three of these writes are refreezes of
			// testdata/swiftfixture.ledger.json, which IS the file this
			// row's tests read -- so unlike the F2-baseline and v1url
			// touches recorded above, the churn is not in a neighbouring
			// file. It is still orthogonal to the ruling: a refreeze
			// changes what the ledger records about the fixture, and the
			// ruling is about whether anything here measures typed
			// lowering. Nothing does, before or after. Left coarse.
			//
			// Re-derived again at 842ad64 after 14a801e added
			// swiftgen/testdata/asynccomposition/handshake_test.go. That is
			// the neighbouring-file class recorded above, not the refreeze
			// class: the new file is an async-composition fixture suite, and
			// ledger_gate_test.go still opens
			// testdata/swiftfixture.ledger.json and nothing else. The premise
			// was re-run, not re-stamped: SWIFTGO_STRICT=1 go test ./swiftgen
			// -run TestB0Ledger passes all four tests with zero skips. A
			// generated async handshake observes no typed lowering, so it
			// cannot settle this ruling in either direction.
			//
			// Re-derived again at 827be34 after f5c706c refroze
			// testdata/swiftfixture.ledger.json for G4 constrained-generic
			// results. That is the refreeze class recorded above: the
			// change updates the fixture ledger and ledger_gate_test.go opens
			// testdata/swiftfixture.ledger.json. The premise was re-run, not
			// re-stamped: SWIFTGO_STRICT=1 go test ./swiftgen -run TestB0Ledger
			// passes all four tests with zero skips. A refreeze changes what
			// the ledger records about the fixture, and the ruling is about
			// whether anything here measures typed lowering. Nothing does,
			// before or after. Left coarse.
			//
			// Re-derived again at d9fabf3 after 1d2e1bc added requireImage(t)
			// to swiftgen/testdata/t1cconformance/zz_t1cconformance_test.go.
			// That is the neighbouring-file class recorded above, not the
			// refreeze class, and it was checked rather than assumed: the t1c
			// fragment is embedded by swiftgen_darwin_test.go and written into
			// a scratch package, and ledger_gate_test.go still opens
			// testdata/swiftfixture.ledger.json and nothing else. The premise
			// was re-run, not re-stamped: SWIFTGO_STRICT=1 go test ./swiftgen
			// -run TestB0Ledger passes all four tests with zero skips.
			// Guarding a conformance test on whether its image opened observes
			// no typed lowering, so it cannot settle this ruling in either
			// direction.
			NoControl: "B0 teeth exist but share the B0 fixture-library build, except the provenance-naming gate, which shares no build and measures a blob hash; covered transitively via complete-accounting wiring decision pending [verified d9fabf3]",
		},
		{
			ID:        "5.3 root parity",
			NoControl: "suspended premise-unverified (amendment 6 lineage); nothing to derive [verified c2e392d]",
		},
		{
			ID:       "5.2 runtime matrix",
			Subjects: []string{"docs/specs/s5-compatibility-handoff-2026-08-13.md", "internal/runtimematrix"},
			// Re-derived at f89bd54; see the G2 row for why the artifact, not
			// the observations, was the reason no row could complete. The count
			// here was also wrong in a second way: Validate requires six
			// physical fields, not five.
			//
			// Re-derived at 3e17e2d, when the first complete row landed and
			// made the recorded K wrong. Re-run, not re-stamped: swiftgo
			// runtime-matrix -check -dir docs/specs/runtime-matrix reports
			// K=1 of 2 over three files, one of them complete.
			//
			// The row that completed is m4max-complete.json, and it is worth
			// saying how, because the reason the count sat at zero for so
			// long was never the code. A person sat at the machine and typed
			// six observations; the tool refuses a non-terminal stdin
			// precisely so no agent can supply them. One observation records
			// a failure -- there is no application menu, so "quit from its
			// menu" cannot be done and teardown reads "running". That is a
			// real product gap the row is right to carry, and it is why the
			// row is evidence rather than a formality.
			NoControl: "K=1/2: three rows are on record and one is complete. m4max-complete.json (26.6.2 25G83, Mac16,6) has its command set, its artifact, and six physical observations attributed to an operator at the machine; the two older files remain skeletons (commands 0, artifact 0, 0 of 6 physical filled). The remaining gap is one complete row on the macOS 27 host, and it is not hardware: both halves have a tool, cmd/runtimematrixrun and cmd/runtimematrixobserve, so nothing unwritten stands between here and K=2; six attributed physical observations remain a person's [verified 3e17e2d]",
		},
		{
			ID:        "5.4 CoreML",
			Subjects:  []string{"docs/specs/completion-2026-08-14.md", "internal/cryptokit/f1_consumer_join_darwin_test.go"},
			NoControl: "ruled unsound: 'a useful scenario' is judged, not measured; consumer tests landed since but the scenario question is unchanged [verified c9df39c] (first verified fe92c50) — re-derived THREE times now on subject touches that cannot bear on the ruling: formatting, then a clause 6 disposition banner at 3e17e2d, then cryptokit's regeneration at c881937/fe92c50 recording library_identity and dropping an internal/fixture import from the generated test. None of the three moved the scenario question. The recurrence is the finding: internal/cryptokit is a DIRECTORY, so every regeneration of a package this row cites only as evidence that consumer tests exist re-stales a ruling about whether a scenario is judged or measured. The subject is coarser than the dependency, exactly as 5.1 was. Narrowing it is a real decision — it would stop firing on generated-byte churn but also stop firing if the consumer tests were deleted — so it is left coarse deliberately and re-derived by hand, and this note is the record of what that costs. Re-derived a FOURTH time at b40919d on 1f6a674, cryptokit regenerated again against updated receiver sample text -- the same churn class, predicted verbatim by the paragraph above. The premise was re-run, not re-stamped: go test ./internal/cryptokit passes, so consumer tests still exist and still run. The scenario question is untouched, because a regeneration cannot make a judged criterion measured. Having now fired four times for the same reason, the finding is no longer that the subject is coarse; it is that this row will re-stale on every cryptokit regeneration until either the ruling is retired or someone accepts the narrowing tradeoff already written down here. Left coarse again, deliberately, and this sentence is the fourth receipt. Re-derived a FIFTH time at 37c08ca, after cecac2c, ab18a54, 76c1566 and the census-hygiene merge each regenerated or repinned internal/cryptokit -- the same churn class again, and the fifth firing of a prediction this row made three derivations ago. The premise was re-run, not re-stamped: go test ./internal/cryptokit passes, so consumer tests still exist and still run. The scenario question is untouched. The two dispositions this row has been offered since -- retire the ruling, or narrow the subject from the directory to the consumer tests themselves -- are both still open and both still someone's decision to make, not a re-derivation's. Re-derived a SIXTH time at a8ff88c, after e58d5e6 regenerated internal/cryptokit to adopt the generator's swiftString0 spelling of a String temporary: a local-variable rename across twelve call sites, with no binding, symbol, plan or refusal changed, and 123 accepted / 494 refused unchanged. That is the generated-byte churn class this row named three derivations ago. The premise was re-run, not re-stamped: go test ./internal/cryptokit passes, so consumer tests still exist and still run. The scenario question is untouched, because renaming a local in generated code cannot make a judged criterion measured. This firing teaches nothing the row had not already predicted in writing, which is itself the argument for settling it rather than receipting it a seventh time. Both dispositions remain open and remain someone's decision. Sixth receipt. SETTLED at c9df39c, instead of a seventh receipt. The row predicted this firing three derivations ago and asked twice for a disposition, so receipting it again would be the formality it warns against. It named two options, retire the ruling or narrow the subject, and rejected narrowing because it 'would stop firing if the consumer tests were deleted'. That tradeoff does not exist. Both tests this row cites, TestF1Consumer and TestF1CryptoKitRunningConsumer, live in one hand-written file, internal/cryptokit/f1_consumer_join_darwin_test.go, which no regeneration writes. LastTouchCommit resolves a file exactly as it resolves a directory, and deleting or gutting that file IS a touch of that path, so the narrowed subject still fires on the event the row wanted to catch and no longer fires on generated-byte churn. The premise was re-run, not re-stamped: go test ./internal/cryptokit passes, so consumer tests still exist and still run, and the scenario question is untouched because narrowing a subject cannot make a judged criterion measured. Retiring the ruling remains open and remains someone else's decision; this changes only which touches are capable of staling it",
		},
		// --- milestone rows (section-5 ledger :866-897, re-derived at
		//ebbe131; wired = the tests the auditor named, ExpectPass guards
		//pass-by-finding-nothing) ---
		{ID: "B0", Note: "TestB0LedgerGate + ProvenanceTeeth + MutationTeeth",
			Cmd: goTest("./swiftgen", "TestB0LedgerGate|TestB0LedgerProvenanceTeeth|TestB0LedgerMutationTeeth"), ExpectPass: true},
		{ID: "B1", Note: "TestB1PlansValidate + SerializationDeterministic + PlanMutationTeeth",
			Cmd: goTest("./swiftgen", "TestB1PlansValidate|TestB1PlanSerializationDeterministic|TestB1PlanMutationTeeth"), ExpectPass: true},
		{ID: "B2", Note: "TestB2AggregateMutationTeeth + B2vVectorPlan/MutationTeeth",
			Cmd: goTest("./swiftgen", "TestB2AggregateMutationTeeth|TestB2vVectorPlan|TestB2vVectorMutationTeeth"), ExpectPass: true},
		{ID: "B4", Heavy: true, Note: "TestB4InOutAndThrows/B4bResilientInOut/B4cNonTrivialInOut teeth",
			Cmd: goTestTagged("./swiftgen", "TestB4InOutAndThrowsMutationTeeth|TestB4bResilientInOutTeeth|TestB4cNonTrivialInOutTeeth"), ExpectPass: true},
		{ID: "C1", Heavy: true, Note: "TestC1aClosureMutationTeeth + TestC1PanicEscapeMutationTeeth",
			Cmd: goTestTagged("./swiftgen", "TestC1aClosureMutationTeeth|TestC1PanicEscapeMutationTeeth"), ExpectPass: true},
		{ID: "C2", Heavy: true, Note: "TestC2cCallback/Generation MutationTeeth + untagged TestC2c*",
			Cmd: goTestTagged("./swiftgen", "TestC2c"), ExpectPass: true},
		{ID: "D1", Heavy: true, Note: "TAGGED TestD1DispatchMutationTeeth (~243s) + untagged swiftdispatch D1 differentials",
			Cmds: []*exec.Cmd{
				goTestTagged("./swiftgen", "TestD1DispatchMutationTeeth"),
				goTest("./swiftdispatch", "TestD1"),
			}, ExpectPass: true},
		{ID: "T1", Heavy: true, Note: "T1a/T1b/T1c mutation+metadata+absence teeth",
			Cmd: goTestTagged("./swiftgen", "TestT1aGenericMutationTeeth|TestT1bGenerationMutationTeeth|TestT1bMetadataOrderSwapGate|TestT1cMetadataAndWitnessTeeth|TestT1cAbsenceGateTeeth"), ExpectPass: true},
		{ID: "T2", Heavy: true, Note: "T2a existential/residency + T2b opaque/generated-opaque teeth",
			Cmd: goTestTagged("./swiftgen", "TestT2aExistentialMutationTeeth|TestT2aResidencyMutationTeeth|TestT2bOpaqueMutationTeeth|TestT2bGeneratedOpaqueMutationTeeth"), ExpectPass: true},
		{ID: "T3", Heavy: true, Note: "T3 keypath/subscript/interface/static-emission teeth",
			Cmd: goTestTagged("./swiftgen", "TestT3KeyPathMutationTeeth|TestT3SubscriptMutationTeeth|TestT3InterfaceMutationTeeth|TestT36StaticEmissionTeeth"), ExpectPass: true},
		{ID: "A1", Note: "TestA1AsyncMutationTeeth + TestA1AsyncAdmission*",
			Cmd: goTest("./swiftgen", "TestA1AsyncMutationTeeth|TestA1AsyncAdmission"), ExpectPass: true},
		{ID: "M0", Note: "TestM0CensusGate + CensusMutationTeeth (requires sibling checkout)",
			Cmd: goTest("./internal/census", "TestM0CensusGate|TestM0CensusMutationTeeth"), ExpectPass: true},
		{ID: "S1", Note: "untagged TestS1* incl PlannedSymbolsAreGenerated (sibling required)",
			Cmd: goTest("./swiftui", "TestS1PlannedSymbolsAreGenerated|TestS1GeneratedCallPlanTeeth"), ExpectPass: true,
			NoControl: ""},
		{ID: "F0", Note: "WITHDRAWN 2026-08-26 at b96ab94: prior ExpectedRed denominator claim; TestF0SelectionGate + selection and SDK-pin mutation teeth now pass",
			Cmd: goTest("./swiftgen", "TestF0SelectionGate|TestF0SelectionMutationTeeth|TestF0SDKPinMutationTeeth"), ExpectPass: true},
		{ID: "F2", Note: "TestF2SDKWideAccounting + TestF2Teeth (~31s)",
			Cmd: goTest("./swiftgen", "TestF2SDKWideAccounting|TestF2Teeth"), ExpectPass: true},
		// --- NOT-DERIVABLE rows, each with its reason ---
		{ID: "B3", Subjects: []string{"swiftgen/b3_framework_sole_darwin_test.go", "docs/specs/b3-framework-sole-2026-08-22.md"}, NoControl: "PARTIAL is a scope limit: framework-sole yield declined by measurement; plans/refusals/teeth all pass but the row's grade is judged [verified 37c08ca] reason re-checked after gate-repair work touched the subject, then re-derived at b40919d after a1e2a1a repinned the counterfactual baseline from 417 accepted to 403. Unlike the three re-derivations this table records against directory churn, that touch moved the row's own measurement, so the premise was re-run rather than re-read: go test ./swiftgen -run TestB3 passes all 19 tests, TestB3FrameworkSoleCounterfactual included. The repin is not a yield change. b3c9e6e taught the pipeline to reject a construct it had been accepting, so 14 declarations left the accepted side of the baseline; the framework-sole DELTA the row grades is measured against that baseline on both sides and is unmoved. The grade stays judged for the original reason, which no count can settle. Re-derived again at 37c08ca after 950eef2 repinned the same counterfactual baseline a second time, 403 accepted to 430, because 469989c routes owned-value hashValue getters into TestHashIntoDifferential instead of refusing them and twenty-seven SwiftUI declarations were admitted with nothing lost. Like a1e2a1a this touch moves the row's own measurement, so the premise was re-run rather than re-read: go test ./swiftgen -run TestB3 passes all 19 tests, TestB3FrameworkSoleCounterfactual included. The repin is not a yield change for the same reason as before -- the framework-sole DELTA is measured against the baseline on both sides and is unmoved -- and a grade that is judged cannot be settled by a baseline moving in either direction"},
		{ID: "D2", Note: "TAGGED D2bObjCSelectorDerivationTeeth (repair 907e67d) + untagged D2b derived-selector gates",
			Cmds: []*exec.Cmd{
				goTestTagged("./swiftgen", "TestD2bObjCSelectorDerivationTeeth"),
				goTest("./swiftgen", "TestD2bSelectorIsDerivedNotEchoed|TestD2bDerivedSelectorSelectsTheCompilerThunk"),
			}, ExpectPass: true},
		{ID: "A2", Note: "swiftmainloop actor/main-actor suite (actor calls, reentry, teeth)",
			Cmd: goTest("./swiftmainloop", "Test"), ExpectPass: true},
		{ID: "G1", Subjects: []string{"swiftgen/g1g2_consolidation_darwin_test.go", "swiftinterface"}, NoControl: "consolidation gate green but 'complete interface/symbol model' is a judged criterion [verified 842ad64] (first verified eea280c) — re-derived because eea280c edited the subject file, and unlike 5.4 this staleness fired precisely rather than on directory churn: the row cites the consolidation gate and the consolidation gate changed. Re-read, and the ruling stands. The edit inverted TestG2RuntimeCompatExemptionSurvivesConsolidation from pinning that coreaidelegates was EXEMPT to pinning that it is COVERED, after its exemption's own staleness tooth expired at 0ab3816. That is about enforcing a recorded deployment target before an image loads, which is orthogonal to whether the interface/symbol model is complete. The row is unsound for the original reason, unchanged: completeness here is judged, not measured. Re-derived again at b40919d after afcb37f added attributed-subscript parsing to swiftinterface -- and this time the staleness fired on directory churn after all, the way 5.4 does: the touch is in the subject DIRECTORY, not in the consolidation gate the row actually cites, so the precision noted above was a property of that one touch and not of this row. The premise was re-run: go test ./swiftgen -run TestG1 passes all four consolidation tests, and TestG2ContractIsConsolidated with them. Parsing one more declaration form makes the fact model LARGER, which is exactly the direction a judged completeness criterion cannot be settled by -- a model that grows on each parser fix is one whose completeness nobody is measuring. The ruling stands, strengthened rather than weakened by its own subject. Re-derived again at 37c08ca after 660ec64 gofmt'd the tree and 38a7991 bounded the E1x fixture slice so the block compiles on its own. Both are in the subject DIRECTORY and neither is in the consolidation gate the row cites, which is the directory-churn class already recorded above. The premise was re-run: go test ./swiftgen -run TestG1 passes all four consolidation tests and TestG2ContractIsConsolidated passes with them. A formatting pass and a test's own corpus slice observe no part of the interface/symbol model, so neither can settle a completeness criterion nobody is measuring. Re-derived again at 842ad64 after 420b5db admitted two more escaping shapes, (Swift.String) -> Swift.Void and (String) -> Swift.Void, in measuredClosureParam. That is in the subject DIRECTORY and not in the consolidation gate the row cites -- the directory-churn class recorded above. The premise was re-run: go test ./swiftgen -run TestG1 passes all four consolidation tests and TestG2ContractIsConsolidated passes with them. Admitting one more closure shape makes the fact model LARGER, the same direction as the attributed-subscript touch, and a judged completeness criterion cannot be settled by a model that grows every time a shape is admitted. The ruling stands"},
		// Re-derived at f89bd54, which changed what this row is waiting on.
		// The old reason named the physical observations as the blocker. They
		// are real and still missing, but they were never the binding
		// constraint: Validate required exactly 23 operations while
		// swiftui.Supported has held 48 since 4547196, so no honest artifact
		// could pass and no row could complete for anyone. Both rows verified
		// still skeletons at this commit: commands null, artifact null, 0 of 6
		// physical fields filled.
		// Re-derived again at 6f1a293, which exported RequiredCommands and added
		// cmd/runtimematrixrun. That changes who owes what: the eight command
		// results and the 48-operation artifact are now producible in one
		// command on any host, so what remains genuinely human is the six
		// physical observations per row. Both rows re-checked and still
		// skeletons: commands null, artifact null, 0 of 6 physical filled.
		{ID: "G2", Subjects: []string{"internal/runtimematrix"}, NoControl: "runtime matrix is K=1/2: one row is complete and two remain skeletons, re-checked at this commit. m4max-complete.json carries its command set, its artifact, and six physical observations attributed to an operator; the two older files are still commands 0, artifact 0, 0 of 6 physical filled. Neither half was ever unbuilt -- cmd/runtimematrixrun produces the commands and the 48-operation artifact, and cmd/runtimematrixobserve walks an operator through the six observations -- and the first complete row confirms the remaining gap is not code: the observations are a person's, and the tool refuses a stdin that is not a terminal precisely so they cannot be supplied any other way. One of the six recorded on m4max is a FAILURE (no application menu, so teardown reads \"running\"), which is what a row looks like when it is evidence rather than a formality [verified 3e17e2d]"},
		{ID: "S2", Note: "TestS2CompositionGate",
			Cmd: goTest("./swiftui", "TestS2CompositionGate"), ExpectPass: true},
		{ID: "S3", Note: "S3StateControlsGate (6d57c5d pairing/dedupe fixes landed); runtime clauses beyond it remain open",
			Cmd: goTest("./swiftui", "TestS3StateControlsGate"), ExpectPass: true},
		{ID: "S4", Note: "TestS4Gate",
			Cmd: goTest("./swiftui", "TestS4Gate"), ExpectPass: true},
		{ID: "S5", Note: "TestS5Gate",
			Cmd: goTest("./swiftui", "TestS5Gate"), ExpectPass: true},
		{ID: "S6-R", Note: "freeze artifact s6r-freeze-20260825.json + integrity gate (7b48fdd); shrink tooth proven",
			Cmd: goTest("./internal/census", "TestS6RFreeze"), ExpectPass: true},
		{ID: "F1", Note: "WITHDRAWN 2026-08-26 at b96ab94: prior ExpectedRed closure-admission claim; consumer joins + TestF1ClosureAdmission now pass; CoreAI model-chain asset remains outside this row",
			Cmds: []*exec.Cmd{
				goTest("./internal/cryptokit", "TestF1Consumer|TestF1CryptoKitRunningConsumer"),
				goTest("./swiftgen", "TestF1ClosureAdmission"),
			}, ExpectPass: true},
		{ID: "R1", NoControl: "run gateledger -r1 for a live six-clause audit; first composed result was 4/6, derived from clean bundle clones on SDK 26.5 and SDK 27.0; clauses 1 and 6 stayed red [verified 1489531]"},
	}
}

// DerivationRecord is one row's last derived state, stamped with the commit
// it was derived at. The merged report requires every row to carry a record
// whose commit is an ancestor of current HEAD: a row with no fresh derivation
// is a FAILING row, not an absent one.
type DerivationRecord struct {
	Row       RowID  `json:"row"`
	Commit    string `json:"commit"`
	State     State  `json:"state"`
	DerivedAt string `json:"derived_at"`
	Detail    string `json:"detail,omitempty"`
}

// HeadCommit returns the current HEAD hash of the module.
func HeadCommit() (string, error) {
	out, err := exec.Command("git", "-C", ModuleRoot(), "rev-parse", "HEAD").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// IsAncestor reports whether ancestor is an ancestor of head (or equal).
func IsAncestor(ancestor, head string) bool {
	if ancestor == head {
		return true
	}
	return exec.Command("git", "-C", ModuleRoot(), "merge-base", "--is-ancestor",
		ancestor, head).Run() == nil
}

// SaveRecords writes derivation records to path.
func SaveRecords(path string, recs []DerivationRecord) error {
	blob, err := json.MarshalIndent(recs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, blob, 0o644)
}

// LoadRecords reads derivation records from path.
func LoadRecords(path string) ([]DerivationRecord, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var recs []DerivationRecord
	if err := json.Unmarshal(raw, &recs); err != nil {
		return nil, err
	}
	return recs, nil
}

// ModuleRoot returns the directory of this module (best effort), so wired
// package paths resolve regardless of the caller's working directory.
func ModuleRoot() string {
	out, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return "."
	}
	return filepath.Dir(strings.TrimSpace(string(out)))
}

// Derive runs one row's control and reports the state.
//
// Skip detection is by output marker ("--- SKIP"), not by demanding
// SWIFTUI_ORACLE_REQUIRED=1: demanding would convert precondition skips into
// failures and destroy the ran-and-lost versus never-ran distinction the
// three-state model exists to keep. The environment variable stays in the
// caller's hands; this package observes what actually executed.
func Derive(r Row) (State, error) {
	if r.Cmd == nil && len(r.Cmds) == 0 {
		return NotDerivable, nil
	}
	if r.Cmd != nil {
		return deriveOne(r.ID, r.Cmd, r.ExpectPass)
	}
	var failures []string
	var skipNotes []string
	for i, c := range r.Cmds {
		state, err := deriveOne(RowID(fmt.Sprintf("%s[%d]", r.ID, i)), c, r.ExpectPass)
		switch state {
		case Fail:
			failures = append(failures, fmt.Sprintf("cmd[%d]: %v", i, err))
		case Skipped:
			skipNotes = append(skipNotes, fmt.Sprintf("cmd[%d]: %v", i, err))
		}
	}
	if len(failures) > 0 {
		return Fail, fmt.Errorf("%d of %d controls failed: %s", len(failures), len(r.Cmds), strings.Join(failures, "; "))
	}
	if len(skipNotes) > 0 {
		return Skipped, fmt.Errorf("%d of %d controls skipped: %s", len(skipNotes), len(r.Cmds), strings.Join(skipNotes, "; "))
	}
	return Pass, nil
}

func deriveOne(id RowID, c *exec.Cmd, expectPass bool) (State, error) {
	out, err := c.CombinedOutput()
	output := string(out)
	// A non-zero exit outranks a skip line. A child that skips one test
	// and fails another prints both, and reading the skip first reported
	// the row as SKIPPED with the failure nowhere in the message. The
	// clause comparison is against Pass, so the gate still went red, but
	// the operator was handed the wrong reason for it. A genuine
	// precondition skip exits zero and is unaffected.
	if err != nil {
		return Fail, fmt.Errorf("%v: %s", err, strings.TrimSpace(output))
	}
	if strings.Contains(output, "--- SKIP") {
		return Skipped, fmt.Errorf("control skipped; output tail: %s", skipTail(output))
	}
	if !strings.Contains(output, "--- PASS") && expectPass {
		return Fail, fmt.Errorf("exit 0 with no --- PASS in output (pass-by-finding-nothing): %s", strings.TrimSpace(output))
	}
	return Pass, nil
}

// skipTail extracts the last skip line for the error message so a skipped row
// names WHY it never ran.
func skipTail(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], "--- SKIP") || strings.Contains(lines[i], "SKIP:") {
			marker := strings.TrimSpace(lines[i])
			if i > 0 {
				reason := strings.TrimSpace(lines[i-1])
				if reason != "" && !strings.HasPrefix(reason, "===") {
					return reason + "; " + marker
				}
			}
			return marker
		}
	}
	return "skip marker seen, reason line not captured"
}

// LastTouchCommit returns the newest commit that touched any of paths.
func LastTouchCommit(paths []string) (string, error) {
	args := append([]string{"log", "-1", "--format=%H", "--"}, paths...)
	out, err := exec.Command("git", append([]string{"-C", ModuleRoot()}, args...)...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// ResolveCommit expands a short or full hash to the full hash, failing if the
// commit does not exist in this repository.
func ResolveCommit(short string) (string, error) {
	out, err := exec.Command("git", "-C", ModuleRoot(), "rev-parse", "--verify",
		short+"^{commit}").Output()
	if err != nil {
		return "", fmt.Errorf("rev-parse %s: %v", short, err)
	}
	return strings.TrimSpace(string(out)), nil
}
