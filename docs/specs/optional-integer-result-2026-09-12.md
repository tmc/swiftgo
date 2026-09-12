# Swift.Int64? and Swift.UInt64? as a property result

Measured 2026-09-12 on macOS 26 (Darwin 25.6.0), arm64e, Xcode at
`/Applications/Xcode.app`, against SDK Foundation interface
sha256 `576e8b754983055486e4e0d742bc67668b9396c47aa172f9cd1e37bc5e27b298`.

## What was refused, and why the refusal was right about the wrong thing

`swiftgen/shape.go` `optionalShape` classifies an optional by its payload, and
its default arm states what it knows:

    optional of %s has no measured tag placement; a spare-bit payload (Bool or
    a no-payload enum) and a one-word payload (Int, Int64 or a one-word frozen
    struct) are what is measured

The list was a list of measurements, not of possibilities. `Swift.Int64?` was
on it as a SHAPE and was still refused as a property RESULT, because
`swiftgen/bind_member.go` `propertyGoType` had no Go lowering name for it; and
`Swift.UInt64?` was on neither list, on the stated ground that signedness had
not been measured.

Both refusals were honest and both were wrong about the conclusion. What had
not been measured was measurable in one command.

## The layout, from the compiler's own numbers

    print(MemoryLayout<Int64?>.size, MemoryLayout<Int64?>.stride, MemoryLayout<Int64?>.alignment)

`xcrun swiftc -O` on a program that prints those three numbers and then the
raw bytes of five values:

    Int64?  size/stride/align: 9 16 8
    UInt64? size/stride/align: 9 16 8
    Int?    size/stride/align: 9 16 8

    Int64?(7)      070000000000000000
    Int64?(-1)     ffffffffffffffff00
    Int64?(nil)    000000000000000001
    UInt64?(max)   ffffffffffffffff00
    UInt64?(nil)   000000000000000001

Three facts, and each one is load-bearing:

1. All three types have the SAME nine-byte layout, so the lowering that
   already existed for `Int?` needs no new placement -- only a new name.
2. The tag is the NINTH byte, not a spare bit: `Int64?(-1)` fills every bit of
   its payload word and still reads `.some`, which is only possible if the tag
   lives outside the word. This is what makes it a two-register result rather
   than a one-register one.
3. `UInt64?` is byte-identical to `Int64?`, including for the widest unsigned
   payload there is. Signedness changes the Go type the payload is read into
   and nothing about where it travels.

A narrower unsigned width is NOT covered by this. `UInt32` leaves four spare
bytes in its word, so `UInt32?` packs its tag at byte 4 the way `Float?` does
-- a different placement, and `optionalShape` still refuses it by name.

## The mangling, and a refusal that named the wrong cause

`URLResourceValues.fileIdentifier` is the only `Swift.UInt64?` member of this
interface. With the lowering in place it refused as

    property accessor is unresolved or unsupported

which reads as a missing symbol -- the framework does not export the getter.
The framework does export it:

    dyld_info -exports /System/Library/Frameworks/Foundation.framework/Foundation
    0x0084289C  _$s10Foundation17URLResourceValuesV14fileIdentifiers6UInt64VSgvg

`swift demangle` prints that as
`Foundation.URLResourceValues.fileIdentifier.getter : Swift.UInt64?`. The
symbol was there and swiftgo could not spell it: `Swift.UInt64` was not in
`swiftmangle/function.go` `stdlibNominals`, so `MangleAccessor` returned
`unmeasured stdlib type "Swift.UInt64"` and the accessor never resolved.

This is worth recording as a defect in the REASON and not only in the code. A
refusal that names the framework sends the next reader to the SDK; the blocker
was two directories away in swiftgo's own mangling table. The teeth test
therefore asserts the mangled symbol rather than the fact that the property
binds, so a regression cannot re-appear wearing the same misleading reason.

`UInt64` was added alone. The narrower unsigned widths are not added
speculatively: a mangling nothing names is a guess carried as a fact.

## What binds

Four members of `Foundation.URLResourceValues`, and no others in any framework
this census reads:

    fileContentIdentifier                        Swift.Int64?
    volumeAvailableCapacityForImportantUsage     Swift.Int64?
    volumeAvailableCapacityForOpportunisticUsage Swift.Int64?
    fileIdentifier                               Swift.UInt64?

The RESULT direction only. An optional PARAMETER has no measured placement in
this work, so `swiftgen/bind_member.go` continues to refuse the setter side;
none of these four declares one anyway.

Adding `Swift.UInt64` to the mangling table and to `scalarShape` moves exactly
ONE declaration in Foundation -- `fileIdentifier`. That number is the
measurement that says the widened mangling admits nothing else by accident,
and it was taken by diffing two full `cmd/sdkcensus -detail` runs rather than
by reading the code.

## The observation, and the blind spot it has

Generated `URLResourceValues` and its sole `init()` from the SDK interface and
ran two gates against a swiftc-compiled oracle.

1. The generated rows. Six differential rows per property, comparing Go
   against `URLResourceValues().<property>` as Swift itself prints it.
   Every one of the four is `nil` on a default-constructed value, and a
   default-constructed value is the only one this package can build:
   `URLResourceValues()` is the type's sole initializer and the fields are
   populated by `URL.resourceValues(forKeys:)`, which is refused. So these
   rows exercise the NONE path and the tag REGISTER, and nothing else.
2. The carried gate. `swiftc` stores five optionals of its own and prints
   their bytes; the generated decoder reads the payload word and the tag byte
   out of those bytes. This is the only thing in the landing that reads a
   payload at all, and it is what makes the some path a measurement rather
   than an inference from the layout table above.

