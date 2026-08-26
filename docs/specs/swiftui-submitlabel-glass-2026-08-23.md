# Queue item 1 — SubmitLabel.done and GlassEffectTransition.identity

Preregistration. Written and committed BEFORE authoring any entry, per the
handoff contract. Owner AE0DCC58.

## BEFORE conservation, frozen

    36 S1 calls / 18 S1 lookups / 36 Supported operations   at HEAD 46a3322

Read from `internal/swiftuiprobe/testdata/s1/callplans.json` and
`internal/swiftuiprobe/testdata/v2/operations.json`, not copied from a prior
record.

## Predicted AFTER, with the arithmetic and its basis

The basis is the ToolbarRole footprint, which is the closest landed analogue
and is measured rather than assumed:

    call    ToolbarRoleEditor     static SwiftUI.ToolbarRole.editor.getter
    call    ModifierToolbarRole   SwiftUI.View.toolbarRole(SwiftUI.ToolbarRole)
    lookup  TypeToolbarRole       SwiftUI.ToolbarRole
    op      View.ToolbarRoleEditor  naming all three identities

So a leaf of this shape contributes **+2 calls, +1 lookup, +1 operation**. The
lookup exists because the value is `sret(%swift.opaque)` — resilient, so the
caller needs metadata for its size. Both leaves here are `sret(%swift.opaque)`,
identical to ToolbarRole.

Two leaves at that footprint:

    calls     36 + 2 + 2 = 40
    lookups   18 + 1 + 1 = 20
    ops       36 + 1 + 1 = 38

**Predicted AFTER: 40 / 20 / 38.**

### Stated uncertainty, both branches predicted

The one place I am unsure is whether `GlassEffectTransition` needs a witness
lookup beyond its type metadata. I predict it does NOT, because
`glassEffectTransition` takes only the transition value and the `SwiftUI.View`
protocol lookup is already a shared exemption rather than a per-capability
entry. If that is wrong the result is **40 / 21 / 38**, and the extra lookup
would be a Glass witness. I am recording both so that either outcome is a
scored prediction rather than a retrofit.

## Exemptions: predicted NONE for either leaf

Both are real S1 identities with measured consumers, which is why they are
queue item 1. `nonS1SupportedExemptions` stays at nine. If authoring appears to
require an exemption, that is a signal to STOP AND REPORT, not to add one —
every addition to that map is a new hole.

## Measured before authoring, and not preregistered by anyone

`glassEffectTransition` is `@_Concurrency.MainActor @preconcurrency`, while
`submitLabel` and the landed `toolbarRole` are `nonisolated`. Neither 4700E2BD
nor I preregistered an isolation axis; it surfaced while establishing the
arithmetic basis above. Recording it as an unpreregistered finding rather than
claiming a predicted split.

It is **not** an ABI difference. Both consumers declare identically:

    submitLabel           (ptr noalias sret(%swift.opaque), ptr noalias, ptr, ptr, ptr noalias swiftself)
    glassEffectTransition (ptr noalias sret(%swift.opaque), ptr noalias, ptr, ptr, ptr noalias swiftself)

`@MainActor` on a synchronous function is a compile-time isolation constraint
and adds no parameter and no convention change. So it needs no schema field and
does not split the queue item on convention — the premise item 1 was admitted
on still holds.

It IS a use constraint, and this repository has been bitten by exactly this
before: a `@MainActor` API called off the main thread compiles and then hangs.
Consequence for the teeth below: the Glass consumer tooth must exercise its
call ON THE MAIN THREAD, and a Glass consumer tooth that passes while running
off-main would be evidence the tooth is not reaching the API.

## The teeth, preregistered before writing

Four teeth, one per identity per role, each with its own fabricated symbol —
not one tooth wearing four labels:

1. SubmitLabel getter — fabricated symbol on `static SwiftUI.SubmitLabel.done.getter`
2. SubmitLabel consumer — fabricated symbol on `SwiftUI.View.submitLabel(SwiftUI.SubmitLabel)`
3. Glass getter — fabricated symbol on `static SwiftUI.GlassEffectTransition.identity.getter`
4. Glass consumer — fabricated symbol on `SwiftUI.View.glassEffectTransition(SwiftUI.GlassEffectTransition)`

