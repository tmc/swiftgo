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

The current generated census has six refused rows for this slice. Five rows
are members of the `URLQueryItem` bridge extension. The sixth is a member of
the separate `NSURLQueryItem` custom-hashable extension. They are the same
classifier family, but the recorded extension target in the reason is
different and must not be collapsed:

```text
Foundation.ext:URLQueryItem._getObjectiveCType->any Any.Type
Foundation.ext:URLQueryItem._bridgeToObjectiveC->Foundation.NSURLQueryItem
Foundation.ext:URLQueryItem._forceBridgeFromObjectiveC:=Foundation.NSURLQueryItem#false:result=Foundation.URLQueryItem?#true
Foundation.ext:URLQueryItem._conditionallyBridgeFromObjectiveC:=Foundation.NSURLQueryItem#false:result=Foundation.URLQueryItem?#true->Swift.Bool
Foundation.ext:URLQueryItem._unconditionallyBridgeFromObjectiveC:=Foundation.NSURLQueryItem?#false->Foundation.URLQueryItem
Foundation.ext:NSURLQueryItem._toCustomAnyHashable->Swift.AnyHashable?
```

The five `URLQueryItem` rows carry exactly:

```text
unsupported-shape: member of extension Foundation.URLQueryItem; extension has conformance
```

The `NSURLQueryItem._toCustomAnyHashable` row carries exactly:

```text
unsupported-shape: member of extension Foundation.NSURLQueryItem; extension has conformance
```

Both reasons are extension-conformance gates, but they are distinct pinned
reason strings. The six declarations also do not have one ABI: the bridge rows
below require separate ownership, indirect-result, metatype, and existential
qualification after their respective gates are lifted.

This is one classifier class, not six independent URLQueryItem fixes. The
same exact reason clause covers 640 Foundation identities across 168
extension targets in the current census. The five URLQueryItem bridge rows are
therefore useful members of a future shared gate, while the NSURLQueryItem
custom-hashable row belongs to its separate extension target. Their ABI
controls remain specific to this Objective-C bridge and existential slice.

SIL measures the bridge entry points as follows:

```text
(@in_guaranteed URLQueryItem) -> @owned NSURLQueryItem
(@guaranteed Optional<NSURLQueryItem>, @thin URLQueryItem.Type) -> @out URLQueryItem
(@guaranteed NSURLQueryItem, @inout Optional<URLQueryItem>, @thin URLQueryItem.Type) -> Bool
```

The complete arm64e symbols and conventions measured with `swiftc -emit-silgen`
are:

```text
$s10Foundation12URLQueryItemV18_getObjectiveCTypeypXpyFZ
  (@thin URLQueryItem.Type) -> @thick any Any.Type
$s10Foundation12URLQueryItemV19_bridgeToObjectiveCSo010NSURLQueryC0CyF
  (@in_guaranteed URLQueryItem) -> @owned NSURLQueryItem
$s10Foundation12URLQueryItemV26_forceBridgeFromObjectiveC_6resultySo010NSURLQueryC0C_ACSgztFZ
  (@guaranteed NSURLQueryItem, @inout Optional<URLQueryItem>, @thin URLQueryItem.Type) -> ()
$s10Foundation12URLQueryItemV34_conditionallyBridgeFromObjectiveC_6resultSbSo010NSURLQueryC0C_ACSgztFZ
  (@guaranteed NSURLQueryItem, @inout Optional<URLQueryItem>, @thin URLQueryItem.Type) -> Bool
$s10Foundation12URLQueryItemV36_unconditionallyBridgeFromObjectiveCyACSo010NSURLQueryC0CSgFZ
  (@guaranteed Optional<NSURLQueryItem>, @thin URLQueryItem.Type) -> @out URLQueryItem
$sSo14NSURLQueryItemC10FoundationE20_toCustomAnyHashables0fG0VSgyF
  (@guaranteed NSURLQueryItem) -> @out Optional<AnyHashable>
```

The declarations are in the pinned arm64e Foundation interface at lines
16780--16792: the five `URLQueryItem` bridge members are in the
`ReferenceConvertible, _ObjectiveCBridgeable` extension, and
`NSURLQueryItem._toCustomAnyHashable` is in the following
`_HasCustomAnyHashableRepresentation` extension.

The bridge can be called from Swift and preserves Unicode and embedded NUL
payloads. A native arm64 run with `URLQueryItem(name: "世界\\0name", value:
"v\\0x")` returned the same name/value through the Objective-C, force,
conditional, and unconditional routes; the conditional route returned
`true`. `_getObjectiveCType()` returned `NSURLQueryItem`, and
`_toCustomAnyHashable()` returned a non-nil `AnyHashable`. This confirms
Foundation semantics, not a Go binding contract.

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
