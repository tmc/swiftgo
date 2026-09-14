# URL.FormatStyle unresolved-accessor audit

This audit covers the `property accessor is unresolved or unsupported` rows
remaining around `URL.FormatStyle`. It is a grouping audit, not an admission.
The current generated package already has an explicit owned-value route for
`ComponentDisplayOption` and `HostDisplayOption`; those four description and
`hashValue` getters are covered by the existing option gates and are not a
new generic property route.

The remaining direct accessor rows are:

| Identity | Symbol | SIL result | Blocking boundary |
| --- | --- | --- | --- |
| `Foundation.URL.FormatStyle.hashValue.getter` | `$s10Foundation3URLV11FormatStyleV9hashValueSivg` | `(@in_guaranteed URL.FormatStyle) -> Int` | resilient `FormatStyle` has no measured owned construction/storage route for its eight option fields |
| `Foundation.URL.FormatStyle.Component.description.getter` | `$s10Foundation3URLV11FormatStyleV9ComponentO11descriptionSSvg` | `(@in_guaranteed Component) -> @owned String` | nested resilient enum has no checked Go representation |
| `Foundation.URL.FormatStyle.Component.rawValue.getter` | `$s10Foundation3URLV11FormatStyleV9ComponentO8rawValueSivg` | `(@in_guaranteed Component) -> Int` | same missing enum representation; native byte layout is not a portable contract |

The companion `Component.init?(rawValue:)` is a separate row with an indirect
optional result and the census reason `receiver parent is not a resilient
struct`. It cannot be treated as a getter prerequisite without measuring the
resilient-enum route. The five `displayWhen`/`omitWhen` and four-argument
`omitSpecificSubdomains` rows are also separate symbols; they remain blocked by
their `Component` parameter and do not justify a generic static-call route.

The option getter slice is already narrow and qualified: static constructors
provide owned receivers, the value witness table closes them, and the native
gate covers description/hash calls, closed and foreign handles, missing-symbol
controls, and repeated cycles. Extending that route to `URL.FormatStyle` would
be unsound because its constructor and field representations are not measured.

The next implementation work is therefore a nested resilient-enum route for
`Component`, with checked valid and invalid raw values, an indirect optional
decoder, borrowed accessor calls, and a wrong-case mutant. A separate
`FormatStyle` route would need an owned representation for all eight fields,
same-library and closed-handle controls, equality/hash differentials, and a
negative symbol target. Neither route is justified by these accessor symbols
alone.