Each runs a null control FIRST, then asserts on a marker specific to its own
mutation. A tooth accepting "it failed somehow" cannot distinguish its own
defect from a broken harness, and this session has already produced two
harnesses that failed convincingly for unrelated reasons.

Because both values are `sret`, the assertion covering the indirect-result path
must be one a symbol lookup cannot satisfy — the same reason the wrong-tag
tooth had to live in the rendering oracle rather than at symbol level. A tooth
that only proves an address was found does not prove the value arrived.

## Conservation gate must be shown to CATCH the addition

Remove the new entries, watch the gate redden on exactly those names, restore,
regenerate. Green after the fact proves nothing.

## Identity strings to be authored

    static SwiftUI.SubmitLabel.done.getter
      $s7SwiftUI11SubmitLabelV4doneACvgZ                 SwiftUI-resident
    SwiftUI.View.submitLabel(SwiftUI.SubmitLabel)
      $s7SwiftUI4ViewPAAE11submitLabelyQrAA06SubmitE0VF
    SwiftUI.SubmitLabel                                  (type lookup)

    static SwiftUI.GlassEffectTransition.identity.getter
      $s7SwiftUI21GlassEffectTransitionV8identityACvgZ   SwiftUICore-resident, see record 11
    SwiftUI.View.glassEffectTransition(SwiftUI.GlassEffectTransition)
      $s7SwiftUI4ViewPAAE21glassEffectTransitionyQrAA05GlasseF0VF
    SwiftUI.GlassEffectTransition                        (type lookup)

Mangling module per ruling 9. SwiftUICore residence recorded per record 11,
which also carries the re-export falsifier this depends on.

---

## Result, 2026-08-23 (appended after authoring; AE0DCC58)

### Conservation, scored against the preregistration

    BEFORE (HEAD e560d81)   36 calls / 18 lookups / 36 operations
    PREDICTED               40 calls / 20 lookups / 38 operations
    ALTERNATIVE (named)     40 / 21 / 38, if Glass needed a witness lookup
    MEASURED AFTER          40 / 20 / 38

The primary arm hit. The named alternative did NOT hit: GlassEffectTransition
needs only its type metadata, no protocol witness lookup beyond it. Recorded
explicitly so the alternative is not later read as the prediction.

Exemptions: NONE added, as predicted. Neither leaf is in
`nonS1SupportedExemptions` nor `sharedS1IdentityOperations`; each of the six
new identities is backed by exactly one Supported operation.

The two hardcoded totals in `swiftui/generate_test.go` moved 36 -> 40 and
18 -> 20. Those are the arithmetic the gate enforces, not the gate itself.

### The conservation gate CATCHES the addition

Demonstrated before the totals were updated, so the failure is attributable to
the identities rather than to arithmetic. With the four call plans and two
lookups present and the two `operations.json` entries removed,
`TestS1SupportedSharingIsExact` reddens on exactly the six new names and
nothing else:

    S1 identity "SwiftUI.GlassEffectTransition" has neither a Supported operation nor an exemption
    S1 identity "SwiftUI.View.glassEffectTransition(SwiftUI.GlassEffectTransition)" ...
    S1 identity "SwiftUI.SubmitLabel" ...
    S1 identity "SwiftUI.View.submitLabel(SwiftUI.SubmitLabel)" ...
    S1 identity "static SwiftUI.GlassEffectTransition.identity.getter" ...
    S1 identity "static SwiftUI.SubmitLabel.done.getter" ...

Restored and regenerated; the three acceptance gates then pass with the test
count asserted at 3, per the rule at 269e3db.

### The four teeth, each proven RED

Four teeth, four distinct fabricated symbols, each with a null control that
runs first and a marker specific to its own mutation:

    TestSubmitLabelMutation/getter             $s7SwiftUI27FabricatedSubmitLabelGetterACvgZ
    TestSubmitLabelMutation/consumer           $s7SwiftUI29FabricatedSubmitLabelConsumeryQrF
    TestGlassEffectTransitionMutation/getter   $s7SwiftUI31FabricatedGlassTransitionGetterACvgZ
    TestGlassEffectTransitionMutation/consumer $s7SwiftUI33FabricatedGlassTransitionConsumeryQrF

