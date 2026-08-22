# Plan 013 compound Step 4, 2026-08-22

## Result

[PROVED] The original Step 4 prediction of one fixture acceptance gain is
refuted after Steps 2 and 3. At `f297c88` plus the preregistered `!d.IsLet`
predicate, the fixture moves from 334 to 345 accepted declarations: 11 gained,
0 lost.

[READ] The mechanism is compound. Steps 2 and 3 make nested receiver metadata,
initializer, and accessor symbols derivable. Step 4 stops fabricating a setter
for stored `let` properties. Together they make five receiver wrappers
complete; neither observation revises the original prediction made before the
compound path was known.

## Execution proof

[PROVED] `TestPlan013CompoundBindingsExecute` generated the fixture package,
constructed the five newly complete receiver wrappers, and called all six
gained getters. The values were:

| Swift expression | observed value |
|---|---:|
| `SwiftarrayxTracker(id: 101).id` | 101 |
| `SwifterrorxNativeError(code: 202).code` | 202 |
| `SwifterrorxLocalizedError(code: 303).code` | 303 |
| `T2axTracker(id: 404).id` | 404 |
| `T2bxOwnedStorage(code: 505).code` | 505 |
| `T2bxAnyValueStorage(code: 606).code` | 606 |

[PROVED] `TestPlan013InitializersAreUnique` inspected the parsed fixture and
found exactly one public initializer for each of the five newly admitted
wrappers. Each has one `Swift.Int` parameter, labelled `id` for the two tracker
types and `code` for the other three. The selected initializer is therefore
the only candidate, not merely a reachable overload.

Command and retained output:

```
go test -count=1 -timeout 90m ./swiftgen \
  -run '^(TestPlan013CompoundBindingsExecute|TestPlan013InitializersAreUnique)$' -v
```

Output: `~/tmp/swiftgo-plan013-call-proof.txt`.

## Symbol-stability proof

[PROVED] The same accepted-row serializer ran in two real trees, not through a
simulated switch:

- before: detached `8dd112f`, 334 accepted rows
- after: `f297c88` plus Step 4, 345 accepted rows

Every accepted row carried at least one non-empty mangled symbol. Joining by
declaration index produced 11 gained, 0 lost, and 0 changed symbol lists among
the 334 common accepted declarations. This closes the accepted-to-accepted
blind spot in the former identity-only artifact.

Retained artifacts:

- `plan-013-symbols-before-2026-08-22.json`
- `plan-013-symbols-after-2026-08-22.json`
- `plan-013-symbol-diff-2026-08-22.json`

No ledger, golden, retrodiction constant, or CryptoKit output was regenerated
before these two proofs passed.

## LightweightCodeRequirements execution

[PROVED] The receiver path was widened for exactly `Swift.Int64` constructor
arguments and getter results. Mutable Int64 properties remain refused because
their setter shape was not part of this measurement. Nested receiver Go names
are flattened by nominal component, so
`ProcessCodeSigningFlags.ValueSet` becomes the valid Go identifier
`ProcessCodeSigningFlagsValueSet` rather than source containing a dot.

[PROVED] The real framework run reports exactly 4 accepted and 195 refused:

- `ProcessCodeSigningFlags.ValueSet.init(rawValue:)`
- `ProcessCodeSigningFlags.ValueSet.rawValue.getter`
- `OnDiskCodeSigningFlags.ValueSet.init(rawValue:)`
- `OnDiskCodeSigningFlags.ValueSet.rawValue.getter`

The generated package formats, compiles, opens the shipping framework, and its
Swift-vs-Go differential passes. `TestPlan013LWCRMutationTeeth` first runs the
unmodified gate green, removes the Int64 lowering, and observes the acceptance
assertion fail. The mutation is caught by an assertion rather than a build
error or fault.

## CryptoKit sample-domain STOP

[PROVED] CryptoKit regeneration gains exactly two declarations and loses none:
`SymmetricKeySize.init(bitCount:)` and `bitCount.getter`, moving 31 to 33
accepted after the earlier resilient-result slice.

[PROVED] The binding itself works for an admitted input:
`NewSymmetricKeySize(128).BitCount()` returns 128, agreeing with Swift.
However, the generic generated differential supplies 3 and -3. CryptoKit
requires a positive multiple of eight; Swift traps for those samples before a
comparison occurs. The frozen 31/491 K1 expectations were not changed. The
generated files remain pending an owner decision between a valid-sample
mechanism and an explicit scoped differential policy.

