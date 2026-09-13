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
`8..<19`, path `19..<21`, and query `22..<23`; a Unicode URL produces
scheme `0..<5`, host `8..<30`, path `30..<43`, and query `44..<52`.
`mailto:user@example.com` has no host or query, and an empty
`URLComponents` has nil scheme, host, and query but a nonnil empty path.
These are native differential observations, not generated-package behavior.

The declarations remain refused. Returning the three raw words as Go integers
would expose Swift's private String.Index representation and would not provide
a usable range. Returning UTF-8 offsets would be an adapter that must retain or
reconstruct the exact Swift String and perform index conversion. A qualifying
adapter therefore needs an explicit String/range result contract, Unicode and
encoding differentials, nil/empty distinctions, and ownership controls around
the retained String. Until that contract exists, direct ABI admission would
be an unsupported representation claim.
