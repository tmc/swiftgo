# B4c: generated non-trivial inout

## Verdict

**PROVED 2026-08-19 on DEV.** The generator admits
`swiftinoutxReplaceTracker`, constructs its `NonTrivialValue` argument through
the generated `NewNonTrivialValue` initializer, passes that wrapper's owned
storage address in place, and observes the result through the generated `Val`
accessor. [PROVED: `TestGenerateFixture`,
`TestB4cNonTrivialInOutAdmission`]

One replacement increments the fixture's `DestroyTracker.destroyCount` by
exactly one before the wrapper is closed. The old value is destroyed by Swift's
assignment through the inout address; the replacement stays owned by the
wrapper and is destroyed later by `Close`. [PROVED:
`TestB4NonTrivialInOutDestroysOnce`; READ: `fixture.swift`]

This is B4's non-trivial inout cell and closes the B4 roadmap row when combined
with the previously landed trivial inout and two throwing cells. [PROVED: named
generated binding and destroy-count gate; READ: roadmap B4 row]

## Shape rule

A resilient struct is recognized from its nominal declaration without reading
or laying out its stored fields. It has no public field layout and travels as an
address to storage Swift initialized. Frozen structs retain the strict
all-fields-layable rule. [READ: `swiftgen/shape.go:881-926`]

Parameter admission then requires a bound resilient-struct receiver whose
initializer arguments each have a readable integer property of the same name
and type. The differential uses that matched public surface for construction
and observation. It does not enumerate `NonTrivialValue.tracker`, synthesize its
class-reference layout, or special-case the fixture type's name. [READ:
`swiftgen/swiftgen.go@dc69b0bbdbc5:1371-1386,1620-1655`; PROVED:
`TestB4cNonTrivialInOutAdmission`]

`makeNonTrivialValue` remains refused as a direct resilient-struct result. Its
reason now names the actual next boundary: the caller has not acquired the
result type's runtime size for an indirect-result buffer. [PROVED: frozen
ledger index 27]

## Ownership oracle

The ordinary differential compares `ok:<Val>` on both sides. It proves the
constructor, address, call, and accessor path, but two identical replacement
calls leave the same final `Val`. The fixture-owned B4 gate therefore reads
`GetDestroyCount` before and after one generated call and requires a delta of
one. [PROVED: `TestB4NonTrivialInOutDestroysOnce`]

A mutation calls the generated binding twice with the same replacement. The
final accessor value remains 41 while the destroy delta becomes two, and the
counter gate reddens after running. Its unmodified control is green. [PROVED:
`TestB4InOutAndThrowsMutationTeeth/the_non-trivial_inout_binding_called_twice`]

A second on-disk mutation restores classification from private stored fields.
The binding and accepted identity disappear, and the focused admission gate
reddens after running. This is an assertion failure, not a generated-package
build error. [PROVED:
`TestB4cNonTrivialInOutTeeth/the_resilient_parameter_classified_from_its_private_stored_fields`]

## Census

The frozen fixture remains 683 declarations. Accepted moves from 270 to 271 and
refused from 413 to 412. Exactly this identity moves, compared element-wise:
[PROVED: `TestB0LedgerGate`; frozen ledger]

```text
swiftfixture..swiftinoutxReplaceTracker:=swiftfixture.NonTrivialValue#true:val=Swift.Int#false
```

No declaration was added or removed, and the denominator did not change.
[PROVED: ledger total 683]

## Reproduction

```sh
go test -count=1 -run '^(TestGenerateFixture|TestB0LedgerGate|TestB4cNonTrivialInOutAdmission)$' ./swiftgen
go test -count=1 -tags=swiftgenmutation -run '^(TestB4cNonTrivialInOutTeeth|TestB4InOutAndThrowsMutationTeeth)$' ./swiftgen
```

The result is DEV-only until the full required suite and H27 run are recorded.
It does not widen result handling for resilient values or admit non-integer
initializer/accessor profiles. [LIMIT]

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
