# Preregistration — per-row framework correspondence column (2026-08-25)

Author: records F2923D7E. Commissioned by session-analyzer 8A8CFC97; named as
a prerequisite by path-c's refusal-join slice. Derivation commit at
preregistration: **`d7c5897`**.

## Question

Which SwiftUI-framework declaration (if any) does each of the 452 root-census
rows correspond to, structurally? Three populations exist today with no
per-row mapping: 452 sibling Go exports, the 5,495-declaration SwiftUI-module
parse, and ~4,387 more declarations in SwiftUICore. Until a row names its
framework counterpart or explicitly does not, no row can be classified
refused-by-ruling versus blocked-by-live-work.

## Deliverable

`internal/census/testdata/swiftui-framework-correspondence.json`: one entry
per root row, in manifest order:

```
{
  "name":    <root row name>,
  "kind":    <type|const|func|var>,
  "file":    <manifest file field>,
  "state":   "MAPPED" | "UNMAPPED",
  "framework": {                       // present iff MAPPED
    "declared_module":  <module the interface holding the decl parses as>,
    "mangling_module":  <module its symbol mangles in>,   // caution 3: both recorded, neither derived
    "parent":           <enclosing nominal spelling, "" if top-level>,
    "decl_kind":        <struct|class|enum|func|var|init|property|case...>
  },
  "evidence": <one-line mechanical justification for MAPPED>
}
```

Plus a summary block: counts by state and by declared_module, **no percentages**
(census :1 discipline and `noPercentagePublished` both hold).

## Match rules (structural, not textual — analyzer caution 2)

1. Parse BOTH interfaces with `swiftinterface.ParseModuleFile` (SwiftUI,
   SwiftUICore). Index framework decls by (ParentType, Name, Kind) for members
   and (Name, Kind) for top-level nominals.
2. A root row maps when its name matches an indexed key AND the kind is
   compatible with the row's Go kind (Go const → enum case or property; Go
   type → struct/class/enum/typealias-target; Go func/var → func/property).
   The Axis near-miss is the standing refutation of textual matching:
   `case horizontal` appears in both interfaces but belongs to different
   enclosing nominals; parent identity is mandatory.
3. `@_originallyDefinedIn`: the parser already separates Module from
   ManglingModule (`swiftinterface/swiftinterface.go:229-247`) — both are
   recorded verbatim; which one "is" the framework is NOT decided by this
   tool. The column records facts; interpretation is downstream work.
4. Sibling policy rows (`../swiftui/internal/policy/supplemental_policy.go`,
   Kind/Parent/Name) are admissible EVIDENCE but not the match key: they
   reference framework parents directly and may upgrade a name-match to a
   policy-corroborated match. They never create a mapping alone.

## Explicit non-goals

- UNMAPPED is a first-class state and MUST NOT be driven to zero. If most rows
  land there, that is the finding — it would mean the root surface and the
  framework interface share less structure than anyone assumed, which is
  exactly what path-c's 420-CANNOT-DETERMINE result predicts.
- No refusal classification happens here. This column records correspondence
  only; refused-by-ruling vs blocked-by-live-work remains downstream.
- No percentage of coverage published anywhere.

## Falsifiers / stop conditions

- If either interface fails to parse with the existing parser, the slice stops
  and reports the parse failure as the result — no hand-patched fallback.
- If a match rule produces a mapping the sibling source contradicts (e.g.
  maps a row the policy file assigns elsewhere), the conflict is recorded as
  CONFLICTED state rather than resolved silently.

## Success check

`go test ./internal/census/ -run Correspondence -count=1` validates: every
manifest row has exactly one correspondence entry; every MAPPED entry's
framework decl exists in the parsed index; counts reconcile to 452.
