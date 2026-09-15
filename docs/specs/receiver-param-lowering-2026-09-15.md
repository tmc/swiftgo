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

## The narrowest sound widening reaches five rows, none of them Foundation's

A resilient struct parameter lowers, on the wider path, to `*T`: the address
of storage only Swift can initialize, which the Go side obtains from `T`'s own
receiver wrapper. That lowering exists, and the receiver path already proves
its borrowed-address convention on an Optional of the receiver's own type.

Admitting it on the constructor path — a resilient struct parameter, not
`inout`, borrowed, whose nominal this module builds a receiver for — reaches
**5 blocked rows SDK-wide**, and `resilientStructNominals` names all five: 3 on
`CreateML.MLClassifierMetrics`, whose initializer takes two `MLDataTable`s, and
1 each on `FoundationModels.Transcript.StructuredSegment` and `...ToolCall`,
whose initializers take a `GeneratedContent`. **Foundation contributes none of
them.**

This corrects a number this lane reported. An earlier throwaway measurement of
the same counterfactual said 0, and the difference is one clause: it required
the parameter to be spelled `__shared` literally, where this tree's own
ownership rule (`paramOwnershipReason`) admits an unspelled convention as well
and refuses only `__owned`/`consuming`. Under the literal spelling the answer
is 0 for a reason that has nothing to do with construction. The gate now uses
the tree's rule, and its failure arm was observed at both values.

`resilientStructShaped` pins what the shape clause alone is worth: **76** of
the 330 rows already have an initializer whose every refused parameter is a
resilient struct. Five of those 76 name a nominal this generator can produce a
value of. That gap, 76 against 5, is this lane's result in one line.

Five is also the whole reach of the widening and not a count of rows that would
bind: nothing here has passed the mangling module, the symbol probe,
`initResult`, constructor naming, or the property's own binding.

The other 71 die on the nominal. There is almost no parameter in this
population whose type this generator can construct; the two that exist —
`MLDataTable` and `GeneratedContent` — are the two that produce these five
rows.

## The lever is constructibility, and it is not this path's

`wideUnlockTypes` is not a list of shapes. Every key in it is a **nominal**,
and what it records is that the Go side has no value of that nominal to pass.
That is the whole of the blocker. Receiver parameter lowering is not a
type-lowering lever with a small yield; it is not this lever's population at
all. The question each of these rows turns on is whether anything in this
generator can produce a value of one particular type, and that question is the
owned-value path's — `Generator.ownedValueProperties` in `swiftgen/valuechain.go`
— not `receiverParamShapesOf`'s.

Two entries make the ownership of the question concrete.
`Foundation.URL.FormatStyle.ComponentDisplayOption` and
`...HostDisplayOption` are, verbatim, the entire hand-written allowlist inside
`ownedValueProperties`, the one reaching into `unwrappedGroups` because
Foundation exposes static factories whose results are already owned values.
They appear here as arguments this path cannot produce and that path already
does.

So the reframing, which is what a reader should leave with: **this population
is not blocked by parameter shape, it is blocked by parameter
constructibility.** Widening admitted shapes binds nothing until some argument
can be produced: the entire yield of the widening is the two nominals that
happen to be constructible, and a sixth sizing of this as a lowering lever
would measure the same five rows in some other framework.

## How far constructibility actually reaches

Asked one level down — does the argument nominal have an initializer of its own
that this receiver path lowers whole — the answer is pinned in
`argConstructibility`, and it is almost entirely no.

Exactly two argument nominals are constructible one level down:
`CreateML.MLDataTable`, reached by 12 blocked rows, and
`FoundationModels.GeneratedContent`, reached by 2. Requiring *every* argument
of an initializer to be constructible leaves **8 rows** SDK-wide, all outside
Foundation.

**Foundation's depth-1 yield is zero.** Its largest entry,
`Foundation.Locale.Language.Components` at 8 rows, has no initializer of its
own that lowers either; so do both `URL.FormatStyle` display options. The
generalization the owned-value lane is working on is worth, in this
population, the single blocked row on `Foundation.URL.FormatStyle` — that
initializer takes eight arguments and every one of them is one of those two
types. `CreateML.MLCheckpoint`, at 45 rows the largest entry SDK-wide, is not
constructible at depth 1 and is outside the parity target anyway.

