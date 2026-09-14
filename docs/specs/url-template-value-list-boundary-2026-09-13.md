# URL.Template.Value list constructors boundary

This slice covers the two remaining collection constructors:

```text
Foundation.ext:URL.Template.Value.list:=some Sequence<String>#false->Foundation.URL.Template.Value
Foundation.ext:URL.Template.Value.associativeList:=some Sequence<(key: String, value: String)>#false->Foundation.URL.Template.Value
```

Both are refused because the extension target
`Foundation.URL.Template.Value` is missing or ambiguous. Their direct SIL
symbols are measurable and show generic underlying parameters, even though the
census generic flag is absent for these `some Sequence<...>` spellings:

```text
list<A>: (@in_guaranteed A, @thin Value.Type) -> @out Value
  where A: Sequence, A.Element == String
associativeList<A>: (@in_guaranteed A, @thin Value.Type) -> @out Value
  where A: Sequence, A.Element == (key: String, value: String)
```

The parser records the `some` parameter as a parameter substitution
(`Sequence<String>` for `list`, and `Sequence<(key: String, value: String)>`
for `associativeList`), but it does not create an explicit `GenericParams`
entry or generic requirement list for either declaration. This is why the
census's generic flag is absent: the opaque-parameter spelling is not the
explicit `<A>` syntax consumed by the generic admission route. At the current
HEAD the extension resolver also stops first with `extension target is missing
or ambiguous`, so no generated call plan is emitted for either symbol.

The generated caller must therefore supply an A metadata and Sequence witness
table, and construct the exact labeled tuple element type for the associative
form. A Go `[]string` or `[][2]string` representation alone does not provide
those generic witnesses, and the resulting resilient Value is not currently a
qualified Go value. Literal constructors are a separate conformance path.

Native controls confirm the semantic payloads independently. A list containing
ASCII, Unicode, and embedded-NUL strings produced the corresponding rendered
list. A labeled associative list containing the same classes of values
preserved key order and rendered the expected dictionary form. Those controls
do not qualify a generated generic call.

A future narrow adapter should choose fixed concrete Swift array instantiations
and hide the generic witness acquisition behind a native helper, or add a
measured runtime Sequence witness path. It then needs copied-element lifetime,
Unicode/NUL, ordering, result ownership, closed/foreign, and negative symbol
controls. No implementation is landed here.

A fixed `[String]` or `[(String, String)]` substitution would qualify only a
named specialization unless the generator also defines how the opaque
parameter's metadata and `Sequence` witness are acquired. It must not be
reported as admission of the unconstrained `some Sequence` identities. The
current direct SIL call is `@in_guaranteed A` plus type metadata and the
`Sequence` witness implied by the generic signature, with an indirect `@out`
resilient `Value` result; none of those generic witness and ownership controls
has a generated Go route here.

The concrete `text(String)` route is now admitted with the nested `URL.Template`
and `URL.Template.Value` nominal kinds supplied to the mangler. It returns an
owned resilient `URLTemplateValue`; the native gate covers description,
hash stability, Unicode/NUL strings, lifetime, foreign handles, and a closed
library. This admission does not widen the two `some Sequence` factories or
the literal constructors.
