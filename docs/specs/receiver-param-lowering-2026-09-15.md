# Receiver parameter lowering, measured at the step that refuses

`docs/specs/receiver-construction-root-causes-2026-09-15.md` named parameter
lowering as the largest single cause behind the SDK's largest refusal: 151
instance extension properties whose nominal built no receiver because every
initializer's parameters were refused by `Generator.receiverParamShapesOf`.

That 151 was derived by replaying `Generator.buildReceiverBinding`'s filters in
a second implementation, in the test that reported it. The lane that wrote it
flagged the risk against itself. This spec closes it: `receiverInitTrace` is a
hook inside `buildReceiverBinding`, and `TestReceiverParamShapeCensus` reads
the answer out of the pass rather than out of a copy of it.

Nothing below is quoted from prose. Every number reddens
`swiftgen/testdata/receiver-param-shapes.json`.

## 151 is confirmed, and it understates the population

Run against the same population the predecessor walked — the instance
extension vars carrying one refusal reason — the instrumented number is
**151**, over 71 nominals. The replay was right.

It is the population that was too small. Keying a census on a refusal reason
means the census empties when the reason is reworded, which happened to this
one mid-measurement. Defining it by identity instead — every refused
non-static extension var — the same instrumented question answers **330 rows
over 108 nominals**. The rows the reason-keyed population dropped are refused
for other sentences and held by exactly the same receiver that was never
built.

The trace's own arms are the control. Removing the admission call leaves the
hook installed on drops only, and the blocked count rises from 330 to 392 —
the misattribution the arm exists to catch — before `t.Fatalf` stops it.

## The band is one shape, and it is not a shape admission

Decomposed by the parameter that refused it, the 330 contains:

  - no Optional of an admitted scalar,
  - no narrow scalar,
  - no `inout`, no escaping closure,
  - no ownership refusal,
  - four rows reached by an `[T]` parameter and one by an `[T]?`.

Every other row is reached only by parameters whose type is another
**nominal**, an existential, or a generic nominal. This is not a band that a wider admission reaches; each row needs a value of some
other Swift type, built on the Go side, to pass.

Asking what the wider top-level parameter path already lowers sharpens it. Counting
the blocked rows each verdict reaches, that path lowers a struct parameter on
155 of them and a dictionary on 3, and refuses the shape outright on 291. Admitting everything it lowers would
give **79** of the 330 rows a buildable initializer — and 57 of those 79 are
CreateML.

## The narrowest sound widening unlocks zero rows

A resilient struct parameter lowers, on the wider path, to `*T`: the address
of storage only Swift can initialize, which the Go side obtains from `T`'s own
receiver wrapper. That lowering exists, and the receiver path already proves
its borrowed-address convention on an Optional of the receiver's own type.

Admitting it on the constructor path — a resilient struct parameter, borrowed,
not `inout`, whose nominal this module builds a receiver for — unlocks
**0 rows SDK-wide**. Measured, not argued.

The per-parameter blockers say why. Of the parameters that reach the test at
all, 129 are refused by the wider path too; 15 name `CreateML.MLCheckpoint`
and 13 more name twelve other nominals for which no receiver is built; 8 are
consumed rather than borrowed. There is no parameter in this population whose
type this generator can construct.

## What that means for the lever

Receiver parameter lowering is not a lever that a shape admission moves. It is
a **construction-closure** problem: a nominal here is unconstructible because
its initializer takes another nominal that is itself unconstructible, and the
chain does not bottom out in anything the Go side can build. Widening the
admitted shapes without first making some argument producible binds nothing,
and a constructor admitted with an argument it cannot receive would be worse
than a refusal.

Foundation, where parity is measured, shows the shape of it directly. Its
largest blocked nominals are `Date.FormatStyle` (27 rows, wanting a `Locale`,
a `Calendar`, a `TimeZone` and a capitalization context), `Calendar` (23 rows,
wanting `Calendar.Identifier`), `CocoaError` (14) and `URLError` (7, both
wanting an `NSError`), and `Locale.Language` (8, wanting a
`Locale.Language.Components`). `Calendar.Identifier` is not `@frozen`, so its
case indices are not part of its ABI and the enum lowering this tree has
measured does not apply to it.

## What this excludes, explicitly

It excludes every row outside the instance-extension-var population, so it is
not a count of what receiver construction costs the SDK overall. It does not
measure how many of the 79 wide-unlockable rows would survive mangling, the
symbol probe, the initializer result and the property's own binding — that
number is an upper bound and is smaller in reality. And the population count
moves when a neighbouring lane changes which declarations are refused: the pin
is re-derived, never merged.
