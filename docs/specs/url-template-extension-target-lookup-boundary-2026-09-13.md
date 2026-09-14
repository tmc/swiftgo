# URL.Template extension-target lookup boundary

The affected URL.Template rows are refused as:

```text
unsupported-shape: member of extension Foundation.URL.Template;
extension target is missing or ambiguous
```

They do not take the parser's `ExtensionNested` path. Before `7473db1`,
`ResolveExtensionProvenance` continued to a nominal lookup where
`matches := n[d.ExtensionNominal]` was empty: the nominal table contained only
top-level declarations, so nested `URL.Template` paths were absent. The
resolver now records qualified nested nominal paths while retaining the
separate `ExtensionNested` refusal for declarations that are actually nested
inside an extension. The remaining rows below therefore still need their own
accessor or constructor qualification; they are not evidence that the
VariableName target is unresolved.

Three rows carry this missing-target reason: the Template failable String
initializer and the Value `list` and `associativeList` members. `Value.text`
is now accepted as its own measured factory, and the VariableName description
now resolves and is accepted after `7473db1`. The Template description remains
an unmeasured property because it has no owned construction path; the Value
description is accepted through `Value.text`. Three additional Value literal
initializers are refused separately because the extension has conformance. The
Template failable initializer therefore cannot be admitted by the
failable-initializer opt-in while its extension target remains unresolved.

Direct SIL remains callable for the individual operations. The pinned SDK
emits `URL.Template.init(_:)` as
`(@owned String, @thin URL.Template.Type) -> @out Optional<URL.Template>` and
`URL.Template.description` as
`(@in_guaranteed URL.Template) -> @owned String`. Native calls accepted empty,
ordinary placeholder, embedded-NUL, and malformed-brace inputs, with the last
two normalizing to `literal%00tail` and `%7Bbad`. Those observations do not
establish the missing declaration model, optional-result ownership, or
generated closed/foreign/lifetime controls. `Value.text` is a separate static
constructor returning an indirect resilient Value, and its owned description
route is already qualified.

The measured blast radius of the missing-target class is 506 Foundation rows
across 83 extension targets. Fifty of those targets are nested qualified names,
covering 362 rows; the remaining 144 rows are on 33 top-level targets.
Single-dot misses such as Foundation.Decimal and Foundation.Scanner show that
the lookup also has a non-nested residue. A safe fix needs qualified nested
nominal-table fixtures, identity-level symbol differentials, and ownership and
negative controls before any admission. No source implementation is made in
this probe.
