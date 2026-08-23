# Queue item 2: Axis.Set plus ScrollBounceBehavior

Preregistration, session AE0DCC58, 2026-08-23T03:57:53Z, HEAD 6d9353e.
Written BEFORE any authoring. Steps 1-3 measured first, per the standing
contract.

## Item 1 is NOT a baseline for this one

Stated before starting, at 4700E2BD's direction, so nobody later builds a rate
out of two non-comparable intervals.

Queue item 1 (`SubmitLabel.done`, `GlassEffectTransition.identity`) reused the
landed `sret` static-nominal path wholesale, which is why it went as smoothly
as it did. Item 2 does not. It introduces **owned option-set injection**: a
direct sub-word value composed from two member getters, which no landed leaf
does. Item 1's cost, shape and smoothness are explicitly **NOT** a predictor
here, in either direction. This is the same non-comparability the queue already
records for Alignment's 613-second interval.

## Step 1: declarations

    SwiftUICore.Axis                     @frozen enum, Int8 raw
    SwiftUICore.Axis.Set                 @frozen struct, OptionSet, let rawValue: Int8
                                         static let horizontal, static let vertical
    SwiftUI.ScrollBounceBehavior         NON-frozen struct (resilient)
                                         static var automatic/always/basedOnSize { get }

    extension SwiftUICore.View
      nonisolated func scrollBounceBehavior(_ behavior: SwiftUI.ScrollBounceBehavior,
                                            axes: SwiftUICore.Axis.Set = [.vertical])

Both `Axis` and `Axis.Set` are **SwiftUICore-resident** and mangle `7SwiftUI`,
the same `@_originallyDefinedIn` situation as record 11. The consumer is
`nonisolated`, so unlike Glass it carries no main-thread constraint.

The `axes:` parameter has a **default argument**. This slice supplies `axes`
explicitly and therefore never calls the default-argument generator. That is a
deliberate scope boundary, not a claim that the generator is absent: default
argument generators are **UNMEASURED** here.

## Step 2: caller IR (measured, not assumed)

    declare swiftcc void @"$s7SwiftUI20ScrollBounceBehaviorV6alwaysACvgZ"(ptr noalias sret(%swift.opaque))
    declare swiftcc i8   @"$s7SwiftUI4AxisO3SetV10horizontalAEvgZ"()
    declare swiftcc i8   @"$s7SwiftUI4AxisO3SetV8verticalAEvgZ"()
    declare swiftcc void @"$s7SwiftUI4ViewPAAE20scrollBounceBehavior_4axesQrAA06ScrolleF0V_AA4AxisO3SetVtF"(
        ptr noalias sret(%swift.opaque), ptr noalias, i8, ptr, ptr, ptr noalias swiftself)

Two different arms in one leaf:

- `ScrollBounceBehavior.always` is `sret` — item 1's shape exactly.
- `Axis.Set` members return a **direct `i8`**, no sret, no self.
- The consumer takes behavior indirectly (`ptr`, x0) and axes **directly**
  (`i8`, w1), then receiver metadata x2, receiver witness x3, self x20.

Note `ScrollBounceBehavior` is size 1 and still returns `sret`. Indirectness
here follows RESILIENCE, not size. Recorded because "small means direct" is
exactly the kind of inference that would be wrong.

## Step 3: symbol resolution, known positive and fabricated negative

Runtime `dlsym` against the real SwiftUI image on this arm64 host:

    $s7SwiftUI4AxisO3SetV10horizontalAEvgZ   PRESENT  raw64=0x...01
    $s7SwiftUI4AxisO3SetV8verticalAEvgZ      PRESENT  raw64=0x...02
    $s7SwiftUI9FabricatedAxisSetGetterAEvgZ  ABSENT   (fabricated negative)

The known positives resolve and the fabricated negative does not, so the
membership test discriminates. This is the correction-8 medicine and the same
check that caught my `grep -qx` error in item 1.

## Measured values (the differential targets)

    Axis.Set        size 1 stride 1 align 1   horizontal=1  vertical=2  both=3
    ScrollBounceBehavior  size 1 stride 1 align 1  bytes 01
    scrollBounceBehavior result  size 10 stride 16 align 8

`both == 3` is the owned-injection target: the composed set must equal the
bitwise OR of the two member getters, and 3 is a value neither member alone
can produce. A tooth asserting only `!= 0` would pass on either member.

## THE SCHEMA QUESTION, reported as its own decision

4700E2BD asked whether option-set injection needs a callplans schema field
that does not exist. The answer has two parts and they point opposite ways.

**To author item 2: NO new field is needed.** The landed plan `EdgeSetInit`
already carries this exact shape:

    "identity": "SwiftUI.Edge.Set.init(rawValue: Swift.Int8)",
    "args":   [{"kind": "int", "width": 1, "align": 1, "reg": 0}],
    "result": {"kind": "int", "reg": 0}

An `Axis.Set` member getter is `self: none`, no args, `result {kind int,
reg 0}` — expressible today, consistent with the landed path.

