# URLQueryItem Objective-C bridge boundary

This slice is the nested `URLQueryItem` bridge group, separate from its
already qualified name/value properties. The installed Foundation interface
contains these bridge identities:

```text
URLQueryItem._getObjectiveCType() -> any Any.Type
URLQueryItem._bridgeToObjectiveC() -> NSURLQueryItem
URLQueryItem._forceBridgeFromObjectiveC(_: NSURLQueryItem, result: URLQueryItem?)
URLQueryItem._conditionallyBridgeFromObjectiveC(_: NSURLQueryItem, result: URLQueryItem?) -> Bool
URLQueryItem._unconditionallyBridgeFromObjectiveC(_: NSURLQueryItem?) -> URLQueryItem
NSURLQueryItem._toCustomAnyHashable() -> AnyHashable?
```

SIL measures the bridge entry points as follows:

```text
(@in_guaranteed URLQueryItem) -> @owned NSURLQueryItem
(@guaranteed Optional<NSURLQueryItem>, @thin URLQueryItem.Type) -> @out URLQueryItem
(@guaranteed NSURLQueryItem, @inout Optional<URLQueryItem>, @thin URLQueryItem.Type) -> Bool
```

The bridge can be called from Swift and preserves Unicode and embedded NUL
payloads. A native round trip of `世界` and `v\\0x` returned the original
name/value and a successful conditional result. This confirms Foundation
semantics, not a Go binding contract.

The route remains blocked at two independent boundaries. `NSURLQueryItem` is
an Objective-C class reference whose ownership and autorelease behavior need a
Go wrapper and an ObjC runtime lifetime witness. The reverse bridge writes an
indirect resilient `URLQueryItem` result and, for the conditional form, takes
an inout optional plus a metatype. `_getObjectiveCType` returns `Any.Type`,
and `_toCustomAnyHashable` returns an existential `AnyHashable`; neither has a
measured Go representation. Force bridging also has failure behavior that must
be mapped explicitly rather than guessed from its name.

Qualifying this group would require a dedicated ObjC class wrapper, metadata
and metatype acquisition, indirect optional-result storage, conditional and
force-failure controls, and retain/release cycles through Swift and Go. The
existing URLQueryItem name/value gate does not provide those controls. The
census therefore keeps these bridge and existential identities refused.

