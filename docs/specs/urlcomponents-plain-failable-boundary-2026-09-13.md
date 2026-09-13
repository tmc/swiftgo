# URLComponents plain failable initializer boundary

The installed arm64e Foundation interface declares:

```swift
public init?(string: __shared Swift.String)
```

Its exact identity and symbol are:

```text
Foundation.URLComponents.init?(string: Swift.String)
$s10Foundation13URLComponentsV6stringACSgSSh_tcfC
```

`swiftc -emit-silgen` measures the direct convention as:

```text
(@guaranteed Swift.String, @thin URLComponents.Type)
    -> @out Optional<URLComponents>
```

The argument and indirect optional result are otherwise shapes already used
by the qualified `Foundation.URL.init?(string:)` route. A focused experimental
binding with exact identity admission, the symbol above, and a native Swift
differential passes valid/invalid, Unicode, and long-string some/none rows.
It also passes 256 balanced calls with no live-block growth and closed-value
guards.

The retained-value gate does not qualify it. Holding 256 returned
`URLComponents` values grows the Darwin malloc-zone count by 256; closing all
256 leaves the same 256 blocks live. The corresponding native Swift control
holds and removes 256 `URLComponents(string:)` values and leaves only a
small allocator/cache residue (+43 blocks). Close returns no error, so the
residual is not a test-threshold artifact. The generic optional result
copy/destroy route is therefore not yet proven for this Foundation value.

The identity remains refused. A qualifying implementation needs to explain
the extra retained storage, then rerun the full differential, some/none,
same-handle lifetime, withheld-close/recovery, and negative mutation controls.
Admission based on the matching symbol or on the already qualified URL
initializer would claim more than the current ownership evidence supports.
