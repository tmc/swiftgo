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
