# URLResourceValues.tagNames boundary

The SDK interface declares `URLResourceValues.tagNames` as
`[Swift.String]?` with a getter and setter. A native arm64 SIL probe records
the getter as

```text
(@in_guaranteed URLResourceValues) -> @owned Optional<Array<String>>
```

and the setter as

```text
(@owned Optional<Array<String>>, @inout URLResourceValues) -> ()
```

The getter therefore needs an owned `Array<String>` result reader and the
setter needs a Swift String-array builder whose ownership is transferred to
the callee. The optional must preserve `.none` versus `.some([])`, and String
elements must be copied through their value witnesses rather than treated as
fixed-width bytes.

This route remains unqualified. The exploratory emitter compiled a generated
package, but it did not yet provide the required native positive, negative,
nil/empty, lifetime, foreign-handle, and allocator-balance controls. The
default census continues to refuse `Foundation.URLResourceValues.tagNames`.