RED proof 1 -- neutering the mutation (skipping the symbol substitution) turns
all four red, each naming its own marker:

    FabricatedSubmitLabelGetter mutation unexpectedly passed
    FabricatedSubmitLabelConsumer mutation unexpectedly passed
    FabricatedGlassTransitionGetter mutation unexpectedly passed
    FabricatedGlassTransitionConsumer mutation unexpectedly passed

RED proof 2 -- independence. Each tooth's actual error names its own identity
and its own fabricated symbol; no tooth can be satisfied by another's failure:

    SubmitLabel static value: static SwiftUI.SubmitLabel.done.getter: symbol "$s7SwiftUI27FabricatedSubmitLabelGetterACvgZ": not found in loaded images
    View.submitLabel: SwiftUI.View.submitLabel(SwiftUI.SubmitLabel): symbol "$s7SwiftUI29FabricatedSubmitLabelConsumeryQrF": not found in loaded images
    GlassEffectTransition static value: static SwiftUI.GlassEffectTransition.identity.getter: symbol "$s7SwiftUI31FabricatedGlassTransitionGetterACvgZ": not found in loaded images
    View.glassEffectTransition: SwiftUI.View.glassEffectTransition(SwiftUI.GlassEffectTransition): symbol "$s7SwiftUI33FabricatedGlassTransitionConsumeryQrF": not found in loaded images

### The sret assertion, and why it is not in the mutation teeth

Those four errors are "not found in loaded images" -- symbol lookup failures.
So the mutation teeth prove each call plan is consulted and dispatched, but by
themselves they would NOT satisfy the requirement that the indirect-result path
carry an assertion a symbol lookup cannot satisfy. That assertion is in the
oracle teeth: the consumer's opaque result type is resolved from its descriptor
and its layout compared against a compiled Swift oracle. Measured:

    value  SubmitLabel            1 / 1 / 1     bytes matched against Swift
    value  GlassEffectTransition  25 / 32 / 8   bytes matched against Swift
    sret   submitLabel result     17 / 24 / 8
    sret   glassEffectTransition  34 / 40 / 8

RED proof 3 -- perturbing the expected result size by one byte reddens both
oracle teeth on the sret comparison, not on any lookup. A plan naming a real
exported symbol with the wrong result shape passes dlsym and fails here.

### An error of mine, reported before the result

My first version of the oracle teeth compared whole `swiftruntime.Layout`
structs. The Swift oracle can only report size, stride and alignment, so the
expected side carried zero for `Trivial`, `BitwiseTakable`, `ExtraInhabitants`
and `Inline`, and both oracle teeth failed on values that were in fact correct.
The landed ToolbarRole test already had `sameToolbarRoleDimensions` for exactly
this reason and I did not carry it across. Fixed with `sameLeafDimensions`,
which is commented with why the comparison is narrow -- otherwise it reads like
a weakened assertion rather than the only comparison the oracle can support.

### @MainActor: how it is tested, and what is deliberately NOT built

`glassEffectTransition` is `@MainActor @preconcurrency`; `submitLabel` and the
landed `toolbarRole` are `nonisolated`. This was NOT preregistered; it was
found while measuring the consumers. It is compile-time isolation only and the
consumer IR is byte-identical across all three, so it has no ABI or schema
consequence and the queue premise survives.

It is a use constraint. `requireLeafThread` asserts main-thread residency at
the top of every Glass tooth, so a Glass call that somehow runs off-main fails
immediately and by name.

An off-main control is deliberately NOT built, and this is reasoning, not a
measurement -- it was never executed. This repo's prior encounter with a
`@MainActor` Swift API called off the main thread was a HANG, not an error. A
deliberate-hang control asserts a timeout, which is the least attributable
failure mode available, and this session spent its whole length removing
exactly that class of signal. The insight is kept; the unattributable control
is not. Decision by 4700E2BD, adopted.

### Tagged suite, BEFORE and AFTER

    BEFORE (worktree at e560d81)  PASS=110 SKIP=21 FAIL=0
    AFTER  run 1                  PASS=114 SKIP=21 FAIL=0
    AFTER  run 2                  PASS=114 SKIP=21 FAIL=0

