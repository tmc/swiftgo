# URLComponents range adapter audit

The remaining range identities are exactly the eight getters below:

```text
Foundation.URLComponents.rangeOfScheme.getter
Foundation.URLComponents.rangeOfUser.getter
Foundation.URLComponents.rangeOfPassword.getter
Foundation.URLComponents.rangeOfHost.getter
Foundation.URLComponents.rangeOfPort.getter
Foundation.URLComponents.rangeOfPath.getter
Foundation.URLComponents.rangeOfQuery.getter
Foundation.URLComponents.rangeOfFragment.getter
```

Their common ABI is
`(@in_guaranteed URLComponents) -> Optional<Range<String.Index>>`.
The installed arm64e SDK returns two packed `String.Index` values and an
optional tag. `MemoryLayout` reports 8 bytes for each index and a 24-byte
stride for the optional range. The two packed values are String.Index
representations, not UTF-8 offsets: they depend on the String's encoding and
storage representation.

The generator's existing admission behavior is deliberate. The parser's
stdlib scan leaves the identifier `Swift.String.Index` alone because it is a
trivial index struct, but the lowering stage refuses the nested result because
there is no measured Go representation. The regression case is
`swiftgen/substitution_admission_test.go:277-280`, whose exact refusal is
`type "Swift.String.Index" has no measured Go lowering`.

Returning the packed words as Go integers would expose a private Swift
representation and would not let callers compare or slice a Go string. A
usable adapter must call Swift String operations while the originating string
is retained, then return a documented representation such as byte offsets.
That changes the contract: it needs a String result or a combined
`URLComponents` plus String conversion operation, Unicode and non-ASCII
differentials, nil versus empty range checks, and ownership/lifetime controls
for the retained value. A byte-offset adapter also has to define how malformed
or non-UTF-8 Go strings are rejected before calling Swift.

Native controls already establish the expected source semantics: ASCII,
Unicode, absent components, and an empty path produce the expected optional
ranges. They do not qualify a generated Go adapter. Until the combined
String.Index conversion contract and its ownership witness exist, these eight
getters remain an explicit ABI boundary and should not be admitted as raw
integer ranges.

