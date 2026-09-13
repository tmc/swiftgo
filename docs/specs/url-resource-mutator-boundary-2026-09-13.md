# URL resource mutator boundary

The remaining URL resource mutators are refused because they mutate resilient
`URL` storage:

- `URL.removeCachedResourceValue(forKey:)`
- `URL.setTemporaryResourceValue(_:forKey:)`

The census reason for both is `mutating-self: mutating method; self is inout
and its storage is unmeasured`.

For `removeCachedResourceValue`, an arm64e IR probe resolves:

```
$s10Foundation3URLV25removeCachedResourceValue6forKeyySo013NSURLResourceH0a_tF
```

The measured call is `void (URLResourceKey pointer, swiftself URL inout)`. The
key is a Clang-imported Foundation object/newtype; the URL is an inout
resilient value, not the existing managed receiver pointer contract.

`setTemporaryResourceValue` adds an `any Sendable` existential argument before
the same inout URL. That value requires an existential container and object or
value ownership; it cannot be represented by a Go `any` interface without a
Swift-side adapter.

A safe route needs an owned mutable URL value representation with writeback,
plus key object construction and (for the setter) a Swift `Sendable`
existential adapter. Gates must compare cache removal and temporary values
against Swift, verify writeback after receiver close, reject foreign/closed
receivers, and measure retained key/value ownership over repeated cycles.
Until mutable resilient URL storage and the existential adapter are measured,
these mutators remain refused.
