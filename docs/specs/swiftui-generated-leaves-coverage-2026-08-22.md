# SwiftUI generated-leaf product coverage — 2026-08-22

## Result

The current S1 corpus serves **6** of the **452** exported package-level
declaration rows in the frozen `github.com/tmc/swiftui` product census. The
remaining **446** rows are not exported package-level functions backed by an
exact current S1 call-plan identity.

This is not a product-completion percentage. The denominator contains exported
package declarations, while S1 also contains support calls for methods and
runtime values. In particular, the ten modifier call plans are real product
support, but modifiers are methods and therefore do not create independent
rows in this denominator. A type row also does not imply that all of the type's
methods are served.

The six exact package-level matches are:

```text
Button
Image
Rectangle
Spacer
Text
Toggle
```

The framework declaration census is a different population with no identity
join to these product rows. It is not imported into this measurement.

## Required-capability partition

Each row has one primary required-capability classification. The classification
uses the precedence described below; it does not claim that a row has only one
dependency.

| Primary capability | Rows |
| --- | ---: |
| Typed value vocabulary plus a consuming leaf | 259 |
| Binding, owned state, and observation | 53 |
| No generated Swift leaf required | 47 |
| Collection or variadic view-builder composition | 18 |
| New typed or generic leaf specialization | 16 |
| Foreign-framework object and selector/block route | 11 |
| Type-erased child-view composition | 10 |
| New direct leaf over existing scalar and S1 value shapes | 9 |
| Swift closure and callback lifetime | 8 |
| Drawing command buffer and renderer closure | 7 |
| Served by current S1 corpus | 6 |
| Runtime namespace ownership | 4 |
| Async phase-builder leaf | 2 |
| AppKit image-resource conversion | 1 |
| New Swift `View` conformance or product redesign | 1 |
| **Total** | **452** |

The 259 value-vocabulary rows are mostly exported types, constants, and
variables. They cannot be served independently by adding a call identity: they
need an owned value representation and at least one generated leaf that
consumes it. The 47 rows requiring no generated Swift leaf are existing Go or
AppKit operations and errors; they remain in the product census but are not a
generated-leaf backlog.

For functions, classification applies the following primary-capability order:
existing S1 identity; existing Go/AppKit route; drawing, namespace, async, or
image-resource subsystem; simple direct leaf; foreign-framework route; new
conformance; state/binding; callback lifetime; collection/variadic composition;
child-view composition; then a new typed or generic leaf. Non-functions fall
under value vocabulary unless an earlier subsystem rule applies.

The classification is an authored primary-capability judgment, not an inferred
ABI fact. The complete per-row classification is retained in
`swiftui-generated-leaves-coverage-2026-08-22.json`. It carries the frozen
product commit, input hashes, source file and declaration kind, extracted Go
signature where applicable, and primary capability for all 452 rows.

## Proposed next tranche

The next tranche should be the four smallest direct leaves:

```text
Capsule
Circle
Divider
EmptyView
```

They have the same product shape as the existing `Rectangle` and `Spacer`
leaves: a direct constructor, type metadata and `View` witness lookup, and
`AnyView` erasure. They introduce no state ownership, callback lifetime,
collection builder, foreign object, or new product conformance.

This is a proposal, not admission evidence. Before implementation, each leaf
still needs an exact Swift symbol and call plan, a real Go-versus-Swift oracle,
and a mutation tooth with a proven-green null control.

## Controls and reproduction

The retained artifact asserts all of the following before it is written:

- the S1 input contains exactly 23 calls and 11 lookups;
- the product census contains 452 unique rows;
- 151 exported function signatures were extracted from frozen commit
  `9360e261810c94a3fe196b27a26644eb4de00db5`;
- the served set is exactly the six names above;
- a fabricated declaration identity is absent;
- the partition is non-uniform; and
- all capability groups sum to 452.

This command validates the committed artifact and its live input hashes. It
does not recreate the authored capability assignments; the per-row artifact is
the audit surface for those judgments. The command was run from the repository
root and exits non-zero on any failed control:

