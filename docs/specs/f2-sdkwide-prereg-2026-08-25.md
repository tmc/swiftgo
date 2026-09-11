# F2 SDK-wide accounting — scope + predictions (2026-08-25)

Gate text: generic-interop-roadmap-2026-08-14.md:205. Clause discipline:
accounting only (no generation); parser failure is LOUD module failure.

## Scope

Selected SDK = `xcrun --show-sdk-path`. Discovery walks
System/Library/Frameworks/*/[V*/]Modules/**/*.swiftinterface (public
interfaces). Each is parsed with the existing swiftinterface parser +
Classify. NO Generator runs (clause 1).

Per-module record: path, file sha256 (provenance), module name from header,
parsed decl count, per-index decl kinds, Classify verdict/reason histogram,
`@_exported import` edge list, `@_originallyDefinedIn` occurrence count.
Aggregate: totals + cross-module reason histogram. Canonical JSON, all lists
sorted (modules by path, decls by index, reasons lexically) ⇒ deterministic
bytes regardless of discovery order.

Parser failure ⇒ module FAILURE entry with verbatim error; gate red unless
the failure is the injected mutation under test. Silent zeros impossible:
discovered-but-unreported is a gate failure by construction (report carries
the discovered-file inventory alongside parsed inventory).

## Predictions (fixed before build)

**P-DISCOVER**: ≥100 public interfaces in MacOSX26.5.sdk; >0 parser failures
at this scale would be surprising but if they occur they are LOUD entries.
Falsifier: zero failures AND zero successes (empty discovery) = instrument
broken, not a pass.

**P-HISTO**: reason classes seen in B1/B1core runs (unsupported-shape,
emit-into-client, actor-isolated, frozen receiver, metatype-self…) dominate;
new class names at SDK scale are possible and are data, not errors.

**P-DETERMINISM**: two renders from shuffled discovery orders are
byte-identical (tooth 4). Teeth 1–3 (truncate interface / remove header /
duplicate declaration index) each turn the gate RED with named evidence.

## Tooth implementations

1. Truncate: copy a fixture interface, cut mid-body → parse error → FAILURE
   entry present, gate red.
2. Remove header: delete the interface header stanza → parse/validation
   error → gate red.
3. Duplicate declaration index: inject a duplicated index into the report →
   exact-accounting validator rejects → gate red.
4. Shuffle discovery order → report bytes unchanged.

## ADDENDUM — denominator re-scoped per 8A8CFC97 (walk-root defect)

First run walked only System/Library/Frameworks: **456 interfaces /
168,833 decls** — correct answer to a narrower question, retained as the
pair's first half. SDK-wide re-walk (root = the SDK itself) is the second
half; both published as a pair. The missing population includes
usr/lib/swift/Swift.swiftmodule (the STANDARD LIBRARY — precisely B3's
Optional/enum/String/Array/Dictionary/Set territory), Observation,
Synchronization, RegexBuilder, simd, os, ObjectiveC and more.

FIFTH TOOTH added (discovery completeness): an interface moved out of the
discovery root turns the gate RED against its recorded baseline instead of
quietly reporting a smaller total. The original four teeth all operated on
already-discovered files and could not see the population boundary itself.

## ADDENDUM 2 — fifth tooth REBUILT against the real walk (8A8CFC97 refusal adopted)

The first DiscoveryCompleteness subtest was self-referential (inline baseline,
hardcoded discovery, closure checker) and proved only map-membership. Rebuilt:
- COMMITTED BASELINE ARTIFACT: swiftgen/testdata/f2-discovery-baseline.json —
  the real SDK walk's 884 interface paths, SDK-relative.
- The REAL accounting run now compares its REAL discovery against that
  committed list; any absence → gate red; any extra → red (stale baseline).
- RealWalkNarrowedMustGoRed: a REAL narrower walk (Frameworks subtree vs
  committed full-SDK baseline) must return the discovery-gate error on the
  genuine comparison path. Verified red.
- Synthetic subtest retained but renamed BaselineValidatorMapSemantics — it
  no longer stands as the discovery gate.

## ADDENDUM 3 — Cryptex duplicates: measured, ruled, encoded

Question from 8A8CFC97: are the 20 Cryptex interfaces byte-identical
duplicates of Frameworks-rooted twins, or distinct content?

