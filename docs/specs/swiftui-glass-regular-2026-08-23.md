# Queue item 3 — Glass.regular and the generic glassEffect consumer

Preregistration, 2026-08-23, session AE0DCC58. Written BEFORE any code, and
before the conservation totals were touched. HEAD at authoring: a0ec3af,
44 calls / 21 lookups / 39 operations, 9 exemptions, tree clean.

Item 2 is NOT a cost baseline for this slice and is not used as one. Item 2
introduced owned option-set injection; item 3 introduces a GENERIC consumer
with a protocol-constrained type parameter. That its `indirectLeafResultLayout`
reused unchanged is encouragement about the descriptor path, nothing more.
Stated here in advance so it cannot be claimed afterwards.

## Step 1 — declaration

`SwiftUICore.swiftinterface`:

    5753  public struct Glass : Swift.Equatable, Swift.Sendable {
    5754    public static var regular: SwiftUICore.Glass { get }

    2529  nonisolated public func glassEffect(
              _ glass: SwiftUICore.Glass = .regular,
              in shape: some Shape = DefaultGlassEffectShape()
          ) -> some SwiftUICore.View

    2534  public struct DefaultGlassEffectShape : SwiftUICore.Shape

`Glass` is not `@frozen`, so by the rule recorded in item 2 — indirectness
follows RESILIENCE, not size — it is `sret`. Confirmed in the IR below.

Both parameters have defaults. As in item 2, this slice supplies both
EXPLICITLY and does not exercise the default argument generators. Default
argument generators remain UNMEASURED, by choice, stated in advance.

## A PREDICTION OF MINE, MADE AND REFUTED BEFORE AUTHORING

I predicted `Glass` would mangle `12SwiftUICore`, and that it would serve as
the negative control for record 11: `Glass` carries NO `@_originallyDefinedIn`
(verified, lines 5751-5753 are two `@available` lines and the struct), so under
record 11 as written it should mangle its residence module.

REFUTED by measurement. It mangles `7SwiftUI`:

    $s7SwiftUI5GlassV7regularACvgZ          resolves
    $s7SwiftUI5GlassVMa                     resolves
    $s7SwiftUI23DefaultGlassEffectShapeVMn  resolves

The prediction is kept here rather than replaced, per the standing rule.

### Record 11's stated mechanism is wrong, and I propagated it

The cause is in SwiftUICore's own module flags:

    -module-abi-name SwiftUI

Every SwiftUICore type mangles `7SwiftUI` unconditionally, from a module-wide
build flag. `@_originallyDefinedIn` is not the operative mechanism. It appeared
to be because both prior instances — `GlassEffectTransition` (item 1) and
`Axis`/`Axis.Set` (item 2) — happen to also carry the attribute, along with
5537 other occurrences in that interface. Two confounded instances, one wrong
cause.

In the item 2 handback I reported record 11 as "confirmed by two independent
instances." That was my claim and it was wrong: the instances were not
independent of the confounder, and what they confirmed was a mechanism that
does not hold. `Glass` is the case that separates them.

The corrected rule is STRONGER and cheaper to apply: a SwiftUICore type mangles
`7SwiftUI` with no per-declaration attribute check required. Correction to be
appended to the handoff record as its own dated entry, not folded into this
slice's result.

## Step 2 — caller IR

`swiftc -Onone -target arm64-apple-macos26.0 -emit-ir`, EmptyView receiver:

    call void @"$s7SwiftUI5GlassV7regularACvgZ"(ptr noalias sret(%swift.opaque) %14)
    call void @"$s7SwiftUI23DefaultGlassEffectShapeVACycfC"(ptr noalias sret(%swift.opaque) %9)
    %15 = call ptr @"$s7SwiftUI23DefaultGlassEffectShapeVAcA0F0AAWl"()
    call void @"...glassEffect..."(
        ptr noalias sret(%swift.opaque) %4,          x0  result
        ptr noalias %14,                             x1  glass, indirect
        ptr noalias %9,                              x2  shape, indirect
        ptr @"$s7SwiftUI9EmptyViewVN",               x3  receiver metadata
        ptr %6,                                      x4  SHAPE METADATA
        ptr @"$s7SwiftUI9EmptyViewVAA0D0AAWP",       x5  receiver View witness
        ptr %15,                                     x6  SHAPE Shape witness
        ptr noalias swiftself undef)                 x20 swiftself

Both leaves are `sret`. The consumer takes FOUR hidden arguments where item 2's
took two: a second metadata and a second witness, for the generic parameter.

The opaque-result pack passed to `swift_getOpaqueTypeConformance2` is the same
four values in the same order:

    { EmptyViewVN, shape metadata, EmptyView:View WP, shape:Shape WT }

## Step 3 — symbol resolution, known positive and fabricated negative

`dlsym(RTLD_DEFAULT, ...)` after dlopening SwiftUI and SwiftUICore:

    OK    $s7SwiftUI5GlassV7regularACvgZ
    OK    $s7SwiftUI5GlassVMa
    OK    $s7SwiftUI5GlassVMn
    OK    $s7SwiftUI23DefaultGlassEffectShapeVACycfC
    OK    $s7SwiftUI23DefaultGlassEffectShapeVMn
    OK    $s7SwiftUI23DefaultGlassEffectShapeVMa
    OK    $s7SwiftUI4ViewPAAE11glassEffect_2inQrAA5GlassV_qd__tAA5ShapeRd__lF
    OK    $s7SwiftUI4ViewPAAE11glassEffect_2inQrAA5GlassV_qd__tAA5ShapeRd__lFQOMQ
    OK    $s7SwiftUI5ShapeMp
    OK    $s7SwiftUI9EmptyViewVN
    MISS  $s7SwiftUI5GlassV31FabricatedGlassRegularGetterACvgZ
    MISS  $s7SwiftUI34FabricatedDefaultGlassEffectShapeVMn

Ten positives resolve, both fabricated negatives miss. Throwaway probe in
`~/tmp/swiftgo-glass-probe/`, nothing committed.

## The two questions 4700E2BD named

### (1) Is the default Shape metadata a lookup or a witness?

BOTH, and they are separable. The metadata is a type lookup. The witness is
obtained from that metadata plus the `Shape` PROTOCOL descriptor through the
landed `Type.Conformance` path, which calls `swift_conformsToProtocol`.

The IR's route — the conformance descriptor symbol
`$s7SwiftUI23DefaultGlassEffectShapeVAA0F0AAMc` fed to `swift_getWitnessTable`
— is what the COMPILER emits, and it is NOT the route this repo has. Taking it
would need new `swiftruntime` API. Taking the `Conformance` route needs none.

Count consequence, which is exactly where the arithmetic can go wrong:

    Conformance route     +2 lookups   type + protocol,  no new API
    getWitnessTable route +1 lookup    conformance desc, NEW RUNTIME API

I am taking the `Conformance` route. `$s7SwiftUI5ShapeMp` resolves, and `Shape`
is NOT among the registered protocol lookups — those are `ProtocolView` and
`ProtocolShapeStyle`, and `Shape` is not `ShapeStyle`. So it is a genuine new
lookup, not a reuse.

### (2) Does the generic consumer need anything the descriptor path lacks?

No. Measured, not assumed:

- `s1CallSpec.hidden` is an ordered array; four entries are expressible.
- `modify` already takes `extraHidden` and merges it before `hiddenArgs`.
- `Runtime.OpaqueType(desc, arguments []uintptr, index)` takes a
  variable-length pack; four is not special.
- The call's hidden order (x3..x6) and the opaque pack order are the SAME
  order, so one ordered slice serves both. This is measured from the IR above,
  not inferred from item 2's two-entry shape.

NO schema change. NO new runtime API. If either turns out to be needed, it
becomes its own reported decision and does not get folded into this slice.

## Conservation, preregistered with arithmetic

    BEFORE          44 calls / 21 lookups / 39 operations

    calls    +3     GlassRegular                 sret getter
                    DefaultGlassEffectShapeInit  sret initializer
                    ModifierGlassEffect          consumer, 4 hidden

    lookups  +3     TypeGlass                    7SwiftUI5GlassV
                    TypeDefaultGlassEffectShape  7SwiftUI23DefaultGlassEffectShapeV
                    ProtocolShape                $s7SwiftUI5ShapeMp

    ops      +1     View.GlassEffect

    PREDICTED       47 / 24 / 40

Exemptions: NONE expected.

### Named alternatives, with mechanisms

    48 / 22 / 40  The Conformance route fails for DefaultGlassEffectShape —
                  `swift_conformsToProtocol` does not find a conformance the
                  compiler resolves statically through the descriptor. Then the
                  getWitnessTable route is forced: one lookup for the
                  conformance descriptor, plus a new runtime call. This is the
                  arm that costs NEW RUNTIME API and would be reported as its
                  own decision before proceeding.

    47 / 25 / 40  The wrong-shape tooth below needs a second Shape conformer
                  (Rectangle), and the conservation gate requires test-only
                  type lookups to be registered rather than resolved directly.

I predict the PRIMARY arm. Both alternatives are recorded now so that if one
hits it is reported as the arm that hit, not quietly adopted as the prediction.

## Teeth, preregistered

Four fabricated-symbol teeth, four DISTINCT fabricated symbols, each asserting
on a marker specific to its own mutation, each preceded by a null control:

    glass_getter      Fabricated Glass.regular getter
    shape_init        Fabricated DefaultGlassEffectShape initializer
    consumer          Fabricated glassEffect consumer
    shape_protocol    Fabricated Shape protocol descriptor

Plus one tooth that changes NO symbol, in the spirit of item 2's composition
tooth, because the four above all fail with "not found in loaded images" and
are blind to values and conventions:

    wrong_shape       Build the opaque result metadata with a DIFFERENT Shape
                      conformer substituted into the shape-metadata slot of the
                      4-entry pack, and require the resulting opaque type to
                      DIFFER from the one built with DefaultGlassEffectShape.

`wrong_shape` proves the shape generic argument actually reaches the opaque
metadata. Every symbol still resolves and every call still succeeds; only the
resulting TYPE moves. If it does not move, the generic argument is decorative
and the 4-entry pack is not doing what this slice claims it does.

Expected side comes from compiled Swift or from a live comparison, never a
literal, so no assertion can drift into agreement with a defect.

The sret assertions live in the ORACLE teeth, not the mutation teeth, since a
symbol lookup cannot satisfy them.

## Gate CATCH, preregistered

Before the totals are updated: remove the `operations.json` entries with the
call plans and lookups in place, and show `TestS1SupportedSharingIsExact`
reddens on exactly the new identities and nothing else. Restore, regenerate.
Green after the fact proves nothing.

## What this slice will NOT measure

- Default argument generators. Both parameters have defaults; both are supplied
  explicitly. UNMEASURED by choice.
- `Glass.clear`, `Glass.identity`, `tint`, `interactive`. Out of scope.
- Whether the callee zero-extends an `i8` result. Correction 13, separate slice,
  4700E2BD's to schedule.
- Any cost prediction for a later slice.

---

## Result, 2026-08-23 (appended after authoring; AE0DCC58)

### Conservation, scored

    BEFORE (HEAD f54f6b4)   44 calls / 21 lookups / 39 operations
    PREDICTED               47 / 24 / 40
    NAMED ALTERNATIVES      48 / 22 / 40  (Conformance route fails, getWitnessTable forced)
                            47 / 25 / 40  (wrong-shape tooth needs a registered Rectangle lookup)
    MEASURED AFTER          47 / 24 / 40

The PRIMARY arm hit. Neither named alternative hit, and both are recorded as
missed rather than dropped:

- The Conformance route WORKS. `swift_conformsToProtocol` returns a witness for
  `DefaultGlassEffectShape` against the `SwiftUI.Shape` protocol descriptor, so
  no conformance-descriptor symbol and no new runtime API were needed. The
  route was not switched mid-authoring.
- `TypeRectangle` was ALREADY a registered lookup, so the second alternative
  could not arise. That is luck, not foresight: the alternative was named
  because a test-only conformer might have needed registering, and it happened
  to be present for an unrelated operation.

Exemptions: NONE added, as predicted. Schema change: NONE. New runtime API:
NONE.

### The gate CATCHES the addition

With the call plans and the three lookups in place and the `operations.json`
entry removed, `TestGeneratedSupported` reddens on exactly the six new
identities and nothing else:

    static SwiftUI.Glass.regular.getter
    SwiftUI.DefaultGlassEffectShape.init()
    SwiftUI.View.glassEffect(_: SwiftUI.Glass, in: some SwiftUI.Shape)
    SwiftUI.Glass
    SwiftUI.Shape
    SwiftUI.DefaultGlassEffectShape

Restored, regenerated, gates pass. Demonstrated BEFORE the totals moved.

### A PREREGISTERED TOOTH THAT MEASUREMENT REFUTED

`wrong_shape` was preregistered as: substitute a different `Shape` conformer
into the shape slot of the four-entry pack and require the opaque result type
to MOVE. **It cannot fail, and it was not kept as a tooth.**

Compiled Swift:

    default 80 80 8
    rect    80 80 8
    sametype true

The runtime agrees, and the runtime is the authoritative check because it is
what the tooth would actually have run — `swift_getOpaqueTypeMetadata` returns
the IDENTICAL metadata pointer for both packs:

    default shape opaque type 0x1f4f28e70
    rectangle opaque type     0x1f4f28e70
    same type pointer: true

`glassEffect`'s opaque result does not depend on its shape type parameter. A
tooth requiring the result to move would have been green forever, on a leaf
where nothing was being tested — the exact shape of decoration this record has
called out before.

The static answer alone was NOT treated as sufficient. `type(of:)` on an opaque
type could have been resolved at compile time; the tooth's real claim is about
runtime metadata, so it was measured at runtime before the tooth was withdrawn.

### What replaced it — three teeth that CAN fail

    shape_pack_is_required            no symbol; the plan must reject a hidden
                                      pack missing shape-metadata/shape-witness,
                                      and must order the full pack in measured
                                      ABI order
    shape_conformance_discriminates   no symbol; DefaultGlassEffectShape and
                                      Rectangle must yield witnesses and AnyView
                                      must NOT. If Conformance returned a table
                                      for anything, every glassEffect call would
                                      be passing a fabricated witness into a
                                      generic Swift function
    shape_argument_does_not_reach_    the refuted prediction, kept as an
    result_metadata                   assertion rather than prose, with a named
                                      falsifier: if a future SDK makes the result
                                      shape-dependent this reddens and says the
                                      withdrawn tooth should be reinstated

The refuted prediction is preserved in the test itself, not only in this
record, so it cannot be lost to a later reader who never opens the spec.

### Seven teeth, four distinct fabricated symbols, all proven RED

    glass_getter     $s7SwiftUI5GlassV31FabricatedGlassRegularGetterACvgZ
    shape_init       $s7SwiftUI37FabricatedDefaultGlassEffectShapeInitVACycfC
    consumer         $s7SwiftUI4ViewPAAE29FabricatedGlassEffectConsumerQrF
    shape_protocol   $s7SwiftUI23FabricatedShapeProtocolMp
    shape_pack_is_required             no symbol
    shape_conformance_discriminates    no symbol
    shape_argument_does_not_reach_...  no symbol

Neutered, each reddens naming its own reason:

    FabricatedGlassRegularGetter mutation unexpectedly passed
    FabricatedDefaultGlassEffectShapeInit mutation unexpectedly passed
    FabricatedGlassEffectConsumer mutation unexpectedly passed
    FabricatedShapeProtocol mutation unexpectedly passed
    glassEffect built a hidden pack without shape-metadata or shape-witness
    AnyView reported a SwiftUI.Shape conformance; the witness is not discriminating
    glassEffect result metadata now depends on the shape: 0x1f4f29040 vs 0x2a2d31ad0

Mutation and restoration were done by file copy, never by `git checkout --`,
because the tree carried uncommitted work throughout.

### The two questions, answered by measurement

**(1) Lookup or witness?** Both, separably. Metadata is a type lookup; the
witness comes from that metadata plus the `Shape` protocol descriptor. Cost was
the predicted +2 lookups and no new API. The compiler's own route — the
conformance descriptor symbol plus `swift_getWitnessTable` — was not taken and
is not needed.

**(2) Does the generic consumer need anything the descriptor path lacks?** No,
with one correction to the encouragement item 2 offered:

- The descriptor PATH generalises. `Hidden` is an ordered array, `modify`
  merges `extraHidden`, and `OpaqueType` takes a variable-length pack. Four
  entries needed no schema change and no API change.
- Item 1's TEST HELPER `indirectLeafResultLayout` does NOT generalise: it
  hardcodes a two-entry pack. `glassResultType` is a separate helper, not a
  reuse. Item 2's single datapoint was correctly labelled encouragement rather
  than a baseline, and this is where the distinction paid.

### A note on how the hidden order was established

The call's `x3..x6` order and the opaque-result generic pack order are the
SAME order — { receiver metadata, shape metadata, receiver witness, shape
witness } — read off the caller IR, where the four values stored into the
32-byte pack at `%0` are literally the same four SSA values passed in
`x3..x6`. This was measured, not inferred from item 2's two-entry shape.

### What this slice did NOT measure

- Default argument generators. Both parameters have defaults; both are supplied
  explicitly. UNMEASURED, by choice, stated in advance.
- Whether the shape metadata and witness affect RENDERING. This slice proves
  they are required by the plan and that the witness is a discriminating
  conformance answer; it does not prove the framework varies its output with
  them. The refuted tooth is the reason this is called out.
- `Glass.clear`, `Glass.identity`, `tint`, `interactive`.
- Whether the callee zero-extends an `i8` result. Correction 13, separate slice.