The 8 is a ceiling, not a forecast. It stops one level down: an argument whose
own initializer takes a third unconstructible nominal counts as not
constructible here, but an argument counted as constructible is not checked
against mangling, the symbol probe, `initResult`, constructor naming, or the
property's own binding.

## Why `Foundation.URL` blocks rows in a tree that builds URL receivers

`unlocks` lists `Foundation.URL` at 8 rows, `Foundation.Data` at 3,
`Foundation.NSError` at 21 and `Foundation.Calendar.Identifier` at 23, and this
generator builds a URL receiver today and binds `Data` as a direct result. Those
facts reconcile, and not the same way for all four.

**URL and Data: cross-module.** The wider parameter path refuses a nominal
defined outside the module being generated — `paramShapeOf` returns
`type "Foundation.URL" has no measured Go lowering`, and the parameter never
reaches the struct question at all. All 8 `unlocks` rows for URL are
`RealityFoundation.PhotogrammetrySample` (`boundingBox`, `camera`,
`captureTime`, `depthConfidenceMap`, `description`, `orientation`,
`scanPassID`, `sessionID`), plus 1 on `PhotogrammetrySession`; the 3 for Data
are `Network.NWTXTRecord` (`startIndex`, `endIndex`, `debugDescription`). Not
one of them is in Foundation. From those frameworks' runs the URL receiver this
tree builds is invisible.

Inside Foundation the same parameter behaves entirely differently: on
`URLRequest`'s three rows (`description`, `debugDescription`, `customMirror`)
the URL parameter lowers as a resilient struct whose receiver IS built, passes
the borrow, and the row is still blocked — by a co-argument,
`URLRequest.CachePolicy`. So URL is a blocker in two unrelated senses, and only
the out-of-module one is about URL.

**NSError and Calendar.Identifier: not cross-module, and not reachable by this
lever.** Both are Foundation types blocked inside Foundation. `NSError` is a
class, refused by the wider path in its own module, and no framework's run
builds a receiver for it anywhere in the SDK; `Calendar.Identifier` is a
non-`@frozen` nested enum, likewise with no receiver anywhere. Neither appears
in the cross-module band below, and cross-module reuse would not move either.

## The cross-module band, sized

Rows with an initializer whose every refused parameter is a bare nominal,
borrowed and not `inout`, naming a nominal **some** framework's own run builds
a receiver for: **18 blocked rows over 7 nominals**, of which **13 need a
nominal from another module** — the part in-module work cannot reach. The
remaining 5 are the in-module counterfactual above. Pinned in
`crossModuleUnlocks`, `crossModuleCrossOnly`, `crossModuleRows` and
`crossModuleTypes`.

| rows | nominal | needs |
| ---: | --- | --- |
| 8 | `RealityFoundation.PhotogrammetrySample` | `Foundation.URL` |
| 3 | `Network.NWTXTRecord` | `Foundation.Data` |
| 3 | `CreateML.MLClassifierMetrics` | `CreateML.MLDataTable` (in-module) |
| 1 | `RealityFoundation.PhotogrammetrySession` | `Foundation.URL`, `...Configuration` |
| 1 each | `FoundationModels.Transcript.StructuredSegment`, `...ToolCall` | `GeneratedContent` (in-module) |
| 1 | `SwiftUICore.Text` | `Foundation.LocalizedStringResource` |

By needed type: `Foundation.URL` 9 rows, `CreateML.MLDataTable` 6,
`Foundation.Data` 3, `FoundationModels.GeneratedContent` 2,
`Foundation.LocalizedStringResource` 1, `PhotogrammetrySession.Configuration` 1.

**What 18 does not account for.** It is a reach at the parameter-shape step and
nothing else: no mangling module (and the accessor mangler carrying one module
is a separate measured bucket that this band would run straight into), no
symbol probe, no `initResult`, no constructor naming, no property binding. It
requires only that a receiver EXISTS somewhere, not that a Go value of it could
be handed across a module boundary, which is the actual engineering. It counts
a row once even when two of its arguments come from two different foreign
modules. It is restricted to bare nominal spellings — an `URL?` parameter is
excluded, so the band is a floor on the Optional side and a ceiling on
everything else. And it moves with the population like every count here.

