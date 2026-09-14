# URL.Template.VariableName description boundary

The row is now accepted by the generator after nested extension-target
resolution landed in `7473db1`:

```text
Foundation.ext:URL.Template.VariableName.description.getter
```

The current census has no refusal reason for this identity. It remains
distinct from the same type's accepted `VariableName.init(String)` and
`hashValue` identities, and the generated fixture now emits the getter symbol
separately.

The installed SDK exposes the direct getter symbol
`$s10Foundation3URLV8TemplateV12VariableNameV11descriptionSSvg` with SIL
convention:

```text
(@in_guaranteed URL.Template.VariableName) -> @owned String
```

The accepted constructor is also directly measurable as
`(@owned String, @thin VariableName.Type) -> @out VariableName`. A native
differential constructed names containing ASCII, Unicode, embedded NUL, and
heap-backed text; `description` preserved each value and reported UTF-8 sizes
6, 6, 3, and 220 bytes respectively. These controls establish String result
and lifetime semantics independently of generated Go.

The generated gate now compares the same values through the Go wrapper,
checks a closed value, and runs 256 create/description/close cycles. It also
zeroes the generated getter symbol and requires the call to fail. A value from
another handle is rejected when passed through the handle-owned equality route;
the description accessor itself uses only the value's owning handle. The getter
was admitted as one exact identity; this does not admit the remaining Template
or Value extension rows.
