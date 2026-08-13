# T15 — Binding reconnaissance

## Verdict

**PROVED exported; no reabstraction wall observed.**
`Binding.init(get:set:)` is present in the stock `SwiftUICore` export surface:

```text
_$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC
```

It demangles to:

```text
SwiftUI.Binding.init(get: () -> A, set: (A) -> ()) -> SwiftUI.Binding<A>
```

The transaction-aware overload is exported as well:

```text
_$s7SwiftUI7BindingV3get3setACyxGxyc_yx_AA11TransactionVtctcfC
SwiftUI.Binding.init(get: () -> A, set: (A, SwiftUI.Transaction) -> ()) -> SwiftUI.Binding<A>
```

The current macOS SDK's `SwiftUICore.tbd` includes that exact mangled symbol.
The arm64e SwiftUICore interface declares it public and available from macOS
10.15. The lookup was against the stock Xcode 26.5 SDK (17F42).

## SIL shape

The fixture below was compiled with `swiftc -emit-silgen`:

```swift
import SwiftUI

func makeBinding() -> Binding<String> {
    Binding(get: { "before" }, set: { _ in })
}
```

Its call site creates both closures with `partial_apply` and passes them
directly to the initializer. There is no `reabstraction_thunk` between the
closures and `Binding.init`:

```text
%4 = partial_apply ... () -> @out String
%7 = partial_apply ... (@in_guaranteed String, Optional<any Actor>) -> ()
%8 = function_ref @$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC
%9 = apply %8<String>(%0, %4, %7, %1)
```

The complete lowered initializer type is:

```text
@convention(method) <T>
  (@owned @isolated(any) @Sendable @callee_guaranteed @substituted <T>
     () -> @out T for <T>,
   @owned @isolated(any) @Sendable @callee_guaranteed
     @substituted <T> (@in_guaranteed T) -> () for <T>,
   @thin Binding<T>.Type) -> @out Binding<T>
```

## Consequence

Unlike the `ForEach` refusal, no compiler-generated reabstraction thunk appears
between the ordinary `get:set:` closures and the initializer. The substituted,
generic-indirect closure shape found in T8 is still present. This is therefore
not yet a supported Go API. Unlike T10's no-argument action, the getter and
setter have an isolated-actor parameter and the generic value travels
indirectly. A future Binding implementation must measure those calling and
ownership conventions; it must not treat the T10 closure witness as sufficient.

No runtime probe or consumer surface changed in this gate.
