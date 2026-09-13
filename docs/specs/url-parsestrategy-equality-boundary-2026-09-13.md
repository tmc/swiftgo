# URL.ParseStrategy equality boundary

Two distinct `==` identities remain refused by the census. The direct
`URL.ParseStrategy` operator is refused for its unspellable name:

```text
Foundation.URL.ParseStrategy.==:
  a=Foundation.URL.ParseStrategy#false:
  b=Foundation.URL.ParseStrategy#false->Swift.Bool
```

Its direct symbol is
`$s10Foundation3URLV13ParseStrategyV2eeoiySbAE_AEtFZ`. SIL measures:

```text
(@in_guaranteed URL.ParseStrategy,
 @in_guaranteed URL.ParseStrategy,
 @thin URL.ParseStrategy.Type) -> Bool
```

The native default-strategy differential returns `true` for two independently
constructed `URL.ParseStrategy()` values. The payload and operator ABI are
therefore measurable, but the type itself is not a qualified Go value: its
initializer takes eight nested generic `ComponentParseStrategy<String|Int>`
values, and the generic URL parser path requires a `ParseStrategy` witness.

The direct row is refused for its unspellable name rather than because Bool
or borrowed arguments are unsafe. A future `Equal` adapter would still need
an admitted ParseStrategy constructor, a complete ownership contract for the
nested components, same-library and closed-handle checks, and a negative
symbol-target control. Admitting only the operator would create an unusable
opaque value and would overstate the generic strategy coverage. No
implementation is landed here.

The extension-scope sibling is a separate identity with a separate reason:

```text
Foundation.ext:URL.ParseStrategy.==:
  a=Foundation.URL.ParseStrategy.ComponentParseStrategy<Component>#false:
  b=Foundation.URL.ParseStrategy.ComponentParseStrategy<Component>#false->Swift.Bool
```

Its census reason is `unsupported-shape: member of extension
Foundation.URL.ParseStrategy; nested extension`. That row is blocked by
extension membership before the nested component value can be considered;
it must not be folded into the naming-only refusal above.
