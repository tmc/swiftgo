# FormatStyle displayWhen and omitWhen constructor boundary

The four remaining identities for the `displayWhen`/`omitWhen` constructor
shape are:

```text
ComponentDisplayOption.displayWhen(Component, matches: Set<String>)
ComponentDisplayOption.omitWhen(Component, matches: Set<String>)
HostDisplayOption.displayWhen(Component, matches: Set<String>)
HostDisplayOption.omitWhen(Component, matches: Set<String>)
```

Each census row has the same direct reason: parameter 0 is
`URL.FormatStyle.Component`, which has no measured Go lowering. SIL measures
the concrete static methods as:

```text
(@in_guaranteed Component, @guaranteed Set<String>,
 @thin Option.Type) -> @out Option
```

The ComponentDisplayOption and HostDisplayOption variants use their respective
output type and exact symbols; the argument and result conventions are shared.
The Set is a borrowed Swift Set, and the output is an indirect resilient
option value.

Native controls constructed Component raw value 1 and a Set containing
`http` and `世界`. `displayWhen` returned a displayed conditional description
and `omitWhen` returned the corresponding omitted conditional description for
both option families. This demonstrates the Set payload and Component
selection semantics, but not a Go representation. The same Component argument
also blocks HostDisplayOption's four-argument `omitSpecificSubdomains`; its
two-argument overload is a separate admitted route.

The Component raw-value constructor is failable and its integer cases are
partially valid; exposing raw integers here would permit invalid or
semantically ambiguous components. A safe adapter must first admit named
Component cases or a managed Component wrapper, then build/deduplicate the
Swift Set, own the resilient result, and test Unicode, ordering, invalid
Component values, closed/foreign handles, and a negative symbol target. No
implementation is landed because the prerequisite Component lowering is
unmeasured.