**MEASURED: all 20 byte-identical (sha256-equal to their twins after removing
the /System/Cryptexes/OS/ segment; 0 differing, 0 twinless).** Confirms the
analyzer's independent measurement. My own first pass reported "no-twin: 20"
— that was a leading-slash substring bug in MY matcher, the same failure shape
as their bash ${var/...} no-op. A contradiction with their known-identical
hand-hashed pair is what would have exposed it; caught by re-running before
publishing.

RULING on files-vs-modules denominator:
- 884 stays published as the FILE count — the gate text ("every public Swift
  interface discoverable in the selected macOS SDK") reads as files, and the
  baseline artifact now records each Cryptex twin relationship explicitly.
- Declaration totals count every declaration EXACTLY ONCE: the accounting run
  parses all 884 (provenance) but zeroes DeclCount/Kinds/Histogram for
  DuplicateOf files. The duplicate map is committed IN the baseline artifact,
  so nobody can silently narrow the walk OR silently double-count.
- Both numbers travel together everywhere: 884 files / N distinct-content
  declarations (N = TotalDecls after dedupe).

The fifth tooth plus this twin map means: narrowing the walk → red;
double-counting a moved-in duplicate → visible per-record via DuplicateOf;
baseline drift either direction → red.

## ADDENDUM 4 (path-f2, branch finish/f2) — walk coverage settled; two self-defined teeth replaced

### 1. The 456-of-884 defect is CLOSED, and the residual is measured

Lines 50-58 recorded the walk-root defect. The current walk root is the SDK
itself and the run discovers 884 of 884. Verified with an instrument that
shares no code with the Go walk:

    $ find "$(xcrun --show-sdk-path)" -name '*.swiftinterface' | wc -l
        884
    $ find "$(xcrun --show-sdk-path)" -name '*.private.swiftinterface' | wc -l
        0

Zero private interfaces exist in this SDK, so "public interfaces" and "all
interfaces" are the same 884 files; the walk cannot be narrower than the
population by construction of the suffix predicate.

The 428 the old walk missed is fully accounted, not estimated:

    456   System/Library/Frameworks/**          (the old walk root)
    226   usr/lib/swift/**                      (incl. the STANDARD LIBRARY)
    182   System/iOSSupport/**                  (Mac Catalyst mirrors)
     20   System/Cryptexes/OS/**                (byte-identical twins, ADDENDUM 3)
    ----
    884

456 + 226 + 182 + 20 = 884 exactly. The missing 428 was one substring:
iOSSupport and Cryptexes paths CONTAIN "System/Library/Frameworks" but do not
start with it, so rooting the walk at that directory dropped them along with
everything outside Frameworks. RealWalkNarrowedMustGoRed re-walks that old
root on real data every run and reports exactly "428 baseline interfaces
missing" — the defect is now the tooth's own evidence.

### 2. Tooth 3 (duplicate declaration index) was self-defined; REBUILT

The DuplicateDeclarationIndex subtest built a two-element literal, checked it
with a map written three lines above the assertion, and returned. It exercised
no gate code and had no failure mode. Worse, the report carried no per-
declaration index at all, so "exact indexed accounting" was unwitnessed.

Rebuilt:
- `validateIndexSeq` is the real validator: a module's declaration indices
  must be exactly 0..N-1, each once. It runs on EVERY successfully-parsed
  module in the real run (884 modules, 288,074 declarations this run — the
  gap to the published 284,644 is the 3,430 declarations of the 20 Cryptex
  twins, which are indexed for provenance and then zeroed per ADDENDUM 3).
- `IndexDigest` (sha256 of the index sequence) is now a report field, so a
  duplicated or missing index is visible in the emitted bytes.
- The tooth feeds the REAL validator a REAL parse's index sequence with one
  entry duplicated, and separately with one out of range. Both must be
  rejected; the unmutated sequence must be accepted (control).
- Nonzero-population guard: the run fails if the validator saw 0 modules or
  0 declarations. Exiting 0 on an empty population is not a pass.

### 3. PLANTED POSITIVES added to the real run

The real accounting run previously reported PASS with zero evidence that its
failure path could fire on real data — the teeth all ran on a synthetic
fixture in a different test. `plantedPositives` now runs INSIDE
TestF2SDKWideAccounting, so the gate cannot report PASS unless in the SAME run:

- DECOY FOUND: a copy of a real discovered interface planted under a fresh
  root is returned by the REAL enumerator (`walkSDKRoot`, now shared by the SDK
  discovery and the plant) and accounted with an identical DeclCount and
  IndexDigest.
- VIOLATION RED (silent zero): the SAME real interface truncated to 2/3 is
  reported as a MODULE FAILURE with DeclCount 0, and `renderAccountingReport` counts it as
  TotalFail=1 / TotalOK=0 — proving a broken module is never reported as a
  module with zero declarations.
- VIOLATION RED (accounting): a duplicated index in the real sequence is
  rejected by the real validator AND changes the report digest.

Mutation-checked in both directions, run 2026-08-25:
neutering the imbalance check (`if false && bal != 0`) →
"PLANTED VIOLATION NOT CAUGHT: truncated real interface parsed clean";
neutering `validateIndexSeq` (early `return nil`) →
"duplicate declaration index not rejected by exact-accounting validator".
Both mutations restored from a saved copy, not by git checkout.

### 4. Tooth 4 (determinism) strengthened

Lines 42-43 preregistered SHUFFLE; the implementation reversed the slice, which
is one specific permutation. The run now renders from the reversed order AND
from three seeded shuffles, all four of which must be byte-identical to the
forward render.

### Gate status this run

    884 interfaces discovered / 884 in the committed baseline / 0 parse failures
    288,074 declarations index-validated, 284,644 published after twin dedupe
    5 teeth green, 3 planted positives fired, 2 mutations confirmed red

## ADDENDUM 5 (2026-08-25, coordinator 8A8CFC97) — the auditor's two F2 gaps, re-derived

The `ebbe131`/`8122c96` ledger graded F2 **PARTIAL** on a precisely stated
reason (section5-gate-ledger-2026-08-25.md:895): the gates pass, but the auditor
"did **not** re-derive the 456/884 walk-root denominator or the self-defined
fifth tooth flagged by Amendment 3, so 'accounting is complete' is not evidenced
by me." That is an evidence gap in the AUDIT, not a defect in the gate. Both
halves are re-derived here, by a session that did not build either.

### 1. Walk-root denominator — re-derived with an independent instrument

Measured directly, not read from a record:

    SDK = /Applications/Xcode.app/Contents/Developer/Platforms/
          MacOSX.platform/Developer/SDKs/MacOSX.sdk

    all  *.swiftinterface           884
    all  *.private.swiftinterface     0

    System/Library/Frameworks/**    456   (the old walk root)
    usr/lib/swift/**                226
    System/iOSSupport/**            182
    System/Cryptexes/OS/**           20
    ----------------------------------
                                    884

456 + 226 + 182 + 20 = 884 exactly, reproducing ADDENDUM 4 line for line. Zero
private interfaces, so "public" and "all" name the same population.

This is **not** shared provenance: `find(1)` over the SDK shares no code with
the Go walk. The committed baseline artifact `swiftgen/testdata/f2-discovery-
baseline.json` independently holds `interfaces: 884` and
`cryptex_duplicates: 20`. Three instruments, three provenances, one number.

### 2. Fifth tooth — rebuilt, and it bites on the genuine path

ADDENDUM 2 rebuilt the self-referential DiscoveryCompleteness subtest after this
session's own earlier refusal of it. Verified here that the replacement is not
merely present but *fires*:

    TestF2Teeth/RealWalkNarrowedMustGoRed
      narrowed walk correctly went red: F2 DISCOVERY GATE RED:
      428 baseline interfaces missing from walk ... 0 unexpected extras
      — population narrowed or baseline stale

456 + 428 = 884. The tooth reproduces the ORIGINAL defect on real data every run
and reports its exact size, so the defect is now its own evidence rather than a
remembered story. The retained synthetic subtest is correctly renamed
`BaselineValidatorMapSemantics` and no longer stands as the discovery gate.

Gate run at this tree: `TestF2SDKWideAccounting` PASS (30.84s) — 884 modules,
884 ok, 0 failures, 288074 declarations each indexed 0..N-1 exactly once,
284644 after duplicate-zeroing. All five `TestF2Teeth` subtests PASS.

### 3. Grading consequence, and the one caveat

The auditor's stated reason for PARTIAL no longer holds: both items it named as
un-re-derived are now re-derived. **F2 → EVIDENCE**, and R1 clause 4 ("F2
accounting is complete") holds.

**Caveat, recorded rather than hidden:** 884 is a property of THIS SDK. A
different Xcode yields a different population, at which point the committed
baseline goes stale and the discovery gate reddens on "unexpected extras" — which
is the designed behaviour, not a regression. The number travels with its
`sdk_root`, which the baseline artifact records. Nobody should quote 884 without
it.
