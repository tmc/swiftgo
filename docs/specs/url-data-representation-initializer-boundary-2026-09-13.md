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

## Re-audit at the current census

The current Foundation census still records this exact identity at row 4976 as:

```text
failable-initializer: failable initializer; admission is per identity and each parameter list needs its own measured lowering
```

The row is a measured refusal, rather than an omitted declaration or a stale
ledger entry. No generated constructor or `failableinits` opt-in was added by
this audit.

A fresh native call control on the installed SDK used the same three explicit
arguments that the symbol receives. Empty `Data` returned `nil` with both values
of `isAbsolute`, while `Data("child".utf8)` returned a relative URL with a nil
base and resolved against `https://example.com/root/` with a nonnil base. The
relative URL's `relativeString` remained `child` for the false arm and became
the resolved absolute string for the true arm. A byte sequence containing
`ff 00 01` was accepted and percent-escaped, so invalid UTF-8 is not a valid
nil-only negative control. Holding 256 successful results simultaneously
preserved the first URL, but this does not measure the Go-side copy and destroy
obligations for the borrowed `Data` and optional-URL arguments.

The smallest admissible implementation would still need one named route that
can copy or borrow an owned `Data` value into the `@guaranteed` argument
convention, construct and destroy `Optional<URL>` from nil, closed, foreign,
and live handles, and retain the indirect optional result after both source
arguments are closed. The gate must compare both Boolean arms and nil/non-nil
bases, hold 256 results, run repeated create/close cycles, and include
wrong-word and released/foreign-handle mutants. Until those controls are
present in the generated package, this exact row remains a boundary and must
not be admitted merely because the native initializer is callable.

## Re-audit at `79de97df`

The current generated package still has no constructor for this identity, and
`example/localefacts/internal/foundation/conformance.json` records it at index
4976 with the same refusal:

```text
failable-initializer: failable initializer; admission is per identity and each parameter list needs its own measured lowering
```

The ABI remains the one measured by `swiftc`:

```text
(@guaranteed Foundation.Data,
 @in_guaranteed Optional<Foundation.URL>,
 Swift.Bool,
 @thin Foundation.URL.Type) -> @out Optional<URL>
```

The existing `Data` value wrapper is sufficient for data results and property
access. The generated package does have one narrower `Data` argument helper for
the separately admitted `URL.writeBookmarkData` static call: that helper makes
a VWT-sized copy and exposes the two measured result words. It is not a
receiver-initializer parameter route, and the receiver emitter does not reuse
it for arbitrary `@guaranteed Data` arguments. Likewise,
the existing optional-URL initializer path is deliberately limited to an
optional of the initializer's own receiver type; widening it to an arbitrary
borrowed `Foundation.Data` plus `Foundation.URL?` would need a separate copy,
temporary construction, and destruction contract. No safe admission follows
from the existing `URL?` route, so this row remains an explicit boundary.

The optional-result mechanism is similarly narrower than the phrase “already
qualified” might suggest. It has native ownership witnesses for selected
optional property/function results, but no constructor route that composes this
borrowed `Data` argument, borrowed optional URL argument, and failable
`Optional<URL>` result. A future implementation may reuse individual measured
pieces, but it must re-measure their composition at this symbol.
