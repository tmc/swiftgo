# Post-Plan-013 counterfactuals, 2026-08-22

These measurements answer the two live follow-ups after Plan 013. They license
no admission change.

## Metatype-self remeasurement

[PROVED] The metatype-self sole counterfactual was rerun at `6645dd2` with the
same accepted-index instrument used for the pre-Plan-013 record. The result is
unchanged:

| Module | Current population | Sole gains |
|---|---:|---:|
| CryptoKit | 1 | 0 |
| Foundation | 84 | 6 |
| SwiftUI | 183 | 2 |
| **Total** | **268** | **8** |

The eight identities are the same six Foundation and two SwiftUI struct static
functions recorded before Plan 013. Plan 013 did not lift the broad getter-kind
gate; it admitted a narrow compound receiver path. The predicted dependency
release therefore did not occur.

[DECISION] Do not implement metatype-self for eight sole gains. This is now a
post-Plan-013 decline, not a stale precondition. A future broad getter-kind
admission would change the upstream gate and must trigger another measurement.

Artifact: `metatype-self-post-plan013-2026-08-22.json`. The retained full run is
`~/tmp/swiftgo-metatype-post013-report.json`, SHA-256
`9a7bd906a397638864e9c6f1aef8db227386a5408a7dd33d2990d52b1a97031c`.

## Receiver-initializer parameter stage

[PROVED] The current stage diagnostic has 37 Foundation methods behind
`receiver initializer parameters have unsupported Go lowering`, not the earlier
34-row estimate. Thirty-three are members of `Foundation.Calendar`, whose sole
public initializer takes `Foundation.Calendar.Identifier`, a frozen no-payload
enum. The other four are two `DateComponents` and two
`ByteCountFormatStyle` members.

[PROVED] A counterfactual admitted `Calendar.Identifier` as one integer-word
receiver-initializer argument and reran all three modules. The movement control
held: 33 rows left the target reason. They all reached
`receiver initializer cannot be mangled or resolved`; four rows remained on
the original reason. Accepted-index deltas were 0 gained and 0 lost in
CryptoKit, Foundation, and SwiftUI.

[DECISION] Do not implement this receiver argument widening as a sole slice.
It opens no binding. The Calendar path is a dependency stack whose next member
is initializer symbol derivation/resolution, followed by member-specific
parameter and result lowerings visible in the declarations themselves.

Artifact: `calendar-receiver-counterfactual-2026-08-22.json`.

## Correction, 2026-08-22

The sentence above saying the predicted metatype dependency release did not
occur overstates what this run tested. Plan 013 was a narrow nested-receiver
and stored-`let` slice; it did not lift the broad getter-kind gate. The earlier
dependency claim is therefore **UNTESTED**, not refuted.

The three populations describe different positions in the gate chain: 866
metatype-self rows appear after C019's getter-kind lift, 268 appear on the
unlifted baseline, and 8 are sole gains on that baseline. The present decision
is to defer implementation pending a future broad getter lift, then rerun the
sole counterfactual. It is not a retirement of the rung on the number 8.

## Receiver dependency follow-up, 2026-08-22

[PROVED] The next receiver stage contains 34 methods on 23 receiver types with
zero usable initializers. Nineteen of those types declare no public
initializer in the parsed interface. The other four expose only downstream
blocked candidates: two decoder initializers are throwing, `TimeZone` has
decoder and optional-copy shapes, and `AnimationTimelineSchedule` takes an
optional `Double`. This is not one initializer gate that can be lifted. It is
a producer/acquisition dependency: an owning receiver cannot be fabricated
when the framework exposes no public construction path.

[PROVED] The next parameter-lowering stage has 31 methods. Its largest coherent
value family is 11 `SetAlgebra` methods taking either
`AccessibilityTechnologies` or `TableColumnCustomizationBehavior`. A detached
counterfactual gave those parameter types one pointer-sized carrier while
leaving symbol, result, and all other gates real. All 11 rows moved off the
parameter reason. SwiftUI gained exactly two accepted declarations and lost
none: `AccessibilityTechnologies.contains(_:)` and the receiver's `init()`.
The remaining ten rows reached named downstream gates: six resilient
same-type results, three Void results, and one unresolved nominal kind for the
nested `Element` alias. CryptoKit and Foundation changed by zero.

[DECISION] Do not implement a general receiver-valued parameter path for two
accepted declarations. The ABI carrier and ownership still need a caller-side
measurement before code, and the per-binding valid-sample mechanism is not yet
reusable here: its schema is `[][]int`, it keys only receiver initializers, and
validation rejects every non-`int` initializer argument. A receiver-valued
method sample would need to construct and retain a second owned wrapper, not
choose another integer constant.

Artifact: `receiver-dependency-counterfactuals-2026-08-22.json`.
