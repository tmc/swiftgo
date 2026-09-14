# URL.FormatStyle.ComponentDisplayOption getter boundary

The measured getter identities are:

```text
Foundation.URL.FormatStyle.ComponentDisplayOption.description.getter
Foundation.URL.FormatStyle.ComponentDisplayOption.hashValue.getter
```

At 812fc0c both rows are admitted through the allowlisted static-constructor
owned-value route. Their direct symbols are:

```text
$s10Foundation3URLV11FormatStyleV22ComponentDisplayOptionV11descriptionSSvg
$s10Foundation3URLV11FormatStyleV22ComponentDisplayOptionV9hashValueSivg
```

The description convention is `(@in_guaranteed ComponentDisplayOption) ->
@owned String`; hashValue is `(@in_guaranteed ComponentDisplayOption) -> Int`.

This nested type has three accepted static constructors: `always`, `never`, and
`omitIfHTTPFamily`. The native gate exercises each constructor, description and
hash calls, closed and foreign-handle rejection, missing-symbol controls, and
repeated constructor/getter/close cycles. The separate `displayWhen` and
`omitWhen` rows remain refused because their first parameter is
`URL.FormatStyle.Component`, which has no measured Go lowering. The admission is
allowlisted to these option types and does not generalize refused initializers.
