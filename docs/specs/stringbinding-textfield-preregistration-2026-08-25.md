# StringBinding + TextField preregistration — first absent S3 control

Author: path-a (7A91760B). Base: shared main at S3-coverage-ledger lineage
(400e839 + gate-refusal amendment 843bbaa; exact parent re-verified at code
commit time per A7). Preregistration committed before any implementation;
sha256 goes in the landing commit message.

## Measured premises (probed at HEAD under runtime, not assumed)

P1. Binding<String> generic metadata ("7SwiftUI7BindingVySSG"):
    size=32, stride=32, flags=0x30007 (=isNonPOD|isNonInline|align 8),
    extraInhabitants=2147483647. NON-TRIVIAL: copy/destroy MUST route
    through the value witness table; the IntState bare-cell mechanism
    cannot be carried across. (Analyzer caution vindicated with more
    precision than predicted: 32 bytes, not 16.)
P2. Symbols resolve live: wrappedValue getter/setter specialized for
    String ($s7SwiftUI7BindingVySSG12wrappedValue{xvg,xvs}) AND
    Binding<String>.init(getter:setter:)
    ($s7SwiftUI7BindingVySSG3get3setACyxSSGxyc_ySctcfC) — all three
    resolved without error via rt.Symbol.
P3. Probe runs were executed during a lane-ownership race window
    (claimed-failed but owner file vanished mid-check). They were pure
    metadata/symbol resolution — no windows, no rendering — but this is
    logged as process debt: probes after a failed claim should have been
    deferred until the lane settled.

## Deliverable

1. `App.StringBinding(initial string)` returning *StringBinding with
   Value/Set/Close mirroring the Binding surface (binding_darwin_arm64.go
   pattern), holding a ManagedValue of Binding<String> built through
   P2's init(getter:setter:) with Go closures routed through NEW
   string-aware trampolines: the get/set callback ABI uses an indirect
   result buffer (16-byte non-POD String) and swiftstring conversion —
   NOT the int64 register cell.
2. `App.TextField(label string, binding *StringBinding)` mirroring
   Toggle's consumption shape (toggle_darwin_arm64.go:18).
3. Oracle/mutation pair pinned in operations.json ONLY IF the v2gen
   manifest flow requires it for supported.gen.go listing; otherwise
   tagged witnesses follow the Toggle precedent (child + oracle/mutation
   wrappers). Counts discipline: any operations.json/callplans.json touch
   updates pins explicitly; target remains zero ledger movement unless
   TextField construction genuinely needs a new call plan — measured
   during implementation, never assumed.

## Falsifiers

F1. Behavior: round-trip (initial readback, Go Set → readback, Swift-side
    set via accessor → Go Value sees it), two-instance cross-talk, Close
    refusal — any failure vs the Binding(int64) behavioral contract.
F2. Physical-edit gate: TextField rendered under Host; accessibility-driven
    text change reaches the Go side (Swift-to-Go callback), and Go Set
    updates the rendered field. If the AX edit path cannot be driven, that
    is reported as uncovered — not papered over.
F3. Controls vacuous: scratch mutation of an expectation fires RED through
    the intended assertion path.
F4. Counts move from 57/25/48 without an explicit pinned manifest change.

## Explicitly out of scope (recorded refusals/boundaries)

- Generation counter: refused as gate subject (843bbaa); built only if
  StringBinding correctness demands it, decided during implementation on
  measured need, never to satisfy the roadmap tooth.
- Picker/Slider/Stepper/DatePicker/focus/validation: later S3 slices.

## Gate sequence

g1. Null PASS on base before mutation proofs.
g2. Scratch compiling mutations -> RED both directions -> precise restore.
g3. Landed tree: full ./... + witness counts by grep + merge-base
    --is-ancestor check BEFORE reporting closed.

---

## HOLD BANNER (2026-08-25, path-a): implementation SUSPENDED pending IR-oracle boundary map

Per fleet hold (analyzer relay, user direction): swiftc -emit-ir tooling may
state ABI facts this preregistration currently plans to measure by hand.
Measured premises P1/P2 remain valid as of their probe date, but if the IR
oracle validates against the 130-symbol hand-pinned test set,
Binding<String>'s declaration shape should be read from compiler output
before any trampoline work begins. Do NOT implement from this document
until the hold lifts or the brief changes. Nothing here is discarded — it
becomes the implementation plan either way.
