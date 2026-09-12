# Foundation.Data as a direct two-word result

Measured 2026-09-12 on macOS 26 (Darwin 25.6.0), arm64e, Xcode at
`/Applications/Xcode.app`, against SDK Foundation interface
sha256 `576e8b754983055486e4e0d742bc67668b9396c47aa172f9cd1e37bc5e27b298`.

## What was refused, and why the refusal was right about the wrong thing

`swiftgen/valuechain.go` `ownedValueFor` refuses a frozen struct by shape, and
its comment states the reason: "a frozen type's layout is exported and its
value travels in registers rather than through the indirect-result register --
a different convention, not a smaller one." `Foundation.Data` is frozen, so
every member answering one was refused as

    unsupported property type Foundation.Data

The reasoning is correct. The conclusion did not follow: the convention it
names is the one that had not been observed, not one that cannot be.

## The compiler's own declaration

    import Foundation
    @inline(never) public func rep(_ u: URL) -> Data { u.dataRepresentation }

`xcrun swiftc -Onone -emit-ir` declares the callee verbatim:

    declare swiftcc { i64, i64 } @"$s10Foundation3URLV18dataRepresentationAA4DataVvg"(ptr noalias swiftself)

Two integer results returned directly, one `swiftself` pointer, and NO `sret`
parameter. The same file declares `Data`'s count getter as

    declare swiftcc i64 @"$s10Foundation4DataV5countSivg"(i64, i64)

which is the two-word direct SELF `foundationDataBinding` already ships
(`directSelfWords: 2`). So the two words the getter returns are exactly the
two words `Data`'s own members take as self, and no step in between decodes
`Data`'s storage.

`TestV1FoundationURLDataRepresentationDirectResult` asserts the first line
before it reads a single register. If a future SDK moves the getter to an
`sret`, the assertion fails and says so.

## What binds

`foundationDataResult` admits the spelling `Foundation.Data` by name, gated on
`foundationDataBinding` returning ok. It therefore inherits that recipe's
Foundation / macos / arm64(e) header conditions and its five-symbol probe, and
it fires only when the `*Data` wrapper -- `Count`, `At`, `Append`, `Close` --
is generated into the same package. What is measured is Data at two integer
words on macOS arm64. It is NOT "a frozen struct comes back directly": that
rule would have to decide the float file, the mixed file and widths past two
words, all of which `swiftgen/shape.go` refuses by name.

The RESULT direction only. The argument direction is unchanged and still
refused at `swiftgen/shape.go:466`:

    parameter 0 has type "Foundation.Data": type "Foundation.Data" has no measured Go lowering

`URL.bookmarkData` and `URL.writeBookmarkData(_:to:)` remain refused. They need
Data as a throwing result and as an argument, plus `Set<URLResourceKey>?` and
`URL?` -- separate measurements with separate differentials.

## The observation

Generated URL + Data into one package from the SDK interface and ran three
differentials against a swiftc-compiled oracle.

1. The generated rows. `ownedPropertyWitnesses` emits one row per scalar
   property of the answered type's receiver; Data's receiver has exactly one,
   `count`, so six rows of `URL.dataRepresentation.count` fall out, comparing
   Go against `URL(fileURLWithPath: "<sample>").dataRepresentation.count`.
2. The bytes. The carried gate compares every byte against Swift's own
   `dataRepresentation.map { String(format: "%02x", $0) }.joined()`, read back
   through Data's SUBSCRIPT -- which the generated rows cannot reach, because
   `ownedPropertyWitnesses` walks properties and `At` is a subscript. A
   mutation that kept the length and lost the bytes is visible only here.
3. Ownership. The answer is +1 and the caller owes a value-witness destroy.
   Measured over n=256 answers, live malloc blocks:

        closed = +0      leaked = +512      (2 blocks per answer)

   Both directions are asserted, because "the count did not move" alone is
   consistent with a getter whose answer was never owned.
4. The number the other three rest on. Every wrong-register arm below answers
   an EMPTY Data, so a differential whose rows were all `0` and all `""`
   would be green while comparing nothing. The non-empty gate states the
   expected size independently: the answer's count equals the length of the
   URL's own `absoluteString`, which travels in the String file and not in
   these two registers. Measured, `count=99` against `len=99` for
   `file:///private/var/tmp/swiftgo-data-result-a-path-comfortably-past-the-small-string-limit/leaf.dat`.

## The arms that must fail, and did

Each mutates the generated package and requires the child to report a compared
value that disagrees, screened so a crash or a build failure cannot pass for
evidence.

| arm | edit | outcome |
| --- | --- | --- |
| words swapped | `[2]uintptr{r.R1, r.R2}` -> `{r.R2, r.R1}` | SEMANTIC-FAIL; count 0 against Swift's 22/24/48 |
| second word dropped | `{r.R1, r.R2}` -> `{r.R1, 0}` | SEMANTIC-FAIL |
| first word dropped | `{r.R1, r.R2}` -> `{0, r.R2}` | SEMANTIC-FAIL |
| layout guard defeated | `layout.Size != 16` -> `!= 0` | SEMANTIC-FAIL |
| indirect-result convention | route through x8, drop the word store | SEMANTIC-FAIL on all four, ownership and non-empty gates included |

The last is the arm that refutes "the existing owned-value path would have
worked": the buffer stays zeroed, so the answer is an empty Data AND the +1 the
registers carried is leaked. It does not crash. A silently empty answer is
exactly the vacuous pass this measurement exists to exclude.

Every probe is calibrated in both directions: each of the four passes on the
unmutated copy and is observed to fail on at least one arm, so none of them is
carried as a test that could not have failed. In total: 4 PASS on the null
control, 11 SEMANTIC-FAIL across the five arms, 2 UNSCREENED controls.

Controls: appending invalid Go, and appending a panicking `init`, both classify
UNSCREENED rather than SEMANTIC-FAIL. An unmutated copy through the identical
harness passes all four probes.

## One arm that is NOT evidence

Rewriting the plan's `Result: ...Count: 2` to `Count: 1` leaves every row
passing. `swiftcall.Plan.Execute` returns R1 through R4 whatever the count
says, so the count is what `Plan.Validate` checks and not what decides which
register the generated store reads. That arm was written, run, and observed to
PASS; it is recorded here and not carried as calibration. The two
dropped-word arms are what establish that both registers carry part of the
answer.

## Accounting

Two members of this interface answer a `Foundation.Data` from a value-chain
receiver, and both moved from refused to accepted:

    Foundation.URL.dataRepresentation.getter
    Foundation.CharacterSet.bitmapRepresentation.getter

In the committed Foundation package: accepted 614 -> 616, refused 6185 ->
6183. Nothing else moved -- no new refusals and no changed refusal reasons.
URL's own identities go 48 -> 49 accepted, 108 -> 107 refused. The owned-value
disclosure pair for Foundation goes 13/7 -> 15/9, and both new admissions are
differentiated. `internal/cryptokit` is byte-identical, which is the
Foundation gate confirming it did not leak.
