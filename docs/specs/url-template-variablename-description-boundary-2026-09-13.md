# URL.Template.VariableName description boundary

The exact remaining row is:

```text
Foundation.ext:URL.Template.VariableName.description.getter
```

The census reason is `unsupported-shape: member of extension
Foundation.URL.Template.VariableName; extension target is missing or
ambiguous`. This is distinct from the same type's already accepted
`VariableName.init(String)` and `hashValue` identities; those accepted rows
are present in the generated fixture and do not prove that extension-member
resolution is complete.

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

The getter remains refused because the extension target is unresolved in the
generator's declaration model. Resolving that target alone would still need a
focused generated gate for String result ownership, closed and foreign handles,
and a negative symbol-target mutant. It should not be admitted by copying the
accepted constructor's binding: the getter is a separate extension identity.
No implementation is landed in this slice.

