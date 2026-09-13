# URL.FormatStyle.HostDisplayOption description boundary

The exact census row is:

```text
Foundation.URL.FormatStyle.HostDisplayOption.description.getter
```

Its refusal is `owned value property: the parent declares 1 initializer(s)
the receiver path refused, and only an init-less struct's getters are read on
an owned value`. The direct getter symbol
`$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV11descriptionSSvg`
has SIL convention:

```text
(@in_guaranteed URL.FormatStyle.HostDisplayOption) -> @owned String
```

The three accepted static constructors (`always`, `never`, and
`omitIfHTTPFamily`) are sufficient to run a native control, but do not remove
the owned-value receiver boundary. Their descriptions on the installed SDK
were:

```text
displayed(omitMultiLevelSubdomains: false, omitSpecificSubdomains: [], condition: no condition
never
omitted(condition: if scheme matches ["https", "http"])
```

The first result demonstrates that this option is richer than an enum: it
contains a Boolean and a String collection. A generated adapter would need an
owned resilient wrapper, constructor lifetime controls, String result
ownership, and Unicode/set-order controls for the conditional and collection
payloads. It must also keep `omitSpecificSubdomains` and the broader
`omitWhen` constructors separate, since those rows have additional
unmeasured Component and Set shapes. No implementation is landed until that
contract exists.

