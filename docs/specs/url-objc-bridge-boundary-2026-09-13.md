# URL Objective-C bridge boundary

The URL `_ObjectiveCBridgeable` entry points remain refused. The current
census records all four as extension members with conformance scope:

- `URL._bridgeToObjectiveC() -> NSURL`
- `URL._forceBridgeFromObjectiveC(_: NSURL, result: inout URL?)`
- `URL._conditionallyBridgeFromObjectiveC(_: NSURL, result: inout URL?) -> Bool`
- `URL._unconditionallyBridgeFromObjectiveC(_: NSURL?) -> URL`

The refusal is currently `unsupported-shape: member of extension Foundation.URL;
extension has conformance`.

A Swift arm64e IR probe resolves the first two symbols as:

```
$s10Foundation3URLV19_bridgeToObjectiveCSo5NSURLCyF
$s10Foundation3URLV34_conditionallyBridgeFromObjectiveC_6resultSbSo5NSURLC_ACSgztFZ
```

The direct bridge takes resilient URL self and returns an Objective-C object
pointer. The conditional bridge takes an NSURL object pointer and an indirect
inout Optional<URL> result, returning a Bool. These are object/Swift-value
bridges, not ordinary value accessors. A managed adapter would need explicit
NSURL retain/release behavior, conversion of the indirect Optional<URL>
writeback, nil handling, and foreign Foundation-library validation.

No existing swiftgo URL/NSURL managed-object type provides that ownership
contract. The current URL wrapper owns a Swift resilient value, while the
bridge result is an Objective-C object pointer whose lifetime is governed by
Foundation/Objective-C conventions. Treating the pointer as an integer or
copying the URL storage would be unsound.

Before admission, a dedicated adapter gate must compare nil, file, http, and
foreign NSURL inputs against Swift; retain the returned NSURL after URL close;
exercise conditional failure writeback; reject closed/foreign wrappers; and
run repeated bridge cycles plus held-object recovery with allocator scope
stated. Until that adapter and gate exist, these bridge symbols remain
unsupported by design.
