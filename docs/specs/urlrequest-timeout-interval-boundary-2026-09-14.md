# URLRequest timeoutInterval boundary

Status: HOLD. The scalar getter/setter ABI is explicit, but no qualified
URLRequest receiver construction or resilient-value storage route is currently
bound. This document records one exact identity and does not generalize to
other URLRequest properties.

## Exact census identity

The pinned Foundation census records:

| Identity | Census reason |
| --- | --- |
| `Foundation.URLRequest.timeoutInterval.getter,setter` | `property accessor is unresolved or unsupported` |

The receiver detail also records `receiver parent has inheritance or
conformance`. The refusal is the current property/receiver admission result;
it is not evidence that the native scalar ABI is unavailable.

## SDK declaration and ABI

The pinned arm64e Foundation interface declares resilient `URLRequest` at line
19004 and `timeoutInterval` at lines 19019-19022:

```swift
public var timeoutInterval: Foundation.TimeInterval {
  get
  set
}
```

A SILGen probe compiled with the pinned SDK emitted:

```text
$s10Foundation10URLRequestV15timeoutIntervalSdvg
(@in_guaranteed URLRequest) -> Double

$s10Foundation10URLRequestV15timeoutIntervalSdvs
(Double, @inout URLRequest) -> ()
```

`Foundation.TimeInterval` is `Double`, so the scalar argument and result have
a measured Go primitive lowering. The receiver remains a resilient value. The
setter requires caller-provided `@inout URLRequest` storage and copyback; a Go
wrapper that stores a URLRequest by value cannot safely substitute a pointer
without an explicit representation and destruction contract.

## Native behavior

The same pinned SDK was exercised with a native probe equivalent to:

```swift
@inline(never) func timeoutRoundTrip(_ x: TimeInterval) -> TimeInterval {
  var r = URLRequest(url: URL(string: "https://example.com")!)
  r.timeoutInterval = x
  return r.timeoutInterval
}
```

The probe constructed a request with timeout `17` and returned `17.0` after the
setter round trip. This confirms native behavior and the direct symbols. It
does not qualify a Go route: the constructor returns `@out URLRequest` and
requires `URLRequest.CachePolicy`, while the generated package has no bound
URLRequest constructor or owned resilient-value buffer.

## Admission boundary

A safe route requires all of the following:

1. a qualified URLRequest constructor or owned-value factory;
2. an explicitly measured lowering for `URLRequest.CachePolicy` and the
   constructor's `@out URLRequest` result;
3. owned resilient-value storage, destruction, and setter copyback;
4. getter and setter calls using the two symbols above;
5. default, positive, zero, and negative timeout mutation controls, repeated
   lifetime cycles, and closed/foreign receiver negatives; and
6. a mutation tooth that independently breaks getter and setter execution.

Until those controls exist, this exact row remains a measured boundary rather
than an accepted route. The family refusal ledger already records the identity
and reason; no ledger change is required.
