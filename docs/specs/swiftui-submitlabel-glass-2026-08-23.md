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
