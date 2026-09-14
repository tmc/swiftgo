# URL.FormatStyle.HostDisplayOption constructor mangling boundary

The census has two `omitSpecificSubdomains` identities. The two-argument
overload is now accepted after nested nominal-kind mangling support; its exact
symbol and native Bool differential are covered by the generator gate. The
four-argument overload remains refused because its `when` argument,
`URL.FormatStyle.Component`, has no measured Go lowering:

```text
Foundation.URL.FormatStyle.HostDisplayOption.omitSpecificSubdomains:
  Set<String>, includeMultiLevelSubdomains: Bool
```

The remaining refusal is `parameter 2 has type "Foundation.URL.FormatStyle.Component":
type "Foundation.URL.FormatStyle.Component" has no measured Go lowering`. Both
are static constructors of `HostDisplayOption`, not methods on `URL.FormatStyle`.

An independent `swiftc -emit-silgen` caller measured both direct symbols:

```text
$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV22omitSpecificSubdomains_017includeMultiLevelJ0AGShySSG_SbtFZ
(@guaranteed Set<String>, Bool, @thin HostDisplayOption.Type)
  -> @out HostDisplayOption

$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV22omitSpecificSubdomains_017includeMultiLevelJ04when7matchesAGShySSG_SbAE9ComponentOALtFZ
(@guaranteed Set<String>, Bool, @in_guaranteed URL.FormatStyle.Component,
 @guaranteed Set<String>, @thin HostDisplayOption.Type)
  -> @out HostDisplayOption
```

The symbols prove that Foundation's nominal owner is available to Swift. The
first now has a generated route; the second still needs a measured `Component`
representation, while both return a resilient nested value indirectly and
consume `Set<String>` witnesses.

The remaining four-argument route needs component-policy controls, a closed
option model for `Set<String>`, and a mutant that swaps the nested nominal
symbol. The admitted two-argument route has its nominal-kind and Bool
differential controls; the four-argument route remains refused.

The native probe also exercised the constructor's set payload with
`{"example.com", "世界"}` under both Boolean values. Foundation preserved both
members and flipped `omitMultiLevelSubdomains` from false to true. Set ordering
is semantic input data, not a numeric ABI contract; a future Go adapter must
construct and deduplicate the Swift Set explicitly and compare membership
rather than relying on iteration order.
