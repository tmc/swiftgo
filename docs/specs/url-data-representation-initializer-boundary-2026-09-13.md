# URL data-representation initializer boundary

The installed arm64e Foundation interface declares:

```swift
public init?(dataRepresentation: __shared Foundation.Data,
             relativeTo base: __shared Foundation.URL?,
             isAbsolute: Swift.Bool = false)
```

The exact declaration identity is:

```text
Foundation.URL.init?(dataRepresentation: Foundation.Data, relativeTo: Foundation.URL?, isAbsolute: Swift.Bool)
```

The shipped symbol is:

```text
$s10Foundation3URLV18dataRepresentation10relativeTo10isAbsoluteACSgAA4DataVh_AGhSbtcfC
```

`swiftc -emit-silgen` measures the direct convention as:

```text
(@guaranteed Foundation.Data,
 @in_guaranteed Optional<Foundation.URL>,
 Swift.Bool,
 @thin Foundation.URL.Type) -> @out Optional<Foundation.URL>
```

The optional result is the already qualified indirect `Optional<URL>` route.
The parameters cross two current boundaries. `Foundation.Data` is a
resilient, nontrivial value borrowed by the callee; its Go wrapper currently
has no receiver-initializer argument lowering. `Optional<Foundation.URL>` is
also borrowed storage and needs a same-handle URL wrapper, optional metadata,
and destruction after the call. The existing optional parameter admission is
restricted to an optional of the receiver's own type, so this exact identity
remains refused before code generation.

A future direct slice needs a measured `*Data` argument copy/borrow contract,
an optional URL temporary with nil, closed, and foreign-handle guards, both
values of `isAbsolute`, and native differentials over absolute and relative
Data representations. Its ownership gate must retain 256 returned URLs and
256 borrowed Data/URL argument combinations, close all values, and compare
allocation recovery with a native Swift control. The default argument for
`isAbsolute` must not be silently treated as a third-parameter omission: the
bound symbol has three explicit ABI arguments. Until these controls exist,
this declaration is an explicit direct-ABI boundary rather than an admitted
capability.

A native Swift control on the installed SDK returns these rows:

```text
absolute + nil/base, false/true: https://example.com/a
relative + nil, false/true:       child
relative + base, false/true:      https://example.com/child
```

The control demonstrates that the Bool and optional base are semantically
observable; it does not qualify a Go call across the unsupported Data and
optional-URL argument shapes.

## Native control measured 2026-09-14

For `URL(fileURLWithPath: "/tmp/example").dataRepresentation`, the native
initializer returned `file:///tmp/example` for both `isAbsolute == false` and
`isAbsolute == true`. Empty `Data` returned `nil` for both Boolean arms.
Four malformed bytes (`00 01 ff 00`) produced a percent-escaped URL rather
than `nil`, so malformed input is not a general invalidity oracle. Holding
256 successful results simultaneously preserved the expected URL in every
result. These observations complement the SIL convention above but do not
remove the borrowed `Data`, optional URL, and optional resilient result
ownership requirements.