## Foundation's blocked rows, by what they want

Pinned in `foundationRows`, because a lever aimed at parity has to be aimed at
these and not at CreateML. The types those rows need are pinned beside them in
`foundationNeeds`, which is the actionable form: `TimeZone` 34, `Calendar` 31,
`Locale` 28, `FormatStyleCapitalizationContext` 27, `Calendar.Identifier` 23,
**`NSError` 21**, `Locale.Language.Components` 8. `NSError` is the largest
single Foundation type by rows that want it and nothing else — `CocoaError`'s
14 and `URLError`'s 7 want it alone, so it is the one type here whose
construction closes a whole cluster. (These are upper bounds like `reach`: a
row wanting a `Locale` and a `Calendar` appears under both and is unlocked by
neither alone, which is why the four-type `Date.FormatStyle` rows show up in
four columns.)

| rows | nominal | what its initializer wants |
| ---: | --- | --- |
| 27 | `Date.FormatStyle` | a `Locale`, a `Calendar`, a `TimeZone` and a capitalization context |
| 23 | `Calendar` | a `Calendar.Identifier` |
| 14 | `CocoaError` | an `NSError` |
| 8 | `Locale.Language` | a `Locale.Language.Components` |
| 7 | `URLError` | an `NSError` |
| 4 | `Date.VerbatimFormatStyle` | a `Date.FormatString`, a `TimeZone`, a `Calendar` |
| 3 each | `DateComponents`, `URLRequest` | an Optional `Calendar`/`TimeZone`; a `URLRequest.CachePolicy` |

`Calendar` is worth a note of its own, because it is the one row here that
looks like an enum lowering and is not. `Calendar.Identifier` is not
`@frozen`, so its case indices are not part of its ABI, and the no-payload
enum lowering this tree has measured does not apply to it. Admitting it would
be reading a tag the library is free to renumber.

## Foundation's co-arguments: 62 of 97 rows are one argument away

Call an argument *satisfiable* when the receiver path already lowers it, or it
is a resilient struct, borrowed, whose nominal this module builds a receiver
for. Ask, per blocked row, the fewest unsatisfiable arguments any of its
initializers has. Foundation's 97 blocked rows answer (`foundationDistance`):

| fewest unsatisfiable arguments | rows |
| ---: | ---: |
| 1 | 62 |
| 2 | 3 |
| 3 | 1 |
| 4 | 4 |
| 5 | 27 |

**62 of 97 are one argument away.** The single blocking type, ranked
(`foundationBlockers`, upper bounds that do not partition — a row one argument
away on two initializers appears under both):

| rows | blocking type |
| ---: | --- |
| 23 | `Foundation.Calendar.Identifier` |
| 21 | `Foundation.NSError` |
| 15 | `any Swift.Decoder` |
| 8 | `Foundation.Locale.Language.Components` |
| 3 | `Foundation.URLRequest.CachePolicy` |
| 1 | `Foundation.PersonNameComponents.FormatStyle.Style` |

**Four of the six are not levers, and the worklist is one type.** Applying the
declared-not-merely-mentioned check from
`docs/specs/nserror-construction-lever-2026-09-15.md` to each blocker in turn:

| rows | blocking type | status |
| ---: | --- | --- |
| 23 | `Calendar.Identifier` | closed: not `@frozen`, its tag is not ABI |
| 21 | `NSError` | closed: 0 declarations over 147 interfaces (a2432dad) |
| 15 | `any Swift.Decoder` | not a lever: means implementing a Swift `Decoder` |
| 8 | `Locale.Language.Components` | **live** |
| 3 | `URLRequest.CachePolicy` | closed: a typealias to `NSURLRequest.CachePolicy`, declared in no swiftinterface |
| 1 | `PersonNameComponents.FormatStyle.Style` | closed: `public enum Style : Swift.Int` with no `@frozen` |

