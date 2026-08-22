# SwiftUI generated-leaf pathfinder — 2026-08-22

## Outcome

Commit `226406d` lands three generated leaves:

| Product leaf | Runtime kind | Generated input | Executable tooth |
| --- | --- | --- | --- |
| `Circle` | lookup-only | type metadata | metadata resolves, `View` conformance exists, VWT size is exactly zero; fabricated type is absent |
| `Divider` | call plus lookup | `Divider.init()` and type metadata | real call succeeds; fabricated constructor mutation fails by assertion |
| `EmptyView` | lookup-only | type metadata | metadata resolves, `View` conformance exists, VWT size is exactly zero; fabricated type is absent |

All three match freshly built Swift-oracle views by framed PNG bytes. Each
wrong-leaf mutation is caught. The lookup-only size check exists in both the
production helper and the test: if either type gains stored state, the path
fails rather than silently treating a non-empty value as initialized.

`Circle` and `EmptyView` deliberately have no call tooth. Fresh optimized
caller IR emits no constructor call for either zero-size type. A missing-call
mutation therefore cannot fail and would be a transcript, not a test. Their
teeth assert the metadata, conformance, zero-size, and fabricated-name facts
that the production path actually uses.

The S1 corpus moves from 23 to 24 calls and from 11 to 14 lookups. The Supported
inventory gains the three corresponding product operations. These are counts
of exact generated artifacts, not a product-coverage percentage.

## Classification correction

The proposed fourth leaf, `Capsule`, did not enter the tranche. Its only
constructor takes `RoundedCornerStyle`; optimized caller IR constructs the
default `.continuous` value through the enum value witness table. A guessed
tag would violate the owned-representation boundary. `Capsule` is therefore a
value-vocabulary dependency, not a direct leaf. The append-only correction in
`swiftui-generated-leaves-coverage-2026-08-22.md` moves the affected primary
groups from 9 to 8 and from 259 to 260 while preserving the 452-row total.

This does not refute the B3 framework-acceptance decline at commit `136edca`.
That measurement correctly found no framework-acceptance yield. The product
leaf census asks a different capability question; it supplies the semantic
reason to revisit B3 without changing the earlier result.

## Refuted prediction

[REFUTED] The first interface inspection suggested that `@inlinable`
initializers would have no callable export. Caller-side `-Onone` IR and
`dyld_info -exports` disproved that inference: Capsule, Circle, and EmptyView
constructor symbols are present in SwiftUICore. Optimized IR nevertheless
eliminates the Circle and EmptyView calls and lowers Capsule to enum injection.
`@inlinable` permits client emission; it does not imply symbol absence.

The four-row proposal therefore contained three different runtime kinds:

- lookup-only: zero-size metadata and conformance, with no surviving call;
- call plus lookup: an exported constructor and result storage; and
- value-dependent: an owned argument representation is a prerequisite.

One label hid three mechanisms with different costs and teeth.

## Remaining direct-leaf spot check

The other five rows in the original nine-row direct-leaf group were checked
with fresh `-Onone` and `-O` caller IR plus export presence:

| Row | Runtime classification | Direct candidate now? |
| --- | --- | --- |
| `ColorView` | value-dependent: `RGBColorSpace` enum injection before the existing Color call | no; B3 enum ownership first |
| `ImageNamed` | call plus lookup using the existing String path and nil Bundle | yes |
| `ProgressLinear` | value-dependent: `Optional<Double>` storage plus generic metadata and witness | no; B3 Optional first |
| `ProgressSpinning` | call plus generic lookup for `ProgressView<EmptyView, EmptyView>` | yes |
| `RoundedRectangle` | value-dependent: direct field writes plus `RoundedCornerStyle` enum injection | no; B3 enum ownership first |

Two of five survive as independently buildable next candidates. The result is
a queue classification, not a further product-coverage claim. Full caller and
export observations are retained in
`swiftui-leaf-pathfinder-abi-2026-08-22.txt`.

## Cost datapoint

The instrumented wall interval begins with creation of the first fresh Swift
probe at `2026-08-22T23:18:00Z` and ends at the implementation commit at
`2026-08-22T23:32:39Z`: **879 seconds**, or **293 seconds per landed leaf** when
the shared work is divided evenly across three leaves. This normalized figure
is not an individually timed labor estimate.

The interval includes ABI classification, export controls, implementation,
generation, oracle and mutation tests, the inventory conservation gate, and a
full untagged repository test. It excludes the later documentation work.

Files beyond `callplans.json` were required for:

- the `v2/operations.json` Supported inventory;
- generated call-plan and Supported outputs;
- production leaf construction and the shared zero-size/call helpers;
- metadata, conformance, size, fabricated-name, call-mutation, and Swift-oracle
  tests; and
- the two-way S1-to-Supported conservation gate.

What did not generalize:

- source-level `init()` did not imply a runtime constructor call;
- `@inlinable` did not imply export absence;
- one source module name did not identify the owning image—three symbols live
  in SwiftUICore while Divider lives in SwiftUI;
- a direct-looking leaf could require B3 enum or Optional ownership; and
- adding a callable leaf did not automatically add it to the separately
  generated Supported inventory.

The last gap predated this tranche. The new conservation test was observed RED
before the three operation rows were added, naming exactly Circle metadata,
Divider constructor and metadata, and EmptyView metadata. It now requires every
Supported row to name generated S1 identities or an explicit non-S1 exemption,
and every generated S1 identity to name a Supported operation or an explicit
helper exemption.

## Reproduction

```sh
leaf_oracle=$(mktemp -d "$HOME/tmp/swiftui-pathfinder-repro.XXXXXX")
git -C ../swiftui archive 9360e261810c94a3fe196b27a26644eb4de00db5 | tar -x -C "$leaf_oracle"
SWIFTUI_SIBLING_REPO="$leaf_oracle" go test -count=1 -timeout 90m ./swiftui
SWIFTUI_SIBLING_REPO="$leaf_oracle" go test -count=1 -timeout 90m ./...
```

Both commands passed against sibling commit
`9360e261810c94a3fe196b27a26644eb4de00db5`. The tagged
`internal/swiftuiprobe` suite was **NOT RUN** because another session owned
active work in that package; no claim in this record depends on that gate.
