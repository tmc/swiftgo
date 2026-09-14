# Foundation.URL file-reference literal initializer boundary

Status: HOLD. The generator does not admit this identity.

## Exact census row

| Identity | Census verdict | Reason |
| --- | --- | --- |
| `Foundation.ext:URL.init(fileReferenceLiteralResourceName: Swift.String)` | refused | `unsupported-shape: member of extension Foundation.URL; extension has conformance` |

The row is an extension member, not a declaration in the primary `URL` body. It is in the `Foundation.URL : Swift._ExpressibleByFileReferenceLiteral` extension. The extension-conformance classifier rejects the extension before the initializer's direct argument/result shape is considered. This is a classifier boundary, not evidence that `String` or resilient `URL` lowering is unavailable.

## ABI evidence

The pinned arm64e Foundation interface declares the initializer at line 16596:

```swift
extension Foundation.URL : Swift._ExpressibleByFileReferenceLiteral {
  public init(fileReferenceLiteralResourceName name: Swift.String)
}
```

The exported symbol is `$s10Foundation3URLV32fileReferenceLiteralResourceNameACSS_tcfC`, demangled as `Foundation.URL.init(fileReferenceLiteralResourceName: Swift.String) -> Foundation.URL`. Its direct Swift-call shape is an indirect resilient `URL` result, one `String` value argument, and the `URL` metatype context. It has no optional result and no `throws` bit.

## What a narrow admission would need

A future opt-in should name this identity rather than lifting all members of conformance-bearing extensions. The generated route can reuse the existing nonthrowing `String -> URL` result machinery used by `URL.init(fileURLWithPath:)`, but it must bind this symbol separately and retain the extension's conformance members under refusal. Native controls should establish:

- resource names for a fixture bundle resource, with the exact URL/path result; a no-bundle interpreter probe must not be treated as a missing-resource semantic oracle (the direct call traps before returning);
- empty, Unicode, and path-like names, with the native result as the oracle;
- returned-value close and repeated create/close lifetime checks;
- closed-handle rejection before symbol dispatch and foreign-handle rejection where a handle is supplied;
- a mutation or invalidation control proving the returned URL is an owned value rather than borrowed storage.

No admission is justified from the current census row alone. Until an opt-in and those controls exist, the exact refusal remains in the generated ledger.
