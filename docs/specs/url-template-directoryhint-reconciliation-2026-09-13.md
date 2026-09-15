# URL template and directory-hint reconciliation

This note closes the census-to-spec gap for the nested URL types that were
absent from the parse-strategy and format-style boundary record. It was checked
against the MacOSX26.5 Foundation interface and an independent
`swiftc -emit-silgen` caller on 2026-09-13.

## Exact identities

The live Foundation census records these rows and reasons:

| Identity | Census reason | Reconciled boundary |
| --- | --- | --- |
| `Foundation.URL.Template` | not a function; only functions are bound | nested resilient value type; its cases and metadata are not a Go constructor surface |
| `Foundation.ext:URL.Template.init?(_: Swift.String)` | unsupported-shape: member of extension `Foundation.URL.Template`; extension target is missing or ambiguous | direct Swift symbol exists, but the receiver is a nested resilient type and the result is an indirect optional |
| `Foundation.ext:URL.init?(template: Foundation.URL.Template, variables: [Foundation.URL.Template.VariableName : Foundation.URL.Template.Value])` | failable-initializer: failable initializer; admission is per identity and each parameter list needs its own measured lowering | direct symbol exists, but it combines nested resilient values, a generic `Dictionary` witness, and an indirect optional URL result |
| `Foundation.URL.Template.Value` | not a function; only functions are bound | nested resilient value type; its literal, sequence, and dictionary factories need a named adapter |
| `Foundation.URL.Template.VariableName` | not a function; only functions are bound | nested resilient value type; its direct `init(_:)` and `hashValue` rows are accepted, but the type still needs a measured Go representation before it can be passed to the template dictionary |
| `Foundation.URL.DirectoryHint` | not a function; only functions are bound | nested resilient enum with four cases; no measured Go enum representation or case constructors |
| `Foundation.ext:URL.init(filePath: Swift.String, directoryHint: Foundation.URL.DirectoryHint, relativeTo: Foundation.URL?)` | parameter 1 has type "Foundation.URL.DirectoryHint": type "Foundation.URL.DirectoryHint" has no measured Go lowering | direct symbol is callable from Swift, and the extension initializer is nameable -- seven same-module extension initializers are accepted in the census -- but the `DirectoryHint` enum has no measured Go representation |

The existing equality record covers `DirectoryHint.==` as a measurement of
borrowed enum operands. It does not qualify enum construction, hashing, or the
file-path initializer. The format-style/parse-strategy record covers the
generic and nested-option mechanisms there; it does not cover Template's
dictionary or DirectoryHint's enum representation.

## Measured Swift conventions

An independent caller was compiled with:

```swift
import Foundation

@inline(never) func makeTemplate(_ s: String) -> URL.Template? { URL.Template(s) }
@inline(never) func expand(_ t: URL.Template, _ k: URL.Template.VariableName,
                           _ v: URL.Template.Value) -> URL? {
    URL(template: t, variables: [k: v])
}
@inline(never) func fromPath(_ s: String, _ h: URL.DirectoryHint) -> URL {
    URL(filePath: s, directoryHint: h)
}
```

The resulting conventions and symbols were:

```text
URL.Template.init(_:) ->
  (@owned String, @thin URL.Template.Type) -> @out Optional<URL.Template>
$s10Foundation3URLV8TemplateVyAESgSScfC

URL.init(template:variables:) ->
  (@in URL.Template,
   @owned Dictionary<URL.Template.VariableName, URL.Template.Value>,
   @thin URL.Type) -> @out Optional<URL>
$s10Foundation3URLV8template9variablesACSgAC8TemplateV_SDyAH12VariableNameVAH5ValueVGtcfC

URL.init(filePath:directoryHint:relativeTo:) ->
  (@owned String, @in URL.DirectoryHint, @in Optional<URL>,
   @thin URL.Type) -> @out URL
$s10Foundation3URLV8filePath13directoryHint10relativeToACSS_AC09DirectoryF0OACSgtcfC
```

These measurements prove that Swift has callable entry points. They do not
prove a safe direct Go binding: `URL.Template`, `Template.Value`,
`VariableName`, and `DirectoryHint` are resilient nested types (the census
already accepts `VariableName.init(_:)` and `VariableName.hashValue`, but that
does not establish a general value lowering); the template
route also needs `Dictionary` key hashing and generic metadata; and both
failable routes return through an indirect optional result. The emitted
`URL(filePath:)` body is client-side convenience code, while the three-argument
initializer has the direct symbol above.

## Required work to reach the rows

The smallest credible implementation is a named Swift adapter with a closed
Go option model. It must construct templates and variable names in Swift,
marshal text/list/associative-list values without exposing `some Sequence`,
select one of the four directory hints explicitly, and return optional results
through a measured result carrier. Native differential tests must cover valid
and invalid templates, missing and extra variables, each directory hint,
relative bases, and repeated retained-value recovery. Mutants that replace
template expansion or directory inference with string concatenation must fail
those tests. Until those controls and the nested-type ABI are implemented, the
rows remain a documented boundary rather than an admission candidate.
