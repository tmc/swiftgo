# Refusal rule audit, 2026-09-07

Matching changes are layered onto semantic baseline `913005381811f7305fa5b03a993149bf13220b49`. Mechanism definitions, class evidence and reporting are unchanged. This is a retained-corpus and finite-control audit, not a new SDK census or a proof about every future reason.

## Population and lineage

The original frozen manifest has SHA256 `aa020ee58b276b252c1667a5c2a91b2a3ffb0331e8dada22bdd61b49772bea0a`. It records 89 pairs for 88 original nonforeign lineages, including the two replacements of original deinitializer rule4. Original foreign rule9 is opaque and excluded from this audit.

Original46's proposed positive `initializer constructor name collision: NewWidget` was independently refuted as unattainable in the emitting branch. The separately frozen replacement uses `NewWidgetWithDefault`: two distinct zero-parameter declaration objects enter receiverConstructorGoNames' collision branch. This establishes an emitter-input construction, not a legal duplicate Swift declaration or a measured SDK path. The original invalid positive remains preserved and must be rejected.

Original64's `nothing to compare against` positive was semantic-only. A bounded search of35 non-test Go files in swiftgen and swiftinterface found no non-ObjC emitter, and the complete retained corpus had zero attributable rows (the four phrase hits were excluded ObjC). The unsupported predicate was retired, with its positive required to remain unclassified. This is not proof that no emitter could ever exist. Actual Void-return grammar remains tested under original65.

Thus87 original lineages remain active, one is retired, and the deinitializer split adds one predicate:88 active nonforeign predicates, plus one unchanged opaque foreign predicate. Every active predicate has its own positive reach check, including predicates with zero retained-corpus hits. The preserved original manifest was not qualified untouched:46 has a reviewed replacement and64 is a retirement assertion.

## Matching and refutations

Substring acceptance was replaced with anchored explanatory clauses derived from the emitting source. The fixture's per-pair rationale and classifier-lineages.json preserve the original provenance and repair lineage. Each sequential audit stopped at its first false acceptance; repairs were followed by a restored-original-predicate red mutation, then restoration and a resumed audit. Frozen negatives were not weakened to fit the implementation.

A corpus pass after the initial clause repairs exposed99 unclassified rows across58 reasons. swiftgen/shape.go composes known variadic, array, optional, dictionary-key/value and set wrappers. The matching grammar now unwraps those contexts while retaining the terminal explanatory clause. A subsequent independent negative exposed greedy type text swallowing diagnostic prose. The final parser finds only a top-level separator, validates balanced Swift type syntax, and preserves colons inside tuples and dictionaries. Six preregistered diagnostic-colon negatives, the original greedy-parser mutation, and the retained corpus distinguish these cases. Unsupported future type syntax fails closed; this helper is not a complete Swift parser.

Deinitializer clauses require whole-reason anchors; a historical-diagnostic prefix cannot supply the current explanation. Obsoleted matching is restricted to the retained macOS15.0/target26.0 reason because its IMPOSSIBLE evidence covers only the six reviewed Charts declarations. A bare future27.0/28.0 reason is source-valid syntax but lacks that evidence and must remain unclassified. The reason-only API cannot distinguish a future declaration with exactly the same text; identity attribution is outside this rule audit.

Patterns compile once. Invalid patterns return an explicit initialization error to tests and classification fails closed, without a panic. No mechanism basis or class is broadened by grammar recognition.

## Reproduction and qualification

From cmd/sdkcensus, run the offline controls:

```
GOMAXPROCS=4 GOWORK=off GOFLAGS=-p=1 go test -json -count=1 -timeout 90m -run '^TestRefusal' .
```

Set `SWIFTGO_RULE_CORPUS` to the retained JSONL to enable TestRefusalRetainedCorpus; it otherwise skips explicitly. Expected SHA256 is `70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c`. Population guards require50,694 raw rows,47,824 refusals and3,626 reasons; excluding1,696 opaque foreign rows leaves46,128 rows and3,439 reasons. The candidate passed these guards with zero unclassified retained reasons. These tests do not walk SDKs.

The original harness was personally qualified with missing corpus, omitted control, always-unclassified positives, catchall negatives and an unmatched selector. An existing empty corpus was separately exercised and observed at zero rows; it was not relabeled from missing-path evidence. Full-positive and full-negative mutations traversed their intended populations. The packaged control test repeats these full-population mutations. Missing named tests must fail the external runner even when Go exits zero. Every mutation used a copied backup and a checked byte-identical restoration. Raw JSON events, commands, PIDs, durations and failed runs remain in the execution receipt directory; finite controls cannot prove a general no-default theorem.

## Evidence retention

Scratch evidence is under `~/tmp/agent-collab/swiftgo/rule-controls-execution-b15446a`; the preregistration is under `rule-controls-20260907-independent` beside it. The append-only repair journal records each stopping boundary. One helper-import mistake reran a now-repaired deinitializer arm and overwrote its first-red-named log. The replay is retained separately, and the independently reproduced original-mutation red still records both identical false acceptances. No unique failure mechanism was lost. The first Go startup delay was sampled but not timed precisely; its exact duration is unmeasured. Later candidate runs record exact process durations.

Independent final review and the coordinator's post-integration gate are separate acceptance steps; this document records the candidate's bounded evidence, not their completion.
