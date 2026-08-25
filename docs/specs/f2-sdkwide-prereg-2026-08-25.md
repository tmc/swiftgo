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
