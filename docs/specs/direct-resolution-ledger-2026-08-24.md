# The second ledger: direct-resolution call sites — 2026-08-24

Author: records F2923D7E. Commissioned by session-analyzer 8A8CFC97 under
operator direction; discharges the condition path-c's ruling b4104d4 attached
to unblocking Family B ("direct-resolution call sites get their own ledger and
their own count assertion… Neither number may be reported without the other").

## 1. Enumeration (derived from tree at HEAD cfbf524)

Every `a.rt.Symbol/TypeByMangledName/ProtocolBySymbol` site in non-test
`swiftui/*_darwin_arm64.go`: **65 sites across 10 files**. Partition:

| class | definition | sites | ledger |
|---|---|---|---|
| planner-execution | the call goes through `executeS1` with a pinned plan (`s1_call_darwin_arm64.go:26` is the single execution arm; `swiftui_darwin_arm64.go`, `group`, `zstack`, `hstack`, `leaves`, `button`, `toggle` resolve types/conformances whose mangled names COME FROM pinned specs — the plan-support arm) | 31 | PLANNER (pinned by `callplans.json`) |
| direct-execution | identity resolved and invoked WITHOUT executeS1 | 34 | SECOND LEDGER (`direct_resolution.json`) |
| mechanics | runtime infrastructure, not SwiftUI identities (`swift_retain/release/allocObject/deallocObject/getGenericMetadata/getKeyPath`, metatypes `$sSiN/$sSbN`, descriptor lookups) | enumerated per-file in the manifest's `mechanics` arrays | neither — explicitly classified so no gap |

Direct-execution identities, by operation:

- **Binding / BoolBinding** (`binding_darwin_arm64.go`, 7 sites):
  `Binding.init(get:set:)` ×2, `wrappedValue` getter ×2, setter ×2 (+5 mechanics).
- **ForEach / ForEach.KeyedIDs** (`foreach_darwin_arm64.go`, 14 sites):
  non-keyed generic init (`forEachMangled`), keyed init
  `$s7SwiftUI7ForEachVA2A4ViewRzlE_2id7contentACyxq_q0_Gx_s7KeyPathCy7ElementQzq_Gq0_AKctcfC`,
  AnyView type, `Si`, `[Int]`, View/Collection/Hashable protocols (+6 mechanics).
- **Host** (`host_darwin_arm64.go`, 5 sites): NSHostingView type,
  designated + convenience inits, `rootD0` setter ×2 (+2 mechanics).
- **TEST-SUPPORT** (`vstack_copy_darwin_arm64.go`, 8 sites): center getter etc.;
  consumed only by probes/tests — ledgered separately so it cannot masquerade
  as production surface.

## 2. Count assertion

`TestDirectResolutionLedger` (`swiftui/direct_resolution_ledger_darwin_arm64_test.go`),
untagged, no lane required. Manifest:
`internal/swiftuiprobe/testdata/v2/direct_resolution.json`. Goes red on:

- a pinned identity string disappearing from its anchored file (content check,
  not count-only);
- ANY new rt.* resolution site appearing in a ledgered file without a manifest
  update (count mismatch both directions — additions are also unaccounted);
- a ledgered operation name vanishing from operations.json (cross-ledger join
  drift);
- the planner-side pins (`calls`/`lookups`) vanishing from callplans.json.

Status: PASS at cfbf524. First verified red would be any of the above.

## 3. Reporting rule, mechanical

`scripts/count-ledgers.sh` prints BOTH ledgers or fails:

```
PLANNER LEDGER (callplans.json): {"calls":57,"lookups":25} ; operations census: 48
SECOND LEDGER (direct_resolution.json): identities=14 across 34 resolution sites
RULE: report both lines together or neither.
```

Reports quoting one number alone are now visibly incomplete against script
output.

## 4. No double-count, no gap

- **No overlap**: the classes partition by source line — a resolution site is
  exactly one line and carries exactly one class. Planner-execution sites'
  mangled names originate in `s1_callplans.gen.go` (generator-pinned);
  direct-execution sites' names are hand-authored literals in planner-free
  files.
- **No gap**: all 65 sites are accounted (31 planner-support + 34 second-ledger;
  mechanics sites live INSIDE those 34 and are itemized separately within it).
  The mixed files (button/hstack/leaves/toggle/swiftui_darwin_arm64) contain no
  identity execution outside executeS1 — verified by reading each rt.* line
  (they resolve types/conformances for erase steps whose calls go through
  executeS1).
- **Cross-check**: every second-ledger operation (Binding, ForEach.KeyedIDs,
  Host) exists in operations.json — asserted by the gate test itself.

The negative-result clause of b4104d4 falsifier 3 does NOT fire: the two
ledgers cover both classes without overlap or gaps, so routing-everything-
through-one-planner remains a convenience tradeoff rather than an accounting
necessity.

## What I did not establish

- That the manifest's identity list is EXHAUSTIVE over semantic calls (it is
  exhaustive over current SOURCE SITES by construction; a future site added in
  a new file will red the count only if that file is added to the ledgered set
  — new-file creation escapes until someone ledger it).
- That vstack_copy's TEST-SUPPORT classification holds forever; if a production
  path starts calling CopyForTest helpers, the class boundary must move.
- Runtime resolvability of each pinned symbol TODAY (this ledger pins source
  text; instruments' dlsym work covers the runtime arm).
