# URL bookmark resolver with inout stale flag

The current Foundation interface declares a distinct non-failable throwing
initializer:

```text
Foundation.URL.init(resolvingBookmarkData: Foundation.Data,
  options: Foundation.URL.BookmarkResolutionOptions,
  relativeTo: Foundation.URL?, bookmarkDataIsStale: Swift.Bool)
```

The census refuses this exact identity because its `inout Bool` argument is
outside the measured inout set: `unsupported-shape: inout parameter of type
Swift.Bool; only a whole-word integer pointee's storage is measured`.

An independent `swiftc -emit-silgen` caller measures the non-failable route:

```text
$s10Foundation3URLV21resolvingBookmarkData7options10relativeTo08bookmarkE7IsStaleAcA0E0Vh_So30NSURLBookmarkResolutionOptionsVACSghSbztKcfC
(@guaranteed Data, NSURL.BookmarkResolutionOptions,
 @in_guaranteed Optional<URL>, @inout Bool, @thin URL.Type)
  -> (@out URL, @error any Error)
```

This is distinct from the optional Swift 4 route: the result is an indirect
nonoptional resilient URL, while the stale flag is caller-owned mutable
storage. The Data and optional URL are borrowed and the call may throw. A Go
adapter must keep the Bool storage pinned for the complete call, propagate its
post-call mutation, marshal BookmarkResolutionOptions, and destroy the
indirect URL result exactly once.

Native qualification requires generated bookmark data for a real file URL,
success and throwing-invalid-data controls, stale-flag before/after checks,
relative-base and nil-base cases, 256 balanced and retained-result cycles,
closed/foreign library and base guards, and mutations that omit the inout
write or substitute an optional result. Until the Bool inout carrier and these
controls are implemented, the non-failable route remains refused.