`Locale.Language.Components` is the one that survives. It is declared, and its
initializer is real: `init(languageCode: Locale.LanguageCode? = nil, script:
Locale.Script? = nil, region: Locale.Region? = nil)`. Every argument is an
Optional of a nominal and every argument has a default, so the 8 rows turn on a
question this census does not answer — whether this tree can lower an Optional
nominal, or call an initializer through its defaults. That is the Foundation
worklist: **8 rows, one type, two possible doors.**

The `CachePolicy` and `Style` rows were checked by grepping the 147 interfaces
for the declaration, not by a full declaration census like the NSError one;
cite that difference if either is re-proposed.

Two of the six are closed for reasons worth restating. `Calendar.Identifier` is not `@frozen`; reading
its tag passes today's differential and breaks on an OS renumbering. `any
Swift.Decoder` is the `Decodable` initializer, and reaching it means
implementing a Swift `Decoder` — 6 of the 62 rows are one argument away *only*
through that door. Excluding every closed door leaves **8 rows** behind one type.

## What holds `TimeZone`, `Calendar` and `Locale`

`foundationNeeds` puts `TimeZone` at 34, `Calendar` at 31 and `Locale` at 28,
and it is tempting to read those as types the tree already has. Only one of the
three is. Of the 37 receivers Foundation's run builds, `Locale`, `URL`, `Date`
and `Data` are present; **`Calendar`, `TimeZone`, `NSError` and `URLRequest`
are not.** `foundationUnmet` — every argument the closest initializer still
cannot be handed — says the rest:

  - **`Locale` is not a blocker.** A bare `Locale` argument is satisfiable
    today; only `Foundation.Locale?` appears, on 4 rows. Its 28 is a reach
    count of rows held by their *other* arguments.
  - **`Calendar` (31 rows) has no receiver because `Calendar` is itself in
    this population**, one argument away from `Calendar.Identifier`. That is a
    two-step cascade — the identifier unlocks the Calendar receiver, which
    unlocks 31 rows that want a Calendar — and its first step is the
    non-`@frozen` enum, so the cascade is closed by an ABI fact, not by effort.
  - **`TimeZone` (31 rows) never reaches parameter lowering at all.**
    `receiverInitTrace` records zero initializers for it: the drop is upstream
    of `buildReceiverBinding`'s loop. All three of its initializers in the
    interface are failable — `init?(identifier:)`, `init?(secondsFromGMT:)`,
    `init?(abbreviation:)` — and no receiver group forms. A bound static getter
    such as `TimeZone.knownTimeZoneIdentifiers` does not make a receiver; it
    returns a value of another type.

So the hypothesis that Foundation's big rows are held by one exotic
co-argument is right for 62 rows and wrong about which types are already in
hand. The 27-row `Date.FormatStyle` family is the clearest case: it is at
distance **5**, not 1, wanting `DateStyle?`, `TimeStyle?`,
`FormatStyleCapitalizationContext`, a `Calendar` and a `TimeZone` — and the
two Optionals are a lowering that does not exist for any nominal, separate from
whether the nominal is constructible.

**What these numbers do not account for.** Satisfiable means a wrapper type
exists, not that a Go caller can reach a value of it — no mangling module,
symbol probe, `initResult`, constructor naming or property binding is
consulted, so every row here is a ceiling. The distance is over initializers
this generator *considered*: an initializer dropped before the parameter loop,
as TimeZone's are, contributes nothing and makes the row look further away than
a different fix would leave it. Blocker counts are per key and overlap.
`Optional<T>` is counted as its own spelling throughout, because admitting `T`
does not admit `T?`.

## What this excludes, explicitly

It excludes every row outside the instance-extension-var population, so it is
not a count of what receiver construction costs the SDK overall. The
five-row counterfactual is a reach at the parameter-shape step only and not a
forecast of bindings. It does not
measure how many of the 79 wide-unlockable rows would survive mangling, the
symbol probe, the initializer result and the property's own binding — that
number is an upper bound and is smaller in reality. It follows the
construction chain exactly one step and no further. And the population count
moves when a neighbouring lane changes which declarations are refused: the pin
is re-derived, never merged.
