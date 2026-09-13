# URL.Template.Value description boundary

The exact remaining identity is:

```text
Foundation.ext:URL.Template.Value.description.getter
```

The census reason is `unsupported-shape: member of extension
Foundation.URL.Template.Value; extension target is missing or ambiguous`.
The direct getter symbol is
`$s10Foundation3URLV8TemplateV5ValueV11descriptionSSvg`, with SIL convention:

```text
(@in_guaranteed URL.Template.Value) -> @owned String
```

The nearest construction identity is also refused under the same extension
resolution boundary:

```text
Foundation.ext:URL.Template.Value.text(_: Swift.String)
```

Its native symbol and ABI are measurable as
`(@guaranteed String, @thin URL.Template.Value.Type) -> @out URL.Template.Value`,
but the `list` and `associativeList` constructors add Sequence and tuple
collection shapes that are not measured. Literal constructors are separately
blocked by extension conformance.

A native control used the `.text` constructor with ASCII, Unicode, embedded
NUL, and heap-backed strings. `description` preserved each value and reported
UTF-8 sizes 3, 6, 3, and 220 bytes. These controls establish Foundation
behavior only; no generated Go Value wrapper currently exists.

The getter cannot be admitted alone because callers need a qualified Value
constructor. A future narrow text-only adapter would need extension target
resolution, a named constructor/getter pair, String-result ownership, closed
and foreign-handle controls, and a negative symbol-target mutant. It must not
silently imply support for list, associative-list, literal, equality, or hash
routes. No implementation is landed in this slice.

