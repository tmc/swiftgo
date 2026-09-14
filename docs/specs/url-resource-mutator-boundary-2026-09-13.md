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

The corresponding `setTemporaryResourceValue` declaration resolves to:

```
$s10Foundation3URLV25setTemporaryResourceValue_6forKeyyyp_So013NSURLResourceH0atF
```

Its emitted wrapper passes the existential value as a 32-byte indirect
container, followed by the key pointer and the same `swiftself` inout URL:
`void (in_guaranteed any Sendable, URLResourceKey pointer, swiftself URL
inout)`. The existential is therefore a concrete ABI obligation, rather than
an interchangeable Go interface value.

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

## Native semantic control

The following control was compiled with the pinned SDK using
`xcrun swiftc -target arm64-apple-macosx26.0` and run against the host
Foundation. It uses the exact `URLResourceKey` spelling passed to both
mutators and reads the value back through `resourceValues(forKeys:)`:

```text
initial=nil
after-set=hello
after-remove=nil
after-reset=world
after-remove-all=nil
missing-set=missing
missing-remove=nil
```

The first five rows use `/etc/hosts`. The last two use a nonexistent path.
They establish the mutation oracle for both `removeCachedResourceValue` and
`setTemporaryResourceValue`, including the missing-path behavior, but they do
not establish a Go admission: the control still constructs the key and the
`String` Sendable existential entirely in Swift and uses a native resilient
`URL` variable. A qualifying generated test must reproduce these rows through
the same Go-owned URL storage, then add closed/foreign-receiver rejection and
retained key/value lifetime controls.