**But there is a real asymmetry, and it is PRE-EXISTING, not introduced here.**
`swiftcall.ArgSpec` has a `Width` field; `swiftcall.ResultSpec` does **not**.
So a direct sub-word result cannot state that only its low 8 bits are
meaningful. `EdgeSetInit` above already returns an `Int8` option set with an
unwidthed result — item 2 does not create this gap, it makes it visible.

This matters because `Plan`'s own doc says: "A plan is complete or it is
refused... a field that is absent where the call needs it makes the plan
incomplete." The consumer IR declares `i8` with **no `zeroext`/`signext`
attribute**, so by AAPCS64 the upper 56 bits of x0 are unspecified and a
caller reading 64 bits is relying on something the ABI does not promise.

**What I measured, and its limit.** In this observation both getters returned
clean `0x01` and `0x02` with zero upper bits. I attempted to dirty x0 before
the call, but the compiler owns call setup and I cannot confirm the register
was actually poisoned. So this is **one observation consistent with
zero-extension, and NOT evidence that the callee guarantees it.** I am not
scoring it either way.

Recommendation, for 4700E2BD to decide separately and not folded into this
slice: `ResultSpec` should gain `Width`, and `EdgeSetInit` should carry it.
That is a change to landed behaviour and belongs to its own reported decision.

## Preregistered conservation

    BEFORE (HEAD 6d9353e)   40 calls / 20 lookups / 38 operations

    NEW CALLS (4)
      static SwiftUI.ScrollBounceBehavior.always.getter      sret
      static SwiftUI.Axis.Set.horizontal.getter              direct i8
      static SwiftUI.Axis.Set.vertical.getter                direct i8
      SwiftUI.View.scrollBounceBehavior(_: SwiftUI.ScrollBounceBehavior,
                                        axes: SwiftUI.Axis.Set)
    NEW LOOKUPS (1)
      SwiftUI.ScrollBounceBehavior                           type metadata
    NEW OPERATIONS (1)
      View.ScrollBounceBehaviorAlways

    PREDICTED AFTER        44 / 21 / 39

Arithmetic: the sret arm needs type metadata to allocate its `ManagedValue`,
exactly as SubmitLabel did. The `Axis.Set` arm needs **no** metadata lookup,
because a direct `i8` is never materialised through a `ManagedValue`. That
asymmetry is the whole prediction and is where I am most likely to be wrong.

**Uncertainty predicted both ways, with mechanisms:**

- If `Axis.Set` DOES require a type metadata lookup, it is **44 / 22 / 39**,
  and the mechanism would be that the executor or the option-set composition
  demands metadata for a value I expect to handle as a bare integer.
- If composing the set from BOTH member getters proves unnecessary and one
  member suffices, it is **43 / 21 / 39**. I predict both are needed, because
  a one-member "set" does not exercise OR composition at all and `both == 3`
  is the only value that distinguishes real composition from picking a member.

**Exemptions: NONE predicted**, for either entry.

## Falsifiers, not assuming any unmeasured baseline

1. If `Axis.Set.horizontal`/`.vertical` do not resolve at runtime on this
   host, the direct-i8 arm is refuted. **Already measured: they resolve.**
2. If the composed value from the two getters is not 3, owned injection is
   refuted, whatever the individual members return.
3. If the consumer's `sret` result layout does not match compiled Swift
   (10/16/8), the consumer plan is wrong regardless of symbol resolution.
4. If authoring requires a schema field, the slice STOPS and the schema change
   is reported as its own decision before any further code.

## The teeth, preregistered before writing them

Same non-negotiable shape as item 1: distinct fabricated symbol per tooth,
null control first, marker specific to its own mutation.

    ScrollBounceBehavior getter     sret arm
    Axis.Set horizontal getter      direct-i8 arm
    Axis.Set vertical getter        direct-i8 arm
    scrollBounceBehavior consumer   two-argument consumer

Plus one tooth that is NOT a symbol-lookup tooth, carrying the lesson from
item 1: an **owned-injection differential** asserting the composed set equals
3, against the compiled Swift oracle. The four teeth above all fail with
"not found in loaded images", which cannot see a value or a result
convention. The composition tooth and the `sret` result-layout comparison are
what cover what a lookup cannot.

The composition tooth must be red for a reason a member getter cannot satisfy:
asserting `3` specifically, since `1` or `2` alone would pass a weaker check.

---

## Rules, appended 2026-08-23 at 4700E2BD's direction (still pre-authoring)

### RULE: indirectness follows RESILIENCE, not size

`ScrollBounceBehavior` is size 1, stride 1, align 1 — and still returns
`sret`. `Axis.Set` is also size 1 and returns a direct `i8`. The difference is
that `Axis.Set` is `@frozen` and `ScrollBounceBehavior` is not.

