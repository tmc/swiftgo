# URL.Template.VariableName equality boundary

The exact remaining operator identity is:

```text
Foundation.URL.Template.VariableName.==:
  a=Foundation.URL.Template.VariableName#false:
  b=Foundation.URL.Template.VariableName#false->Swift.Bool
```

The census reason is `name is not spellable as a Go identifier`. Unlike the
description getter, `VariableName.init(String)` and `hashValue` are already
accepted and have generated constructors/hash helpers. The operator's direct
symbol and ABI are:

```text
$s10Foundation3URLV8TemplateV12VariableNameV2eeoiySbAG_AGtFZ
(@in_guaranteed VariableName,
 @in_guaranteed VariableName,
 @thin VariableName.Type) -> Bool
```

Native controls constructed names containing Unicode and embedded NUL values.
Equal names compared true and a differing name compared false. This confirms
the operator payload independently of generated Go, but it does not make
renaming operators a general safe rule.

A narrow `Equal` method could reuse the accepted constructor and managed
wrapper, but it still needs same-library and closed/foreign-handle checks,
borrowed argument lifetime controls, and a wrong-symbol mutant. Since no
operator naming contract or focused generated gate exists, this identity
remains refused; no implementation is added here.

The first implementation probe also found a separate symbol prerequisite:
the generated metadata accessor for `URL.Template.VariableName` requires the
enclosing `Foundation.URL.Template` nominal kind in the mangler's context.
The current nested equality path does not carry that enclosing kind, so the
probe fails before a callable equality binding is produced. Measuring that
context and adding it to the symbol plan would still require the runtime
controls above; it is not evidence that renaming `==` globally is safe.

The direct equality symbol makes the context requirement precise. Its
`TypeKinds` map must contain all three declarations—`Foundation.URL`,
`Foundation.URL.Template`, and `Foundation.URL.Template.VariableName`—because
the mangled nested context writes each enclosing declaration before the leaf.
Supplying only the leaf fails first on `Foundation.URL.Template`; supplying the
leaf and its immediate parent then fails on `Foundation.URL`. No generated
route is admitted until those three kinds and the runtime controls are
qualified together.
