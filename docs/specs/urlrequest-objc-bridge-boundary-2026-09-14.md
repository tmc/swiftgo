# URLRequest Objective-C bridge boundary

Status: HOLD. The URLRequest bridge group is measured, but the current
generator does not admit any of its six extension-conformance identities.

## Exact census rows

The current Foundation census records these rows with the same refusal:

| Identity | Census reason |
| --- | --- |
| `Foundation.ext:URLRequest.customMirror.getter` | `unsupported-shape: member of extension Foundation.URLRequest; extension has conformance` |
| `Foundation.ext:URLRequest._getObjectiveCType->any Any.Type` | `unsupported-shape: member of extension Foundation.URLRequest; extension has conformance` |
| `Foundation.ext:URLRequest._bridgeToObjectiveC->Foundation.NSURLRequest` | `unsupported-shape: member of extension Foundation.URLRequest; extension has conformance` |
| `Foundation.ext:URLRequest._forceBridgeFromObjectiveC:=Foundation.NSURLRequest#false:result=Foundation.URLRequest?#true` | `unsupported-shape: member of extension Foundation.URLRequest; extension has conformance` |
| `Foundation.ext:URLRequest._conditionallyBridgeFromObjectiveC:=Foundation.NSURLRequest#false:result=Foundation.URLRequest?#true->Swift.Bool` | `unsupported-shape: member of extension Foundation.URLRequest; extension has conformance` |
| `Foundation.ext:URLRequest._unconditionallyBridgeFromObjectiveC:=Foundation.NSURLRequest?#false->Foundation.URLRequest` | `unsupported-shape: member of extension Foundation.URLRequest; extension has conformance` |

The census reason is an extension gate. It does not establish that the
underlying bridge or mirror ABI is safe to expose after that gate is lifted.
The six rows are one classifier class, rather than six independent adapter
implementations.

## SDK declarations and ABI boundary

The pinned arm64e Foundation interface declares `URLRequest` as a resilient
struct at line 19004 and places these members in three conformance extensions:

```swift
extension Foundation.URLRequest : Swift.CustomStringConvertible,
  Swift.CustomDebugStringConvertible, Swift.CustomReflectable {
  public var customMirror: Swift.Mirror
}
extension Foundation.URLRequest : Swift._ObjectiveCBridgeable {
  public static func _getObjectiveCType() -> any Any.Type
  @_semantics("convertToObjectiveC") public func _bridgeToObjectiveC() -> Foundation.NSURLRequest
  public static func _forceBridgeFromObjectiveC(_ input: Foundation.NSURLRequest,
    result: inout Foundation.URLRequest?)
  public static func _conditionallyBridgeFromObjectiveC(_ input: Foundation.NSURLRequest,
    result: inout Foundation.URLRequest?) -> Swift.Bool
  @_effects(readonly) public static func _unconditionallyBridgeFromObjectiveC(
    _ source: Foundation.NSURLRequest?) -> Foundation.URLRequest
}
extension Foundation.NSURLRequest : Swift._HasCustomAnyHashableRepresentation { ... }
```

`customMirror` returns `Mirror`, an owned reflective value whose storage and
child representations are not a measured Go type. `_getObjectiveCType`
returns `any Any.Type`. The remaining five bridge rows cross both a resilient
Swift value and an Objective-C class reference; the conditional and force
forms additionally write an indirect optional `URLRequest` result, and the
unconditional form accepts a nullable Objective-C input.

## Required qualification

Lifting the extension-conformance gate for this group would still require a
dedicated adapter and native controls for:

- retain/release and autorelease behavior of `NSURLRequest`, including a
  held-object check after the Go `URLRequest` wrapper is closed;
- nil, valid, invalid, and foreign Objective-C inputs for all reverse bridge
  forms, including conditional failure writeback and force-bridge failure;
- indirect optional-result ownership and a closed/foreign Go receiver guard;
- metadata acquisition for `_getObjectiveCType`, with no integer or opaque
  pointer substitution; and
- a copied, typed reflection result before `customMirror` can be admitted.

No existing URLRequest route supplies these contracts. A source-level
extension opt-in or a successful Swift call would not qualify the rows. They
remain refused until the adapter and its positive, negative, mutation, and
lifetime controls exist.
