# FormatStyle owned-value getter probe

The generated Foundation fixture has owned wrappers and static constructors for
`ComponentDisplayOption` and `HostDisplayOption`. Each wrapper allocates
metadata-sized storage, uses the value witness table for destruction, and
exposes `Size` and `Close`. At 812fc0c those constructors also supply the owned
receiver path for the four getter identities below.

The direct getter symbols are:

```text
$s10Foundation3URLV11FormatStyleV22ComponentDisplayOptionV11descriptionSSvg
$s10Foundation3URLV11FormatStyleV22ComponentDisplayOptionV9hashValueSivg
$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV11descriptionSSvg
$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV9hashValueSivg
```

Their conventions are:

```text
ComponentDisplayOption.description: (@in_guaranteed ComponentDisplayOption) -> @owned String
ComponentDisplayOption.hashValue:    (@in_guaranteed ComponentDisplayOption) -> Int
HostDisplayOption.description:      (@in_guaranteed HostDisplayOption) -> @owned String
HostDisplayOption.hashValue:         (@in_guaranteed HostDisplayOption) -> Int
```

The native gate covers all measured constructors, description and hash calls,
closed and foreign receiver rejection, missing-symbol mutants, and repeated
constructor/getter/close cycles. The admission is deliberately allowlisted to
these two option types; it does not generalize the refused-initializer path for
unrelated resilient types.
