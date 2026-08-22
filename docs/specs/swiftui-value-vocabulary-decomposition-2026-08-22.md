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
