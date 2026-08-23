# SwiftUI value-vocabulary decomposition

Date: 2026-08-22. Product source: `tmc/swiftui` commit
`9360e261810c94a3fe196b27a26644eb4de00db5`. SDK: active macOS 26.5 SDK.

## Result

This is a product-surface dependency measurement, not framework acceptance and
not a coverage percentage. It does not join the 452 Go product declarations to
the 5,495 SwiftUI framework declarations.

Fresh caller IR moved four of the original nine direct-leaf rows into the
typed-value population:

| Row | Caller-side requirement |
| --- | --- |
| `Capsule` | `RoundedCornerStyle` enum injection |
| `ColorView` | `RGBColorSpace` enum injection before `Color.init` |
| `ProgressLinear` | `Optional<Double>` storage plus metadata and witness |
| `RoundedRectangle` | `RoundedCornerStyle` enum injection |

The partition therefore moves from 259 typed-value and 9 direct rows to 263
typed-value and 5 direct rows. All other groups remain 184, so
`263 + 5 + 184 = 452`.

The five direct rows are all verified by identity. `Circle`, `Divider`, and
`EmptyView` are the landed pathfinder leaves; `ImageNamed` and
`ProgressSpinning` survived the separate five-row caller-IR check. There is no
unexamined remainder.

## Primary ABI shape

Primary shapes are disjoint and sum to 263. They describe the first owned
value mechanism a consuming leaf needs; they are not declarations admitted by
implementing that mechanism.

| Primary ABI shape | Rows |
| --- | ---: |
| Static nominal value through metadata and value witnesses | 85 |
| Protocol-conforming concrete value plus witness | 48 |
| Native no-payload enum injection | 41 |
| Synthetic adapter requiring consumer-specific lowering | 30 |
| Opaque handle or static preset | 16 |
| Plain scalar or frozen aggregate | 15 |
| Option-set injection | 9 |
| Configured aggregate | 8 |
| Payload enum | 4 |
| Scalar sentinel | 2 |
| String-bearing aggregate | 2 |
| Optional plus witness | 1 |
| Array plus Optional recursive aggregate | 1 |
| Callback-bearing aggregate | 1 |
| **Total** | **263** |

The old primitive-Go-type label hid four different ABI mechanisms. The 214
primitive-backed vocabulary rows split into native enums, static struct
values, protocol-conforming style values, and synthetic adapters. Treating all
214 as enum injection would overstate that capability by almost fivefold.

## Named value capabilities

These tags overlap when one row needs more than one capability. Explicit zero
means the 263-row population contains no row with that dependency; it does not
mean the runtime mechanism is implemented.

| Capability | Rows carrying the dependency |
| --- | ---: |
| Witness acquisition | 49 |
| Enum injection, including payload enums | 45 |
| Optional | 2 |
| String | 2 |
| Array | 1 |
| Dictionary | 0 |
| Set | 0 |

The largest named B3 dependency is witness acquisition, but 48 of its 49 rows
also require construction of a concrete style value. Witness lookup alone does
not unlock those rows. Static nominal values are the larger newly exposed
shape at 85 rows and need metadata, correctly-sized storage, a value-producing
getter or initializer, and value-witness ownership operations.

Dependencies form a graph rather than a queue:

- enum and option-set injection are independent foundations;
- concrete style values precede their protocol witnesses;
- `Optional<T>` requires `T` metadata and, where the consumer is generic, its
  witness;
- `Array<T>` requires the element representation and metadata first;
- the one recursive Array row also carries Optional state; and
- Dictionary and Set have no demand in this population, so this measurement
  does not license building them first.

## Proposed build order

1. Static nominal value acquisition and ownership, because it is the largest
   independently identified shape at 85 rows.
2. Native enum and option-set injection, including a separate payload-enum
   tooth; together these account for 54 rows and unblock the three reclassified
   direct leaves that use enums.
3. Concrete protocol-style values together with witness acquisition. Building
   witness lookup without the concrete values would reproduce the single-gate
   mistake.
4. Optional with `ProgressLinear` as the consuming leaf, because it provides a
   direct caller-IR oracle and exercises metadata plus witness handling.
5. String, then Array after its element representation. Dictionary and Set
   wait for a product row that actually demands them.
6. Classify the 30 synthetic adapters at their consuming leaves before
   implementation; their Go names do not identify one common ABI mechanism.

