# T22 — Binding<Int> construction

## Verdict

**PROVED and graduated as `swiftui.App.Binding(int64)`.** The exported
`Binding.init(get:set:)` constructs `Binding<Int>` from two hand-built
closures. `Binding.Value` and `Binding.Set` cross Swift's exported
`wrappedValue` accessors and observe the same C-managed integer cell.

## Measured convention

The closures are `@isolated(any)`, `@callee_guaranteed`, and substituted over
the generic value. Their 48-byte Swift heap context has a header at `0...15`,
a nil erased-isolation value at `16...31`, and its capture at offset `32`.
The getter receives the context in `x20` and writes the indirect result through
`x8`; the setter receives an indirect input in `x0` and the context in `x20`.

## Mutations

The direct-convention getter mutation returns in `x0` without writing the
out-parameter and goes RED at the wrapped-value read. The wrong-cell mutation
writes a different C cell and goes RED at the setter/readback assertion.

## Scope

This graduates only `Binding<Int>`. It does not establish property-wrapper
graph attachment for `@State`, arbitrary binding element types, or SwiftUI
controls that consume bindings.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT22' -v ./internal/swiftuiprobe
go test -count=1 -tags=swiftuioracle -run '^TestBinding' -v ./swiftui
```