So "it is small, therefore it returns directly" is WRONG, and it is wrong in
the worst available way: it is plausible, it is right often enough to feel
reliable, and nothing fails when you believe it. A leaf authored on that
inference would produce a plan that reads a pointer as a value, and the only
thing standing between that and a silent wrong answer is a differential tooth.

Check the declaration for `@frozen`. Do not infer the convention from the
layout. Recorded as a rule because this is the exact shape of inference that
yields a confident wrong answer with no failing test behind it.

### RULE: a value tooth must assert the value, not its non-emptiness

The owned-injection tooth asserts the composed `Axis.Set` equals **3**
specifically. `!= 0` would be a decoration: `horizontal` alone is 1 and
`vertical` alone is 2, so a leaf that never composes anything at all would
still pass. Only 3 distinguishes real OR composition from picking a member.

This generalises the item 1 finding. The four symbol-lookup teeth fail with
"not found in loaded images" and can see neither a value nor a result
convention, so whatever covers those has to be a different kind of assertion:
a differential against compiled Swift, or a descriptor-resolved layout. A
suite of lookup teeth can be complete and still prove nothing about values.

### Record 11 confirmed: second instance

`Axis` and `Axis.Set` are SwiftUICore-resident and mangle `7SwiftUI`, the same
`@_originallyDefinedIn` situation as `GlassEffectTransition` in record 11.
With two independent instances the pattern is CONFIRMED rather than a single
case, and the mangling-module ruling (ruling 9) holds for both.

---

## Result, 2026-08-23 (appended after authoring; AE0DCC58)

### Conservation, scored

    BEFORE (HEAD 6d9353e)   40 calls / 20 lookups / 38 operations
    PREDICTED               44 / 21 / 39
    NAMED ALTERNATIVES      44 / 22 / 39  (Axis.Set needs metadata)
                            43 / 21 / 39  (one member getter suffices)
    MEASURED AFTER          44 / 21 / 39

The PRIMARY arm hit. NEITHER named alternative hit, and both are recorded as
missed rather than quietly dropped:

- `Axis.Set` needs **no** type metadata lookup. The direct `i8` is never
  materialised through a `ManagedValue`, so the predicted asymmetry between
  the two arms is real: one lookup for the `sret` arm, zero for the direct arm.
- Both member getters ARE needed. The composition tooth below is what makes
  that a measured fact rather than a preference.

Exemptions: NONE added, as predicted.

Totals in `swiftui/generate_test.go` moved 40 -> 44 and 20 -> 21.

### The gate CATCHES the addition

Entries removed from `operations.json` with the call plans and lookup in
place; `TestS1SupportedSharingIsExact` reddens on exactly the five new
identities and nothing else. Restored, regenerated, three gates pass with the
count asserted at 3.

### Five teeth, each proven RED

    behavior_getter   $s7SwiftUI36FabricatedScrollBounceBehaviorGetterACvgZ
    axis_horizontal   $s7SwiftUI33FabricatedAxisSetHorizontalGetterAEvgZ
    axis_vertical     $s7SwiftUI31FabricatedAxisSetVerticalGetterAEvgZ
    consumer          $s7SwiftUI38FabricatedScrollBounceBehaviorConsumeryQrF
    composition       no symbol at all

Neutering the mutations turns all five red, each naming its own reason:

    FabricatedScrollBounceBehaviorGetter mutation unexpectedly passed
    FabricatedAxisSetHorizontalGetter mutation unexpectedly passed
    FabricatedAxisSetVerticalGetter mutation unexpectedly passed
    FabricatedScrollBounceBehaviorConsumer mutation unexpectedly passed
    dropping neutered still composed 3, the full set; the OR is not real

### Why the composition tooth is the one that matters

The first four fail with "not found in loaded images" — symbol lookups, which
can see neither a value nor a convention. The composition tooth changes **no
symbol at all**: every call still resolves, the leaf still succeeds, and only
the composed VALUE moves. Its RED proof is a value disagreement, not a
resolution failure, which is exactly the class of defect the other four are
blind to.

It asserts the oracle's composed value (3) specifically, plus that the
composed value differs from either member. `!= 0` would have been green for a
leaf that never composed anything, since `horizontal` is 1 and `vertical` is 2.

### The sret arm

`indirectLeafResultLayout` from item 1 was reused unchanged for the consumer's
opaque result: 10 / 16 / 8 against compiled Swift. That code was written for
item 1's one-argument consumers and needed no change for a two-argument one,
which is a small piece of evidence that the descriptor path generalises.

### Tagged suite

Recorded in the handback message; two runs, and the name+status join against
the item 1 baseline.

### What this slice did NOT measure

- Default argument generators. `axes:` has a default and this slice always
  supplies it explicitly. **UNMEASURED**, by choice, stated in advance.
- Whether the callee guarantees zero-extension of the `i8` result. See
  correction 13; a Go probe cannot witness it.
- Item 2's cost as a predictor for item 3. Item 2 introduced a new mechanism
  and item 3 (`Glass.regular`) introduces another (default Shape metadata and
  witness). Not comparable, in either direction.
