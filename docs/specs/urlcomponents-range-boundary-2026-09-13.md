# URLComponents range getter boundary

The eight remaining `URLComponents.rangeOf*` getters all return
`Swift.Range<Swift.String.Index>?`:

```
Foundation.URLComponents.rangeOfScheme.getter
Foundation.URLComponents.rangeOfUser.getter
Foundation.URLComponents.rangeOfPassword.getter
Foundation.URLComponents.rangeOfHost.getter
Foundation.URLComponents.rangeOfPort.getter
Foundation.URLComponents.rangeOfPath.getter
Foundation.URLComponents.rangeOfQuery.getter
Foundation.URLComponents.rangeOfFragment.getter
```

The pinned arm64e interface and SIL name the eight accessors separately. They
are not one shared Go route:

| getter | accessor symbol |
| --- | --- |
| `rangeOfScheme` | `$s10Foundation13URLComponentsV13rangeOfSchemeSnySS5IndexVGSgvg` |
| `rangeOfUser` | `$s10Foundation13URLComponentsV11rangeOfUserSnySS5IndexVGSgvg` |
| `rangeOfPassword` | `$s10Foundation13URLComponentsV15rangeOfPasswordSnySS5IndexVGSgvg` |
| `rangeOfHost` | `$s10Foundation13URLComponentsV11rangeOfHostSnySS5IndexVGSgvg` |
| `rangeOfPort` | `$s10Foundation13URLComponentsV11rangeOfPortSnySS5IndexVGSgvg` |
| `rangeOfPath` | `$s10Foundation13URLComponentsV11rangeOfPathSnySS5IndexVGSgvg` |
| `rangeOfQuery` | `$s10Foundation13URLComponentsV12rangeOfQuerySnySS5IndexVGSgvg` |
| `rangeOfFragment` | `$s10Foundation13URLComponentsV15rangeOfFragmentSnySS5IndexVGSgvg` |

On the installed arm64e SDK, `swiftc -O -emit-silgen` reports the direct
accessor convention as:

```
(@in_guaranteed URLComponents) -> Optional<Range<String.Index>>
```

`MemoryLayout` measures `String.Index` as 8 bytes and
`Optional<Range<String.Index>>` as 17 bytes (24-byte stride). The optimized
caller observes the result in three integer registers: the two packed
`String.Index` values followed by a one-byte optional tag (`1` for none).
That is enough to call the accessor, but the packed indexes are not UTF-8
offsets. Their representation depends on the String encoding and storage;
in particular, a URLComponents value reached through a bridged NSString can
carry UTF-16-backed storage even when native UTF-8 test strings happen to
produce plausible byte-looking words. Turning them into useful offsets
requires the original Swift String and its String.Index operations.

A native control confirms the semantic rows independently. On the installed
SDK, `https://example.com/p?q#f` produces byte ranges scheme `0..<5`, host
`8..<19`, path `19..<21`, and query `22..<23`; a Unicode URL is canonicalized
to its percent-encoded string and produces scheme `0..<5`, host `8..<30`,
path `30..<43`, and query `44..<52`. The returned indexes therefore happen
to have the same UTF-8 and UTF-16 distances in this control; that is an
observation about Foundation's canonical URL string, not proof that
`String.Index` is a byte offset. `mailto:user@example.com` has no host or
query, and an empty `URLComponents` has nil scheme, host, and query but a
nonnil empty path. Empty query and fragment are nonnil empty ranges, which
must remain distinct from nil. These are native differential observations,
not generated-package behavior.

A fresh arm64 native probe also checked a composed scalar and a supplementary
scalar through both a native Swift `String` and an `NSString`-backed `String`.
`URLComponents` canonicalized both inputs to the same punycode URL before
returning the ranges:

```
https://xn--xample-9ua.xn--tg8h/p?q#f
scheme 0..<5   host 8..<31   path 31..<33   query 34..<35   fragment 36..<37
```

The bridged and native cases agreeing here is a useful semantic control, but
it does not make the returned indexes byte offsets. Canonicalization removed
the original storage boundary before the accessor result was observed; an
adapter still has to convert indexes against the exact Swift `String` that
produced them. The same probe found `mailto:user@example.com` has nil host and
query ranges, while an empty component has a nonnil empty path range.

The control also needs to cover the storage boundary rather than only native
ASCII strings. A Swift `String` can be backed by a bridged `NSString`; its
`String.Index` values are valid only with the originating String's encoding
and storage. The same textual value can therefore make raw index words look
like UTF-8 offsets in one case and UTF-16/transcoded offsets in another.
An adapter must exercise native and bridged-NSString construction, non-ASCII
scalars including supplementary characters, composed versus decomposed text,
percent-encoded text, and mutation after construction. The values must be
converted with Swift String operations before the originating String is
released.

The declarations remain refused. Returning the three raw words as Go integers
would expose Swift's private String.Index representation and would not provide
a usable range. Returning UTF-8 offsets would be an adapter that must retain or
reconstruct the exact Swift String and perform index conversion. A qualifying
adapter therefore needs an explicit String/range result contract, Unicode and
encoding differentials, nil/empty distinctions, and ownership controls around
the retained String. Until that contract exists, direct ABI admission would
be an unsupported representation claim.

## Re-audit at `f7ccf59`

The current generated census still refuses all eight identities with the
direct reason `unsupported property type` and the receiver note `receiver
parent has inheritance or conformance`. The package snapshot is now 738
accepted / 5998 refused / 6736 total; the range verdicts did not change.

An arm64e `swiftc -emit-silgen` probe re-confirmed every accessor as a
separate symbol with the same convention:

```
(@in_guaranteed URLComponents) -> Optional<Range<String.Index>>
```

The probe also exercised native and `NSString`-bridged construction with
non-ASCII scalars, mutation, empty components, and `mailto:`. Foundation
canonicalized the URL text before returning the ranges, and the native and
bridged cases agreed in those controls. That agreement does not turn the
index words into byte offsets: conversion still requires the exact Swift
String that owns the indexes, and mutation changes the component string and
the ranges. No generated adapter or ownership witness exists at this
revision, so no narrow direct route is justified.
