# V64: swiftgo is clean under Swift 6.4

2026-08-17. Evidence tags: `[PROVED]` = a command in this document produces it
on a named host; `[READ]`; `[INFERRED]`.

DEV: macOS 26.6.1, arm64. Two toolchains: `Xcode.app` = Swift 6.3.3,
`Xcode-beta.app` = Swift 6.4.

## The result

`[PROVED]` Both toolchains, full suite, on the tree shipped:

    go test -count=1 ./...                            exit 0   (6.3.3, 20 packages)
    DEVELOPER_DIR=<Xcode-beta> go test -count=1 ./...  exit 0   (6.4)

The seven `swiftgen` failures recorded in
`docs/specs/e1b-word-substitution-2026-08-17.md` are gone. They reproduced
exactly as measured before any change was made — `TestB0LedgerGate`,
`TestB3aEnumRefusals`, `TestB3cArrayPlan`, `TestC6ReplayFromRecordedInputs`,
`TestC6ReplayMutationTeeth`, `TestGenerateFixture`,
`TestGenerateFixtureRefusals`, and no others.

## One fix, not seven

`swiftinterface/grammar.go` is new and holds the whole change.
`SelectGrammar(compilerVersion)` maps the **language** version to a module
separator, and `Grammar.canonical` is applied per line in `Parse` before the
scope tracker or the declaration scan sees it. **Zero per-site patches.**

`[PROVED]` The grammar is known before it is needed: `swiftc` prints every
header line as a comment, and all of them precede the first declaration, so the
grammar freezes at the first line that is neither blank nor a comment.

`headerName` and `splitExtensionSubject` keep their E1b accept-both handling as
a tolerant fallback, unchanged. That is deliberate — the per-site tolerance is
now belt to the version gate's braces, not the mechanism.

## The load-bearing result: the seven tests cannot catch the real defect

`[PROVED]` This is why the slice exists and it is confirmed empirically rather
than predicted. Mutating `SelectGrammar` to read the version from the
environment — `swiftc --version` instead of the parsed file's header — and
running under Swift 6.4:

    go test -count=1 ./swiftgen/         ok  36.317s     <- ALL SEVEN PASS
    go test -count=1 ./swiftinterface/   FAIL
      --- FAIL: TestSelectGrammarReadsLanguageVersion
      --- FAIL: TestBothPrintersReadTheSame
      --- FAIL: TestGrammarFallbackIsVisible
      --- FAIL: TestValidateRefusesAnUnmeasuredPrinter
      --- FAIL: TestDottedGrammarDoesNotRepairDoubleColons

The seven tests that motivated this slice **cannot discriminate a file-read gate
from an environment-read one**, because on this host the toolchain and its SDK
agree at 6.4. A gate that reads the right answer from the wrong source passes
its own tests. Only a test that parses two differently-versioned headers **in
one process** can see the difference; that test now exists
(`TestBothPrintersReadTheSame`).

`[PROVED]` The reason an environment gate is wrong, restated with the
measurement: in the *release* install the toolchain and its bundled SDK disagree
across the language version — `swiftc` 6.3.3, interfaces 6.3.2. Those grammars
agree today, so the defect is invisible until the first release where they
diverge.

## Loud on 6.5, not tolerant

`[PROVED]` `Grammar.Unmeasured()` is true above the newest measured version, and
`Header.Validate` refuses it: *"was printed by Swift 6.5; swiftgo has measured
the printing grammar through 6.4 only"*. `TestValidateRefusesAnUnmeasuredPrinter`
pins 6.3.3 and 6.4 accepted, 6.5 and 7.0 refused.

`[INFERRED]` This is the difference the version gate buys over accept-both.
Accept-both has no opinion about 6.5 and cannot form one.
`TestDottedGrammarDoesNotRepairDoubleColons` is the other half: a file whose
header says 6.3.3 but whose body prints `::` is **not** silently repaired. This
is version selection, not tolerance.

## The fallback is observable

Per the condition agreed with `8737DC77` — a fallback that quietly becomes the
normal path is indistinguishable from accept-both. Four signals: a non-empty
`Grammar.Fallback` naming why; a warning to `GrammarWarnings` naming the *path*;
`Header.Validate` refusing an absent version line on the generate path; and
`swiftgo inspect` printing the grammar. `Parse` on an in-memory fragment is
silent by design — there is no path to name, and noise there would bury the
warning that matters. Gated by `TestGrammarFallbackIsVisible`.

`[PROVED]` Zero fallbacks fire across the shipped corpus: 201 arm64e interfaces
under Xcode-beta all read `Swift 6.4, separator "::"`, and 147 under release
Xcode all read `Swift 6.3, separator "."`.

## Teeth

`[PROVED]` Three mutants, all built, all RED, no `[build failed]`. M1 removes
the fix (`canonical` made a no-op) and returns all seven verbatim under 6.4 —
*and* reddens three `swiftinterface` gates under 6.3.3, so the defect is caught
without the 6.4 toolchain. M2 moves the version boundary off by one minor. M3 is
the environment-read defect above, re-run independently for this document.

`[PROVED]` One honest limitation, from M2: `TestHeaderStatesThePrinterItUsed`
fires only under 6.4. On a 6.3.3 host that mutation is invisible to a
compiler-driven probe, which is why the checked-in two-header fixture gates
exist beside it.

`[PROVED]` Line-level canonicalization is safe on the shipped corpus: 318
arm64e interfaces under Xcode-beta contain **zero** lines with `::` inside a
double-quoted string, so no string literal is touched.

## Changed expectations

