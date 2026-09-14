# CocoaError.Code and URLError.Code nested static properties boundary

Status: HOLD. This slice audits the 139 nested Code static-property rows that
are refused by the census because their extension target is missing or
ambiguous. They have accepted top-level twins and existing Go Code wrappers,
but the twins are different Swift symbols and the generated package has not
called the nested symbols.

## Exact census population

At the Foundation census represented by `example/localefacts/internal/foundation/conformance.json`
(738 accepted, 5998 refused, 6736 total), the population is:

| Receiver | Rows | Recorded reason |
| --- | ---: | --- |
| `Foundation.ext:CocoaError.Code.*.getter` | 91 | `unsupported-shape: member of extension Foundation.CocoaError.Code; extension target is missing or ambiguous` |
| `Foundation.ext:URLError.Code.*.getter` | 48 | `unsupported-shape: member of extension Foundation.URLError.Code; extension target is missing or ambiguous` |

The 139 rows are exactly the Code-nested forms. The census also has 91
accepted `Foundation.ext:CocoaError.*.getter` rows and 48 accepted
`Foundation.ext:URLError.*.getter` rows. Those are same-named API twins for
this audit, not the same census identities. They include the non-deprecated
and deprecated (`*Error`) Cocoa names separately.

The Code types themselves are already admitted through their direct
identities:

```text
Foundation.CocoaError.Code.init(rawValue: Swift.Int)
Foundation.CocoaError.Code.rawValue.getter
Foundation.URLError.Code.init(rawValue: Swift.Int)
Foundation.URLError.Code.rawValue.getter
```

The accepted top-level twins do not prove that the nested rows are reachable.

## Native symbols and conventions

A standalone `swiftc -emit-silgen` caller against the pinned arm64e Foundation
interface resolves the nested and top-level forms to distinct symbols. For
example:

```text
CocoaError.Code.fileNoSuchFile
$s10Foundation10CocoaErrorV4CodeV14fileNoSuchFileAEvgZ
(@thin CocoaError.Code.Type) -> @out CocoaError.Code

CocoaError.fileNoSuchFile
$s10Foundation10CocoaErrorV14fileNoSuchFileAC4CodeVvgZ
(@thin CocoaError.Type) -> @out CocoaError.Code

CocoaError.Code.fileNoSuchFileError  [deprecated]
$s10Foundation10CocoaErrorV4CodeV014fileNoSuchFileC0AEvgZ
(@thin CocoaError.Code.Type) -> @out CocoaError.Code

URLError.Code.unknown
$s10Foundation8URLErrorV4CodeV7unknownAEvgZ
(@thin URLError.Code.Type) -> @out URLError.Code

URLError.unknown
$s10Foundation8URLErrorV7unknownAC4CodeVvgZ
(@thin URLError.Type) -> @out URLError.Code
```

The generated package already has the matching Code result lowering for the
raw-value constructor and getter. It defines `CocoaErrorCode` and
`URLErrorCode` as owned managed values, with `NewCocoaErrorCode` /
`NewURLErrorCode`, `RawValue`, `Close`, generation checks, closed-value checks,
and foreign-handle checks. It also generates wrappers for the accepted
top-level static properties. It does not register or execute the nested
`CodeV...AEvgZ` accessor symbols.

The SDK declarations carry availability on the individual extension members,
including macOS 10.10 and later additions, and the deprecated Cocoa aliases
carry their own deprecation/renamed metadata. An admission must preserve that
metadata per nested symbol; a same-name top-level twin is not an availability
substitute.

## What the existing controls establish

The generated differential cases exercise the accepted top-level accessors
and then call `RawValue` on the returned Code wrapper. The Code wrapper's
constructor and getter controls establish ordinary Int-backed value ownership,
close behavior, generation invalidation, and foreign-handle rejection for
values constructed through `New*CocoaErrorCode` and `New*URLErrorCode`.

They do not establish any of the following for a nested accessor:

- that the nested `CodeV...AEvgZ` symbol is loaded and called;
- equality of each nested value with its top-level twin across all 139 names;
- availability and deprecation behavior for the nested declaration;
- negative symbol-target behavior proving the top-level symbol was not called;
- repeated nested accessor allocation and close behavior under the managed
  `@out` Code result.

No mutating receiver control is needed for these static value getters, but
closed and foreign handle controls still apply to returned managed values.

## Qualification boundary

The likely implementation lever is resolving `Foundation.CocoaError.Code`
and `Foundation.URLError.Code` as extension targets, or introducing a narrow
static-Code-accessor route that emits the nested symbols. Either route must
retain the exact 139 identities and must not silently map them to the
accepted top-level symbols.

Before admitting a representative pair, add a native/Go differential control
that calls both symbols and compares raw values, includes a deprecated alias
where applicable, and checks the exact SDK availability. The generated test
must also use a negative symbol target, close the returned value, reject calls
through a foreign handle, and repeat enough allocations to expose an
`@out`-result lifetime mistake. Expand that control to the 91 Cocoa and 48
URL rows or explicitly record any availability exclusions.

The accepted twins show that the Code value representation and managed
wrapper already exist. They do not qualify the nested accessors themselves,
so this remains a boundary rather than an admission. No implementation is
landed in this slice.
