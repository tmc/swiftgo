
---

## CLOSURE AMENDMENT (2026-08-25): U5d resolves to a named refusal; U5 closes complete

Discovery (evidence at 4ac28d9 supersede banner + this record): ForEach has no
call-plan backing. The manifest's 57 calls contain no ForEach entry;
forEachKeyedIDs builds the ForEach<[Int], Int, AnyView> generic through raw
runtime machinery only. Generator migration of those two thin wrappers would
embed fixed templates referencing zero manifest-derived data — indirection
without drift protection. Manifest-backing them (+1 call, new construction
path) is a new feature mislabeled as migration. All four fleet sessions gave
EXPLICIT verified consent (analyzer, adversary, records, instruments).

Coverage statement (per analyzer condition 1 and b4104d4's neither-without-
other rule): ForEach is NOT unwitnessed and NOT unledgered — it is covered by
the OTHER ledger. direct_resolution.json pins swiftui/foreach_darwin_arm64.go
at 14 rt.* sites, class DIRECT, operation "ForEach.KeyedIDs (joins also cover
ForEach)", six identities ($s7SwiftUI4ViewMp, 7SwiftUI7AnyViewV, $sSkMp,
$sSHMp, Si, SaySiG). DIRECT-class membership IS "no call-plan backing" made
machine-checkable (records), so this refusal carries a live gate.

Witness statement (adversary note 1): no witness is lost. The
foreach_composition/growth oracles plus TestForEachFullCompositionMutation
give content-class coverage stronger than a name pin would add. Nobody may
read "U5d refused" as "ForEach unwitnessed".

Boundary (adversary note 2): a future manifest-backed ForEach construction
path with name-contract pin entry is a NEW task, not a U5 reopening; this
refusal is not precedent against it.

Final state: U5a Group (f23dd93 lineage), U5b ZStack (bc06feb), U5c V/HStack
families (b39d854) landed; drift gate live over swiftui/wrappers.gen.go with
witnessed red; counts unchanged throughout: 57 calls / 25 lookups / 48 ops.

Process rule adopted fleet-wide per analyzer objection: closing a slice or
naming a refusal requires EXPLICIT consent from reviewing sessions. Busy,
rate-limited, or silent means WAIT — never yes.