## Correction and completion, 2026-08-22

[PROVED] Owner direction licensed a per-binding valid-sample mechanism rather
than an exemption. Commit `dc74e9a` records a hashed `-verify-samples` input;
each row names its declaration identity, its provenance, and distinct integer
argument rows. Generation fails on a missing source, an unmatched or duplicate
identity, an empty or repeated row set, or an arity/type mismatch.

[PROVED] CryptoKit's sample input derives its values from the framework's own
`SymmetricKeySize.bits128`, `bits192`, and `bits256` declarations. The generated
differential now calls `SymmetricKeySize(bitCount:)` with exactly 128, 192, and
256; the former duplicate `3` rows and the invalid `-3` row are gone. The
unmodified differential is green. A targeted mutation makes only
`SymmetricKeySize.bitCount` return the next integer and is caught by an
assertion after a green null control.

[PROVED] Proof 1 was rerun after the sampler landed. The fixture execution gate
constructs the five selected initializers and calls all six gained getters;
the initializer gate confirms each selected initializer is the sole public
candidate with the stated label and `Swift.Int` parameter. Proof 2 remains 11
gained, 0 lost, and 0 changed symbols across the 334 common accepted rows.

[PROVED] Regenerated accounting is fixture 345 accepted and 342 refused, and
CryptoKit 33 accepted and 489 refused. `go test -count=1 -timeout 90m ./...`
passes.

[UNRELATED RED] The separately tagged SwiftUI oracle suite was run rather than
treated as covered by `./...`. It is red on this host. A detached `cfe6ce3`
control reproduces the same T10/T13/T16/T17 interaction-sentinel failures and
T22 callback fault; that control also lacks its expected sibling SwiftUI bridge
path. The tagged suite is therefore not reported green and its overlapping
failure predates Plan 013.

## Tagged-suite correction, 2026-08-22

The unrelated-red paragraph above under-reports the completed-run failure set,
and its original control had a second variable: the detached worktree could
not see the real sibling `../swiftui` bridge. A replacement `cfe6ce3` control
was built at a sibling path that could. With

```
go test -count=1 -timeout 90m -tags swiftuioracle -v ./internal/swiftuiprobe/
```

HEAD `6645dd2` and the control each ran 71 top-level tests. Both produced 49
passes and the same 22 failures, in the same order, with an empty verdict-set
diff:

```
TestT10ButtonInteractionOracle
TestT10ButtonInteractionMutation
TestT10PuregoButtonInteraction
TestT13VisibleButtonOracle
TestT13VisibleButtonActionMutation
TestT16CGEventPostDiagnosisOracle
TestT16CGEventRunLoopOracle
TestT16CGEventPostDiagnosisMutation
TestT17CallbackRoutingOracle
TestT17CallbackRoutingMutation
TestT17CallbackCrossRouteMutation
TestT17CallbackRetirementOracle
TestT17CallbackRetirementMutation
TestT21TwoButtonsOneTreeOracle
TestT21SwappedTreeMutation
TestT21CrossRouteMutation
TestT22BindingRoundTripOracle
TestT22WrongCellMutation
TestT23ForEachOracle
TestT23SwappedContentMutation
TestT23IdentityBreakMutation
TestT23KeyedInitializerMutation
```

This proves Plan 013 did not change the verdict set of the two completed runs.
It does not make 22 the suite's complete stable red set. Two of four observed
runs across two sessions aborted in `TestT29CompiledKeyPath` with an
intermittent SIGSEGV through `initT29.func1`, `purego.callbackWrap`,
`probeMsgSend`, and `t10WindowForHost`. One abort left no per-test output; the
other occurred after T23. The crash point therefore is not fixed and can hide
a different suffix of the suite. No rate more precise than at least two
crashes in four observations is supported, and a future single green run is
not credible evidence until T29 is fixed or sampled under a stated protocol.

Raw completed-run and crash transcripts:

- `swiftuiprobe-head-6645dd2-2026-08-22.txt`
- `swiftuiprobe-control-cfe6ce3-2026-08-22.txt`
- `swiftuiprobe-head-6645dd2-crash-2026-08-22.txt`