This ordering is a proposal, not admission. Each increment still requires a
counterfactual or product-demand measurement, a RED-first claim test, a
mutation tooth with a green null control, ownership-balance checks, and a real
Swift oracle.

## Relationship to the B3 framework decline

The measured decline at `136edca` remains correct. Lifting B3 gates admitted no
SwiftUI framework declaration. This record asks a different question: which
owned value mechanisms the Go product surface and its consuming leaves need.
Framework acceptance was the wrong denominator for that capability decision;
the earlier measurement was not wrong about its own denominator.

## Controls and reproduction

The retained TSV is the 263-row audit surface. The JSON freezes its aggregates,
the corrected partition, all four movements, and the five verified direct
identities. This validation command was run from the repository root:

```sh
python3 - <<'PY'
import json
import hashlib
from collections import Counter

p = "docs/specs/swiftui-value-vocabulary-decomposition-2026-08-22.json"
d = json.load(open(p))
for name, want in d["inputs"].items():
    got = hashlib.sha256(open(name, "rb").read()).hexdigest()
    assert got == want, (name, got, want)
rows = [line.rstrip("\n").split("\t") for line in open(
    "docs/specs/swiftui-value-vocabulary-decomposition-2026-08-22.tsv")]
header, rows = rows[0], rows[1:]
assert header == ["identity", "abi_shape", "dependencies", "evidence_basis"]
assert len(rows) == len({r[0] for r in rows}) == 263
assert Counter(r[1] for r in rows) == Counter(d["shape_counts"])
assert d["corrected_partition"] == {
    "typed_value_vocabulary_plus_consuming_leaf": 263,
    "new_direct_leaf_over_existing_scalar_and_s1_value_shapes": 5,
    "all_other_capabilities": 184,
    "sum": 452,
}
assert sum(d["shape_counts"].values()) == 263
assert d["controls"]["population_unique"] == 263
assert d["controls"]["fabricated_identity_resolved"] is False
assert not any("FabricatedValueLeaf" in r[0] for r in rows)
assert d["direct_group_verified_identities"] == [
    "Circle", "Divider", "EmptyView", "ImageNamed", "ProgressSpinning",
]
assert d["requested_value_capabilities_nonexclusive"] == {
    "enum_injection": 45,
    "optional": 2,
    "string": 2,
    "array": 1,
    "dictionary": 0,
    "set": 0,
    "witness_acquisition": 49,
}
print(263, 5, 184, sum(d["shape_counts"].values()))
PY
```

Observed output:

```text
263 5 184 263
```

Caller IR and export controls for all nine original direct rows are retained in
`swiftui-leaf-pathfinder-abi-2026-08-22.txt`. No generator or product code
changed. The tagged `internal/swiftuiprobe` suite was not run because another
session owns active changes in that package.

## Correction — 2026-08-22, family/consumer unit and census boundary

[REFUTED] The proposed order above treats 85 static-nominal rows as the first
build tranche. Those rows are 15 Go vocabulary types plus 70 constants or
presets. They are demand, not 85 independently callable leaves. The buildable
unit is one value family plus one real consuming call plan.

The 452-row census is also narrower than “product surface.” It contains every
exported package-level function, type, variable, and constant in the frozen
root package. Its scanner deliberately excludes methods. A second parse of the
same frozen commit found 414 exported methods, so the method-inclusive exported
declaration count is `452 + 414 = 866`. This second count is not a replacement
denominator for the strict S1 service relation: that relation is defined only
for package-level functions. It makes the omitted method population visible.

Methods are the dominant consumer in the static-family graph: ten of the 13
families with a product consumer are consumed by methods, three by package
functions, and two more families have no consumer in the frozen package. Thus
the 6 served, 446 unserved, 263 typed-value, and 5 direct counts remain exact
for the package-level census, but none describes a method-inclusive product
surface or may be published as a completion percentage.

### Family/consumer graph

Fresh `-Onone` and `-O` caller IR used `AnyView` for method receivers, matching
the product's erased receiver rather than substituting a convenient concrete
view. Both runtime export images were non-empty, a known constructor resolved,
and a fabricated symbol did not. Thirteen real consumer probes compiled;
twelve consumer symbols are present and one is absent.

