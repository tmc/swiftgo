# G1m — canonical Swift symbol encoding

Date: 2026-08-15. Parent commit: 786da74 "swiftgen: lower aggregate and packed
values" (B2). Toolchain: go1.26.3 darwin/arm64; Apple Swift 6.3.3
(swiftlang-6.3.3.1.3), target arm64-apple-macosx26.0; SDK MacOSX26.5;
macOS 26.6.1 (25G76).

## 1. What was wrong

The encoder before this slice treated a symbol as a concatenation of
independently encoded components. Swift's mangling is not that. Two tables span
the whole symbol and every component consults both:

- **the entity table** — each module, identifier, nominal declaration and bound
  generic type the mangler writes is given the next index, and a repeat is
  written as a back-reference to that index;
- **the word table** — each word of each identifier is given the next index, and
  an identifier repeating a word already in the table writes a letter naming the
  word instead of the word.

Without those tables the encoder could not know whether to write a type or a
reference, so it refused every signature naming one type twice, every signature
whose type shared a word with the declaration's own name, and every bracketed
spelling. Roadmap B2 worked around the word table by renaming its fixtures
(`b2xTakeF2` → `b2xPairSum`, `b2xRetF4` → `b2xMakeQuad`, `b2xRetF5` →
`b2xMakeQuint`).

## 2. The measured model

Every rule below was read off `nm -gU` on compiled fixtures, not off the
specification. The measuring corpus is under `~/tmp/g1m` (scratch); the
permanent corpus is `internal/fixture/fixture.swift` plus the case table in
`swiftmangle/compiler_signatures_darwin_test.go`, which is the gate of record.

`swift-demangle` was not used as an oracle anywhere. The demangler accepts forms
the linker never emits, so a demangle-clean symbol can still name nothing.

### 2.1 Entity numbering

Indices are assigned in emission order. Counting from a top-level function
`$s<module><name>…`:

| written | indices taken | referenced by |
| --- | --- | --- |
| the symbol's own module | 0 and 1 | 0 (`AA`) |
| a foreign module written inline (`10Foundation`) | 1 | that index |
| the Swift module (`s`) | 0 | — (standard substitution) |
| a standard substitution (`Si`, `SS`, `Sa`, `SD`, `Sh`, `Sb`, `Sf`, `Sd`) | 0 | — |
| a nominal declaration (`AA5AlphaV`) | 2: its identifier, then the declaration | the second |
| a bound generic (`SaySiG`, `s5SIMD4VySfG`, `<T>Sg`) | 1, **after** its arguments | that index |
| a tuple (`Si_Sit`) | 0 | — (a repeated tuple is written again) |

Witnesses:

