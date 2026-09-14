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

The package now admits this identity through the exact `failableinits` opt-in.
The generated route uses the same indirect optional-result ownership sequence as
URL's qualified string initializer: inspect the optional tag, copy the payload
into an owned value, destroy the optional, and close the returned value.

`TestURLComponentsFailableStringOwnership` exercises 3,000 valid and invalid
strings. Every valid result is non-nil and closed; invalid results are either
nil or are also closed. It then holds 256 valid results simultaneously, records
the retained allocation, closes every value, and verifies that the allocator
returns to its baseline. The test records Darwin live-block counts before and after both phases, requires
a retained-result signal while 256 values are held, and fails on residual growth
greater than eight blocks. The
focused gate passes on the pinned Foundation image.

The default census still refuses this row because the package opt-in is
intentional. The separate `encodingInvalidCharacters:` overload is also
package-admitted through its own opt-in and ownership gate; it is not implied
by this route. The remaining URLComponents failable initializer,
`init?(url:resolvingAgainstBaseURL:)`, remains refused because its borrowed
non-optional `URL` parameter has no measured lowering. Package admission of
either String overload does not imply admission of that URL-parameter route.