The blind spot is stated as a measurement, not as a caveat. Two of the
calibration arms below are run against BOTH gates and required to fail one and
pass the other: a payload misread is invisible to a nil-only differential, by
observation.

## The arms that must fail, and did

| arm | edit | differential | carried gate |
| --- | --- | --- | --- |
| payload and tag registers swapped | `OptionalUint64FromTag(result.R1, result.R2)` -> `(result.R2, result.R1)` | FAIL | -- |
| payload word off by one | `OptionalInt64{Value: int64(lo)` -> `int64(lo) + 1` | PASS | FAIL |
| unsigned payload truncated to 32 bits | `uint64(lo)` -> `uint64(uint32(lo))` | PASS | FAIL |
| getter symbol mangled for Int32? | `fileContentIdentifiers5Int64VSgvg` -> `...s5Int32VSgvg` | SKIP, symbol not found | -- |

The two PASS cells are evidence, not omissions. They are what the carried gate
is for, and without them the claim "a nil-only comparison cannot see a payload
misread" would be an argument instead of an observation.

The register arm is anchored on the UNSIGNED getter because it is the one of
the four whose call site is unique in the generated file; the three `Int64?`
getters emit the same line, and a rewrite that matched three places is not one
mutation.

## One arm that is NOT here

Decoding a tag of 1 as a some-zero -- rewriting `OptionalInt64FromTag`'s none
return -- is already a gated tooth. `TestB3aEnumMutationTeeth` carries it as
"tag-word none decoded as a zero payload" over the same generated type. Adding
it here would give one measurement two names, and
`TestMutationManifestIsTheTaggedSuite` reddens on a shared anchor for exactly
that reason -- which is how the duplication was found rather than reasoned
about. The none path of these four getters is still calibrated, by the register
arm: every live row it fails is `nil`.

## Accounting

The claim is the delta. In the committed Foundation package, accepted
617 -> 621 and refused 6119 -> 6115; all four moved rows are the four members
listed above, and no other row changed state or changed its reason.
`URLResourceValues` goes 78 -> 82 accepted and 38 -> 34 refused. The
initializer-kind population is unchanged at 166: a `var` is not an
initializer. The owned-value disclosure pair for Foundation is unchanged at
15 admitted / 9 differentiated, because a scalar optional is not an owned
value.

The refused ABSOLUTE is recorded as a measurement at a named sha and not as a
claim about the interface: 6115 is measured at `1f7b1d6` plus this change, and
it includes the 28 known phantom refusal rows the brace-scope gate does not yet
cover. `swiftinterface/brace_scope_gate_darwin_test.go` lists SwiftUI and
SwiftUICore in `braceScopeGateModules` and not Foundation, so local `let`/`var`
declarations inside the `@inlinable` bodies this interface ships as source are
still read as declarations and still refused. Widening that gate deletes
refusal rows only, so the accepted absolute and the delta above survive it
unchanged.

`internal/cryptokit` and `internal/coreaidelegates` are byte-identical, which
is the drift gate confirming the widened mangling did not leak into them.

## The refusal message is pinned in five places, and this missed three

Adding `UInt64` to `optionalShape`'s default arm changed one human-readable
sentence, and that sentence is load-bearing. Five things consume it. Only one
of them -- the generated packages, which this landing regenerated anyway --
went in updated, and `ddc88aa` was committed red.

What went red, and what found it:

| consumer | kind | what failed |
| --- | --- | --- |
| `cmd/sdkcensus/classify.go` rule70 | anchored whole-clause regex | `TestPartitionCoversTheCensus`: 6 reasons, 8 declarations unclassified SDK-wide |
| `cmd/sdkcensus/testdata/classifier-controls-v1.json` control 70 | frozen positive control | the positive no longer matched its own rule |
| `swiftgen/enum_plan_darwin_test.go` | expected reason literal | `TestB3aEnumRefusals` |
| `swiftgen/testdata/swiftfixture.ledger.json` | frozen reason histogram | `TestB0LedgerGate`, at index 285 |
| the three committed generated packages | refusal reasons in `example/localefacts/internal/foundation/conformance.json` and its two siblings | nothing: regenerating them was already part of the landing |

The 92-second `TestPartitionCoversTheCensus` and the 200-second
`./swiftgen/` run are why this was not caught before the commit: the fast
gates were all green. That is a fact about which commands were run, not about
the tests, and the correction is to run those two on any change to a refusal
string rather than to make them cheaper.

Two of the five were NOT edited, deliberately. `cmd/sdkcensus/testdata/classifier-lineages.json`
is a frozen provenance record that no test reads and whose own note says the
production source is the authoritative grammar; rewriting its
`pattern_at_repair` would falsify the repair history it exists to preserve.
`cmd/sdkcensus/testdata/classifier-controls-v1.json` is sha256-pinned, so the new wording arrives as
`cmd/sdkcensus/testdata/classifier-control70-v2.json`, the mechanism control
46 established -- the
frozen bytes stay frozen, the replacement carries its own hash, and the test
requires the negative to be unchanged so a replacement cannot quietly weaken
the rule while moving its positive.

Rule70 was not widened to accept both wordings. The old clause is emitted
nowhere, so a pattern tolerating it would carry a dead grammar, and rule70's
whole point is that it matches a whole clause rather than a substring.
Calibration: restoring the old pattern reddens
`TestRefusalRuleControls` by name -- "intended rule70 did not match positive".

The dated records that quote the old wording -- `docs/specs/b3a-enum-optional-2026-08-15.md`
and `docs/specs/metatype-self-post-k5-2026-08-22.json` -- are snapshots of what the
emitter said on their dates and are left as they are.
