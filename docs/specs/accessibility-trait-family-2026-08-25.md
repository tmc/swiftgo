# AccessibilityTrait type+constants family: leaves-pipeline bindability (2026-08-25)

Corrected slice from session-analyzer 8A8CFC97 (their correction supersedes my
modifier-shape measurement, which is discarded — raw lists preserved at
~/tmp/agent-collab/swiftgo/acc-*.txt, never committed as records).

## The question (as re-aimed)

Census manifest pins exactly 6 accessibility rows: AccessibilityTrait (type)
+ Button/Header/None/SearchField/StaticText (consts), all disposition
`generic`, milestone B3 ("S5 consumes; trait data"). The user's ruling admits
accessibility rows "via the leaves pipeline". Tension: a type+constants
family is representation-shaped, not leaf-method-shaped. MEASURE which is
right.

## Reference precedent for const families already in the tree

Text.LineStyle.Pattern.solid was bound as a static-getter lookup consumed
inside the Underline leaf (`v.app.staticIndirectValue("Text.LineStyle.Pattern.solid", s1TypeTextLineStylePattern, s1TextLineStylePatternSolid)`,
swiftui_darwin_arm64.go). That entry lives in callplans.json with self=none,
indirect_result=true, result=none.

## Predictions (fixed before export-table probes)

**P1**: AccessibilityTrait demangles as an OptionSet-style struct in SwiftUI
with an integer RawValue; the five consts are exported static computed
getters (…vgZ form), not stored data.
**P2**: Their symbol shape matches the Pattern.solid precedent axis-for-axis
(static getter, no self, indirect result) — i.e., the EXISTING
staticIndirectValue machinery could consume them unchanged.
**P3**: No Go-side owned representation exists today (no AccessibilityTrait
type anywhere in swiftui/ package source); census "B3" refers to generating
that owned mirror, which is genuinely different work from binding a lookup.
Falsifier for the pipeline claim: if the consts are NOT static getters or
differ structurally from the Pattern.solid precedent, "binds via leaves
pipeline" dies and B3-representation stands alone.

## Outcome buckets

| bucket | evidence |
| --- | --- |
| PIPELINE-HOSTABLE | P1+P2 hold; family shape = exercised precedent |
| REPRESENTATION-ONLY | consts absent/not getters; lookup machinery can't host them |
| SPLIT | lookups hostable AND owned-mirror work still owed (expected if P3 holds) |

Disclosure: population from runtime export table of shipped SwiftUI binary;
per-symbol classification is demangler-derived (mangling-level syntax).
