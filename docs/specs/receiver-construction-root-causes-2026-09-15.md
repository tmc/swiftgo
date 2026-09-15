# Receiver construction, decomposed by cause

`docs/specs/instance-extension-property-blocker-2026-09-15.md` found that four
fifths of the SDK's largest refusal never reach the property path, and named
the step that stopped each one. A step is not a cause: "every initializer of
the receiver group refused" is one row in that table and was a dozen different
things underneath it.

`TestInstanceExtensionPropertyBlocker` now derives both. Its
`roots` map decomposes each bucket by the reason behind it and is pinned in
`swiftgen/testdata/extension-property-blocker.json` beside the buckets, off the
same walk. Nothing below is quoted from prose; every number reddens the test.

## Seven rows were not refused at all

The first thing the decomposition found was not a cause but an error.

`Generator.acceptOwnedValueProperties` is the pass that reconciles the refusal
ledger with the getters bound on an owned value — a value of a type no
receiver wrapper stands for, which some other call hands back. It matched one
blanket refusal string, `property accessor is unresolved or unsupported`, which
is what a member written in the type's own body carries. A member written in an
*extension* of the same type arrives carrying the other one,
`swiftinterface.Classify`'s default for a non-static var. The pass skipped
those rows, so a getter this generator had already emitted stayed in the ledger
as refused.

Seven declarations across five frameworks were in both lists at once. One is
`Foundation.ext:TimeZone.description.getter`, which

  - is emitted as `func (v *TimeZone) Description() (string, error)`,
  - reads `$s10Foundation8TimeZoneV11descriptionSSvg`, and
  - is compared against Swift's own `TimeZone.current.description` by the
    differential the generator emits into `foundation.gen_test.go`,

while the census reported it as evidence that no accessor symbol is mangled or
called. The other six are `AppIntents.ext:AppIntentError.description`,
`Foundation.ext:TimeZone.debugDescription`,
`SwiftUI.ext:DragDropPreviewsFormation.description`,
`TabularData.ext:DataFrame.Slice.description` and `.debugDescription`, and
`_MusicKit_SwiftUI.ext:MusicSubscriptionOffer.Options.description`.

Matching both strings moves those seven to Accepted — `acceptedDeclarations`
3139 to 3146, re-derived from the live census, not merged — and gives the other
26 rows whose parent is an emitted owned value the reason
`Generator.ownedValueRefusal` names instead of the blanket sentence. The
population carrying the blanket string falls from 576 to 543 and the receiver
buckets from 464 to 431.

`TestOwnedValueGetterNotReportedRefused` holds the invariant that was missing:
no declaration whose getter this generator emitted may appear in `res.Refused`.
Reverting the one-line match takes it red with exactly those seven rows named.

## The 431 by cause

| rows | cause |
| ---: | --- |
| 151 | every initializer's parameters were refused by `receiverParamShapesOf` |
| 88 | the nominal (a struct) declares no initializer at all |
| 75 | the extended nominal is an enum, which pass one does not group |
| 42 | the nominal is declared here but has no body member to group |
| 18 | the nominal is a frozen struct |
| 17 | every body member is unavailable at the target |
| 13 | the initializer's own verdict is unmeasured |
| 6 | the constructor Go names collided |
| 4 | the nominal is generic |
| 2 each | not declared in this module; declares no initializer (class); async verdict; generic-runtime verdict; failable and not admitted; initializer symbol does not resolve; metadata accessor does not resolve |
| 1 each | parent conforms or inherits and is not admitted; unsupported-type verdict; initializers pass the verdict gate but pass one admitted no member |

Two causes hold 55% of it, and neither is initializer *binding* in the sense
the buckets suggested.

**Parameter lowering, 151 rows.** These nominals have an initializer that the
group admitted; `receiverParamShapesOf` then refused its parameters, for all of
them, so no receiver was built. It is a type-lowering lever, not a receiver lever, and its rows are
counted here only because the property hangs off the receiver it prevented.

**No initializer at all, 90 rows (88 struct, 2 class).** No fix to initializer
binding reaches these: there is nothing to bind. They are irreducible to this
lever and reducible only by the owned-value path, and only for a type some call
hands back.

## Must a receiver come from an initializer?

No, and this package already says so twice.

A property getter needs a live instance, so *something* must produce one — but
an initializer is not the only producer this generator accepts.
`Generator.ownedValueProperties` binds the scalar and String getters of a value
some other call handed back, against that value's own storage, with exactly the
call a receiver property makes: the address in the self register, the getter
from `swiftmangle.MangleAccessor`, the answer in x0 (and x1 for a String). The
seven rows above are that path already working on extension members. And
`ownedValueProperties` carries an explicit allowlist —
`URL.FormatStyle.ComponentDisplayOption` and `HostDisplayOption` — that reaches
into `unwrappedGroups`, that is, into a group whose initializers *were*
refused, because Foundation exposes measured static factories whose results are
already owned values.

So "no bindable initializer" is not an irreducible verdict. What bounds the
path is narrower and was measured rather than assumed: the type must actually
appear as an owned value somewhere in the same module. Of the 464 rows the
prior spec left, 33 sit on a nominal that does, and 431 do not.

Lifting the allowlist to every unwrapped group was measured as a
counterfactual: it accepts 52 more declarations SDK-wide, of which **3** are in
this population — the rest are body-scope properties outside it. The remaining
Calendar-family rows are not held by the allowlist at all but by their type,
`[Swift.String]`, which is the unsupported-property-type lever. The
counterfactual is a widening that emits new calls and was reverted unmeasured;
it is not claimed here.

## What is reducible

Defensible, landed: **7 rows**, which were never refusals.

Defensible, measured, not landed: **3 rows**, from generalizing the owned-value
allowlist, at the cost of 49 unrelated new bindings that would need their own
differential.

Everything else in the 431 is a different lever's rows. 151 belong to
parameter lowering, 90 to nominals with no initializer, 75 to enums and 60 to
unsupported property types. Sizing any of them as a receiver-construction fix
would repeat the mistake this spec's predecessor found.

What this excludes, explicitly: it excludes every row where a receiver *could*
be built if some other lever moved, because this lane measured the cause and
not that lever's ceiling; and it excludes the 26 rows whose parent is already
an owned value but whose getter did not bind, because their type, not their
receiver, refuses them.

## Update: the reported reason is now the derived one

The census no longer reports `swiftinterface.Classify`'s default for any of
these rows. `swiftgen.Generator.derivedPropertyRefusal` gives each the reason
the generator's own path derived — for 431 of them, that no receiver wrapper is
built for the extended type, which is this spec's subject — and
`Generator.nameDerivedPropertyRefusals` replaces the default with it after
`Generator.acceptOwnedValueProperties` has run, because that pass keys on the
default and promotes the seven getters named above by matching it. Reverting the
key reddens `TestOwnedValueGetterNotReportedRefused` with exactly those seven
rows, which is how the ordering was checked rather than assumed.

The causes in the table above are unchanged and are still not readable off a
refusal reason: the reason names the step, and the step is not the cause. That
distinction is why the decomposition stays in
`swiftgen/testdata/extension-property-blocker.json` and not in the reason text.
