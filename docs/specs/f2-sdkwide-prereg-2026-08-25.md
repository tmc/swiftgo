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