| Outcome | Families | Vocabulary rows |
| --- | ---: | ---: |
| Source classification holds at a measured consumer | 12 | 71 |
| Reclassified at the consumer | 1 | 6 |
| No product consumer; consumer ABI is UNMEASURED | 2 | 8 |
| **Total** | **15** | **85** |

`Transition` is the movement. At the consuming call, `.opacity` is an
`OpacityTransition` value plus its `Transition` witness, not an
`AnyTransition` static value. The generic `View.transition(_:)` consumer symbol
is absent from both runtime images. The six `Transition` vocabulary rows move
from static nominal to protocol-conforming value plus witness. The corrected
shape counts are therefore 79 static-nominal rows and 54 protocol/witness rows;
all other primary shapes are unchanged and the total remains 263. The
non-exclusive witness-acquisition tag moves from 49 to 55.

`HoverEffectKind` and `NavigationSplitViewVisibilityKind` are the two
UNMEASURED families: the product exports their vocabulary but no function or
method consumes either one. Their source-level Swift kinds are not evidence of
a product call plan.

Every measured family also has a downstream dependency. Examples include
Optional for Animation, PointerStyle, SymbolRenderingMode, and Font.Weight;
Shape metadata and witness for Glass; Axis.Set for ScrollBounceBehavior; and
builder closures for stack alignment and ToolbarItemPlacement. A static getter
alone therefore does not complete a family.

The corrected first implementation candidate is `ToolbarRole.editor` plus the
real `AnyView.toolbarRole(_:)` consumer. Its static getter returns through
indirect result storage, its consumer symbol is present, and the measured call
has no second value, Optional, collection, or builder dependency. This is a
pathfinder proposal, not admission: it still requires a before measurement,
owned storage and VWT balance, a Swift oracle, and a mutation tooth before any
broader family is inferred from it.

The complete graph and raw census are retained in:

- `swiftui-static-nominal-family-graph-2026-08-22.tsv`;
- `swiftui-static-nominal-family-evidence-2026-08-22.txt`;
- `swiftui-static-nominal-family-consumers-2026-08-22.swift`; and
- `swiftui-method-inclusive-census-2026-08-22.tsv` plus its retained scanner
  source, `swiftui-method-inclusive-census-2026-08-22.go.txt`.

This command validates the retained graph and method census:

```sh
python3 - <<'PY'
import csv

graph = list(csv.DictReader(open(
    "docs/specs/swiftui-static-nominal-family-graph-2026-08-22.tsv"),
    delimiter="\t"))
assert len(graph) == 15
assert sum(int(r["vocabulary_rows"]) for r in graph) == 85
assert sum(r["consumer_kind"] == "method" for r in graph) == 10
assert sum(r["consumer_kind"] == "package-function" for r in graph) == 3
assert sum(r["consumer_kind"] == "none" for r in graph) == 2
assert [r["family"] for r in graph if r["verdict"] == "reclassified"] == [
    "Transition"]
assert sum(r["consumer_export"] == "present" for r in graph) == 12
assert sum(r["consumer_export"] == "absent" for r in graph) == 1

lines = [line.rstrip("\n").split("\t", 1) for line in open(
    "docs/specs/swiftui-method-inclusive-census-2026-08-22.tsv")]
facts = dict(lines[:3])
methods = [value for kind, value in lines[3:] if kind == "method"]
assert facts == {
    "package_level": "452",
    "methods": "414",
    "method_inclusive": "866",
}
assert len(methods) == len(set(methods)) == 414
print(15, 85, 12, 1, 2, 452, 414, 866)
PY
```

Observed output:

```text
15 85 12 1 2 452 414 866
```

## Dated correction: Transition symbol identity

The statement above that the generic `View.transition(_:)` consumer is absent
does not establish that the callable product overload is absent. The searched
symbol was the client-emitted generic helper, while the exported
`AnyTransition` overload is present in both the SDK stub and the loaded
SwiftUICore runtime image. The six-row shape movement remains valid because the
measured caller still acquires an `OpacityTransition` value and its
`Transition` witness before erasing it to `AnyTransition`.

See `swiftui-transition-symbol-reconciliation-2026-08-22.md` for the exact
mangled symbols, caller route, controls, and corrected retained graph. This
banner supersedes only the earlier export-presence claim; the 79/54/263
arithmetic is unchanged.
