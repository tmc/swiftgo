# Top-level callable-kind sole counterfactual — 2026-08-22

## Result

The SwiftUI first-blocker census groups 1,449 declarations under `not a
function; only functions are bound`. Re-deriving the population at the live
`Generator.bind` decision site confirms that 769 are callable declaration
kinds: 600 initializers, 164 properties, and 5 subscripts. The other 680 are
636 structs, 28 enums, 15 classes, and one deinitializer; they name no call
entry point and remain outside the counterfactual.

Lifting only the declaration-kind gate for the 769 callable rows produces:

```
gained 0 / lost 0 / changed symbols 0
```

The 343 accepted / 5,152 refused baseline is unchanged. This licenses no
admission change. In particular, the 600 initializers are a dependency channel
rather than standalone yield.

## Downstream conservation

Every targeted row reaches one named downstream gate:

| Next blocker | Rows |
| --- | ---: |
| Emit-into-client linkage | 245 |
| Generic parameter metadata | 143 |
| Extension target in foreign module | 91 |
| Extension with conformance | 57 |
| Extension with where clause | 53 |
| Enclosing scope unread | 49 |
| Extension target missing or ambiguous | 48 |
| Actor isolation | 36 |
| Generic runtime substitution map | 19 |
| Nested extension | 10 |
| Inlinable symbol resolution | 8 |
| Generic runtime witness table | 4 |
| Accessor coroutine | 3 |
| Async call convention | 2 |
| Unmeasured standard type lowering | 1 |
| **Total** | **769** |

The largest next blocker is the 245-row emit-into-client correctness refusal:
those declarations have client-emitted bodies rather than framework ABI
symbols. No downstream family alone can be described as the initializer gate's
yield.

## Controls

The counterfactual copies the complete parsed declaration set, changes only
the target declarations' kind to `func`, regenerates, and diffs accepted
indices and symbols. The test asserts the exact kind partition, all downstream
counts, their conservation, and the zero accepted diff.

A movement control constructs direct declarations of each selected kind. Init,
var, and subscript are refused at the null control and bind after the same kind
lift. Struct, enum, class, and deinit are asserted outside the selection. Thus
the measured zero is not an empty population or an immobile instrument.

Reproduce with:

```sh
go test -count=1 -timeout 90m ./swiftgen \
  -run '^TestTopLevelCallableKind(SoleCounterfactual|CounterfactualMoves)$' -v
```

The tagged `internal/swiftuiprobe` suite was not run: another session owns and
is actively changing that package. No admission code, generated output,
golden, ledger, or conformance report changed.
