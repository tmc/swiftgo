# URL format-style and parse-strategy boundary

The URL family exposes two related but separate generic mechanisms. They are
not scalar URL values that can be added by selecting another property.

`URL.ParseStrategy.init(scheme:user:password:host:port:path:query:fragment:)`
has a generic nested argument shape:

```text
ComponentParseStrategy<String> x 7
ComponentParseStrategy<Int>      x 1
```

The arm64 SIL convention is an indirect result followed by eight indirect
component arguments and type metadata for the strategy. The defaults are
out-of-line factories returning `@out ComponentParseStrategy<T>`. The direct
generic URL initializer is the symbol
`$s10Foundation3URLV_8strategyAC10ParseInputQz_xtKcAA0D8StrategyRzAC0D6OutputRtzlufC`.
Its convention is an indirect URL result, an input value, a strategy value, a
URL metatype, an error result, and a conformance requirement
`T: ParseStrategy` with `T.ParseOutput == URL`. The generated runtime does not
acquire or pass that witness table. The census records the exact refusal:
`generic-runtime: conformance requirement T : Foundation.ParseStrategy; no
witness table is acquired`.

`URL.FormatStyle.init(scheme:user:password:host:port:path:query:fragment:)`
has a similarly indirect result and eight indirect arguments, but its
arguments are nested `ComponentDisplayOption` and `HostDisplayOption` values.
The default factories and initializer symbols are present in SIL, including:

```text
$s10Foundation3URLV11FormatStyleV6scheme4user8password4host4port4path5query8fragmentA2E22ComponentDisplayOptionV_A2oE04HostnO0VA4OtcfC
$s10Foundation3URLV11FormatStyleV6scheme4user8password4host4port4path5query8fragmentA2E09ComponentcD0Oy__SSG_A3pOy__SiGA3PtcfC
```

The nested option types have no measured Go lowering. Their convenience
methods also contain `Set<String>` arguments and Codable/Hashable
conformance paths. The census therefore refuses the format-style initializer
as ambiguous or unsupported rather than exposing opaque words as option
values.

The practical route is a deliberately narrow adapter, not direct generic
binding. It would need a Go-owned option model with a Swift-side constructor,
metadata and witness acquisition for the parse strategy, throwing error
transport for malformed URLs, and ownership tests around both indirect result
values. A qualifying implementation would compare default and non-default
component policies, invalid input, Unicode, and repeated construction cycles;
source-only symbol presence is insufficient. Until that adapter contract and
its controls exist, the format-style and parse-strategy rows remain explicit
generic/Codable boundaries.

## ParseStrategy initializer re-audit at 8598e19

The current census records the exact ParseStrategy initializer as refused with
`unmeasured: String parameter` (the receiver detail also records
`receiver parent has inheritance or conformance`). This is the row:

```text
Foundation.URL.ParseStrategy.init(
  scheme: ComponentParseStrategy<String>,
  user: ComponentParseStrategy<String>,
  password: ComponentParseStrategy<String>,
  host: ComponentParseStrategy<String>,
  port: ComponentParseStrategy<Int>,
  path: ComponentParseStrategy<String>,
  query: ComponentParseStrategy<String>,
  fragment: ComponentParseStrategy<String>)
```

That reason is not a claim that the initializer has an unconstrained generic
parameter at this call site. The SDK declaration specializes the nested
generic enum to `String` for seven arguments and `Int` for `port`; its parent
`URL.ParseStrategy` is also declared in an extension with `Codable`, `Hashable`
and `Sendable` conformances. The refusal is the measured String-value route
boundary for the nested component payload, before any receiver construction
is admitted.

A fresh SILGen caller at the pinned arm64e SDK resolves the constructor as:

```text
$s10Foundation3URLV13ParseStrategyV6scheme4user8password4host4port4path5query8fragmentA2E09ComponentcD0Oy__SSG_A3pOy__SiGA3PtcfC
(@in ComponentParseStrategy<String>, @in ComponentParseStrategy<String>,
 @in ComponentParseStrategy<String>, @in ComponentParseStrategy<String>,
 @in ComponentParseStrategy<Int>, @in ComponentParseStrategy<String>,
 @in ComponentParseStrategy<String>, @in ComponentParseStrategy<String>,
 @thin URL.ParseStrategy.Type) -> @out URL.ParseStrategy
```

The default argument factories return `@out ComponentParseStrategy<String>`
or `@out ComponentParseStrategy<Int>`. There is no generic metadata or
witness-table argument in this specialized constructor convention. The
remaining work is therefore a concrete lowering for the two specialized
`ComponentParseStrategy` payloads, an indirect resilient `ParseStrategy`
result route, and a receiver path that admits the parent conformance. A
future adapter must exercise required, optional and default-value cases for
all eight fields, malformed input through `parse`, Unicode values, retained
result recovery, and same-library/foreign/closed receiver controls. Symbol
presence or lifting the failable/generic gates alone does not qualify it.
