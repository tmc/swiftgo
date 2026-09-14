# URL alias-file initializer boundary

The installed arm64e Foundation interface declares:

```swift
public init(resolvingAliasFileAt url: __shared Foundation.URL,
            options: Foundation.URL.BookmarkResolutionOptions = []) throws
```

The exact symbol and direct convention are:

```text
$s10Foundation3URLV20resolvingAliasFileAt7optionsA2Ch_So30NSURLBookmarkResolutionOptionsVtKcfC

(@in_guaranteed Foundation.URL,
 Foundation.URL.BookmarkResolutionOptions,
 @thin Foundation.URL.Type)
    -> (@out Foundation.URL, @error any Error)
```

The return is a resilient `URL` written to indirect result storage. The
initializer borrows another resilient `URL` and carries a Foundation
`BookmarkResolutionOptions` option set as a direct value. The current
receiver-initializer path has no measured lowering for a required foreign
resilient URL argument or this option-set spelling. The optional-own-type
argument route used by the qualified relative initializers cannot be reused:
this parameter is non-optional and the argument belongs to a different
receiver value.

The current census records this exact identity as
`initializer is ambiguous or unsupported`; that reason is the generator's
shape boundary, not evidence that the SDK declaration is unavailable. The
declaration is present at line 16287 of the pinned arm64e interface, and the
symbol resolves in the Foundation image. The generator has no binding hook
for this initializer: `failableInitializerAdmitted` only addresses optional
results, while the ordinary receiver-initializer route accepts no borrowed
foreign resilient argument plus imported option-set value. Adding a name-only
opt-in would therefore emit an unmeasured call plan.

A fresh `swiftc -emit-silgen` probe using

```swift
@inline(never) func resolve(_ u: URL, _ o: URL.BookmarkResolutionOptions) throws -> URL {
  try URL(resolvingAliasFileAt: u, options: o)
}
```

emits the exact caller convention shown above and references
`$s10Foundation3URLV20resolvingAliasFileAt7optionsA2Ch_So30NSURLBookmarkResolutionOptionsVtKcfC`.

A native control on the installed SDK resolves `/etc/hosts` successfully for
option raw values `0`, `256` (`withoutUI`), and `512` (`withoutMounting`),
returning `/etc/hosts` in each case. This verifies that both the borrowed URL
and options are semantically live; it does not qualify a Go call. A native
throwing control must also use a non-alias input and require the Go adapter to
return the Foundation error without retaining the input after the call.

The observed native output was:

```text
success raw=0 path=/etc/hosts
success raw=256 path=/etc/hosts
success raw=512 path=/etc/hosts
```

Reaching this identity needs an adapter contract for the option-set raw value,
same-handle URL validation, borrowed lifetime, throwing error transport, and
owned-result destruction. Its gate must vary all three options, retain 256
returned URLs, close them, compare allocation recovery with native Swift, and
include closed and foreign input controls. Until that evidence exists, the
symbol remains a direct-ABI boundary rather than an admitted capability.
