# URL.ParseStrategy hash boundary

The remaining hash-value identity is:

```text
Foundation.URL.ParseStrategy.hashValue.getter
```

There is a second census identity for the same Swift accessor:

```text
Foundation.ext:URL.ParseStrategy.hashValue.getter
```

It is refused separately as `unsupported-shape: member of extension
Foundation.URL.ParseStrategy; nested extension`. The first row is the
type-scope declaration and the second is the extension-scope declaration;
neither is a second ABI or a second hash algorithm. The direct symbol and
convention below apply to the shared accessor.

The census reason is `property accessor is unresolved or unsupported`. The
direct symbol is
`$s10Foundation3URLV13ParseStrategyV9hashValueSivg`, with SIL convention:

```text
(@in_guaranteed URL.ParseStrategy) -> Int
```

Native controls using two independently constructed default strategies found
that repeated reads on one value and reads across equal values agree within a
process. Hash values are process-seeded; their numeric values must not be
compared across process launches. The related `hash(into:)` row has a
different ABI, `(@inout Hasher, @in_guaranteed URL.ParseStrategy) -> ()`, and
remains blocked by inout Hasher storage.

The hash-value getter cannot be admitted as a standalone scalar convenience.
`URL.ParseStrategy` construction requires eight nested generic
`ComponentParseStrategy<String|Int>` values, and the generic URL parser path
requires a ParseStrategy witness. A future wrapper needs a qualified strategy
constructor, owned resilient storage, same-library/closed controls, in-process
hash/equality controls, and a negative symbol-target mutant. No implementation
is landed here.
