# URL resource values from bookmark boundary

`Foundation.URL.resourceValues(forKeys:fromBookmarkData:)` remains refused.
This note records the ABI and the missing qualification work.

The SDK interface declares:

```swift
public static func resourceValues(
  forKeys keys: Swift.Set<Foundation.URLResourceKey>,
  fromBookmarkData data: Foundation.Data
) -> Foundation.URLResourceValues?
```

The resolved symbol is:

```
$s10Foundation3URLV14resourceValues7forKeys16fromBookmarkDataAA011URLResourceD0VSgShySo16NSURLResourceKeyaG_AA0I0VtFZ
```

An arm64e IR probe shows an indirect result (`sret`) containing
`Optional<URLResourceValues>`, followed by the Set pointer and a direct
two-word `Foundation.Data` argument. The function is static and nonthrowing.

The current census refusal is at the Set argument because the generic static
route does not select the measured `URLResourceKey` builder for this method.
The builder is independently qualified by `TestOptionalURLResourceKeySet` for
optional sets; the nonoptional builder is used by the existing instance
`URL.resourceValues(forKeys:)` route.

This shape cannot be admitted by copying the instance route. The result is an
optional resilient value and the Data argument is a two-word value with its
own copy/destroy behavior. A qualifying implementation must prove both
placements and their composition.

## Fresh native probe

On 2026-09-13, a probe compiled with the installed macOS SDK (`xcrun
--show-sdk-path`, Swift 6.3.3) regenerated the call in SILGen as:

```
$s10Foundation3URLV14resourceValues7forKeys16fromBookmarkDataAA011URLResourceD0VSgShySo16NSURLResourceKeyaG_AA0I0VtFZ
@convention(method) (@guaranteed Set<URLResourceKey>, @guaranteed Data,
  @thin URL.Type) -> @out Optional<URLResourceValues>
```

The native executable created bookmark data for `/etc/hosts` with
`includingResourceValuesForKeys: [.fileSizeKey]`. The static method returned a
non-nil value for both an empty key set and the file-size key set; the latter
reported `fileSize == 213` on this host. Three malformed inputs (empty data,
one zero byte, and 64 bytes of `0xa5`) all returned nil. Holding 256 returned
`URLResourceValues` values succeeded. These controls establish native
semantics and the exact indirect optional result, but they do not qualify a Go
route: the Set element, static metatype, Data ownership, and optional
resilient result still need generated positive, malformed, held-result, and
mutant controls together.

Required native gate before admission:

- generate real bookmark data and compare empty, known, duplicate, ordered,
  and unknown key behavior against a Swift oracle;
- retain and read the returned optional value after source Data and key-set
  teardown;
- exercise malformed bookmark data and verify a nil result;
- run repeated success and malformed-data cycles with allocator scope stated,
  including a held-result/recovery control; and
- mutate the Set word, both Data words, optional tag/payload, and result
  storage, with each mutant producing a semantic failure.

No generated implementation was added by this boundary note.
