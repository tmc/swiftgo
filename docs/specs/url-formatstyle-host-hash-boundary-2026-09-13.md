# URL.FormatStyle.HostDisplayOption hash boundary

The remaining distinct identity is:

```text
Foundation.URL.FormatStyle.HostDisplayOption.hashValue.getter
```

The census reason is the owned-value receiver boundary: the parent declares
an initializer that the receiver path refused, and only init-less struct
getters are read on an owned value. The direct getter symbol is
`$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV9hashValueSivg` with
SIL convention:

```text
(@in_guaranteed URL.FormatStyle.HostDisplayOption) -> Int
```

The accepted static constructors provide three native controls. Within one
process, `always`, `never`, and `omitIfHTTPFamily` each returned a stable
hashValue on repeated reads; pairwise equality for the three distinct options
returned false in all three comparisons. Hash values are process-seeded, so a
cross-process numeric constant is not a valid differential oracle.

This getter cannot be admitted independently of the description getter or
static constructors: all three are the same resilient nested option value
family, and the initializer path remains refused. A future adapter needs an
owned wrapper, same-library/closed lifetime controls, in-process hash
consistency and equality controls, and a negative symbol-target mutant. The
rich host option also contains a Boolean and String collection, so no scalar
hash shortcut is justified. No implementation is landed here.

