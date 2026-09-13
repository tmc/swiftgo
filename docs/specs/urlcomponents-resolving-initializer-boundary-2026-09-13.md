# URLComponents resolving initializer boundary

The installed arm64e Foundation interface declares:

```swift
public init?(url: __shared Foundation.URL,
             resolvingAgainstBaseURL resolve: Swift.Bool)
```

The exact declaration identity is:

```text
Foundation.URLComponents.init?(url: Foundation.URL, resolvingAgainstBaseURL: Swift.Bool)
```

The shipped symbol is:

```text
$s10Foundation13URLComponentsV3url23resolvingAgainstBaseURLACSgAA0G0Vh_SbtcfC
```

An `swiftc -emit-silgen` caller measures the direct convention as:

```text
(@in_guaranteed Foundation.URL, Swift.Bool, @thin URLComponents.Type)
    -> @out Optional<URLComponents>
```

The result uses the same indirect optional storage already qualified for
`URL.init?(string:)`. The remaining boundary is the first parameter: it is a
borrowed, resilient `Foundation.URL` value supplied by the caller. The
receiver initializer path currently admits strings, scalars, and an optional
of the receiver's own type. It has no measured lowering for a foreign
resilient nominal (`Foundation.URL`) passed by address, so the exact identity
remains refused rather than being admitted on the strength of its symbol.

Reaching this initializer requires a disjoint ABI slice that passes a live
`*URL` from the same handle as `@in_guaranteed`, keeps it alive through the
call, rejects nil, closed, and foreign wrappers before entering Swift, and
exercises both values of `resolvingAgainstBaseURL` over relative and absolute
URLs. Its ownership gate must retain 256 returned components, close them, and
compare native allocation recovery against a Swift control. A direct binding
must also retain the existing optional-result tag and destroy path. Until
those controls exist, this declaration is an explicit direct-ABI boundary,
not a runtime-qualified capability.
