# An Array of String returned by a call with no self

Measured 2026-09-15 on macOS 26 (Darwin 25.6.0), arm64e, Xcode at
`/Applications/Xcode.app`, against SDK Foundation interface
sha256 `576e8b754983055486e4e0d742bc67668b9396c47aa172f9cd1e37bc5e27b298`.

Companion to `docs/specs/array-of-string-result-2026-09-12.md`, which measured
the same value arriving through a receiver property.

## What was refused, and why the reason was misleading

`docs/specs/array-of-string-result-2026-09-12.md` admitted an Array of String in
the RESULT direction and left it refused in the ARGUMENT direction. The refusal
for the argument direction is written once, in
`swiftinterface/swiftinterface.go` `arrayElementReason`, and
`swiftinterface.Classify` applied it to results as well by appending a word:

    unmeasured: Array of String parameter result

So seven Foundation declarations that return `[Swift.String]` from a call with
no receiver kept a refusal whose own sentence says "parameter". The reason was
not describing what blocked them. Nothing about them had been measured and
found wanting; the direction they travel in had already been measured, and the
gate in front of them had not been told.

This is the failure mode that makes a refusal reason a bad instrument for
sizing a lever. Read as prose, these seven look like an unmeasured Array
lowering. Measured, they are the already-measured lowering behind a gate that
never distinguished the two directions.

## The lever, measured rather than read off the reason

`go run ./cmd/sdkcensus -detail` over the whole SDK returns 11 declarations
whose single result is spelled `[Swift.String]` and whose reason is the
sentence above. Four are in CreateML and TabularData and take parameters that
are themselves unbound, so they are blocked on more than this. The seven in
Foundation are blocked on nothing else:

    Foundation.Locale.preferredLanguages.getter
    Foundation.ext:Locale.availableIdentifiers.getter
    Foundation.ext:Locale.commonISOCurrencyCodes.getter
    Foundation.ext:Locale.isoCurrencyCodes.getter
    Foundation.ext:Locale.isoLanguageCodes.getter
    Foundation.ext:Locale.isoRegionCodes.getter
    Foundation.ext:TimeZone.knownTimeZoneIdentifiers.getter

Every one is `static`. Staticness is not what refused them: 327 accepted
Foundation declarations are static vars today, 39 of them returning
`Swift.String`. The static call path had a String result and not an Array of
String, and that is the whole of the gap.

## What binds

`swiftinterface.Classify`'s result loop now skips a bare Array of String before
asking `unmeasuredStdlibType`, and only for a `String` element:
`isMeasuredStringArrayResult` in `swiftinterface/swiftinterface.go`. `Substring`
and `StaticString` share `arrayElementReason`'s sentence but no reader has read
a buffer of either, so they keep the refusal.

The parameter direction is untouched. `arrayElementReason` still writes the
same sentence for an argument, `swiftgen/shape.go` `Generator.paramShapeOf`
still carries the ownership clause behind it, and
`swiftinterface/variadic_test.go` still pins the variadic spelling of it.

Nothing in `swiftgen` changed to emit these. The generated getters call
`arrayReadString`, the same reader
`docs/specs/array-of-string-result-2026-09-12.md` measured, and the ownership
facts recorded there — element stride from the value witness table, elements
read at +0 and copied out, buffer at +1 with exactly one release owed — are
what these seven rest on too.

## What the static call plan does with self

A static member takes no receiver value. The generated call produces the type's
metadata and places it in the self register:

    m0, err := planMetadataFoundationLocale.Execute(lib.symMetadataFoundationLocale, 0, 0, nil)
    result, err := planLocaleIsoLanguageCodes.Execute(lib.symLocaleIsoLanguageCodes, m0.R1, 0, args)

Whether the callee reads it was not known. It is now, and the answer is no:
zeroing the self register leaves all seven differential rows comparing clean
against swiftc. That is recorded in
`swiftgen/foundationstatic_stringarray_teeth_darwin_test.go` as an assertion in
the direction it was observed in, so a later Foundation that made the register
load-bearing would redden it. It is deliberately not written as a calibration
arm: the mutation manifest requires every case it records to be red, and a
perturbation required to pass is not one.

## Calibration

`TestV1FoundationStaticStringArray` generates a package holding exactly these
seven getters, runs the generated differential as a null control, then perturbs
three things and requires each to be seen. Run it with

    go test -tags swiftgenmutation ./swiftgen/ -run '^TestV1FoundationStaticStringArray$'

The arms:

1. `isoLanguageCodes` wired to `isoCurrencyCodes`'s getter. This is the arm the
   static path needs and the receiver path did not. Both symbols resolve, both
   return `[Swift.String]`, and every other arm below passes with one wired to
   the other; only the compiler's own values separate them. Without it, a
   binding that called any admitted getter would pass.
2. The Array result read from x1 instead of x0.
3. The element stride re-offset by a further 16 bytes per element, so the
   reader walks at 32 instead of the value witness table's 16.

The three cases are recorded in `swiftgen/mutationmanifest_test.go`, so the
untagged build fails if one is deleted or renamed.

## Accounting

Seven members moved from refused to accepted; they are the seven listed above.
In the committed Foundation package: accepted 738 -> 745, refused 5998 -> 5991,
with 6736 rows unchanged. No refusal reason moved anywhere else in the census.

`cmd/sdkcensus` `acceptedDeclarations` is repinned 3132 -> 3139, which is the
same seven SDK-wide. The initializer-kind population in
`swiftgen/initializer_kind_sole_darwin_test.go` is unchanged at 169; a `var` is
not an initializer, so only the totals beside it move.

## An import wart this made reachable

A package whose only Array shape is a RESULT now exists, and the generator
over-imported for it: `packageUsesUnsafe` asked `bindingArrayShapes`, which
counts both directions, and the differential file asked `packageUsesString`,
which an Array-of-String result also answers. Neither import was used, and an
unused import does not compile. `swiftgen/emit_shape.go` now asks
`bindingArrayParamShapes` — only an Array passed IN needs an address — and
`swiftgen/emit_verify.go` asks `boundUsesString`, which counts exactly the
bindings `emitStringBalance` writes its control for. Regenerating
`example/localefacts/internal/foundation` across both changes is byte-identical:
that package uses both imports for other reasons, so the fix is visible only in
a package narrow enough to have made the wart fatal.
