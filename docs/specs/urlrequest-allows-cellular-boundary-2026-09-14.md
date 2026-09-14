# URLRequest allowsCellularAccess scalar boundary

Status: HOLD. `allowsCellularAccess` is a promising scalar getter/setter
shape, but no URLRequest receiver construction route is currently bound. The
native Bool ABI and mutation semantics are measured below; a Go admission
must first provide a qualified URLRequest constructor or another owned
receiver route.

## Exact census identity

The pinned Foundation census records this getter/setter pair as one identity:

| Identity | Census reason |
| --- | --- |
| `Foundation.URLRequest.allowsCellularAccess.getter,setter` | `property accessor is unresolved or unsupported` |

The receiver detail also records `receiver parent has inheritance or
conformance`. This is an exact URLRequest row, distinct from the other Bool
properties (`allowsExpensiveNetworkAccess`, `allowsConstrainedNetworkAccess`,
`assumesHTTP3Capable`, `requiresDNSSECValidation`, and
`allowsPersistentDNS`). This document does not claim that those sibling rows
share an implementation result.

## SDK declaration and native ABI

The pinned arm64e Foundation interface declares `URLRequest` as a resilient
struct at line 19004 and declares the property at lines 19027-19030:

```swift
public var allowsCellularAccess: Swift.Bool {
  get
  set
}
```

A Swift SILGen probe compiled with the pinned SDK emitted these symbols:

- getter: `$s10Foundation10URLRequestV20allowsCellularAccessSbvg`
- setter: `$s10Foundation10URLRequestV20allowsCellularAccessSbvs`

The SIL conventions are:

```text
getter: (@in_guaranteed URLRequest) -> Bool
setter: (Bool, @inout URLRequest) -> ()
```

The setter's `@inout URLRequest` receiver is materialized caller storage. A
Go wrapper that stores URLRequest by value would need an explicit copyback
contract, and a wrapper close must release the resilient value exactly once.
The existing generated package has no bound URLRequest initializer: the
census row for
`Foundation.URLRequest.init(url: Foundation.URL, cachePolicy: Foundation.URLRequest.CachePolicy, timeoutInterval: Foundation.TimeInterval)`
is refused as `initializer is ambiguous or unsupported`. Therefore the
scalar type alone is insufficient to make this property callable from Go.

## Native controls

The following native probe was compiled and run with
`xcrun swiftc -target arm64-apple-macosx26.0` against the same SDK:

```swift
@inline(never) func read(_ r: URLRequest) -> Bool {
  r.allowsCellularAccess
}

@inline(never) func write(_ r: URLRequest, _ x: Bool) -> URLRequest {
  var r = r
  r.allowsCellularAccess = x
  return r
}

@inline(never) func roundTrip(_ x: Bool) -> Bool {
  var r = URLRequest(url: URL(string: "https://example.com")!)
  r.allowsCellularAccess = x
  return r.allowsCellularAccess
}
```

Observed output:

```text
default true
set false get false
set true get true
round false true
```

This establishes the default and both Bool mutation arms for a valid native
receiver. It does not qualify Go ownership. A future generated gate should
also cover a repeated set/get loop, copy-before-and-after mutation, and
receiver close behavior. A negative/closed receiver control must prove that a
closed Go wrapper cannot call either accessor; a foreign receiver must not be
accepted as a URLRequest value. Those controls cannot be written against the
current package because neither the constructor nor URLRequest storage route
is bound.

## Admission boundary

The cheapest plausible implementation is a paired scalar getter/setter route,
but it is not a property-only change. It requires, in order:

1. a qualified URLRequest constructor or owned-value factory;
2. a Go value/copyback representation for the setter's `@inout` receiver;
3. direct getter and setter calls using the two symbols above;
4. positive `true`/`false` mutation controls, copyback checks, repeated
   lifetime cycles, and closed/foreign receiver negatives; and
5. regeneration followed by a mutation tooth that breaks both getter and
   setter paths independently.

Until those controls exist, this row remains a measured boundary rather than
an accepted route. The family ledger already records the identity and reason;
no ledger change is needed for this HOLD.
