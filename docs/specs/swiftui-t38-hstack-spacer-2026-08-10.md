# T38 — public HStack and Spacer

## Verdict

**PROVED and public.** `App.HStack` and `App.Spacer` are operations 22 and 23.

`HStack` is the measured `VStack` pattern with three symbols swapped: the
`HStack` nominal type descriptor, the static `VerticalAlignment.center`
getter, and

```text
SwiftUI.HStack.init(alignment: SwiftUI.VerticalAlignment,
    spacing: CoreGraphics.CGFloat?, content: () -> A) -> SwiftUI.HStack<A>
```

All three are exported by `SwiftUICore.tbd`. The implementations now share one
`stack` helper; `VStack` behavior is unchanged and its suite still passes.

`Spacer` calls the exported

```text
SwiftUI.Spacer.init(minLength: CoreGraphics.CGFloat?) -> SwiftUI.Spacer
```

with a nil optional lowered exactly like the measured `VStack` `spacing`
argument: payload word zero, tag word one. The nine-byte result (eight payload
bytes, one tag byte) returns in two registers and is written back with that
exact shape. The constructor checks the value-witness size is nine and fails
loudly on drift rather than writing past the measured layout. `Spacer`'s
`View` conformance witness is present in `SwiftUICore.tbd`.

Both constants carry their `swift demangle` output as a comment; that is now
the package convention for every mangled symbol.

## Oracles and mutations

`TestHStackOracle` renders `HStack(H00, H01)` and requires it to differ from
both `HStack(H00)` (composition control, first) and `VStack(H00, H01)` (axis
evidence). `TestHStackMutation` builds the pair with `VStack` instead; the
child fails at the axis assertion and reports
`swiftgo v2 HStack axis mutation active`.

`TestSpacerOracle` requires `HStack(S00, Spacer, S01)` to differ from
`HStack(S00, S01)`, after a two-versus-one composition control.
`TestSpacerMutation` omits the `Spacer`; the child fails at the separation
assertion and reports `swiftgo v2 Spacer drop mutation active`.

An earlier draft of the axis mutation passed vacuously because the control
stack's children were accidentally reversed; the committed test pins equal
child order so the axis differential is the only difference under test.

## Scope

Alignment is fixed at center and spacing at nil for both stacks, matching
`VStack`. `Spacer` always passes `minLength: nil`; a non-nil minimum length is
unmeasured. Spacer expansion is asserted inside `HStack` only; its behavior in
`VStack` follows the same `View` conformance but has no dedicated oracle.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^Test(HStack|Spacer)(Oracle|Mutation)$' ./swiftui
```
