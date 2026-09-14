# URL.Template.Value description boundary

The exact remaining identity is:

```text
Foundation.ext:URL.Template.Value.description.getter
```

At the current census the reason remains `unmeasured: property; no accessor
symbol is mangled or called`. The direct getter symbol is
`$s10Foundation3URLV8TemplateV5ValueV11descriptionSSvg`, with SIL convention:

```text
(@in_guaranteed URL.Template.Value) -> @owned String
```

The adjacent construction identity is now admitted:

```text
Foundation.ext:URL.Template.Value.text(_: Swift.String)
```

Its native symbol and ABI are measured as
`(@guaranteed String, @thin URL.Template.Value.Type) -> @out URL.Template.Value`,
but the `list` and `associativeList` constructors add Sequence and tuple
collection shapes that are not measured. Literal constructors are separately
blocked by extension conformance.

A native differential gate uses `.text` with ASCII, Unicode, embedded NUL,
and heap-backed strings. It calls the still-unqualified `description` getter
only as an oracle for the returned value, so this does not admit the getter
itself. The gate also checks hash stability, closed values, foreign handles,
and a closed library.

The native gate uses the generated text result and its description operation as
a semantic oracle, but that oracle does not change the census status of the
description identity. The text-only admission does not imply support for
list, associative-list, literal, or equality routes. Those remain separate
refusals.
