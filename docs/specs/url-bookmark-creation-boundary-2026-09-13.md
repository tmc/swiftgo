# URL bookmark creation boundary

This note records the measured boundary for
`Foundation.URL.bookmarkData(options:includingResourceValuesForKeys:relativeTo:)`.
It is a refusal boundary, not an admission claim.

## Identity and ABI

The SDK 27 Foundation interface declares:

```swift
public func bookmarkData(
  options: Foundation.URL.BookmarkCreationOptions = [],
  includingResourceValuesForKeys keys: Swift.Set<Foundation.URLResourceKey>? = nil,
  relativeTo url: Foundation.URL? = nil
) throws -> Foundation.Data
```

The resolved arm64e symbol is:

```
$s10Foundation3URLV12bookmarkData7options30includingResourceValuesForKeys10relativeToAA0D0VSo28NSURLBookmarkCreationOptionsV_ShySo16NSURLResourceKeyaGSgACSgtKF
```

A native IR probe gives the relevant calling shape as a throwing method with
`BookmarkCreationOptions` in x0, optional `Set<URLResourceKey>` in x1,
optional `URL` in x2, resilient `URL` self, and an owned two-word `Data`
result in x0/x1. The error register is the throwing-error argument.

The optional Set helper is separately qualified by
`TestOptionalURLResourceKeySet`: 256 balanced cycles report delta 0; 256
held values grow 768 blocks and recover 768 after close. That gate uses the
process default malloc zone statistic; it is not an all-zone enumeration.

## Binding composition failure

The isolated generated prototype composed the three already measured pieces:

- optional Set construction;
- optional URL construction from the receiver's runtime metadata;
- direct owned two-word `Data` result storage using the existing Data metadata
  recipe.

Its native semantic rows and throwing/error controls reached Foundation, but
the ownership gate failed:

```
malloc zone blocks diff over 256 iterations: 1279
semantic mismatch: malloc zone leaked 1279 blocks over 256 iterations
```

The standalone Swift oracle performed the same 256-call loop with a zero
allocation delta. Therefore the discrepancy is in the binding composition,
not evidence that Foundation itself leaks. The prototype also initially
ignored the key argument (`_ = keys`); that code is not a qualifying route.

## Required closure

Keep the census refusal until a fresh generated gate proves all of the
following in one package:

1. nil, empty, ordered, and duplicate optional Set inputs reach the native
   method with the expected resource-value behavior;
2. nil and non-nil relative URL arguments agree with a Swift oracle;
3. successful owned Data remains readable after URL and argument teardown;
4. thrown errors release their error objects and return no initialized Data;
5. closed and foreign receivers are rejected before the native call; and
6. repeated success and failure cycles balance allocation counters, with the
   allocator scope stated explicitly.

The direct Data, optional Set, and optional URL recipes are evidence for their
individual shapes only. They do not qualify this composed method.

## Native route used by the controls

The bookmark bytes used by the resolver controls above were produced by this
native call with a real file URL:

```swift
let data = try target.bookmarkData(
  options: .suitableForBookmarkFile,
  includingResourceValuesForKeys: [.fileSizeKey],
  relativeTo: nil)
```

That call returned 868 bytes on the pinned SDK. It is a semantic oracle for
the resolver's success and failure cases, not evidence that the Go binding
can yet compose the throwing `Data` result, optional `Set<URLResourceKey>`,
and optional relative `URL` argument.