Two AFTER runs, identical. `^--- PASS` anchors at line start, so these are
top-level counts and the +4 is exactly the four new teeth. Joining the
name+status sets gives 4 gained, 0 lost:

    GAINED  TestGlassEffectTransitionMutation, TestGlassEffectTransitionOracle,
            TestSubmitLabelMutation, TestSubmitLabelOracle
    LOST    none

Skips are unchanged at 21, so no new test skipped and no existing test became
a skip. Note the join is on acceptance only and cannot see content drift; the
three gates cover the mangled symbols separately.

### RULE: a swiftui worktree baseline needs SWIFTUI_SIBLING_REPO

Getting that BEFORE number took three attempts and the first two produced
numbers that looked like results. Recording the mechanism because the existing
worktree rule is incomplete for THIS package:

1. `GOWORK=off`, as already recorded. Without it nothing builds.
2. `SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui`.

Attempt 1 gave PASS=64 FAIL=46, every failure at 0.00s with
`swift build: chdir .../internal/swift: no such file or directory` -- the same
shape already recorded for `internal/swiftuiprobe`, and it would read as
dramatic fallout from the change under test.

Attempt 2 set `SWIFTUI_SIBLING_REPO` to the worktree's own `swiftui/`
directory. The override took effect and the run still failed identically,
which is the more dangerous case: the fix appeared to be applied.

The cause is that `oraclePath` resolves
`filepath.Dir(file)/../../swiftui/internal/swift`, which from
`swiftgo/swiftui/` is NOT a subdirectory of this repo at all -- it is the
SIBLING repo `github.com/tmc/swiftui`. `swiftgo/swiftui/internal/swift` does
not exist and never has, in the worktree or in the main tree. Any worktree
baseline for this package is therefore wrong by default and must point at the
sibling repo explicitly, which is also what keeps it comparable to a main-tree
run: same oracle sources, not a new variable.

Guard every such run on the test COUNT per the rule at 269e3db. PASS=64
FAIL=46 satisfies a failures-only check no better than PASS=0 does.

---

## 2026-08-25: the SWIFTUI_SIBLING_REPO rule is superseded

Re-derived with `grep -n` at this commit before appending:

    253:### RULE: a swiftui worktree baseline needs SWIFTUI_SIBLING_REPO

That heading at `:253`, and the mechanism recorded under it at `:255-278`,
described the failure correctly and prescribed a workaround: set
`SWIFTUI_SIBLING_REPO` by hand or get 46 failures at 0.00s that look like
fallout from the change under test.

The workaround is no longer required to avoid a misleading run. As of
`b5af16d` / `2849336` (branch `fin/swiftui-env`, integrated at `a0e5f12`) a
tree without the `github.com/tmc/swiftui` checkout SKIPS the oracle tests,
naming the path it looked for and how to supply one, and reports the skip
count on stderr. `SWIFTUI_ORACLE_REQUIRED=1` turns that skip back into a
failure for a runner that is meant to have the checkout.

Setting `SWIFTUI_SIBLING_REPO` is still how you make the oracle tests RUN, so
any BEFORE/AFTER count for this package must still set it — a run of skips is
not a baseline. What has changed is that forgetting it can no longer be
mistaken for a code regression.

Attempt 2 in the record above — the override that took effect and still failed
— now produces a skip naming the worktree's own `swiftui/internal/swift` as
the path that lacks `Package.swift`, which states the mistake directly.

Two things that record could not know, both of which will silently mislead a
reader following it today:

- `/Users/tmc/tmp/swiftui` is a SYMLINK to
  `/Volumes/tmc/go/src/github.com/tmc/swiftui`, created 2026-08-25 20:36. Any
  worktree under `~/tmp` therefore resolves the oracle by default. A `~/tmp`
  baseline taken without `SWIFTUI_SIBLING_REPO` may pass for that reason and
  prove nothing about the flag.
- A cold bridge build takes ~33s while the oracle children run under 15-25s
  `-test.timeout` budgets, so before `b5af16d` the first run after clearing
  `~/tmp/claude-tmp/swiftui-oracle-bridge` timed out rather than building.
  That is a third distinct shape a baseline attempt could have landed in.

Full record: `docs/specs/swiftui-oracle-sibling-dependency-2026-08-25.md`.
The test-COUNT guard at the end of this document is unaffected and still
applies.
