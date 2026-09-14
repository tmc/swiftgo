# Nested URL equality naming boundary

The existing equality admission is deliberately narrow: it accepts a static
`==` only when the receiver is a measured resilient struct with two borrowed
operands and a Bool result. It does not solve the remaining URL-family rows by
renaming the operator.

The refused rows are equality operators on nested enums or nested values:

```text
Foundation.URLQueryItem.==
Foundation.URL.ParseStrategy.==
Foundation.ext:URL.ParseStrategy.==
Foundation.URL.DirectoryHint.==
Foundation.URL.Template.==
Foundation.URL.Template.Value.==
Foundation.URL.Template.VariableName.==
Foundation.URL.FormatStyle.==
Foundation.URL.FormatStyle.ComponentDisplayOption.==
Foundation.URL.FormatStyle.HostDisplayOption.==
```

The ten nested/supporting rows above share the census reason `name is not
spellable as a Go identifier` except for the extension-scope
`Foundation.ext:URL.ParseStrategy.==`, which is refused as
`unsupported-shape: member of extension Foundation.URL.ParseStrategy; nested
extension`. `URLRequest.==` and `URLResource.==` are the two additional
refused URL-family operators, but they are top-level types and are outside
this nested/supporting boundary. The
direct Swift symbols can be measured for individual rows, but symbol naming is
not the limiting contract: each nested nominal needs a qualified Go value
representation and independent constructors before equality can safely accept
operands.

The existing URL and URLComponents equality gates keep positive and negative
operator, operand, ownership, inout, nominal-kind, module, throwing, frozen,
generic, and async controls. Reusing that gate with an arbitrary `Equals`
name for these nested types would overclaim: DirectoryHint and FormatStyle
components have no accepted case constructors, Template values require
extension factories and dictionary semantics, and FormatStyle options carry
their own nested component policies.

The safe extension is therefore a per-nominal adapter contract, not a global
operator renaming rule. It must define constructors, borrowed/owned storage,
foreign and closed guards, native equality semantics, and a wrong-symbol
mutation for each nominal. Until those contracts exist, the census naming
refusals remain correct and no generator change is made.
