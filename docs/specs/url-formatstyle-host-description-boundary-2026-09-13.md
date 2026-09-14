# URL.FormatStyle.HostDisplayOption getter boundary

The measured getter identity is:

```text
Foundation.URL.FormatStyle.HostDisplayOption.description.getter
Foundation.URL.FormatStyle.HostDisplayOption.hashValue.getter
```

At 812fc0c both rows are admitted through the allowlisted static-constructor
owned-value route. Their direct symbols are:

```text
$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV11descriptionSSvg
$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV9hashValueSivg
```

Description has convention `(@in_guaranteed HostDisplayOption) -> @owned
String`; hashValue has `(@in_guaranteed HostDisplayOption) -> Int`.

The accepted static constructors `always`, `never`, and `omitIfHTTPFamily`
supply the owned receivers. The native gate exercises description and hash
through each constructor, closed and foreign-handle rejection, missing-symbol
controls, and repeated constructor/getter/close cycles. `omitSpecificSubdomains`
and the broader `omitWhen` constructors remain separate because they have
additional unmeasured Component and Set shapes. The admission is allowlisted to
these option types and does not generalize refused initializers.
