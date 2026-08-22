# Getter and receiver counterfactuals, 2026-08-22

This record closes the measurement phase for the not-a-function getter family
and the receiver-ambiguity family against `ae2c3ed`. It licenses no admission
change by itself.

## Getter view

The text `not a function; only functions are bound` covers several declaration
kinds. The 1,453-row headline is exactly its `var` population:

| Module | Getter rows | Sole gains |
| --- | ---: | ---: |
| CryptoKit | 140 | 0 |
| Foundation | 1,143 | 0 |
| SwiftUI | 170 | 0 |
| **Total** | **1,453** | **0** |

The counterfactual changed only those rows to a nullary getter-function view,
then reclassified and regenerated the full declaration set. Every getter moved
off the original reason: the same-reason residue was 0 in all three modules.
No getter became accepted. The zero is therefore accompanied by a movement
control; it is not an empty population or a counter stuck at zero. Extension
membership, enclosing-scope provenance, generic signatures, actor isolation,
and metatype-self are among the next blockers.

This does not mean getters have no yield. It means the kind gate is never the
only gate in this population. A compound slice is required.

### Plan 013 partition

The following is a syntactic blast-radius partition, not an acceptance
prediction. A row is inside when it is a stored `let` with no accessor block or
its receiver is a nested nominal, the two facts Plan 013 changes.

| Module | Nested nominal | Stored `let` | Outside | Total |
| --- | ---: | ---: | ---: | ---: |
| CryptoKit | 119 | 19 | 2 | 140 |
| Foundation | 654 | 396 | 93 | 1,143 |
| SwiftUI | 156 | 12 | 2 | 170 |
| **Total** | **929** | **427** | **97** | **1,453** |

Rows satisfying both predicates are counted once, as stored lets. Plan 013's
own measured yield remains narrower than this syntactic population because the
other gates remain in force.

The full textual refusal bucket is larger: CryptoKit 248, Foundation 1,988,
and SwiftUI 1,455. It also contains 1,183 initializers and nominal, subscript,
and deinitializer declarations. Those rows are not evidence about the getter
channel.

## Receiver ambiguity

The baseline `receiver method is ambiguous or unsupported` population was 240:
CryptoKit 6, Foundation 128, and SwiftUI 106. The premise that this is a Go
overload-naming bucket is false. Naming collisions already have distinct
`Go name ...` reasons from `receiverMethodGoNames`; none of these 240 rows was
one of them.

Seventy-nine rows were not methods at all: 26 Foundation enums, 8 Foundation
structs, 14 SwiftUI enums, and 31 SwiftUI structs. Nested nominal declarations
had fallen through a receiver-method catch-all.

The remaining 161 methods split by the first failing stage:

| Failure | Rows |
| --- | ---: |
| Receiver initializer parameters have no supported lowering | 34 |
| Receiver has no usable initializer | 33 |
| Method parameters have no supported lowering | 27 |
| Receiver has two usable initializers | 24 |
| Receiver has five usable initializers | 12 |
| Receiver has three usable initializers | 11 |
| No receiver group reached binding | 12 |
| Receiver has four usable initializers | 1 |
| Method result has no supported lowering | 7 |
| **Total** | **161** |

The split was obtained by retaining the baseline declaration indices, adding
stage-specific diagnostics in a detached scratch worktree, regenerating, and
joining back by module and index. It changes refusal names, not accepted-index
membership. There is no single receiver-ambiguity gate to lift and therefore
no honest sole-refusal counterfactual for the aggregate. Work must start from
one of the concrete stages above, not from this catch-all string.

## Decisions

- Do not implement the getter-kind lift alone; its measured sole gain is zero.
  Evaluate compound slices, beginning with the already specified Plan 013.
- Do not fund a receiver naming-policy slice from the 240-row catch-all. Its
  premise is refuted, and the actual naming-collision family must be counted
  separately if that policy is reconsidered.
