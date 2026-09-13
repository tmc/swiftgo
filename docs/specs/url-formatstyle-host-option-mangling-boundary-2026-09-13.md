# URL.FormatStyle.HostDisplayOption constructor mangling boundary

The census has two `omitSpecificSubdomains` identities. The two-argument
overload is refused before symbol probing:

```text
Foundation.URL.FormatStyle.HostDisplayOption.omitSpecificSubdomains:
  Set<String>, includeMultiLevelSubdomains: Bool
```

Its exact reason is `cannot be mangled: mangle func Foundation.omitSpecificSubdomains:
receiver: type "Foundation.URL.FormatStyle" needs a nominal kind`. The
four-argument overload is refused later because its `when` argument,
`URL.FormatStyle.Component`, has no measured Go lowering. Both are static
constructors of `HostDisplayOption`, not methods on `URL.FormatStyle`.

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

The symbols prove that Foundation's nominal owner is available to Swift; they
do not qualify a direct Go route. The first blocker is generator/mangler
ownership of a nested nominal static constructor. The second additionally
needs a measured `Component` representation, while both return a resilient
nested value indirectly and consume `Set<String>` witnesses.

A qualifying implementation must add a nominal-kind regression test for the
first symbol, a closed option model for `Set<String>`, and native differential
controls for empty/nonempty subdomain sets, both Bool values, Unicode and NUL
names, and repeated retained-value recovery. The four-argument route also
needs component-policy controls and a mutant that swaps the nested nominal
symbol. No implementation is admitted by symbol presence alone.
