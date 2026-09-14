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

The concrete `text(String)` route was probed separately after lifting only its
extension-target guard. It still failed closed in the symbol mangler with
`cannot be mangled: mangle func Foundation.text: receiver: type
"Foundation.URL.Template" needs a nominal kind`. The nested `Value` target's
kind is therefore insufficient: the mangler also needs the nominal kind of its
enclosing `URL.Template` context. The probe was reverted and the census did not
move. This is a narrower next implementation boundary than the two `some
Sequence` factories, but it still requires nested-context kind measurement, an
indirect resilient-Value owner, and the constructor/getter controls already
listed in the Value description boundary.
