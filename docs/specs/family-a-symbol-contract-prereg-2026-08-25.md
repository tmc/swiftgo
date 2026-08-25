# Preregistration — Family-A symbol-contract gate (VWT-measured population)

Preregistered by adversary B7E6CA9B, 2026-08-25, before any implementation.

## Sequencing dependency (declared, binding)

path-a is restoring s1ZeroSizeLeaf (tagged layout-size measurement) this
slice. THAT lands FIRST; this gate consumes the same measurement primitive
(rt lookup -> VWT().Size) but adds the population/conservation logic. This
gate MUST NOT land before the restoration: a contract gate whose predicate
stands on an unlanded measurement repeats the premise-drift S1-A created.

## What lands (two files)

1. `swiftui/s1_symbol_contract_pins.go` — HAND-OWNED, never generated
   (header says so explicitly). Contents: map[identity]exact-mangled-symbol
   covering the inert class members (initially Circle, Rectangle, EmptyView).
   OWNER: adversary (B7E6CA9B). Pin edits happen ONLY via deliberate commits
   citing SDK-drift evidence or identity-addition review. Generator pipeline
   and mechanical sweeps MUST NOT touch this file: its entire value is
   independence from the generation chain.

2. `swiftui/s1_symbol_contract_darwin_arm64_test.go` (tag swiftuioracle),
   test name TestS1SymbolContractGate:
   - For every manifest `lookups` entry with kind "type": resolve via
     rt.TypeByMangledName(value), read VWT().Size.
   - Measured-zero set must EQUAL the pinned set, both directions
     (conservation-style set identity).
   - Each pinned identity's manifest call symbol must equal its pin string.
   - Unresolvable type = named refusal (fabrication class).

## Red-proof matrix required before reporting closed (one lane booking)

pristine GREEN; call-symbol swap RED; pin-vs-manifest mismatch RED;
synthetic escape case (inert init spelled indirect_result:true in manifest)
now CAUGHT because the predicate reads measurement, not manifest syntax.

## Named residual (NOT closed by this landing)

Generic-parameterized types (ZStack<V>) need OpaqueType argument binding —
scoped, not built. The gate covers non-generic kind:"type" lookups fully.
Do not cite the landed gate as closing generics coverage.

## Evidence classes on record

Extensional-equality impossibility argument: class B (analysis).
Escape-case blindness of the syntax-predicate draft: class A (constructed).
VWT-measured PoC results (size=0 x3, controls 32/8, fabricated refuses): class A.
Landed-gate proofs: pending lane; nothing above is citable until committed.

---

## ADDENDUM — SUPERSEDES IN PART (same day, after analyzer structural review)

Analyzer correctly identifies the remaining blindness level: set identity is
asserted between two sets BOTH drawn from manifest `kind:type` lookups. A
zero-size type bound in CODE that never becomes a manifest lookup is outside
both sets — green, unmeasured, unpinned. This moves the a722440/0fe9699
shape up a level rather than closing it.

### Residual named (joins ZStack<V> OpaqueType residual; landing does NOT close either)

POPULATION RESIDUAL: the gate sees only identities the manifest declares.
Its advertised strength is "measured-zero == pinned among MANIFEST-DECLARED
types", not "among ALL bound identities".

### Candidate v2 population source (named, not built): reflection over the built binary

`reflect.TypeOf(app).Method()` enumerates every bound operation ON THE
COMPILED TEST BINARY — the same grade of independence as `go list` for the
ledger and GoFiles for path-c's tag escape: it cannot disagree with what
builds, because it IS what builds. Mapping convention: App method name ↔
lookup name (TypeCircle ↔ Circle). Convention-dependence remains (that
mapping is still spelled somewhere human-owned), but the enumeration side
becomes build-truth. Scoped for a future slice; not part of this landing.

### Pin-file header strengthened (collision defense, instruments coordination)

When landed, s1_symbol_contract_pins.go opens with a header stating:
deliberately hand-owned; owner adversary B7E6CA9B; generation mechanically
forbidden because independence from the generation chain is the table's
entire value; sweeps must read intent from this header, not infer orphan/
should-be-generated status. Analyzer is informing instruments concurrently.

Original preregistration above stands otherwise unchanged.