```sh
python3 - <<'PY'
import hashlib
import json
from pathlib import Path

p = Path("docs/specs/swiftui-generated-leaves-coverage-2026-08-22.json")
d = json.loads(p.read_text())
for name, meta in d["inputs"].items():
    got = hashlib.sha256(Path(name).read_bytes()).hexdigest()
    assert got == meta["sha256"], (name, got, meta["sha256"])
assert d["served"] == 6
assert d["unserved"] == 446
assert d["controls"] == {
    "unique_product_rows": 452,
    "exported_function_signatures": 151,
    "fabricated_identity_present": False,
    "nonuniform_partition": True,
    "group_sum": 452,
}
assert len(d["rows"]) == 452
assert len({r["name"] for r in d["rows"]}) == 452
assert sum(d["groups"].values()) == 452
served = {r["name"] for r in d["rows"]
          if r["capability"] == "served by current S1 corpus"}
assert served == {"Button", "Image", "Rectangle", "Spacer", "Text", "Toggle"}
assert "FabricatedSwiftUIProductDeclaration" not in {r["name"] for r in d["rows"]}
print(d["served"], d["unserved"], sum(d["groups"].values()))
PY
```

Expected output:

```text
6 446 452
```

No generator admission rule or product implementation changed. The tagged
`internal/swiftuiprobe` suite was not run because another session owns active
changes in that package; this docs-only measurement does not claim that gate.

## Correction — 2026-08-22, Capsule classification

[REFUTED] The proposed tranche above classified `Capsule` as a direct leaf over
existing scalar and S1 value shapes. Fresh caller-side IR showed that
`Capsule()` constructs the default `RoundedCornerStyle.continuous` value by
calling the enum value witness table's `DestructiveInjectEnumTag`, then passes
that value to `Capsule.init(style:)`. There is no zero-argument Capsule
constructor to bind. Passing a guessed enum tag would assume the layout that B3
exists to own.

The corrected primary-capability counts are:

| Primary capability | Original | Corrected |
| --- | ---: | ---: |
| New direct leaf over existing scalar and S1 value shapes | 9 | 8 |
| Typed value vocabulary plus a consuming leaf | 259 | 260 |

All other groups are unchanged, and the corrected groups still sum to 452.
The checked-in JSON remains the original dated artifact; this append-only
correction, rather than an in-place rewrite, records its refutation.

The strict `6 served / 446 unserved` relation above is a floor under its stated
identity rule. It must not be converted into or published as a percentage.

## Correction — 2026-08-22, completed direct-group ABI check

[REFUTED] The preceding correction moved only `Capsule`. Fresh caller IR also
shows that `ColorView`, `ProgressLinear`, and `RoundedRectangle` require owned
values. The corrected partition is therefore:

| Primary capability | Original | Corrected |
| --- | ---: | ---: |
| New direct leaf over existing scalar and S1 value shapes | 9 | 5 |
| Typed value vocabulary plus a consuming leaf | 259 | 263 |

The movements are `Capsule` and `RoundedRectangle` through
`RoundedCornerStyle`, `ColorView` through `RGBColorSpace`, and
`ProgressLinear` through `Optional<Double>` plus a witness. The retained caller
IR and export evidence is in
`swiftui-leaf-pathfinder-abi-2026-08-22.txt`.

The five rows left in the direct group are all verified by identity:
`Circle`, `Divider`, `EmptyView`, `ImageNamed`, and `ProgressSpinning`. The
first three are the landed pathfinder leaves; the latter two survived the
fresh five-row ABI check. There is no unexamined remainder. All other groups
remain 184, and `263 + 5 + 184 = 452`.

This append-only correction supersedes the 260/8 intermediate partition above
without editing it away. The checked-in original JSON remains unchanged. The
strict service relation remains a floor and must not be published as a
percentage.

## Correction — 2026-08-22, package-level census boundary

The 452 rows above are the exported **package-level** declaration surface, not
a method-inclusive product surface. The scanner excludes methods by
construction. A parse of the same frozen product commit found 414 exported
methods, for 866 exported declarations when the two disjoint populations are
listed together.

This does not change the 452-row arithmetic or expand the S1 service relation:
method call plans deliberately do not create package-level rows. It does mean
that 6 served, 446 unserved, 263 typed-value, and 5 direct are claims only about
the package-level census. They exclude methods and must not be read or
published as product completion. The retained method list and the 15-family
consumer graph are recorded with
`swiftui-value-vocabulary-decomposition-2026-08-22.md`.
