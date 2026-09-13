# URL resource mutator and bookmark refusal reconciliation

The remaining resource mutator/bookmark rows are seven distinct identities.
Their census reasons and measured ABI are:

| Identity | census reason | measured ABI / boundary |
| --- | --- | --- |
| `URL.setTemporaryResourceValue(_:forKey:)` | mutating-self: inout URL storage is unmeasured | `(@in_guaranteed any Sendable, @guaranteed URLResourceKey, @inout URL) -> ()`; existential Sendable and imported ObjC key |
| `URL.removeCachedResourceValue(forKey:)` | mutating-self: inout URL storage is unmeasured | `(@guaranteed URLResourceKey, @inout URL) -> ()`; imported ObjC key |
| `URL.promisedItemResourceValues(forKeys:)` | receiver method ambiguous or unsupported | `(@guaranteed Set<URLResourceKey>, @in_guaranteed URL) -> (@out URLResourceValues, @error any Error)`; ObjC key Set and throwing result |
| `URL.bookmarkData(options:includingResourceValuesForKeys:relativeTo:)` | receiver method ambiguous or unsupported | `(BookmarkCreationOptions, @guaranteed Optional<Set<URLResourceKey>>, @in_guaranteed Optional<URL>, @in_guaranteed URL) -> (@owned Data, @error any Error)` |
| `URL.resourceValues(forKeys:fromBookmarkData:)` | Set element URLResourceKey is not one swifthashed can build | `(@guaranteed Set<URLResourceKey>, @guaranteed Data, @thin URL.Type) -> @out Optional<URLResourceValues>`; static metatype and optional resilient result |
| `URL.init?(resolvingBookmarkData:options:relativeTo:bookmarkDataIsStale:)` | failable initializer return representation is unmeasured | throwing/failable initializer with Data, imported option mask, optional URL, and Bool; optional resilient URL result |
| `URL.init(resolvingBookmarkData:options:relativeTo:bookmarkDataIsStale:)` | inout Bool storage is unmeasured | throwing initializer with Data, imported option mask, optional URL, and inout Bool; optional resilient URL result |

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
cache or SIL controls must not be promoted to generated Go coverage.
