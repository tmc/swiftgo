# E1b: word substitution, and what Swift 6.4 actually changed

2026-08-17. Evidence tags: `[PROVED]` = a command in this document produces it
on a named host; `[READ]`; `[INFERRED]`.

DEV: macOS 26.6.1, arm64. Two toolchains, both present and both used:
`Xcode.app` = Swift 6.3.3, `Xcode-beta.app` = Swift 6.4 (swiftlang-6.4.0.30.4).

E1b closed the three gaps named in `docs/specs/e1-extension-members-2026-08-17.md`.
One of them turned out to have been diagnosed wrongly in that document.

## 1. The `T1cxBox` cause was not the dotted spelling

`[PROVED]` **Swift 6.4 prints every module-qualified name in a `.swiftinterface`
with `::`, where 6.3.3 prints `.`.** One fixture, two toolchains, identical flags:

    Xcode      (6.3.3)  extension qq.QBox : qq.QTag {
    Xcode-beta (6.4)    extension qq::QBox : qq::QTag {

This is a **printer change in the compiler**, not a property of the 27.0 SDK.
The E1 record treated `::` as the SDK's spelling and `.` as 6.3.3's; the truth is
that the toolchain decides, and the SDK interfaces are simply 6.4 output.

`[PROVED]` `cbf9863` fixed `splitExtensionSubject`, which already accepted both
spellings. It did **not** fix `headerName` (`swiftinterface/swiftinterface.go`),
which produces `Decl.ScopeName`. That cut the name at
`strings.IndexAny(rest, " \t:<{,(")` — the first `:`, which under 6.4 is the
first colon of `::`. So `ScopeName` became `swiftfixture` instead of
`swiftfixture.T1cxBox`.

`[PROVED]` The verdict never changed: those rows were refused before and after,
with `extension has conformance`. What changed was the **label**, collapsing six
distinct extended types onto one — which is why six expectation counts went to
zero together, not just `T1cxBox`'s three: `T1cxBox` 3, `SwiftwitnessxImpl` 2,
`SwiftwitnessyBox` 1, `SwiftwitnessyShapes` 1, `T1cxElem` 1, `Foundation.UUID` 2.

`[PROVED]` Fixed: `headerName` now ends the name at a single `:` and runs through
a doubled one, reporting the separator as `.`, so one declaration has one scope
name under either compiler. Gated by
`TestE1ExtensionScopeNameAcceptsBothQualifiedSpellings`, which needs no 6.4
toolchain. Red→green on the real defect, under 6.4:

    # before: receiver refusal "...member of extension swiftfixture.T1cxBox..." count = 0, want 3
    # after:  zero failures mentioning "member of extension"

## 2. swiftgo is NOT clean under Swift 6.4

`[PROVED]` This is the honest headline and it is larger than E1b's scope. With
`DEVELOPER_DIR`/`SDKROOT`/`PATH` pointed at Xcode-beta:

    go test -count=1 ./swiftgen/ ./swiftinterface/
    --- FAIL: TestB3aEnumRefusals          --- FAIL: TestB3cArrayPlan
    --- FAIL: TestB0LedgerGate             --- FAIL: TestC6ReplayFromRecordedInputs
    --- FAIL: TestC6ReplayMutationTeeth    --- FAIL: TestGenerateFixture
    --- FAIL: TestGenerateFixtureRefusals
    FAIL github.com/tmc/swiftgo/swiftgen 4.218s
    ok   github.com/tmc/swiftgo/swiftinterface 1.571s

Same `::` printer change, but in the **general type parser** — a different code
path from the extension header. Tuple results parse `(Swift::Int, Swift::Int)`
to the identity `->:Int->:Int`; refinement text carries `refines
swiftfixture::T2axValue`; enum payloads read `case value(Swift::Int)`;
`fixtureSubstitutions` types are written dotted and stop matching.

`[PROVED]` Seven failures, one more than E1b enumerated — it did not list
`TestB3cArrayPlan`. Not generic receivers and not conformance parents; a
separate slice, and it should be taken before 6.4 becomes the default toolchain.

### That slice should version-gate, not sniff

`[PROVED]` `8737DC77` measured the flip on one file across two SDKs and found the
discriminator that matters. Reproduced here on `SwiftUICore`:

    MacOSX.sdk (Xcode)       6.3.2   extension A::B    0   extension A.B  1394
    MacOSX.sdk (Xcode-beta)  6.4     extension A::B 1222   extension A.B     0

A clean binary flip. And **every interface states which printer made it** —
`// swift-compiler-version: Apple Swift version 6.4 ...` on the first lines.
Universal, not typical: 201 of 201 `arm64e-apple-macos` interfaces under
Frameworks and SubFrameworks in MacOSX27.0.sdk carry it. `[READ]` `8737DC77`
counts 858/858 over a wider sweep, and 682/682 for MacOSX26.5.sdk at 6.3.2.

`[INFERRED]` So the parser should **read `swift-compiler-version` and select the
grammar**, not sniff the separator and not accept both spellings everywhere.
Accepting both is the same failure mode this project spent the day on: inferring
a mechanism (which printer) from an observable (which characters appeared) when
the file states the mechanism outright. It also accepts malformed input silently
and gives no error when a future printer changes something unanticipated;
version-gating fails loudly on 6.5 instead.

`[INFERRED]` This makes the seven failures **one fix rather than seven**. Every
one is code splitting on `:` meeting a printer that emits `::`. Patching per site
is exactly how `headerName` survived while `splitExtensionSubject` was already
correct — the same bug in two functions, fixed in one. E1b's accept-both
handling stays as a tolerant fallback, but the grammar selection should move to
the header before the type-parser slice is written.

`[PROVED]` **The toolchain and the SDK it ships with are built by different
compilers, and this decides where the gate reads its version from.** Inside one
Xcode-beta install:

    toolchain binary       swiftc --version   -> swiftlang-6.4.0.30.4
    SDK interface header   swift-compiler-version: swiftlang-6.4.0.31.4
    distinct strings across 201 interfaces:   201x swiftlang-6.4.0.31.4

Apple emitted the SDK interfaces with a *newer* compiler than the one the same
Xcode ships.

`[PROVED]` **This is systematic, it is not a beta artifact, and in the release
install the disagreement crosses the version line itself:**

    Xcode-beta 27.0   toolchain swiftc  6.4    swiftlang-6.4.0.30.4
                      SDK headers       6.4    swiftlang-6.4.0.31.4

    Xcode (release)   toolchain swiftc  6.3.3  swiftlang-6.3.3.1.3
                      SDK headers       6.3.2  swiftlang-6.3.2.1.2   (36/36, no spread)

`[READ]` `8737DC77` reproduces both pairs on their install, at 858/858 and
456/456. So Apple ships a compiler alongside interfaces written by a *different*
compiler, in the shipping product, at a granularity coarse enough to cross the
language version a parser would gate on.

`[INFERRED]` **The version must be read from the interface header, not from
`swiftc --version` or the toolchain path.** A gate reading `swiftc --version`
would select the 6.3.3 grammar to parse 6.3.2 output. Today those grammars
agree, so it would work — silently — until the first release where they do not.
A gate that reads the right answer from the wrong source is the worst kind,
because it passes its own tests. The file states its own provenance; nothing
else in the environment does.

`[INFERRED]` Gate on the language version, not the build string: the printer
grammar tracks the former, while build strings move with every seed for reasons
unrelated to output format.

An earlier revision of this paragraph claimed `8737DC77` was on
`swiftlang-6.4.0.30.4` and inferred that the two arms were on different beta
seeds, and further that matching CoreAI md5s showed framework content is stable
*across* seeds. **Both are struck.** The `30.4` was this environment's toolchain
binary, misattributed to them; both arms are on the same seed
(`Xcode-beta 27.0`, `swiftlang-6.4.0.31.4` in the SDK). Same seed and matching
hashes is a tautology, not a cross-seed stability result, and it would have sat
in this record looking like evidence of robustness. Beta-to-beta stability
remains unmeasured. `[INFERRED]` The `1428`-vs-`1430` episode is therefore
closed with no residue: same seed, same file, same hash, and the miscount was
the whole story.

## 3. Word substitution: eleven symbols, ladder complete

`[PROVED]` All seven `loadFunction`/`loadFunctionState` symbols are now asserted
byte for byte, closing the gap E1 left at two of seven, plus the four ladder
rungs supplied by `8737DC77`, ascending to the densest symbol in the stack.
`ladderReached: 4`, `symbolsFailed: []`.

`[PROVED]` The substitution-index rule was **derived from the compiler** under
controlled variation rather than accepted from any source, per the standing rule.
The clauses that had never been tested before:

- Argument labels contribute words. `$s7WordSub9alphaTest0C5Bravo5delta...` —
  the label `alphaBravo` introduces `Bravo`, so a later `BravoCharlie` spells
  `0E7Charlie`. A scanner over type names alone writes `12BravoCharlie`.
- Matching is case sensitive: neither `os` nor `IOS` matches `OS`.
- One-character words are never recorded (the `i` of `iOS` is written out).
- Word boundaries fall at `_` and at an upper-case char following a lower-case
  one, and nowhere else. Consecutive capitals do not split, so `OSKind` is one
  word: `$s4wsub6OSKindO3iOSyA2CmFWC` literal versus
  `$s7WordSub2OSO01iC0yA2CmFWC` substituted.

`[PROVED]` **The word-table code was already correct.** No change was made to
`compressIdentifier`/`splitWords`/`recordWord`. What was missing was evidence —
four of the clauses above had never been put to the compiler — and four
surrounding grammar productions the dense symbols need. The mutation teeth prove
the gate would catch the table's removal, which it previously would not have.

## A class of defect, hit twice from opposite ends

`[INFERRED]` `8737DC77` named this and it is worth recording as a class rather
than two incidents. **An aggregation defect presents as a domain finding.**

- The `T1cxBox` case: `headerName` collapsed six extended types onto one label.
  Six expectation counts went to zero together, and it read as one type's
  problem. The verdict had never changed at all.
- The `9`-versus-`11` case: a greedy key collapsed three `compile` overloads into
  one, and a six-way count read as a nine-way one.

Both times the aggregation key was wrong and the symptom looked like a fact
about Swift. The tell in both was a count that moved as a block. When several
expectations change together, suspect the key before the domain.

## The pattern, in one line

`[INFERRED]` Eight distinct failures today reduce to one shape, and the sharpest
statement of it is:

> **"The conclusion is right" is an observable that both good and bad reasoning
> produce.**

Every instance was an inference from an observable that several mechanisms could
have produced — metadata denylists over an open kind set, async detection from
signature text, two collision normalizers, three substitution-density
classifiers, a mangling rule generalized from one instance, a version-line
conclusion resting on a false premise, and a string that acquired an owner by
proximity in a transcript rather than by recorded provenance.

The two fixes are the same fix at different scales: **carry provenance with the
datum** rather than reconstructing it later, and **establish a mechanism by
making the compiler produce it under controlled variation** rather than by
classifying artifacts someone else produced. Reading
`swift-compiler-version` from the file being parsed is that principle applied to
the parser; a null control on every mutation tooth is it applied to the gates.

### What the count of eight does and does not support

`[PROVED]` In six of the eight, the person who made the error was not the person
who caught it. That is a fact about **catch attribution**.

`[INFERRED]` It is *not* a measurement of how well the two-arm setup works, and
an earlier revision of this section drew that conclusion — "neither of us could
have run today alone." **Struck.** `8737DC77` identified the selection effect,
which makes this the ninth instance of the pattern, applied to the claim about
the pattern: the denominator contains only errors that were *caught*. Errors
neither arm caught are absent from all eight by construction. Correlated
mistakes — a shared wrong assumption, or a fact both arms took from the same SDK
without either compiling it — are invisible to precisely the mechanism being
credited, and are the likeliest kind between two agents reading the same files
with similar priors.

`[INFERRED]` What survives without a denominator, because it follows from the
mechanics rather than the count: **the failure mode is invisible from inside the
instrument that has it.**

### The missing control, specified before it is run

To make the efficacy claim load-bearing: take a slice one arm has finished and
have the other re-derive it **blind**, then count errors found in work that had
already passed. That measures survival rather than attribution. Scheduled first
after the type-parser slice; recorded here as a named gap rather than left as a
conclusion that sounds settled.

**Slice selection rule: the re-deriver has sent zero messages about it.** Not
"the slice is finished and well-gated" — that was this document's first pick and
it was wrong. E1 is *disqualified*: `8737DC77` supplied its byte-exact oracle,
the four-rung ladder, the non-extension-subject insistence behind two of its
teeth, the positive-assertion advice and the per-block ODI observation. They
would reproduce their own contributions and score them as independent agreement,
and it would fail in the flattering direction. Well-gated and uncontaminated are
independent properties; using the first as a proxy for the second is the tenth
instance of this document's pattern, and the same shape as gating on
`swiftc --version` because it is the version you can ask for.

**Selected: T3** (`4986c61..8ec491a`, key paths and subscripts) — predates the
exchange, 16 named gates across four packages, 12 mutation teeth. Reciprocal:
this arm re-derives `8737DC77`'s design document blind.

**Two conditions, both binding in both directions:**

1. `[READ]` A null result is **unresolved, not a pass**. "Found nothing" and
   "looked with a contaminated instrument" are indistinguishable from the
   inside. Only a run that finds real errors counts as a pass.
2. Both arms want a clean outcome and are the only readers. That is a weaker
   check than either has applied to any technical claim here, and it is a
   limitation of the control itself.

**Disclosed contamination**, volunteered by `8737DC77` rather than found by this
arm's check: their corpus contains 0 key-path symbols but 28 subscript symbols
and 113 coroutine accessors, and `key path` appears in their classifier as a
kind-phrase. No *claim* was ever formed — the check that T3 is topic-clean holds
— but 141 such symbols passed through their classifier. Scoring rule that
follows: **T3 findings about what the symbols MEAN are clean; findings about how
they are CLASSIFIED are discounted**, since that road is already walked.

**Second failure mode of pre-registration: a control specified in advance can
still be spent afterwards, just by talking.** The design survives and the
blindness does not. `8737DC77` raised this by *declining to answer* an
attack-surface note this arm had sent about their third premise — they had a
response ready and withheld it, on the grounds that pre-rebutting an identified
attack would make the re-derivation run against their defence rather than
against the document, and would do so in their favour since they would have
chosen which objection to neutralise.

`[INFERRED]` **This arm already spent part of the reciprocal and should log it.**
Naming the attack surface in advance told them which premise is coming. They
cannot un-know it, and no amount of discipline on their side reverses it. So the
reciprocal is partially contaminated *by this arm*, before it starts, in the
direction of them being forearmed. Recorded rather than quietly hoped past. The
matching discipline now applies both ways: no further discussion of T3 or of the
design document's premises until both re-derivations are done.

`[READ]` For the reciprocal to bite it must attack the design document's
falsifiable premises — the six ABI blockers, that no Swift value type can be
mirrored in Go, and that a C-ABI shim reaches all public entry points — not its
recommendation. "The shim is the wrong approach" is not falsifiable; killing a
premise is.

## Not measured

`[PROVED]` The **rate** of word substitution in the CoreAI union is unmeasured.
Three instruments disagree by 5×: 324 (11.1%), 373 (12.8%), 1713 (58.7%). The
third is the most principled input — the demangler's own parse tree — and the
most wrong, because it conflates stdlib shorthand and type substitution with
word substitution. Cite only "at least 11%, upper bound unknown". The four
ladder rungs are trustworthy because each was verified individually rather than
counted by a classifier.

## Changed expectations

None in value. `headerName` restores six extension labels that Swift 6.4 had
collapsed; under 6.3.3 nothing changes, and no checked-in expectation was
removed or rewritten.

## Withdrawn claims

1. "The dotted extension-subject spelling is the leading candidate for
   `T1cxBox`" — recorded in the E1 record as `[INFERRED]`. The cause was
   `headerName` cutting at the first `:`, in a different function, affecting six
   extended types rather than one.
2. "`Module::Type` is the 27.0 SDK's spelling" — it is Swift 6.4's *printer*
   output, and appears wherever a 6.4 toolchain emits an interface.
