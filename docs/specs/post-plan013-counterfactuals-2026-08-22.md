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
