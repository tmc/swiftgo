# T18 — Nested composition identity

## Verdict

**PROVED for nested static state identity.** Two stateful `AnyView` leaves are stored
inside `TupleView<(AnyView, AnyView)>`, then inside `VStack`, and the result is
erased to `AnyView`. Replacing that root with a newly constructed tree preserves
the rendered state. A fresh host differs, proving the discriminator can observe
a reset. Replacing one leaf with the bridge's different concrete identity leaf
goes RED at the state-reset assertion.

This extends T14's root-only result to the binary-fold topology v2 uses for
static multi-child composition. It does not prove identity through child-count
changes, reordering, or keys; those are the refused `ForEach` problem.

## Nested Button routing

**UNVERIFIED.** An attempted indexed accessibility walker could not press even
a known-good bridge Button in its positive-control window (`result = 0`,
sentinel `0`). It therefore cannot say whether two Buttons within one folded
tree route independently. The invalid walker is not kept as a test.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT18NestedIdentity' -v \
  ./internal/swiftuiprobe
```
