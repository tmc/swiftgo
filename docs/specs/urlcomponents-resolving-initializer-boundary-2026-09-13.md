# URLComponents resolving initializer boundary

The current census records this exact identity as refused with:

```text
failable-initializer: failable initializer; admission is per identity and each parameter list needs its own measured lowering
```

The installed arm64e Foundation interface declares:

```swift
public init?(url: __shared Foundation.URL,
             resolvingAgainstBaseURL resolve: Swift.Bool)
```

On the pinned arm64e macOS 26 interface this is the declaration at line
16602. The census identity and symbol below are taken from that same
declaration; the SDK spelling does not include an optional marker on the
`URL` parameter.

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
`URL.init?(string:)`. A native Swift probe compiled with `xcrun swiftc -target arm64-apple-macosx26.0` and run against the pinned SDK exercised absolute URLs, file URLs, relative URLs carrying a base URL, percent escapes, and both Bool values. For a relative `../b?x=2` URL, `false` preserved the relative component string and `true` resolved it to `https://example.com/b?x=2`; absolute and file URLs preserved their component strings. A 2,000-call native loop completed with checksum `34000`; this establishes native semantics and the symbol convention, not a Go ownership qualification.

The remaining boundary is the first parameter: it is a borrowed, resilient
`Foundation.URL` value supplied by the caller. The receiver initializer path
currently admits strings, scalars, and an optional of the receiver's own type.
`Foundation.URL` is a different nominal from the `URLComponents` receiver,
even though both belong to Foundation; it is not covered by the receiver's
optional-self rule. The generator therefore has no measured lowering for
this plain resilient nominal passed by address, and the exact identity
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

## Current generator boundary

At the integrated Foundation census snapshot (`738 accepted / 5998 refused /
6736 total`), this exact identity remains refused as
`failable-initializer: failable initializer; admission is per identity
and each parameter list needs its own measured lowering`. The identity must first be named in
`Generator.FailableInitializers`, but that list only matches an existing
declaration. `Generator.failableInitializerAdmitted` then applies the
measured parameter contract: it accepts the value-chain scalar/string shapes
and an optional of the receiver's own type, but rejects this plain resilient
nominal parameter. The function starts at
`swiftgen/bind_receiver.go:297`; the parameter check is at lines 350-370.
Adding this identity to `-failableinits` alone therefore cannot admit it.

The existing `URLComponents.url(relativeTo:)` route does not qualify this
initializer by analogy. That method takes `Optional<URL>` and has a dedicated
`@in_guaranteed Optional<URL>` path; this initializer takes a non-optional
`@in_guaranteed URL` and returns `Optional<URLComponents>`. It therefore needs
its own identity-level admission and controls rather than widening the existing
optional-URL method or the string failable initializer.

## Re-audit at `5ba502fd` (2026-09-14)

The current generated package remains `738 accepted / 5998 refused / 6736 total`.
The exact identity remains refused with the same census reason:

```text
Foundation.URLComponents.init?(url: Foundation.URL, resolvingAgainstBaseURL: Swift.Bool)
failable-initializer: failable initializer; admission is per identity and each parameter list needs its own measured lowering
```

Recent optional-result work does not change this result. The measured
`receiverSelfOptionalParamType` branch in
`swiftgen/bind_receiver.go:360-369` recognizes only an optional of the
receiver's own nominal (`URLComponents?` for this initializer). The ordinary
receiver parameter path at `swiftgen/bind_receiver.go:1400-1417` has the same
scope: it admits scalar/string shapes and the receiver's optional self, but no
borrowed non-optional `Foundation.URL` nominal. The initializer is therefore
still rejected before a call plan can be emitted; adding its identity to
`-failableinits` alone would not change the verdict.

This re-audit found no safe implementation to integrate. The next admissible
slice remains a named borrowed-URL parameter route with a live-handle check,
closed/foreign rejection, both resolver Bool branches, an indirect optional
result witness, and a retained-result/recovery control. The existing native
SIL and differential evidence above remains diagnostic evidence only.

The re-audit was reproduced against the installed arm64e interface rather than
the package's generated output. A fresh SILGen probe with
`@inline(never) func make(_ u: URL, _ b: Bool) -> URLComponents?` emits:

```text
@$s10Foundation13URLComponentsV3url23resolvingAgainstBaseURLACSgAA0G0Vh_SbtcfC
  (@in_guaranteed URL, Bool, @thin URLComponents.Type)
  -> @out Optional<URLComponents>
```

The package has no constructor or plan for this identity. Its existing
`URLComponents.url(relativeTo:)` method is a different symbol and consumes an
`Optional<URL>` buffer; its controls therefore do not qualify this plain
`@in_guaranteed URL` parameter. The current generated `URLComponents` wrapper
can construct the URL argument, but no admitted initializer route currently
passes a non-optional nominal value by borrowed address. Implementing that
route would require a separate generator admission and emitter, followed by
the native and managed controls listed above; no source-only or symbol-only
change is sufficient.

## URLComponents failable-initializer inventory at `5ba502fd`

The two String failable initializers are package-admitted by separate opt-ins
and generated constructors:

```text
Foundation.URLComponents.init?(string: Swift.String)
Foundation.URLComponents.init?(string: Swift.String, encodingInvalidCharacters: Swift.Bool)
```

Their symbols are present in `foundation.gen.go`, and the Foundation package
fixture runs the plain and encoding ownership gates. The only URLComponents
failable initializer still refused in the current package census is the
borrowed-URL identity documented above:

```text
Foundation.URLComponents.init?(url: Foundation.URL, resolvingAgainstBaseURL: Swift.Bool)
failable-initializer: failable initializer; admission is per identity and each parameter list needs its own measured lowering
```

This inventory is intentionally package-scoped. The two String rows are not
default census admissions merely because the package opts into them; the URL
parameter row remains outside both the default and package generated routes.
