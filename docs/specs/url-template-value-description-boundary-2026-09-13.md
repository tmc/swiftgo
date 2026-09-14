# URL.Template.Value description boundary

The exact getter identity now has an admitted owned-value route:

```text
Foundation.ext:URL.Template.Value.description.getter
```

The direct getter symbol is
`$s10Foundation3URLV8TemplateV5ValueV11descriptionSSvg`, with SIL convention:

```text
(@in_guaranteed URL.Template.Value) -> @owned String
```

The construction identity that qualifies this getter is:

```text
Foundation.ext:URL.Template.Value.text(_: Swift.String)
```

Its native symbol and ABI are measured as
`(@guaranteed String, @thin URL.Template.Value.Type) -> @out URL.Template.Value`,
but the `list` and `associativeList` constructors add Sequence and tuple
collection shapes that are not measured. Literal constructors are separately
blocked by extension conformance.

A native differential gate uses `.text` with ASCII, Unicode, embedded NUL,
and heap-backed strings. `description` preserves each value. The gate also
checks hash stability, closed values, foreign handles, and a closed library.

The text-only admission does not imply support for list, associative-list,
literal, or equality routes. Those remain separate refusals.
