# URL resource mutator and bookmark refusal reconciliation

The remaining resource mutator/bookmark rows are eight distinct identities.
Their census reasons and measured ABI are:

| Identity | census reason | measured ABI / boundary |
| --- | --- | --- |
| `URL.setTemporaryResourceValue(_:forKey:)` | mutating-self: inout URL storage is unmeasured | `(@in_guaranteed any Sendable, @guaranteed URLResourceKey, @inout URL) -> ()`; existential Sendable and imported ObjC key |
| `URL.removeCachedResourceValue(forKey:)` | mutating-self: inout URL storage is unmeasured | `(@guaranteed URLResourceKey, @inout URL) -> ()`; imported ObjC key |
| `URL.promisedItemResourceValues(forKeys:)` | receiver method ambiguous or unsupported | `(@guaranteed Set<URLResourceKey>, @in_guaranteed URL) -> (@out URLResourceValues, @error any Error)`; ObjC key Set and throwing result |
| `URL.bookmarkData(options:includingResourceValuesForKeys:relativeTo:)` | receiver method ambiguous or unsupported | `(BookmarkCreationOptions, @guaranteed Optional<Set<URLResourceKey>>, @in_guaranteed Optional<URL>, @in_guaranteed URL) -> (@owned Data, @error any Error)` |
| `URL.resourceValues(forKeys:fromBookmarkData:)` | Set element URLResourceKey is not one swifthashed can build | `(@guaranteed Set<URLResourceKey>, @guaranteed Data, @thin URL.Type) -> @out Optional<URLResourceValues>`; static metatype and optional resilient result |
| `URL.init?(resolvingBookmarkData:options:relativeTo:bookmarkDataIsStale:)` | failable initializer admission is per identity and each parameter list needs its own measured lowering | throwing/failable initializer with Data, imported option mask, optional URL, and Bool; optional resilient URL result |
| `URL.init(resolvingBookmarkData:options:relativeTo:bookmarkDataIsStale:)` | inout Bool storage is unmeasured | throwing initializer with Data, imported option mask, optional URL, and inout Bool; optional resilient URL result |
| `URL.init(resolvingAliasFileAt:options:)` | initializer is ambiguous or unsupported | `(@in_guaranteed URL, BookmarkResolutionOptions, @thin URL.Type) -> (@out URL, @error any Error)`; borrowed resilient URL, imported option mask, throwing indirect resilient result |

The first two rows have native cache behavior controls in
`url-resource-method-boundaries-2026-09-13.md`, but they cannot be observed
through the generated package while the key and temporary `Any Sendable`
route are refused. The optional resource-key Set prerequisite and its nil,
empty, populated, duplicate, Unicode, NUL, and ownership controls are in
`optional-urlresourcekey-set-2026-09-13.md`; it does not qualify the bookmark
method itself. The direct `bookmarkData(withContentsOf:)` route is a separate
qualified Data slice.

No row here is an unmeasured scalar setter. Every route combines at least one
of imported Objective-C newtypes, an existential, a throwing error result, a
static metatype, an inout resilient value, or an optional resilient result. A
future implementation therefore needs a named options/key API, metadata and
witness acquisition, per-call error and autorelease handling, bookmark file
and relative-base differentials, stale-flag mutation controls, and retain/
release tests for Data, URL, Set, and URLResourceValues. Existing native-only
cache or SIL controls must not be promoted to generated Go coverage. The
existing `NewURLResourceKeySet` adapter qualifies only the aggregate Set
route; it does not measure a standalone `URLResourceKey` argument or the
`Any`/`Sendable` existential required by the setter.

## Census check at the current generated snapshot

The Foundation census still contains these eight identities under the
resource/bookmark slice, with the reasons in the table above. The related
`bookmarkData(withContentsOf:)` reader, `writeBookmarkData(_:to:)`, and
`resourceValues(forKeys:)` rows are accepted separately; their generated
bindings do not imply that any of these eight routes is reachable. In
particular, the accepted reader only produces `Data` from a URL and the
accepted writer consumes `Data` and a URL. It does not measure the optional
`Set<URLResourceKey>` argument, the static metatype call, or the optional
`URLResourceValues` result used by the refused rows.

The two bookmark-resolving declarations must remain separate identities. The
Swift 4 compatibility declaration is failable and returns an indirect
`Optional<URL>`; the current Swift 4.2 declaration is non-failable and returns
an indirect resilient `URL`. Both still carry borrowed `Data`, an optional URL
base, an imported option set, throwing error transport, and caller-owned
`inout Bool` storage. A future opt-in must name the declaration and compiler
mode explicitly rather than treating the two interface spellings as one
constructor.

The data-representation initializer is tracked by
`url-data-representation-initializer-boundary-2026-09-13.md`, not by this
eight-row slice. It has the same optional-result and borrowed `Data`/optional
URL argument boundary, so the native controls in that document do not qualify
any bookmark row here.

The alias initializer is included here because it is a bookmark-resolution
route, but it is not interchangeable with either `resolvingBookmarkData`
declaration: it takes a borrowed URL rather than bookmark `Data`, returns a
non-optional URL, and has its own throwing symbol. The exact census identity is
`Foundation.URL.init(resolvingAliasFileAt: Foundation.URL, options:
Foundation.URL.BookmarkResolutionOptions)`, refused as `initializer is
ambiguous or unsupported`. Its native and SIL controls are recorded in
`url-alias-initializer-boundary-2026-09-13.md`; those controls do not qualify
the seven Data/resource routes above.
