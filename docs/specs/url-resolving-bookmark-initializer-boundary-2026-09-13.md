# URL resolving-bookmark initializer boundary

Foundation's arm64e interface contains two source declarations with the same
spelling:

```swift
// Swift 4 compatibility declaration
public init?(resolvingBookmarkData data: __shared Foundation.Data,
             options: Foundation.URL.BookmarkResolutionOptions = [],
             relativeTo url: __shared Foundation.URL? = nil,
             bookmarkDataIsStale: inout Swift.Bool) throws

// Swift 4.2 and later declaration
public init(resolvingBookmarkData data: __shared Foundation.Data,
            options: Foundation.URL.BookmarkResolutionOptions = [],
            relativeTo url: __shared Foundation.URL? = nil,
            bookmarkDataIsStale: inout Swift.Bool) throws
```

Compiling the same caller with `swiftc -swift-version 4` measures the
obsolete failable symbol:

```text
$s10Foundation3URLV21resolvingBookmarkData7options10relativeTo08bookmarkE7IsStaleACSgAA0E0Vh_So30NSURLBookmarkResolutionOptionsVAHhSbztKcfC
```

Its direct convention is:

```text
(@guaranteed Foundation.Data,
 Foundation.URL.BookmarkResolutionOptions,
 @in_guaranteed Optional<Foundation.URL>,
 @inout Swift.Bool,
 @thin Foundation.URL.Type)
    -> (@out Optional<Foundation.URL>, @error any Error)
```

The Swift 4.2 declaration uses a different non-optional result symbol and is
the active spelling for current Swift clients. The two declarations must not
be collapsed by identity or counted as one runtime capability.

The obsolete failable route remains a direct-ABI boundary. Its result is an
optional resilient `URL`, but the argument list additionally combines a
borrowed resilient `Data`, a `URL.BookmarkResolutionOptions` value, a borrowed
optional URL temporary, and an `inout Bool` writeback together with throwing
error transport. The current receiver path has no measured Data argument,
option-set argument, or throwing failable initializer with this combination.

A future adapter must pin the SDK/compiler mode, create real bookmark Data
from a native control, pass options in their measured value representation,
guard nil/closed/foreign bases, and verify stale-flag writeback on both
success and throw. It must retain 256 returned URLs, close them, and compare
allocation recovery with a Swift control, while separately checking Data and
base lifetimes. The current bookmark read/write routes do not prove this
initializer. No admission is justified by the symbol alone.

## Native control measured 2026-09-14

The installed SDK was exercised with a real bookmark produced by
`URL.bookmarkData(options:includingResourceValuesForKeys:relativeTo:)` for a
file containing `00 01 ff 00 02 00 03`. The native call returned an 868-byte
bookmark. Both nil-base and directory-base success arms resolved to the
target and wrote `bookmarkDataIsStale == false`. Empty and four-byte
malformed data threw `NSCocoaErrorDomain` code 259 and left the stale flag
`true`. Holding 256 successful `URL` results at once preserved the target
path in every result.

The active Swift 4.2 route measured with `swiftc -emit-silgen` as:

```text
$s10Foundation3URLV21resolvingBookmarkData7options10relativeTo08bookmarkE7IsStaleAcA0E0Vh_So30NSURLBookmarkResolutionOptionsVACSghSbztKcfC
(@guaranteed Data, NSURL.BookmarkResolutionOptions,
 @in_guaranteed Optional<URL>, @inout Bool, @thin URL.Type)
  -> (@out URL, @error any Error)
```

These controls establish Foundation behavior and the ABI. They do not
qualify a Go call: the optional Swift 4 symbol still has an indirect optional
resilient result, and both routes require borrowed `Data`, optional URL
storage, throwing error transport, and caller-owned `inout Bool` writeback.

## Current generator decision

At the current generator snapshot (`45546e2`), adding either identity to an
admission list is deliberately insufficient. The failable-initializer
contract accepts only measured integer-word, `String`, or receiver-optional
parameters; this declaration also has borrowed `Data`, an imported
`BookmarkResolutionOptions` value, and an `inout Bool`. The non-failable route
reaches the same parameter binder, whose measured Bool carrier is restricted to
synchronous top-level `Void` calls. Consequently neither route can be admitted
by configuration without widening several independent contracts. The census
reasons remain identity-specific: the Swift 4 declaration is refused for its
optional result, while the current declaration is refused for its Bool inout
storage. The Bool copyback gate in `bool-inout-copyback-2026-09-13.md` is a
prerequisite measurement only; it is not a qualification of this initializer.

## Current non-failable census boundary

At the current generated snapshot the active Swift 4.2 identity is recorded
separately as:

```text
Foundation.URL.init(resolvingBookmarkData: Foundation.Data,
  options: Foundation.URL.BookmarkResolutionOptions,
  relativeTo: Foundation.URL?, bookmarkDataIsStale: Swift.Bool)
unsupported-shape: inout parameter of type Swift.Bool; only a whole-word
integer pointee's storage is measured
```

The direct symbol is
`$s10Foundation3URLV21resolvingBookmarkData7options10relativeTo08bookmarkE7IsStaleAcA0E0Vh_So30NSURLBookmarkResolutionOptionsVACSghSbztKcfC`.
The current compiler emits the following call convention:

```text
(@guaranteed Data, NSURL.BookmarkResolutionOptions,
 @in_guaranteed Optional<URL>, @inout Bool, @thin URL.Type)
    -> (@out URL, @error any Error)
```

The refusal is specifically the generated binder's Bool-inout scope guard,
not an inability to mangle or locate the symbol. The guard currently limits
Bool inout to synchronous top-level Void calls; this initializer is a
throwing metatype call with an indirect URL result. The receiver initializer
path independently rejects inout parameters, so adding the identity to a
configuration list would still produce no constructor. A qualifying change
would need an explicit initializer route that combines result-buffer setup,
throwing error transport, and Bool copy-in/copy-back on both success and
throw; the existing top-level Bool writeback test does not establish that
composition.

The failable compatibility identity remains a distinct row and a distinct
symbol. It is not admitted by the current optional-result route, and evidence
for the active non-failable declaration must not be copied to it.
