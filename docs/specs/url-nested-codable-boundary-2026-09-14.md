# Nested URL Codable initializer boundary

The two nested URL Codable initializer identities are:

```text
Foundation.URL.ParseStrategy.init(from: any Swift.Decoder)
Foundation.URL.FormatStyle.init(from: any Swift.Decoder)
```

The live census refuses both as `initializer is ambiguous or unsupported`.
They are separate identities and separate resilient nested result types; this
spec records their shared decoder/result boundary without implying that one
adapter can represent either type.

The installed arm64e Foundation interface declares both nested types as
`Codable` (MacOSX SDK `arm64e-apple-macos.swiftinterface`, ParseStrategy near
line 325 and FormatStyle near line 17909). Standalone callers compiled with
`swiftc -emit-silgen` measure these direct entry points:

```text
$s10Foundation3URLV13ParseStrategyV4fromAEs7Decoder_p_tKcfC
(@in any Swift.Decoder, @thin URL.ParseStrategy.Type)
    -> (@out URL.ParseStrategy, @error any Error)

$s10Foundation3URLV11FormatStyleV4fromAEs7Decoder_p_tKcfC
(@in any Swift.Decoder, @thin URL.FormatStyle.Type)
    -> (@out URL.FormatStyle, @error any Error)
```

The caller SIL copies the borrowed decoder existential into temporary storage,
then invokes each Foundation symbol with an indirect resilient result and
throwing error transport. A Go route would need a measured representation and
lifetime for each nested result, decoder existential witness acquisition, and
conversion of Swift decoding errors. The two result types also have different
payloads: ParseStrategy contains eight component strategies (String and Int),
while FormatStyle contains component/host display options and conditional Set
requirements.

Native JSON controls on the pinned SDK establish the semantic behavior. The
following Swift values were encoded and decoded with Foundation's
`JSONEncoder` and `JSONDecoder`:

```text
ParseStrategy() ->
{"fragment":{"optional":{}},"password":{"optional":{}},"port":{"optional":{}},"scheme":{"required":{}},"path":{"optional":{}},"query":{"optional":{}},"host":{"required":{}},"user":{"optional":{}}}
equal=true

ParseStrategy(scheme: .optional, host: .optional, path: .required) ->
{"query":{"optional":{}},"fragment":{"optional":{}},"user":{"optional":{}},"path":{"required":{}},"password":{"optional":{}},"scheme":{"optional":{}},"port":{"optional":{}},"host":{"optional":{}}}
equal=true

FormatStyle() ->
{"password":{"option":0},"host":{"option":{"displayed":{}},"omitMultiLevelSubdomains":false},"query":{"option":0},"user":{"option":0},"scheme":{"option":1},"fragment":{"option":0},"port":{"condition":{"requirements":["http","https"],"component":1},"option":0},"path":{"option":1}}
equal=true

FormatStyle(scheme: .never, host: .never, path: .never, query: .always) ->
{"query":{"option":1},"fragment":{"option":0},"host":{"option":{"omitted":{}},"omitMultiLevelSubdomains":false},"user":{"option":0},"path":{"option":0},"port":{"option":0,"condition":{"requirements":["http","https"],"component":1},"password":{"option":0},"scheme":{"option":0}}
equal=true
```

Decoding `{}` fails for both with a missing `scheme` key, rather than silently
producing a default value. These controls establish valid round trips, nested
enum/Set payloads, and a malformed-input error, but they do not establish a Go
adapter.

A qualifying route needs an explicit decoder format and Swift-side existential
adapter, throwing error mapping, managed result storage, and positive and
negative lifetime controls. It must also exercise retained copies and closed
or foreign handles; FormatStyle additionally needs deterministic treatment of
its Set requirements. Until those contracts and a differential gate exist,
both exact identities remain refused. The direct symbols and native Codable
round trips are diagnostic evidence, not an admission.
