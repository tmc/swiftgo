# URL.Template extension-target lookup boundary

The affected URL.Template rows are refused as:

```text
unsupported-shape: member of extension Foundation.URL.Template;
extension target is missing or ambiguous
```

They do not take the parser's `ExtensionNested` path. `ResolveExtensionProvenance`
checks that path first; these declarations continue to the nominal lookup,
where `matches := n[d.ExtensionNominal]` is empty. The nominal table `n` is
currently populated from top-level nominal declarations, so nested
`URL.Template`, `URL.Template.Value`, and `URL.Template.VariableName` targets
are absent from it. The blocker is nominal-table population, before mangling
context or receiver ownership.

Seven rows carry this missing-target reason: the Template failable String
initializer, Template and VariableName descriptions, and the Value text, list,
associative-list, and description members. Three additional Value literal
initializers are refused separately because the extension has conformance.
The failable initializer therefore cannot be admitted by the failable-initializer
opt-in while its extension target remains unresolved.

Direct SIL remains callable for the individual operations. For example,
`Value.text` is a static constructor returning an indirect resilient Value,
and `Value.description` returns an owned String from a borrowed Value. Native
String controls pass, but they do not establish the missing declaration model,
receiver ownership, or generated closed/foreign/lifetime controls.

The relevant blast radius is the missing-target class: 553 Foundation rows
across 126 extension targets, including 93 nested targets covering 409 rows.
Single-dot misses such as Foundation.Decimal and Foundation.Scanner show that
the lookup also has a non-nested residue. A safe fix needs qualified nested
nominal-table fixtures, identity-level symbol differentials, and ownership and
negative controls before any admission. No source implementation is made in
this probe.
