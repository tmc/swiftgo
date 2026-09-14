# URL.Template.Value description boundary

The exact remaining identity is:

```text
Foundation.ext:URL.Template.Value.description.getter
```

At the current census the reason is `unmeasured: property; no accessor symbol
is mangled or called`. The nested extension-target resolver now recognizes
`Foundation.URL.Template.Value`; this row has moved past target lookup, but
the accessor measurement path still does not produce a callable symbol.
The direct getter symbol is
`$s10Foundation3URLV8TemplateV5ValueV11descriptionSSvg`, with SIL convention:

```text
(@in_guaranteed URL.Template.Value) -> @owned String
```

The nearest construction identity remains refused under the extension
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
constructor, and its accessor symbol still has no measured generator route. A
future narrow text-only adapter would need nested accessor mangling, a named
constructor/getter pair, String-result ownership, closed and foreign-handle
controls, and a negative symbol-target mutant. It must not silently imply
support for list, associative-list, literal, equality, or hash routes. No
implementation is landed in this slice.
