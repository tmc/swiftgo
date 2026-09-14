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

