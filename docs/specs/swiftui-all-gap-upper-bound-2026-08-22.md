# SwiftUI all-gap upper bound — 2026-08-22

## Outcome

The requested compound counterfactual does not converge. The upper bound is
**UNMEASURED**. Gained, lost, and changed are **undefined**, not `0/0/0`.

The arithmetic envelope

```
343 <= accepted <= 343 + 3,048 = 3,391
```

is **NOT A CEILING**. The 3,048 term adds top-ten first-blocker rows classified
as mechanism gaps. It does not account for their downstream blockers, and must
not be cited as achievable yield.

No synthetic `Accepted` rows were produced. An accepted declaration must carry
a real non-zero binding and its emitted symbols; suppressing refusal accounting
without constructing those would repeat the zero-Binding false-green found in
the standard-library census.

## Why the compound does not exist

The gaps are inputs to one another rather than independent switches:

- The 769 callable-kind rows produce zero sole gains and redistribute into 15
  downstream families. Of those, 245 terminate at the closed
  emit-into-client correctness refusal.
- The receiver-property switch changes only the refusal label. The real
  decision in `propertyBinding` requires a concrete Go type and call/result
  plan, so lifting it requires the missing value lowering.
- Foreign and missing extension targets lack verified nominal provenance and
  image routing before a receiver can exist.
- Generic-runtime rows require a substitution map and witness acquisition.
  Clearing their verdict would emit an ABI-invalid call.
- Actor-isolated rows require an executor hop; no generator path emits one.
- Generic receiver parents require the generic-runtime machinery plus owned
  instantiated storage before `receiverBindings` can form a group.
- Receiver initializer selection composes overload choice with parameter
  lowering, metadata, mangling, and symbol resolution. Picking an arbitrary
  overload is not a lift.

The only relevant live measurement switch is explicitly label-only. There are
no independent switches for imported provenance, witness acquisition, executor
hops, generic receiver instantiation, or initializer construction. Therefore
no generator configuration has the semantics “all closable mechanisms are
implemented,” and an accepted-index diff would be formally computable but
false.

## Decision

Stop single-gate and compound counterfactual measurement here. A true cascade
can now be learned only by implementing one upstream mechanism and measuring
the resulting accepted-index and refusal-family movement. Correctness refusals,
including emit-into-client linkage and the unclassified static-metatype family,
remain closed.

No admission rule, generated output, golden, ledger, or conformance report was
changed for this result.