- `$s2nn2h2yyAA5AlphaV_ADtF` — Alpha at 3 = 1 (module's second) + 2.
- `$s2rr2r4yy10Foundation4DataV_AC3URLVAEtF` — Foundation at 2, Data at 4, and
  URL's context is `AC` = Foundation.
- `$s2ss2s7yySDySSSaySiGG_ACtF` — `Array<Int>` is 2 and `Dictionary` is 3, so the
  bound type's index follows its arguments'.
- `$s2ss2s1yySi_Sit_AA5AlphaVADtF` — the tuple takes no index.
- `$s2pp5AlphaV2m2yyAC_ACtF` — a method's receiver is written in context
  position and takes the same two indices, so Alpha is 2 rather than 3. The same
  model covers top-level and method symbols; there is no second rule.

### 2.2 Back-reference spelling

A run of adjacent back-references opens with one `A`; each entry contributes a
letter, lower case except the last, which is upper case; an entry repeated *n*
times carries the decimal *n* before its letter.

- `$s2tt2t1yyAA5AlphaV_AdA4BetaVtF` — `AdA` is entity 3 then entity 0 (the
  module context of the next nominal joins the run).
- `$s2rr3r10yySaySiG_A2CtF` — `A2C` is entity 2 twice.
- `$s2tt2t3yyAA5AlphaV_A2dA4BetaVtF` — a repeat count inside a mixed run.

Standard substitutions never back-reference; they repeat through the `S<n><c>`
form: `$s2vv2v1ySiSS_S2StF`.

Index 26 and beyond has no letter form. It is refused by name
(`back-reference to entity %d: the letter form names at most 26 entities and
the natural-number form is unmeasured`), not wrapped around.

### 2.3 Word compression

A word starts at a character that is neither a digit nor `_`, and ends at `_` or
at an upper-case character following a non-upper-case one. Words shorter than
two characters are never recorded; the table stops at 26.

The compressed form is `0`, then alternating runs of word letters and
length-prefixed literal text; the last letter is upper case; a form whose last
element is a letter closes with a zero length.

- `$s2rr09fooBarFoocD0yySiF` — `fooBarFooBarFoo`: literal, then two letters.
- `$s2rr09xRedGreenbcB0yySiF` — the one-character word `x` is written out.
- `$s2rr011snake_case_B0yySiF` — `_` ends a word.
- `$s2rr06rAlphaB0yyAA0B0VF` — the parameter's whole identifier is one letter.
- `$s2uu2u15alphayAaCV_tF` — an identifier equal to an earlier one is an entity
  back-reference, not a word compression.
- `$s12swiftfixture12g1mxMixedRunySiAA5AccF2V_AdA0E2F4VtF` — `AccF2` is written
  out (its words are new) and `AccF4` is `0E2F4`: the word `Acc` by letter, then
  the literal `F4`.

### 2.4 Type grammar admitted

`Optional<T>` (`<T>Sg`), `Array<T>` (`Say…G`), `Dictionary<K,V>` (`SDy…G`),
`Set<T>` (`Shy…G`), `SIMD2/3/4/8/16/32/64<Scalar>` (`s5SIMD4Vy…G`), tuples,
module nominals with a supplied kind, `Int8/16/32/64`, and the abbreviated
standard types. Sugar is desugared before encoding, so `[Swift.String :
Swift.Int]` and `Swift.Dictionary<Swift.String, Swift.Int>` take one path.

## 3. Reachability, per new branch

Each branch below has: an accepted declaration identity that enters it, the
symbol read back, an nm match and a dlsym resolution, a mutation that goes red,
and a named gate that fails if the branch is removed. The nm match and the dlsym
resolution are performed by `TestG1mSignaturesAgainstCompiler`
(`swiftmangle/compiler_signatures_darwin_test.go`), which compares the encoder's output with a
symbol written out in the case *and* requires that symbol to be in the export
table of the compiled fixture *and* resolves it with `dl.Dlsym`.

| branch | identity | symbol | mutation that reddens it | gate that fails without it |
| --- | --- | --- | --- | --- |
| word compression | `swiftfixture..b2xTakeF2` | `$s12swiftfixture9b2xTakeF2ySiAA03AccD0VF` | `declaration-name word compression disabled` | `TestG1mSignaturesAgainstCompiler/b2xTakeF2`, and `TestGenerateFixture` (the binding disappears) |
| word compression, letter mid-name | `swiftfixture..g1mxPairSumPair` | `$s12swiftfixture011g1mxPairSumC0ySiAA5AccF2V_ADtF` | same | `TestG1mSignaturesAgainstCompiler/g1mxPairSumPair` |
| word compression, letter first | `swiftfixture..g1mxMixedRun` (`0E2F4`) | `$s12swiftfixture12g1mxMixedRunySiAA5AccF2V_AdA0E2F4VtF` | same | `TestG1mSignaturesAgainstCompiler/g1mxMixedRun` |
| bound generic argument list | `swiftfixture..g1mxSumInts` | `$s12swiftfixture11g1mxSumIntsySiSaySiGF` | `generic argument dropped` | `TestG1mSignaturesAgainstCompiler/g1mxSumInts` |
| two-argument bound generic | `swiftfixture..g1mxCountPairs` | `$s12swiftfixture14g1mxCountPairsySiSDySSSiGF` | same | `.../g1mxCountPairs` |
| Set | `swiftfixture..g1mxCountSet` | `$s12swiftfixture12g1mxCountSetySiShySiGF` | same | `.../g1mxCountSet` |
| sugared optional | `swiftfixture..g1mxOptionalPair` | `$s12swiftfixture16g1mxOptionalPairySiAA5AccF2VSgF` | `repeated-type back-reference suppressed` (the wrapped nominal) | `.../g1mxOptionalPair` |
| SIMD bound generic | `swiftfixture..g1mxScaleVector` | `$s12swiftfixture15g1mxScaleVectorys5SIMD4VySfGAEF` | `generic argument dropped` | `.../g1mxScaleVector` |
| back-reference, bound generic | `swiftfixture..g1mxEchoInts` | `$s12swiftfixture12g1mxEchoIntsySaySiGACF` | `entity number`, `repeated-type back-reference suppressed` | `.../g1mxEchoInts` |
| back-reference, nominal | `swiftfixture..g1mxEchoPair` | `$s12swiftfixture12g1mxEchoPairyAA5AccF2VADF` | same | `.../g1mxEchoPair` |
| back-reference run with repeat count | `swiftfixture..g1mxThreeArrays` | `$s12swiftfixture15g1mxThreeArraysySiSaySiG_A2CtF` | `entity number` | `.../g1mxThreeArrays` |
| back-reference run, mixed indices | `swiftfixture..g1mxMixedRun` | as above (`AdA`) | `entity number` | `.../g1mxMixedRun` |
| generic base back-referenced alone | `swiftfixture..g1mxVectorWidths` | `$s12swiftfixture16g1mxVectorWidthsySds5SIMD4VySfG_ADySdGtF` | `entity number` | `.../g1mxVectorWidths` |
| standard-substitution repeat, not a back-reference | `swiftfixture..g1mxThreeStrings` | `$s12swiftfixture16g1mxThreeStringsySiSS_S2StF` | `repeated-type back-reference suppressed` leaves it green, which is the point: this branch is proved by `entity number` staying green here and red elsewhere | `.../g1mxThreeStrings` |
| method receiver numbering | `swiftfixture.G1mHolder.combine` | `$s12swiftfixture9G1mHolderV7combineySiACF` | `entity number` | `.../G1mHolder.combine` |
| module type inside a method | `swiftfixture.G1mHolder.scale` | `$s12swiftfixture9G1mHolderV5scaleySiAA5AccF2VF` | `entity number` | `.../G1mHolder.scale` |
| initializer result as back-reference | `swiftfixture.G1mHolder.init(base:)` | `$s12swiftfixture9G1mHolderV4baseACSi_tcfC` | `entity number` | `TestG1mInitializerAgainstCompiler` |

Eight of these identities are additionally **executed against Swift**: the
generator now binds `b2xTakeF2`, `b2xRetF4`, `b2xRetF5`, `g1mxPairSumPair`,
`g1mxEchoPair`, `g1mxMixedRun`, `swiftaccxReadComputedV` and
`swiftaccxReadComputedBase`, and `TestGenerateFixture` runs the generated
differential, which calls each binding and the same declaration compiled by
Swift and compares the results.

`TestG1mCoversEveryFixtureExport` fails if the fixture exports a `g1mx`
declaration no case asserts, so a declaration cannot be added and left
unmeasured while the suite stays green.

## 4. Refusals

### 4.1 Satisfied, not deleted

Three refusals disappeared because their inputs now encode:

- `type %q shares a word with the declaration's own name; the compressed
  identifier form is unmeasured` — the two ledger declarations carrying it,
  `swiftaccxReadComputedV` and `swiftaccxReadComputedBase`, moved from refused to
  **accepted** and are now bound, executed and asserted.
- `type %q appears twice; the substitution form is unmeasured` — replaced by an
  entity back-reference; `g1mxPairSumPair`, `g1mxEchoPair`, `g1mxEchoInts`,
  `g1mxEchoPairs`, `g1mxEchoSet`, `g1mxOptionalInt` all name a type twice.
- `type %q in a method signature: the module is not entity 0` — the numbering is
  now measured for methods; `G1mHolder.scale` is the witness.

No refusal was deleted while its input remained unencodable.

### 4.2 Still refused, by name

From `swiftmangle/symbol.go` and `swiftmangle/function.go`:

- `unmeasured generic type %q` — any generic nominal that is not Optional,
  Array, Dictionary, Set or a SIMD width.
- `generic type %q takes %d arguments` — wrong arity for a known generic.
- `unmeasured stdlib type %q` — a Swift type with neither an abbreviation nor a
  measured `sNNameV` form (UInt, UInt8…, Character, …).
- `type %q needs a nominal kind` — a module type with no `TypeKinds` entry.
- `type %q: invalid nominal kind %q`.
- `unqualified type %q` — a bare name that is not a stdlib type.
- `nested type %q` — `Swift.String.Index` and anything else whose context is a
  type rather than a module.
- `function type %q`, `unsupported type %q` (existential `any`/`some`, `inout`,
  `borrowing`, `consuming`, attributes, `!`, `&`).
- `parenthesised type %q` — a one-element parenthesised spelling.
- `labelled tuple element %q` — the element label's mangling is unmeasured.
- `unbalanced brackets in %q`, `empty element in %q`, `empty type`,
  `empty identifier`, `empty module`.
- `back-reference to entity %d: the letter form names at most 26 entities and
  the natural-number form is unmeasured`.
- All input-validation refusals of the previous slice are unchanged (`no
  module`, `no name`, `%d labels for %d parameters`, `invalid nominal kind`,
  initializer kind and shape checks, accessor checks).
- Punycode's internal refusals are unchanged.

Named refusals asserted by `TestG1mRefusesUnmeasuredGrammar` and
`TestG1mRefusesUnnameableEntity`.

**Refusal surface count**: the baseline enumeration counted 45 `fmt.Errorf`
sites across four files. It is now 70 across five (`accessor.go` 8,
`function.go` 26, `punycode.go` 5, `swiftmangle.go` 7, `symbol.go` 24). The
surface grew, not shrank: G1m widened what can be named and, where the grammar
reaches further than the measurements, added a named refusal rather than a
guess. What shrank is the set of *inputs* that are refused, and the evidence for
that is the ledger, not the site count.

## 5. Ledger movement

Regenerated with `swiftgo gen` over a fresh build of the fixture, then
`swiftgo ledger write`.

| | before | after |
| --- | --- | --- |
| declarations | 252 | 276 |
| accepted | 83 | 91 |
| refused | 169 | 185 |
| distinct refusal reasons | 48 | 49 |

24 declarations added, 0 removed, 2 changed verdict (refused → accepted).

Added and accepted (8): `b2xTakeF2`, `b2xRetF4`, `b2xRetF5`, `g1mxPairSumPair`,
`g1mxEchoPair`, `g1mxMixedRun` — plus the two verdict changes,
`swiftaccxReadComputedV` and `swiftaccxReadComputedBase`, which were already in
the denominator.

Added and refused (16), every one of them for a **lowering** reason that belongs
to roadmap B3, not to mangling: `g1mxSumInts`, `g1mxEchoInts`, `g1mxThreeArrays`,
`g1mxArrayOfPairs` (Array parameter); `g1mxCountPairs`, `g1mxEchoPairs`,
`g1mxThreeStrings` (String parameter); `g1mxCountSet`, `g1mxEchoSet`,
`g1mxOptionalInt`, `g1mxOptionalPair` (no measured Go lowering);
`g1mxScaleVector`, `g1mxVectorWidths` (vector argument); `G1mHolder` (not a
function), `G1mHolder.base.getter`, `G1mHolder.combine`, `G1mHolder.scale`,
`G1mHolder.init(base:)` (receiver shapes).

Reason buckets: two gone (the two shared-word mangling refusals, satisfied);
three new, all from lowering (`Swift.Int?` and `swiftfixture.AccF2?` have no
measured Go lowering; `receiver method is ambiguous or unsupported`). **No
mangling refusal remains in the ledger.**

Two hardcoded expectations in `swiftgen/swiftgen_darwin_test.go` moved with the
fixture and are disclosed here: the `property accessor is unresolved or
unsupported` count 21 → 22 (G1mHolder's `base`), and `wantIdentities` /
`want` grew by the eight new accepted bindings.

## 6. Gates

Run at the end of the slice, verbatim forms:

- `go build ./...` — exit 0, no output.
- `go vet -unsafeptr=false ./...` — exit 0, no output.
- `gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime swiftmangle swiftarray swiftstring swiftui internal | wc -l` — `0`.
- `go test -count=1 ./...` — all packages ok.

Anti-vacuity, `-v`: swiftmangle 129 PASS / 0 FAIL / 1 SKIP (the pre-existing
`TestDlsymResolvesNominalKind/CryptoKit.SymmetricKeySize`); swiftgen 135 PASS /
0 FAIL / 0 SKIP. swiftgen was 136 PASS before: the `swiftaccxReadComputedV`
refusal subtest is gone because the declaration is no longer refused.

## 7. Out of scope, deliberately

- B3's lowering. The Optional, Array, Dictionary, Set and vector fixtures are
  nameable and refused by the generator for lowering reasons. That is the next
  slice, and it is now unblocked.
- G1f's fact retention (protocol, generic, ownership, isolation, availability,
  opaque) and G1a's SDK-wide audit.
- `MangleAccessor` and `MangleAccessorThunk` still use the stateless
  `EncodeType` path, so a property whose type needs a bound generic, a
  back-reference or word compression is still refused there. Named limitation,
  not a silent one: those symbols are measured by
  `TestMangleAccessorAgainstCompiler` and none of the measured shapes needs the
  tables.