1. `TestExtensionProvenance` (`swiftinterface/swiftinterface_test.go`):
   `ExtensionRawTarget` changes VALUE from `"Demo::Box"` to `"Demo.Box"`, and
   the four unresolved-target keys change VALUE from
   `{"Other::Box", "Box", "Demo::Box : Demo::Marker", "Demo::Box where T == Swift.Int"}`
   to `{"Other.Box", "Box", "Demo.Box : Demo.Marker", "Demo.Box where T == Swift.Int"}`.
   Cause: `Parse` canonicalizes the separator at the line boundary, so the raw
   target is the canonical spelling under either printer. **Nothing removed** —
   the count assertion and all four entries remain; verified by diff.

## What this does not do

`[INFERRED]` This slice makes the *parser* version-aware. It does not make
swiftgo's mangling version-aware.

### The mangling grammar, bounded then attributed

`[READ]` `8737DC77` bounded it from the SDKs. Comparing Swift symbol sets for
frameworks present in both — 26.5 interfaces written by 6.3.2, 27.0 by 6.4:

    DeveloperToolsSupport   471 / 471 shared   100.0%
    Foundation            39925 /39960          99.9%
    RealityFoundation     35246 /35487          99.3%
    SwiftUICore           74013 /75236          98.4%
    CoreTransferable        259 /  290          89.3%

They explicitly declined to call this stability: the residual is *unattributed*,
because ordinary API churn and a grammar change both produce "symbol absent from
the other set". Correctly stated as an upper bound.

`[PROVED]` **Attributed here by the control they named**, which separates churn
from grammar by construction because the source is identical. One fixture,
compiled by both toolchains with the same flags, symbols read with `nm -gU`:

    Xcode      (6.3.3)  50 symbols   md5 93d58cb5271f1e5a2d0ee07555d8d037
    Xcode-beta (6.4)    50 symbols   md5 93d58cb5271f1e5a2d0ee07555d8d037
    diff: identical — zero mangling differences

`[PROVED]` The fixture exercises the constructs that could plausibly have moved,
verified present in the output rather than assumed: word substitution
(`_$s4mfix2OSO01iB0yA2CmFWC` for `iOS`, `03macB0` for `macOS`), generics and a
conditional conformance, a subscript, a protocol extension default (`AAE`), an
extension on a foreign type, `@_originallyDefinedIn` (8 symbols), and
`async throws` (`Ya`).

`[INFERRED]` So for these constructs the mangling grammar is **unchanged**
between 6.3.3 and 6.4, and `8737DC77`'s 0–1.6% residual is API churn rather than
a grammar change. The bound becomes a fact for the constructs swiftgo depends
on.

`[INFERRED]` **Scope limit:** this says nothing about constructs the fixture does
not contain. It is not "no mangling change anywhere in Swift 6.4" — it is "none
in the constructs this project mangles".

`[READ]` The residual itself is now attributed too, closing the place a change
could have hidden. `8737DC77` took SwiftUICore's 1,223 symbols present at 26.5
and absent at 27.0 and asked whether each *declaration* survived: 1,214 gone
entirely (churn), 9 present under a different mangling (grammar candidates).

`[PROVED]` **The nine dissolve, and the reason is instructive.** Verified here
against both tbds:

    26.5  _$s7SwiftUI23GestureContainerFeatureV17isEnabledOverrideSbSgvMZ
    27.0  _$s7SwiftUI23GestureContainerFeatureO17isEnabledOverrideSbSgvMZ

`V` → `O`: the type changed from a **struct to an enum** between OS releases.
That is an API change. The demangler prints both as
`static SwiftUI.GestureContainerFeature.isEnabledOverride.getter : Swift.Bool?`
because **demangled text does not carry the kind sigil**. All nine are this.
True count: **1,223 churn, 0 grammar changes.**

`[INFERRED]` So two independent instruments agree that the mangling grammar did
not move between 6.3.2 and 6.4 — one over symbols *produced* under controlled
variation, one over 1,223 real symbols *observed* and attributed by cause.

`[READ]` `8737DC77` attributes their near-miss to their own instrument: the
attribution test used demangled text as the discriminator, and demangled text
under-discriminates. They caught it only because nine was small enough to read
by hand; at nine hundred they would have reported a grammar change.

**Sharpened rule, superseding the day's weaker form.** "No string surgery on
demangled text" is not the statement. The statement is: **the demangled form is
a lossy projection of the mangled form** — kind sigils `V`/`O`/`C`, substitution
structure and thunk markers all collapse — so any question whose answer depends
on what was lost cannot be asked of it at all, carefully or otherwise. The
mangled form is strictly more informative.

`[PROVED]` One incidental confirming the substitution rule again: `iOS` spells
`01iB0` in this fixture and `01iC0` in `CoreAIDelegates`. Same word, different
index, because the preceding word table differs — position dependence, in a
symbol this document produced rather than one it read.

One CoreAI function has since been called from Go, and this document's
grammar gate is on its path: `CoreAIRuntime.AIModel.deviceArchitectureName`,
read by a swiftgo-generated binding on H27 (macOS 27.0 build `26A5406e`,
`CoreAIDelegates` UUID `A682309A-CA7D-35C4-9EE1-6F29306B633D`), gated by
`TestF0CoreAIFirstCall` in `internal/coreaidelegates`, which skips loudly on
any host without the framework. It is one static property getter and nothing
else: see `f0-coreai-first-call-2026-08-17.md`. Nothing in this document was
re-measured for it; the `::` separator gate is simply what let the interface
parse at all.
