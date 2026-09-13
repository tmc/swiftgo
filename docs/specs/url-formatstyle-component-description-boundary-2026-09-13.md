# URL.FormatStyle.ComponentDisplayOption description boundary

The parent-initializer blocker affects two getter identities:

```text
Foundation.URL.FormatStyle.ComponentDisplayOption.description.getter
Foundation.URL.FormatStyle.ComponentDisplayOption.hashValue.getter
```

Its refusal is:
`owned value property: the parent declares 1 initializer(s) the receiver path
refused, and only an init-less struct's getters are read on an owned value`.
The direct getter symbol is
`$s10Foundation3URLV11FormatStyleV22ComponentDisplayOptionV11descriptionSSvg`
with SIL convention:

```text
(@in_guaranteed URL.FormatStyle.ComponentDisplayOption) -> @owned String
```

This nested type does have three accepted static constructors:
`always`, `never`, and `omitIfHTTPFamily`. Native calls to those constructors
and the getter returned `always`, `never`, and
`omitted(condition: if scheme matches ["https", "http"])`. The third result
shows why a String differential must preserve the nested Set<String> semantics
of the option rather than compare only enum-like labels.

The description and hash getters are still not admitted by copying the static
constructor rows. Both carry the same owned-value refusal because the parent
initializer is unresolved. The separate `displayWhen` and `omitWhen` rows are
refused for an unrelated reason: their first parameter is
`URL.FormatStyle.Component`, which has no measured Go lowering. A narrow
adapter for the getter pair would need a generated owned-value wrapper, static
constructor lifetime controls, description String ownership, and
Unicode/set-order controls for the conditional form. No implementation is
landed here; the exact refusal is retained until the relevant receiver and
Component contracts exist.
